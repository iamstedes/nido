// Kills the built app and opens it again, with the demo and with the real
// service: the service it started must end with it, and the next one must be new.
// A service started by hand, or by another copy of the app, must stay.
//
//   xvfb-run -a dbus-run-session -- npm run test:forced-close [-- path/to/nido]
//
// Linux and macOS; everything runs in an empty profile. Quit any running Nidō first.
import { execFileSync, spawn } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import http from "node:http";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const app = resolve(process.argv[2] ?? join(root, "src-tauri/target/debug/nido"));
const agentctl = join(dirname(app), "agentctl");
if (process.platform === "win32") {
  console.error("Not on Windows: it would use your own profile.");
  process.exit(2);
}
if (!existsSync(app) || !existsSync(agentctl)) {
  console.error(`No app at ${app}: build it first (npm run sidecar && npx tauri build --debug --no-bundle).`);
  process.exit(2);
}
const linux = process.platform === "linux";
const { identifier } = JSON.parse(readFileSync(join(root, "src-tauri/tauri.conf.json"), "utf8"));
const DEMO_PORT = 17361;

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function until(test, seconds, what) {
  for (const end = Date.now() + seconds * 1000; Date.now() < end; await sleep(50)) {
    const found = await test();
    if (found) return found;
  }
  throw new Error(what);
}
const check = (ok, what) => {
  if (!ok) throw new Error(what);
};

let profile, env, running;

function begin(p) {
  p.log = "";
  p.child.stdout.on("data", (d) => (p.log += d));
  p.child.stderr.on("data", (d) => (p.log += d));
  p.child.on("exit", (code, signal) => (p.ended = signal ?? String(code)));
  running.push(p);
  return p;
}
const launch = (program = app, more = {}) => begin({ child: spawn(program, [], { env: { ...env, ...more } }) });
/** A service started by hand: nobody writes to its stdin, as in a terminal. */
const byHand = (...args) => begin({ child: spawn(agentctl, args, { env, stdio: ["pipe", "pipe", "pipe"] }) });

function settings(s) {
  const dir = linux ? join(profile, ".config", identifier) : join(profile, "Library/Application Support", identifier);
  mkdirSync(dir, { recursive: true });
  writeFileSync(join(dir, "settings.json"), JSON.stringify({ httpUrl: `http://127.0.0.1:${DEMO_PORT}`, language: "en", ...s }));
}

const sockets = { mock: () => join(profile, "nido-mock.sock"), serve: () => join(profile, ".local/share/nido/agentd.sock") };
const tree = (socketPath) =>
  new Promise((done) => {
    const req = http.get({ socketPath, path: "/desk/v1/tree", timeout: 2000 }, (res) => {
      let text = "";
      res.on("data", (d) => (text += d)).on("end", () => done(JSON.parse(text)));
    });
    req.on("error", () => done(null)).on("timeout", () => req.destroy());
  });

/** The pids of the services this copy of the app started, oldest first. */
const services = (p) => [...p.log.matchAll(/sidecar: agentctl .*\(pid (\d+)\)/g)].map((m) => Number(m[1]));
const adopted = (p) => p.log.includes("a daemon already answers");
function alive(pid) {
  try {
    process.kill(pid, 0);
    // Ended, but not yet collected by its parent: that is ended too.
    return !(linux && / \(agentctl\) Z /.test(readFileSync(`/proc/${pid}/stat`, "utf8")));
  } catch {
    return false;
  }
}
/** Waits until the app has started a service that answers; its pid. */
async function own(p, socket) {
  const pid = await until(() => adopted(p) || p.ended || services(p).at(-1), 30, "the app started no service");
  check(!p.ended, `the app exited (${p.ended})`);
  check(!adopted(p), "the app uses a service it did not start");
  await until(() => tree(socket), 10, "the app's service does not answer");
  check(alive(pid), "the app's service ended");
  return pid;
}
async function kill(p, signal = "SIGKILL") {
  p.child.kill(signal);
  await until(() => p.ended, 10, "the app is still there");
}
const gone = (pid) => until(() => !alive(pid), 5, `the service (pid ${pid}) outlived the app that started it`);

/** Another folder with the same app: an update, as the service's own path tells. */
function updated(name) {
  const dir = join(profile, name);
  mkdirSync(dir);
  for (const f of [app, agentctl]) execFileSync("cp", [f, dir]);
  return join(dir, "nido");
}

const tests = {
  "demo: killed and reopened": () => reopened("mock"),
  "real service: killed and reopened": () => reopened("serve"),

  "real service: killed, then a new version": async () => {
    settings({ daemonMode: "serve" });
    const old = launch(updated("old"));
    await own(old, sockets.serve());
    await kill(old);
    const next = updated("new");
    await own(launch(next), sockets.serve());
    const { server } = await tree(sockets.serve());
    check(server.agentctl === join(dirname(next), "agentctl"), `the service is still ${server.agentctl}`);
  },

  "demo: killed, then other settings": async () => {
    settings({});
    const first = launch();
    const pid = await own(first, sockets.mock());
    await kill(first);
    settings({ socketPath: join(profile, "other.sock") }); // the port is the same
    await own(launch(), join(profile, "other.sock"));
    await gone(pid);
  },

  "real service: ends by SIGTERM to the app too": async () => {
    settings({ daemonMode: "serve" });
    const p = launch();
    const pid = await own(p, sockets.serve());
    await kill(p, "SIGTERM");
    await gone(pid);
  },

  "real service: the app pauses, the service stays": async () => {
    settings({ daemonMode: "serve" });
    const p = launch();
    const pid = await own(p, sockets.serve());
    p.child.kill("SIGSTOP");
    await sleep(8000);
    check(alive(pid) && (await tree(sockets.serve())), "the service ended while the app was paused");
    p.child.kill("SIGCONT");
    await sleep(6000); // more than a health check
    check(alive(pid) && services(p).length === 1, "the service was replaced after the pause");
  },

  "real service: started again if it ends": async () => {
    settings({ daemonMode: "serve" });
    const p = launch();
    const first = await own(p, sockets.serve());
    process.kill(first, "SIGKILL");
    const next = await until(() => services(p)[1], 15, "not started again");
    await until(() => tree(sockets.serve()), 10, "the second service does not answer");
    await kill(p);
    await gone(next);
  },

  "demo started by hand: left alone": () => leftAlone("mock", "desk-mock", "--addr", ""),
  "real service started by hand: left alone": () => leftAlone("serve", "serve"),
};

async function reopened(mode) {
  settings({ daemonMode: mode });
  const first = launch();
  const pid = await own(first, sockets[mode]());
  await kill(first);
  await gone(pid);
  check((await tree(sockets[mode]())) === null, "something still answers");
  const second = launch();
  check((await own(second, sockets[mode]())) !== pid, "the same service");
}

async function leftAlone(mode, ...args) {
  settings({ daemonMode: mode });
  const mine = byHand(...args);
  await until(() => tree(sockets[mode]()), 10, "the service does not start");
  for (let i = 0; i < 2; i++) {
    const p = launch();
    await until(() => adopted(p), 30, "the app does not use the service that is there");
    await sleep(1000);
    await kill(p);
    await sleep(1000);
    check(!mine.ended && (await tree(sockets[mode]())), "the app took the service with it");
    check(services(p).length === 0, "the app started another service");
  }
}

if (linux) {
  // The app lets one copy run per session bus: another bus, another copy.
  tests["another copy of the app: its service stays"] = async () => {
    settings({ daemonMode: "serve" });
    const first = launch();
    const pid = await own(first, sockets.serve());
    const bus = begin({ child: spawn("dbus-daemon", ["--session", "--nofork", "--print-address"], { env }) });
    const address = await until(() => bus.log.trim(), 5, "no second bus");
    const second = launch(app, { DBUS_SESSION_BUS_ADDRESS: address });
    await until(() => adopted(second), 30, "the second copy does not use the first one's service");
    await kill(second);
    await sleep(1000);
    check(alive(pid) && !first.ended, "the first copy's service ended");
    // And when the first goes, the one that stays starts its own.
    const third = launch(app, { DBUS_SESSION_BUS_ADDRESS: address });
    await until(() => adopted(third), 30, "the third copy does not use the first one's service");
    await kill(first);
    await gone(pid);
    await until(() => services(third)[0], 15, "the copy that stays has no service");
    await until(() => tree(sockets.serve()), 10, "its service does not answer");
  };
  const deck = () => String(execFileSync("xdotool", ["search", "--sync", "--onlyvisible", "--name", "^Nidō$"], { timeout: 20000 })).trim();
  /** Asks the window to close, as its close button would, and waits for the app to exit. */
  const close = async (p) => {
    begin({ child: spawn("xfwm4", [], { env }) }); // it passes the request on
    await until(() => execFileSync("xprop", ["-root", "_NET_SUPPORTING_WM_CHECK"]).includes("window id"), 10, "no window manager");
    execFileSync("wmctrl", ["-i", "-c", deck()]);
    await until(() => p.ended, 10, "the app does not close");
    check(p.ended === "0", `the app exited with ${p.ended}`);
  };
  tests["real service: normal close"] = async () => {
    settings({ daemonMode: "serve" });
    const p = launch();
    const pid = await own(p, sockets.serve());
    await close(p);
    check(!alive(pid), "the app did not wait for its service");
    check(!existsSync(sockets.serve()), "the service was not stopped cleanly: its socket is there");
  };
  tests["real service: frozen at a normal close"] = async () => {
    settings({ daemonMode: "serve" });
    const p = launch();
    const pid = await own(p, sockets.serve());
    process.kill(pid, "SIGSTOP");
    await close(p);
    check(!alive(pid), "the frozen service is still there");
  };
  tests["from the demo to the real service"] = async () => {
    settings({});
    const p = launch();
    const demo = await own(p, sockets.mock());
    const id = deck();
    // The welcome card's “Use my agents”, at the bottom left of the quick panel.
    await until(() => {
      const at = Object.fromEntries(String(execFileSync("xdotool", ["getwindowgeometry", "--shell", id])).split("\n").map((l) => l.split("=")));
      const height = Number(at.HEIGHT);
      if (height < 180 || height > 260) return false;
      execFileSync("xdotool", ["mousemove", String(Number(at.X) + 95), "60", "sleep", ".1", "mousemove", String(Number(at.X) + 95), String(height - 37), "sleep", ".3", "click", "1"]);
      return services(p)[1];
    }, 30, "the app did not change service");
    check(!alive(demo) && (await tree(sockets.mock())) === null, "the demo is still there");
    await until(() => tree(sockets.serve()), 10, "the real service does not answer");
    await kill(p);
    await gone(services(p)[1]);
  };
}

const only = process.env.ONLY;
let failed = 0;
for (const [name, test] of Object.entries(tests)) {
  if (only && !name.includes(only)) continue;
  profile = mkdtempSync("/tmp/nido-fc."); // short: the services' sockets are in it
  env = { ...process.env, HOME: profile, TMPDIR: profile, LANG: "C.UTF-8", LC_ALL: "C.UTF-8" };
  for (const k of ["XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "AGENTSTERM_HOME", "AGENTSTERM_SOCK", "CLAUDE_CONFIG_DIR", "CODEX_HOME"]) delete env[k];
  running = [];
  try {
    await test();
    console.log(`ok    ${name}`);
  } catch (e) {
    failed++;
    console.error(`FAIL  ${name}: ${e.message}`);
    if (process.env.VERBOSE) for (const p of running) console.error(`---\n${p.log.slice(-3000)}`);
  } finally {
    // Only what this test started: its programs and the services they logged.
    for (const p of running) {
      if (!p.ended) p.child.kill("SIGKILL");
      for (const pid of services(p)) if (alive(pid)) process.kill(pid, "SIGKILL");
    }
    await sleep(200);
    rmSync(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 });
  }
}
process.exit(failed ? 1 : 0);
