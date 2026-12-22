// Starts the built app twice and checks that the second copy exits and the
// first one is asked to show itself. Quit any running Nidō first.
//
//   npm run test:single-instance [-- path/to/nido]
//
// On macOS and Linux the app gets an empty profile (HOME, TMPDIR); on Windows
// it uses yours.
import { spawn, spawnSync } from "node:child_process";
import { existsSync, mkdtempSync, rmSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const windows = process.platform === "win32";
const root = join(dirname(fileURLToPath(import.meta.url)), "..");
const app = resolve(
  process.argv[2] ?? join(root, "src-tauri/target/debug", `nido${windows ? ".exe" : ""}`),
);
if (!existsSync(app)) {
  console.error(`No app at ${app}: build it first (npm run sidecar && npx tauri build --debug --no-bundle).`);
  process.exit(2);
}

// Short on purpose: the mock daemon's unix socket path lives under it.
const profile = windows ? null : mkdtempSync("/tmp/nido-si.");
const env = { ...process.env };
if (profile) {
  Object.assign(env, { HOME: profile, TMPDIR: profile });
  for (const k of ["XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"]) delete env[k];
}

const running = [];
function start() {
  // Its own process group, so stop() takes the daemon sidecar with it.
  const child = spawn(app, [], { env, detached: !windows });
  const p = { child, log: "", code: undefined };
  child.stdout.on("data", (d) => (p.log += d));
  child.stderr.on("data", (d) => (p.log += d));
  child.on("exit", (code, signal) => (p.code = code ?? signal));
  child.on("error", (e) => {
    p.log += String(e);
    p.code = "not started";
  });
  running.push(p);
  return p;
}

function stop() {
  for (const { child } of running) {
    if (!child.pid) continue;
    if (windows) spawnSync("taskkill", ["/T", "/F", "/PID", String(child.pid)]);
    else {
      try {
        process.kill(-child.pid, "SIGKILL");
      } catch {
        // the group is already gone
      }
    }
  }
  if (profile) rmSync(profile, { recursive: true, force: true });
}

async function until(test, seconds, what) {
  for (let i = 0; i < seconds * 10; i++) {
    if (test()) return;
    await new Promise((r) => setTimeout(r, 100));
  }
  throw new Error(what);
}

let failed = false;
try {
  const first = start();
  // "daemon:" is logged at the end of the app's setup.
  await until(() => first.log.includes("daemon:") || first.code !== undefined, 30, "the app did not finish starting");
  if (first.code !== undefined) {
    throw new Error(`the first copy exited (${first.code}): is Nidō already running? Quit it and try again`);
  }

  const second = start();
  await until(() => second.code !== undefined, 15, "the second copy is still running");
  if (second.code !== 0) throw new Error(`the second copy exited with ${second.code}`);
  if (second.log.includes("daemon:")) throw new Error("the second copy went on to start before exiting");
  await until(() => first.log.includes("second launch"), 10, "the running copy was not told about the second launch");
  if (first.code !== undefined) throw new Error(`the first copy exited (${first.code})`);
  console.log("OK: the second launch exited and the running copy was asked to show itself");
} catch (e) {
  failed = true;
  console.error(`FAIL: ${e.message}`);
  for (const [i, p] of running.entries()) console.error(`--- copy ${i + 1}\n${p.log.slice(-3000)}`);
} finally {
  stop();
}
process.exit(failed ? 1 : 0);
