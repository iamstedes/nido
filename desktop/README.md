# Nidō — app

The always-on-top overlay that shows Claude Code and Codex sessions with their subagents
(Phase 2 of [docs/PLAN.md](../docs/PLAN.md), plus the Phase 3 buttons that need no native
code). Tauri 2, UI in Svelte 5 + TypeScript + Vite, core in Rust. It talks to the `agentctl` daemon
following [docs/desk-protocol.md](../docs/desk-protocol.md); the TypeScript types come from
[contract/desk-api.ts](contract/desk-api.ts).

![The open panel](docs/screenshots/readme/sessions.webp)

## Structure

| Path | What |
|---|---|
| `src/` | UI: `App.svelte`, `components/` (session card, node, inspector, permission, capabilities, settings) |
| `src/lib/desk/` | pure, tested derived state (`derive.ts`), Svelte store, Tauri or browser transport |
| `src/lib/i18n/` | **all** the texts (`en.json`, `it.json`), read by the UI and by the tray in Rust |
| `src/lib/pixel/` | Nidō's characters (`birds.ts`), species and plumages (`species.ts`), each project's bird (`flock.svelte.ts`), poses (`avatar.ts`) |
| `src-tauri/desk-client/` | Rust crate without Tauri: HTTP and SSE over unix socket or loopback, reconnection, watchdog |
| `src-tauri/src/` | core: sidecar, connection, events to the webview, commands, window, tray, `focus/` |
| `scripts/` | sidecar for every triple, icons, screenshots, README images (`readme-media.mjs`), pixel art sync |

## Running it

You need Go (for `agentctl`), Node 22, stable Rust and, on Linux, Tauri's system dependencies
(`libwebkit2gtk-4.1-dev`, `libayatana-appindicator3-dev`, `librsvg2-dev`, `libxdo-dev`).

```sh
cd desktop
npm install
npm run sidecar            # agentctl for this machine in src-tauri/binaries/ (--all: every triple)
npm run tauri dev          # the app; it starts agentctl desk-mock as a sidecar by itself
```

UI only in the browser, connected to the mock over HTTP through Vite's proxy:

```sh
(cd ../backend && go build -o agentctl ./cmd/nido/agentctl && ./agentctl desk-mock) &
npm run dev                # http://127.0.0.1:1420/?view=expanded|pill&select=waiting
```

In the browser console `deskDebug.speak("<node id>", 3000)` simulates the voice event.

### A single copy

Starting Nidō when it is already open shows the open one's window (even if it was hidden from the
tray) and the new process exits. On macOS reopening it from Finder or the Dock does the same. The
development build and the installed one have the same identifier: before `npm run tauri dev` close
the installed one. To test it, with Nidō closed:

```sh
npm run sidecar && npx tauri build --debug --no-bundle
npm run test:single-instance
```

### Closed by force

`npm run test:forced-close` kills the built app and opens it again, with the demo and with `agentctl serve`, and checks that
the service it started ends with it while the others stay. Linux and macOS, in an empty profile; without a desktop:

```sh
xvfb-run -a dbus-run-session -- npm run test:forced-close
```

### Linux Debian 13 and XFCE

The test build includes the UI, the Tauri core and `agentctl`. It uses the mock at first start
and leaves the voice engines off. You need a Go compatible with `backend/go.mod`, an up-to-date
Node 22, npm and stable Rust. On Debian 13 install the build dependencies
and those of the graphical test with an administrator account.

```sh
sudo apt install build-essential pkg-config libwebkit2gtk-4.1-dev libgtk-3-dev libayatana-appindicator3-dev librsvg2-dev
sudo apt install xvfb xauth xfwm4 xdotool wmctrl x11-utils dbus-daemon
```

From the `desktop/` folder run the following commands.

```sh
npm ci
npm run build:linux
npm run test:linux
```

The debug package is in `src-tauri/target/debug/bundle/deb/`. To try
the app without installing it run `./src-tauri/target/debug/nido`.
Keep `agentctl` in the same directory. The test uses a temporary profile, a
dedicated Xvfb display and a slow mock on the local socket. The Wayland tests and
the command to bring the agent's window to the front are still open.

## How it works

- **Connection.** The core opens `GET /desk/v1/events` on the daemon's unix socket (setting
  `transport: "http"` for the loopback `http://127.0.0.1:7351`, loopback addresses only). It
  reconnects with 1→10 s backoff, closes a connection silent for 40 s, resumes the journal with
  `Last-Event-ID`. It forwards `desk://tree`, `desk://journal`, `desk://permission`,
  `desk://connection`, `desk://sidecar` to the webview. The state shown comes only from `tree`.
- **Sidecar (D4).** `externalBin` is `binaries/agentctl`; `scripts/build-sidecar.mjs` builds it
  as `agentctl-<triple>[.exe]` for `x86_64-pc-windows-msvc`, `aarch64-pc-windows-msvc`,
  `aarch64-apple-darwin`, `x86_64-apple-darwin` and Linux. Mode in the settings: `mock`
  (default, `agentctl desk-mock`), `serve` (configurable arguments, default `serve`) or `external`.
  Health check every 5 s, restart with 1→30 s backoff after an exit or 3 failed checks. If a
  daemon already answers on the endpoint, the app uses it instead of starting a second one.
  In `serve` mode the app adds `--network-opt-in`: the daemon opens no network ports unless
  `config.json` (`deviceAddr`) or an already approved device asks for it
  (`docs/desk-protocol.md` §1). The service the app started ends with it, even after a forced close
  ([details](#closed-by-force-the-service-ends-with-the-app-24-december-2026)).
- **Window.** A pill without decorations, transparent, always on top. The plugin
  saves position and size. On macOS it uses FullScreenAuxiliary and the status level, and the first click on
  an inactive Nidō acts right away (`acceptFirstMouse`), even if it lands on Approve or Deny.
- **Panels.** Settings, new session, “Today” and inspector cover the session list, which
  stays mounted; title and × stay in view while scrolling. The “waiting for you” counter becomes the
  button that returns to the list. If the voice recipient has to be chosen, the list stays visible.
- **First run.** After the demo is chosen or the hooks are in, a short tour of the real window is offered. It only points;
  Settings → “Tour” starts it again.
- **New session.** “+” asks for tool and folder, with recent folders and the system's own folder window, then opens a
  terminal through `agentctl open-terminal`.
- **Tray.** Show/hide, collapse to pill, settings, quit. The icon signals waits.
- **Avatars.** Each project has its own bird, or, if the person prefers, Claude is an orange owl and Codex a blue bird
  ([details](#a-bird-for-each-project-24-december-2026)). The subagents' chicks
  wear an explorer's hat, a programmer's helmet, the reviewer's glasses
  or the planner's beret and pencil. The generic chick has no accessories.
  The laptop means work, the tilted head thinking, the hop completion and the Zs a pause.
  “Change the bird” in a session's menu chooses species and plumage for its project. Voice reading moves the beak. Requests (?) and errors (!) always take precedence.
  Reduce motion keeps the static pose.
- **Permissions.** The app composes the title from the tool, in the app's language (“Wants to run a
  command”, “Wants to edit a file”…, `src/lib/desk/titles.ts`), with the detail below; the
  daemon stays language-neutral. While the pointer is on the list, or a permission is
  open, cards don't change order; every Approve/Deny acts on the request (`requestId`)
  drawn in its card. Approve / Deny in the card and in the inspector, with a countdown to
  `expiresAt` on the daemon's clock; on expiry, or with a `409`, the UI says “answer in the app”.
- **Capabilities per session** ([docs/VOICE-PILOT.md](../docs/VOICE-PILOT.md)). Detection, status,
  reading, bring to front, copy and direct send are shown separately. The contract doesn't have
  a field to say them yet, so the UI derives them cautiously: the desktop app doesn't receive text
  (“direct send: no”), the terminal “to be verified”, bring to front “no” until there is native focus,
  reading “partly” because `lastMessage` is a preview.
- **Text.** The recipient is always written above the draft and sending is explicit. If the daemon
  answers `fallback: clipboard`, the app **only copies** (from the core, with
  `tauri-plugin-clipboard-manager`: no user gesture in the webview is needed), says so and keeps the draft: it doesn't bring anything to the
  front and doesn't paste by itself (unlike what §5 of the contract suggests, see below).
- **Focus (Phase 3).** `focus_node` asks the daemon for `focus-target` and passes it to `focus::NativeFocuser`,
  right after the click. For the Codex app it first opens the `codex://…` deep link. Then it tries the processes of the
  chain from the tool upwards: on Windows the first one with a visible window (`EnumWindows`,
  `ShowWindow(SW_RESTORE)`, `SetForegroundWindow`, `AttachThreadInput` as a backup); on macOS the first
  app (`NSRunningApplication.activate`). For the Claude or Codex app it brings the app to the front, not the
  conversation. It never writes into the window. The UI says the outcome: in front, no window
  found, refused by the system; on Linux “the app doesn't bring windows to the front”. With the mock the
  PIDs are fake: `agentctl desk-mock --focus-pid <pid>` puts a real process at the head of the terminal's
  chain.
- **System notifications.** For “waiting for you” (`needs_you`) and “done” (`task_done`), off
  by default (Settings → “System notifications”, `tauri-plugin-notification`). Only recent events,
  not those re-read on a reconnection. Settings → “Events that notify” chooses the kinds: permissions and
  questions (`needs_you` with reason `permission`, `question` or `input`), errors and blocks (`needs_you` with
  reason `error`), completions (`task_done`); all of them until the person says otherwise. The choice is in
  `settings.json` (`notifyPermissions`, `notifyErrors`, `notifyCompletions`), is asked in one place
  (`mayNotify` in `lib/desk/notices.ts`) and stops only the notification: list, counts, “Today” and the pill
  opening by itself stay the same. Telegram has its own switch and doesn't follow it.
  Desktop notifications don't tell the app about the click: if you return to
  Nidō (its window takes focus) within 2 minutes of a notification, that agent's inspector opens.
  Not when a press inside Nidō gave it the focus (**Approve** on the pill), nor when the pill already
  shows that request with its buttons.
- **Send.** The button says “Send” with `capabilities.send` and “Copy to clipboard” without (the draft
  stays). A closed session (`ended`) is dimmed with “closed”, without bring to front or send; a draft
  for it stays and the app asks for another recipient. If it closed after an error, the reason stays until it is read
  ([details](#closed-after-an-error-the-reason-stays-until-it-is-read-24-december-2026)).
- **Voice.** The app integrates `desktop/crates/deck-voice` (PRs #6 and #7): the core in
  `src-tauri/src/voice/`, the UI in `src/lib/voice/`, the interface in
  [docs/desk-voice-app.md](../docs/desk-voice-app.md). In the UI: push-to-talk (button and
  global shortcut), dictated draft to check and send by hand, “Read”/“Stop”, “Tell me the
  status”, talking avatar, voice settings (automatic announcements off by default). Without the
  `voice-*` features the build runs with engines off: no audio, the UI says so.

## Pill

On the desktop the pill is the only shape, even with an earlier configuration.
Hovering enlarges the pill slightly. A click on a bird opens its details, while the arrow or the counter show all sessions. To close it use **Collapse**,
Esc or Ctrl+Shift+L with the window active, or **Collapse to pill** from the tray menu.
Closing by hand keeps the draft and leaves the permission pending. A new request
can open a new preview. Automatic closing keeps respecting drafts.
**Themes.** In Settings → Theme you choose among Essential (black, the default), Paper (light) and
Sunset (purple). It changes right away and survives a restart (`nido.theme` in the webview). The colors are in
`src/themes.css`. Tested on 22 December 2026 with vitest, in
Chromium and in the real window on Linux (XFCE/X11 under Xvfb, fake daemon); not on macOS and Windows.

**Panel from the icon.** A click on the Nidō icon in the menu bar or tray opens the panel with
all the agents, in place of the pill; another click, Esc or a click elsewhere close it. The icon's
menu also has “Open the panel”: on Linux it is the only way, because there the click only opens the menu.
To hide the pill use “Show / Hide” in the menu. Tested with vitest and in Chromium
(22 December 2026); **not tested** the real click on the icon on macOS, Windows and Linux.
**Pin to top center** is on by default. Turn it off to drag from the edges,
turn it back on to recenter on the current monitor. The preference stays in the webview.
The first start too stays in the pill: its card is in the quick panel. Nothing opens the full window by itself any more; for who still
has it saved, its ▴ goes back to the pill.
Hooks to update don't open anything: the card waits in the panel. There is no compact view any more (22 December 2026).

The strip shows up to five avatars. Attention requests, voice and work in progress
take precedence. The counter says how many other agents there are. The native window
is 52 points high at rest and resizes at the ends of the transition. The damped spring
lasts 410 ms and is turned off with Reduce motion. The CSS filter
can only see the page in the webview, so the dark tint keeps the contrast.

Test from the root, with dependencies already present, in two terminals:

```sh
cd backend && go run ./cmd/nido/agentctl desk-mock
```

```sh
cd desktop && npm run dev
```

1. Open `http://127.0.0.1:1420/?view=pill`. Check the avatars, the waiting border and
   the speech bubble with `deskDebug.speak(null, 3000)` in the console.
2. Verify that hovering alone doesn't open the panel. Use click, Enter or Space. Move away for 360 ms, come back to
   cancel closing. Also try Esc and the system's Reduce motion preference.
3. At second 11 of the cycle, with the pointer outside, check the command, the time and
   Approve/Deny. Try both decisions in different cycles. With several requests the
   first open one appears, a click on the strip shows all the cards. Check the stable order.
4. Try `deskDebug.dictate({text:"Test",nodeId:null,target:null,needsTarget:true})`.
   The cards stay visible even outside the window. Reload to reset the voice mock.

For Tauri stop Vite and the external mock, then from the root run
`cd desktop && npm run sidecar && npm run tauri dev` in mock mode. On macOS and Windows
still to try: focus while typing in an editor when the permission arrives, smoothness
on screens with different DPIs, transparency over white and black backgrounds and restoring after
a move and restart. Svelte rendering checks with simulated data don't cover these cases.

## Message in the nest

While a session works and receives text (`capabilities.send`), next to “Send” there is “Send when
it finishes”. The state machine is in `src/lib/desk/queued.ts`.

- It goes only after a `task_done` of that session with a `seq` after the confirmation, and after
  re-reading the tree from the daemon (command `desk_tree`): session present, open, idle, without open
  requests and with `send` true. If it is still working or asks something, it waits for the next `task_done`.
- A single `POST …/text`. If it doesn't answer `sent`, the message goes back to being a draft with the reason and doesn't go again by
  itself. With `clipboard` Nidō **doesn't touch the clipboard** (decided on 22 December 2026: at the end of a turn the person
  is doing something else); with `check` or a timeout it may already have arrived, and it says so.
- It also goes back to a draft on an error, a session closed or gone, a lost send, a restarted daemon, or if the session
  stays idle 5 s without `task_done` (for example after Esc).
- It isn't offered to `tracking: seen` sessions: without hooks the end of the turn doesn't arrive.
- It stays in memory only: closing Nidō loses it.

## Checks done

The maintainer confirmed that voice works with a real microphone in a later test,
distinct from the historical session reported below.

The test logs below were written when the app was in Italian: interface labels are given here
with their current English text, while messages typed or spoken during a test are kept in Italian.

### macOS 26 Intel

12/12/2026, Intel Mac (x86_64), macOS 26.7, without Homebrew. Go 1.27.5, Node 26.15.0 (official
archive), Rust 1.100.1 (rustup, minimal profile), Apple's Command Line Tools (clang 21). First
build for `x86_64-apple-darwin`. Voice excluded from the test (no Piper or whisper model).

**Build** (times on this Mac, with empty npm and cargo caches):

| Command | Outcome | Time |
|---|---|---|
| `npm install` | ok, 0 vulnerabilities; npm 11 doesn't run the `fsevents` script (`allowScripts` warning), with no visible effects | 7 s |
| `npm run sidecar` | ok, `agentctl-x86_64-apple-darwin` | 21 s |
| `npm run check` | ok, 0 errors and 0 warnings | 9 s |
| `npm test` | ok, 53 tests | 5 s |
| `cargo test --workspace` | ok, 33 tests, no warnings (including crate download) | 155 s |
| `AGENTCTL=… cargo test -p desk-client --test mock_daemon` | ok | 26 s |
| `npm run tauri dev` (first app compilation) | ok | 67 s |
| `npm run tauri build -- --debug --bundles app` | ok, `Nidō.app` of 66 MB | 76 s |

**App with the fake daemon** (`tauri dev` and then the debug `.app` bundle, always with the
`desk-mock` sidecar). The user did the manual tests; clicks and window screenshots also with
computer use, which only sees an app with a bundle: hence the bundle.

| Item | Outcome | Seen |
|---|---|---|
| a) window | ok | no borders, transparent background, stays above other apps (window level 5), drags from the header; after “Quit” and restart it comes back where it was left. The state file saves `width: 0, height: 0` and `decorated: true` (see B5) |
| b) tray | ok | icon present, “!” when someone is waiting, menu, show/hide, view change |
| c) views and avatars | ok | compact (the window takes the content's height, 85 px) and expanded; parent and three subagents indented; poses: “?” when waiting, party at the end of work, zZ when paused, parent's crown and hats by role, blue Codex |
| d) permission | ok | “Approve” from the card → “Approved”, the coder resumes; next round “Deny” from the inspector → “Denied”; countdown down to “Expires in 2 s”, then “Expired: answer in the app” and the buttons disappear |
| e) reviewer's question | ok | at +18 s avatar with “?” and “2 waiting for you”, at +21 s it disappears (`needs_you` 23:33:52, `attention_cleared` 23:33:55 in the journal) |
| f) inspector | ok | state, “running for”, model, tokens (input, output, cache), attention reason with command and context, last answer in markdown (marked “preview” only if it is). Since 18 December 2026 no cost and no capabilities table (this stays in the settings, `AgentsPanel`) |
| g) Spaces and full screen | **partly** | the overlay follows desktop switches; **it doesn't appear over a full-screen app** (Safari). See B1 |
| h) robustness | ok | `kill -9` of the sidecar → `agentctl exited (code None); restarting in 1s`, new sidecar after 1 s and UI “Connected” again; “Quit” from the tray → `sidecar: stopping pid …`, no process left |
| i) draft to the session | ok | above the draft there is “To: checkout-api · … (Claude, app)”; “Send” with a real click → “Not sent: copied to the clipboard”, draft kept, nothing pasted elsewhere. With a synthetic click (computer use, window in the background) `navigator.clipboard` is refused: the UI says so and keeps the draft (B3). When the recipient session disappears, a notice at the top says so and keeps the draft |

**App with real Claude sessions.** Test daemon from the integration branch (`agentctl serve` with
`AGENTSTERM_HOME` in a test folder, `localAddr` 127.0.0.1:7350, empty `deviceAddr`). Hooks
**project only**: the block from `agentctl install-hooks claude --dry-run` in the
`.claude/settings.local.json` of a synthetic folder. `~/.claude/settings.json` identical before and
after (SHA-256), `~/.codex/hooks.json` absent. In the app: Settings → “Already started by me”
(`external`) and the path printed by `agentctl desk-socket`, then “Save and reconnect”: the mock
sidecar stops and the app connects to the real daemon, all from the UI. Surfaces: **Claude Code CLI
2.1.346** in a terminal and **Claude desktop app, Code tab**, open together on the same
folder. Codex not tested.

| Scenario | Outcome | Seen |
|---|---|---|
| simple turn (CLI) | ok | the session appears at `SessionStart` (surface unknown, then “terminal”); “working” → “done”, one `task_done`, cost and title |
| permission approved from the app | ok | “1 waiting for you”, command and countdown; “Approve” → the CLI writes “Allowed by PermissionRequest hook”, the command runs |
| permission denied from the app | ok | “Deny” → the CLI writes “permission denied · The user denied this from Nidō” and the file isn't created. The agent didn't look for the cause of the block (V2 of the daemon check didn't recur) |
| permission answered in the terminal | ok | “Yes” in the CLI → `permission_closed answered_elsewhere` after less than 1 s and the notice in the app disappears by itself |
| question (AskUserQuestion) | ok | “1 waiting for you” with the question and the first option, without Approve/Deny; on answering in the terminal `attention_cleared question` and the notice disappears |
| two background subagents | ok | parent and two children indented, duration and cost per node, a single `task_done` after the children. The children lasted 3 s: their “working” state wasn't seen |
| Esc | ok, with delay | no hook: the node stays “working” about 30 s, then “paused” (`idle`) when the daemon re-reads the transcript; no `task_done` (like V1) |
| CLI and app together | ok | two cards: “app · deck-project · <sidebar title>” and “terminal · deck-project · <title>”. With a permission open in each, “Approve” on the app's card and “Deny” on the CLI's: the app's file created, the CLI's not, each decision recorded on the right session. In the Claude app the user clicked nothing; whether its confirmation box appeared wasn't observed |
| “Bring to front” | as expected | the UI says it asked to bring it to the front: window unknown. It isn't a send; log `focus (not implemented yet): kind=unknown pid=None chain=[]`. No window moves (Phase 3; the daemon gives `focus: false`) |

Text to real sessions not tested: the real daemon always answers `fallback` (`send: false`).

#### Bugs and differences found on macOS

- **B1. The overlay doesn't appear over full-screen apps.** Steps: app started; Safari full
  screen with the green button. Expected: the overlay stays visible, as on the other desktops.
  Seen: the overlay isn't there (on normal desktops it is). Hypothesis already in the README, not verified in the
  code: the window needs `NSWindowCollectionBehaviorFullScreenAuxiliary` besides
  `CanJoinAllSpaces` (`visibleOnAllWorkspaces`).
- **B2. The voice says “text copied” even when the copy fails.** Read in the code, not
  heard (TTS off): `send_draft` in `src-tauri/src/voice/mod.rs` calls
  `say("testo_copiato")` as soon as the daemon answers `fallback`, before and independently of
  `navigator.clipboard.writeText` in the webview. Steps: draft to the mock's Claude session,
  “Send” with the copy refused (see B3). Expected: no copy announcement if the copy fails.
  Seen: the UI says it wasn't sent nor copied and meanwhile “Speaking /
  Quiet” appears for a moment, that is the voice reply without a node, even with voice off.
- **B3. Copy refused without a user gesture.** The copy happens after the `await` of the
  daemon's answer (`sendDraft` in `src/lib/desk/store.svelte.ts`). With a real click
  WKWebView accepts it; with a synthetic click on a background window it refuses it with
  `NotAllowedError`. Not a problem for the user, but it is for automated tests and, perhaps, for a
  voice send (no click). The message is mixed: the Italian text followed by “The request is not
  allowed by the user agent… permission..” (English and a double period).
- **B4. Header on two lines.** In the expanded view, with “1 waiting for you”, “NIDŌ” wraps.
  Cosmetic only.
- **B5. Window state with zero size.** `~/Library/Application Support/<identifier>/.window-state.json`
  saves `width: 0, height: 0, decorated: true`; the position is right and on restart the window is
  400×600 again. No effect seen.
- **B6. “Status: partly” with project hooks.** With project-only hooks the daemon says
  `hooksClaude: missing` (it only looks at the global file) and the UI shows status “partly”, even though
  the hooks arrive. An effect of the test configuration; with global hooks not tested.
- **B7. Permission title in English.** The card says “run this command?” (it arrives like that from the daemon)
  in a UI that was entirely in Italian.
- **B8. Cards change order while you look at them.** Sessions are sorted by most recent:
  after an approval the other session's card can move to the top. With two open permissions
  a click made at a glance can land on the wrong card. It didn't happen in the test; it is a
  risk for Approve/Deny.
- **Documentation:** “How it works → Voice” says the app doesn't integrate `deck-voice`, but
  `src-tauri` depends on `deck-voice` and the UI shows microphone, “Read”, “Tell me the status” and
  the “Speaking” banner.
- Note: at startup after a “Quit” the mock's socket is still on disk
  (`Connection refused` in the log for a second), then the new mock replaces it. The app's
  log has times in UTC.

#### Status of the bugs (branch `claude/app-macos-fixes`)

Fixed in the code and covered by tests in the container; **to retry on the Mac** (steps below):

| Bug | Fix | Tested in the container | Only a Mac can confirm |
|---|---|---|---|
| B8 card order | the order stays put with pointer or focus on the list and with an open permission; the buttons are tied to the card's `requestId` | vitest tests: stable order, new sessions at the bottom, decision to the given `requestId` | — (same code) |
| B1 full screen | `NSWindowCollectionBehavior` `CanJoinAllSpaces` + `FullScreenAuxiliary` + `Stationary` and level `NSStatusWindowLevel` (25), only `cfg(target_os = "macos")` | `cargo check` and `clippy` for `x86_64-apple-darwin` | that the overlay appears over a full-screen app |
| B3 copy without gesture | copy from the core (`tauri-plugin-clipboard-manager`, registered once): for `voice_send_draft` the voice core does it in Rust and the UI trusts `copied`/`copyError` without copying again; for the old `send_text` the UI copies with the plugin's `writeText`. The error message is in the app's language only | vitest tests: copy from the transport, “not copied” if it fails, draft kept | that the copy succeeds even with a synthetic click |
| B4 header | name and badge don't wrap, the connection text shortens | — | seen on 18 December in WKWebView: no wrapping ([details](#interface-finishing-fixes)) |
| B5 window state | no behavior change: the plugin saves only `POSITION`, the other fields are its defaults and aren't re-read. Documented under “Window” | reading the plugin 2.5.1 code | — |
| B6 “partly” | `hooksClaude`/`hooksCodex` concern only global hooks: the status is “to be verified” with “Global hooks: missing…” | vitest tests | — |
| B7 English title | title composed by the app from the tool; without a `PermissionRequest` (permission known only from `Notification`) “Asks for permission: ” followed by the daemon's text, which is the only detail | vitest tests | — |
| B2 voice “text copied” | belongs to voice (V's core) | — | — |

Steps on the Mac:

1. `npm run tauri dev`; in the log look for `window: collection behavior 0x111, level 25` (B1).
2. Safari full screen (green button): the overlay must stay visible over Safari. If it doesn't
   appear, try with the app in accessory mode (no Dock icon), which macOS requires for
   some windows over full screen: it is a behavior change, to be decided first.
3. With the mock, two open permissions: keep the pointer on the list and approve one; the other
   card must not move (B8).
4. Draft to the mock's Claude session, “Send” with a synthetic click (computer use): the UI must
   say “Not sent: copied to the clipboard” and the clipboard must contain the draft (B3).
5. “1 waiting for you” in the expanded view: header on one line (B4). Permission title in the app's language (B7).

### macOS 26 Intel · milestone 0.4 (native window, real Claude Code)

18 December 2026, Intel Mac (x86_64), macOS 26.7.4, Claude Code 2.1.346, build `a2fb175` of `main`
(`npm run tauri build -- --debug --bundles app --features voice-audio`: debug `Nidō.app`, 74.6 MiB).
`npm run check` without errors, `npm test` 138 tests. Real daemon (`agentctl serve`) in the default data
folder, local only (empty `deviceAddr`); app in `external` mode. Hooks **project only**
(`.claude/settings.local.json` in two synthetic folders): `~/.claude/settings.json` identical before and after
(SHA-256), `~/.codex/hooks.json` absent. The first-run card, which proposed global hooks, was
closed with “Not now”. App driven in the background with computer use (synthetic clicks and typing).

| Scenario | Outcome | Seen |
|---|---|---|
| + button (Terminal.app) | ok | “Open a terminal” opens Terminal.app without AppleScript or permissions; the session appears after about 12 s with `tracking: hooks`, `send: true`, empty `pendingRuns`. Tested with one folder; the second session was opened with `agentctl open-terminal` from a shell (the same command), because the path field didn't respond reliably to background control |
| Two managed sessions, send after switching window | ok | draft typed in the inspector, recipient visible (“To: proj-alfa · main (Claude, terminal)”), TextEdit in front, send button: in alfa's transcript **a single** user message with the marker, none in beta's |
| Destination gone | ok | beta's `claude` process closed with the draft ready: “The draft's session (…) is closed. The draft is kept: pick another agent…”; the draft is in no transcript. It isn't redirected by itself: “Use it for this recipient” or “Discard the draft” |
| Session opened in a terminal without `agentctl run` | ok | `send: false`: “Copy” puts the text on the clipboard, says to paste it into the conversation yourself and that the draft stays here, neither pastes nor sends (no transcript contains it) |
| Preview and reading | partly | the last answer is marked “preview” and “Read” activates after the first `Stop`; **not audible**: synthesis and dictation are “not installed” (no Piper, no whisper model, build without `voice-download`) |
| Choosing an option | ok | single-choice question asked by Claude (`AskUserQuestion`, `choose: true`): a choose button and “Copy” per option; choosing 2 asks to confirm pressing option 2 (“Verde”) in session proj-alfa, which can't be undone; confirmed → Claude answers “Verde” |
| “Today” panel | ok | says since 19:04, when the daemon started, and that nothing is saved to disk; 7 events in order (work finished, session closed, has a question, no longer waiting for you…); searching “beta” gives “1 of 1” |
| “What happened while I was away?” summary | partly | only the empty state seen (no events since HH:MM). With the window driven in the background the triggered turns fell before the “away” moment and the period menu (native control) doesn't open in the background: **the case with events wasn't seen** |
| “Bring to front” | **inconclusive** | the UI says it couldn't bring it to the front: “macOS did not activate Terminale (29608)”; Safari stayed in front. The click was synthetic and Nidō wasn't the active app: to repeat with a real click |

Found:

- **A question's options on one line.** In the card's box and in “Today” the options appear joined
  (“Rosso — Rosso Verde — Verde Blu — Blu”); in the inspector they are separate. Cosmetic only. Fixed with
  #51 ([details](#interface-finishing-fixes)).
- **`open-terminal` and the data folder.** The `.command` script that opens Terminal doesn't pass `AGENTSTERM_HOME`: with
  a test data folder the new window would look for the launch file and socket in the default one.
  The test was done with the default folder.
- **Text field of the + panel.** With synthetic clicks and typing in the background the path field
  concatenated two paths instead of replacing the first; not observed in real use. Rechecked with a
  full-screen click, cmd+A and typing: the text is replaced, no change made.

Not tested: microphone, shortcut and dictation (no engine installed; downloading the model and whisper-cli
requires explicit permission); session in Claude's desktop app; dragging, recentering, full screen
and clicking another app with a draft or a permission pending; Codex (not found in `PATH`); subagents and Esc
on this build; the summary with events; “Bring to front” with a real click.

#### Interface finishing fixes

18 December 2026, same Mac, debug `Nidō.app`. Defects reproduced on `main` `305ddca` and fixed in
four PRs, then merged into `main`. **Fake sessions**: synthetic hook events sent to a test `agentctl serve`
with its own data, and `agentctl desk-mock` in the browser. No real Claude session.

| Defect | Fix | Seen in the native window |
|---|---|---|
| A question's options joined on one line | #51: one per line, numbered | three numbered lines in the card and in “Today” |
| Narrow panels, with the fixed card above covering them | #52: the panel covers the list, fixed header | “Today”, settings and inspector full height; the counter returns to the list |
| The first click on an inactive Nidō didn't open the pill (reproduced with TextEdit in front) | #53: `acceptFirstMouse` | one click opens the list, which stays open |
| Connection status cut off (“Daemon not reach…”) | #54: “Disconnected”, “Connecting…” | the intermediate text for not connected was seen, still cut off; “Disconnected” not seen again |

The native test was done with the four fixes merged, before the last text change of
#54. On `main` after the merges: `npm run check` without errors, `npm test` 197 tests. Reduced motion:
in headless Chrome, forced, 0 animations and 0 transitions in list, settings, “Today” and
inspector.

Not tested: “Disconnected” on screen, real Claude sessions, a mouse or trackpad click made by a
person, the first click on an owl or on Approve/Deny, choosing the voice recipient with a panel
open, the “New session” panel, “Reduce motion” from the macOS settings, Windows, Linux.

### macOS 26 Intel · dictation with the real microphone

18 December 2026, same Mac (macOS 26.7.4 Intel), build from `main` `850e244`
(`npm run tauri build -- --debug --bundles app --features voice-audio,voice-whisper-rs`, debug `Nidō.app` of
75.5 MiB). whisper.cpp is compiled **into** the app (`cmake` 4.5.1 from PyPI in a venv). `npm run check` without
errors, `npm test` 196 tests. Model `ggml-small.bin` (487,601,967 bytes) downloaded by hand from Hugging Face into
`models/` of the app's data folder, used only after checking that the SHA-256 is the one pinned in
`WHISPER_SHA256` (`crates/deck-voice/src/assets.rs`); the build has no `voice-download`. No synthesis engine
(Piper not installed). Two managed Claude Code sessions (`agentctl open-terminal`), project-only hooks, real
daemon. The person spoke and pressed send; I read the app's log and the transcripts.

| Scenario | Outcome | Seen |
|---|---|---|
| Microphone and engine | ok | log: `voice: microphone Microfono MacBook Pro`, then `stt Ready`, `tts Missing`. The macOS permission step wasn't observed (dictation worked) |
| Dictation | ok | Italian sentences recognized without errors: “A che punto siamo?” and “Aggiungi il test del logout.” (`voice: heard …`; the second without “scrivi:” in the log: not clear whether said and removed, or not said) |
| Confirmed send to a session | ok | after sending the log says `text sent to` proj-alfa's session; in its transcript **a single** user message “Aggiungi il test del logout.”; zero in proj-beta and in alfa's old closed session; Claude answers that there is no logout code in the folder (synthetic folder) |
| Reading aloud | not testable | `tts Missing`: no synthesis, so no announcement or reading of the answer |

Not verified: the frontmost window at the moment of sending (the log doesn't record it and it wasn't noted whether
the person switched window); the latency from releasing the key to the draft (the log doesn't record the release); the
recipient and text shown on the draft (seen by the person, not recorded); refusal of the microphone
permission; pressing without speaking; recording beyond 30 s; shortcut already used by another app; automatic
key repeat; `base` versus `small`; “approva” by voice; the shortcut with the app full screen; Windows 11.
With the synthetic click the new pill doesn't open: for this test the selection and the send were done by the
person.

### macOS 26 Intel · sending to sessions started by hand

18 December 2026, same Mac (macOS 26.7.4 Intel), Claude Code 2.1.352 (`--model haiku`), branch
`claude/determined-bell-1459b4`, contract 1.7. Real daemon (`agentctl serve`) in the default data
folder, **project-only** hooks in the two synthetic folders. `agentctl install-shell` run on a test
`.zshrc` (`ZDOTDIR`): the real one and `~/.claude/settings.json` are identical before and after
(SHA-256). The Terminal.app windows were opened with `.command` files that run
`zsh -i -c claude`: the shell and the function are real, the command **was not typed by a person**. The
messages were sent with the same request the app makes (`POST …/text` on the socket), **not** from the
app's window.

| Scenario | Outcome | Seen |
|---|---|---|
| `install-shell`: preview, without confirmation, with `--yes`, removal | ok | `--dry-run` and the empty answer don't write; with `--yes` block and backup; `zsh -i` sees the function; `uninstall-shell` removes it |
| Three real sessions: two with the function, one with `command claude` | ok | the two with the function `send: true`; the hand one `send: false`, `sendBlock: not_run` |
| Send with TextEdit in front | ok | `sent`; in alfa's transcript **a single** user message with the marker, none elsewhere; TextEdit in front before and after |
| Send to the hand-started session | ok | `fallback`; the marker is in no transcript |
| Destination gone (alfa's `claude` process closed) | ok | `fallback: the session has ended`; the marker is in no transcript, beta receives nothing |
| Daemon restarted with sessions open | ok | right after, no session and `404` (the app keeps the draft); after a prompt written in beta (imitated by writing on the run's socket) `send: true` and the message arrives **once** |
| `claude -p` launched inside the session (`!` mode) | ok | appears as a session of its own, closed and not sendable; the containing session stays sendable |
| “Reopen” command (`agentctl run claude --resume <id>`) | ok | same session id, `send: true`, message arrived **once** |
| `agentctl run claude -p` | ok | answer on stdout, no run socket created |
| “Why can't I send” box | partly | seen in the browser (Vite) with a real tree of the daemon served read-only, with a session **marked by hand** `not_run`; not seen in the Tauri window, and the copy-command button wasn't pressed |

Covered only by Go tests (not seen with real Claude): the same conversation in two terminals, waiting for
an approval after the restart, an existing `claude` alias. The check on nested Claude is also proven
the other way round: with it removed, the test with two real runs fails. Not tested: iTerm2 (not installed), bash
as interactive shell, Linux, Windows 11 (the check on the process chain and the direct passthrough of
`-p` compile, they have never been run), Codex, Claude Code installations via npm, the new
`Nidō.app` with `agentctl` bundled in the package.

#### Second test: real `.zshrc` and built app

18 December 2026, same Mac, branch with `main` merged in. Debug `Nidō.app` copied out of the worktree;
`agentctl install-shell` run on the real `.zshrc`; `claude --model haiku` started in two interactive
terminals (tabs of the Claude Code app's terminal, not Terminal.app). The command was written
into the shell by a tool, not on the keyboard.

| Scenario | Outcome | Seen |
|---|---|---|
| The `.zshrc` function starts `agentctl run` | ok | two sessions with `send: true` |
| Message to alfa | ok | `sent`; one message in alfa's transcript, none in beta's |
| Beta's terminal closed, then message to beta | ok | `fallback`, in no transcript. The closed session stays listed as “not sendable” (`not_run`) though, not as closed |

Not tested: the send button in the native window (the Mac's screen was locked; the
messages were sent with the same `POST …/text` request), the draft kept in the app, and the command
typed by a person.

### Sending to an already open session: the routes on macOS 26

Question: can a Claude opened by hand **without** `agentctl run` be reached by writing only in its
terminal? The first two routes were tried on fake terminals created by the test; `do script` on
Terminal windows opened by the test (none of the user's windows).

| Route | Tried? | Outcome on macOS 26.7.4, normal user |
|---|---|---|
| `write()` on `/dev/ttysNNN` (owned by its user, mode `crw--w----`) | yes | the text appears **on screen**; the program doesn't receive it. It isn't a send |
| `ioctl(TIOCSTI)` on another's tty | yes | refused: `EACCES` (`EPERM` if opened write-only), even without a controlling terminal. It works only on your own controlling terminal. From root it would pass (read in the XNU source, not tried): Nidō must not run as root |
| The “master” side of the pty | no | only the terminal that created it holds it; there is no intended way to get it |
| Terminal.app, `do script … in` the tab with that `tty` | yes | really writes in the chosen tab, without bringing it forward, but **only a short one-line text goes by itself** (see below). Asks for the macOS “Automation” permission |
| iTerm2, `write text` in the session with that `tty` | no | same idea; iTerm2 isn't installed |
| Claude Code hook with `asyncRewake` | yes | **wakes an idle session opened without Nidō** and Claude carries out the request (see below). It arrives as a hook note, not as the person's sentence |

#### `do script` tried with real Claude Code

Claude Code 2.1.352, `--model haiku`, two sessions opened without Nidō (`proj-alfa`, `proj-beta`). The text was
sent by a test script with `osascript`, not by Nidō. Checked in the transcripts.

| Test | Outcome |
|---|---|
| Short one-line text to alfa, with TextEdit in front | arrived **once**, only at alfa; TextEdit stayed in front |
| Tab chosen only by `tty` | not enough: an already closed tab had the same `tty` as the live one. Also require that `claude` be among its processes |
| Bytes received (a recorder in place of Claude) | a single block with Enter at the end, **without** the “paste” markers; 1500 characters arrive in two pieces (the first of 1022 bytes); control characters pass as they are |
| Three lines (117 characters), nothing else | **doesn't go**: stays in Claude's box |
| Next message sent with the previous one still in the box | the two merged into one message, and 146 of the second's 550 words were missing |
| 105 characters, and four lines (85), followed by a second Enter (`do script ""`) | arrived identical |
| 945 characters, followed by a second Enter | arrived whole, inside a `pasted_content` block |
| 3886 characters, followed by a second Enter | arrived split into four `pasted_content` blocks, with blank lines **in the middle of words** |
| Claude suspended with Ctrl-Z | the tab still appears occupied by `claude`, but **the shell executed the text** |

For comparison, with `agentctl run` 945 and 3886 characters go by themselves and arrive in a single
`pasted_content` block (58 extra characters, that is just the frame). So a long message is recorded by Claude
Code as pasted text with the chosen route too.

**Conclusion on `do script`: not implemented.** Using `do script` would need a second Enter, which can approve a
permission request that appeared in the meantime, and the “Claude is in front” check would stay at risk of
a change between check and send: if there is a shell, the text is **executed**. The Automation permission covers
**all** Terminal tabs. The route stays `agentctl run`: a channel towards a single program, without
macOS permissions, the same on Linux.

Not tested: the permission request for `Nidō.app` (in the test the permission belonged to the app running the
script), a send while Claude is answering, iTerm2.

#### `asyncRewake` hook: tried, works

18 December 2026, Claude Code 2.1.353, session started with `command claude --model haiku` (without `agentctl
run`), **project-only** test hook on `SessionStart` and `Stop`: a program waits for a file named after
the session and, when it appears, writes the text on stderr and exits with code 2.

| Scenario | Outcome |
|---|---|
| Message to an idle session, never used | the session wakes and answers |
| Request to create a file (session in auto mode) | file created and answer |
| How Claude sees it | “Stop hook feedback” in a `system-reminder`, not a message from the person |

It isn't in Nidō yet: the test is a separate script. To try: waiting beyond the hook's `timeout` (600 s in the
test), a session already open when the hook is installed, Claude's desktop app, a message
while Claude is working, two sessions together, a refusal by Claude because the text doesn't appear to be from the
person. A command such as `/context` this way isn't a command (not tried); with `agentctl run` instead it
is executed.

#### Sending to the session's inbox (cross-session messaging): the best route

18 December 2026, Claude Code 2.1.353. Every session opens its own socket (documented in
[cross-session messaging](https://code.claude.com/docs/en/cross-session-messaging); path read from
`~/.claude/sessions/<pid>.json`, whose format isn't documented). Tried with a script on a
`command claude` session (without `agentctl run`, without added hooks), with two other test sessions on, one in the
same folder. Line sent: `{"type":"user","message":{"role":"user","content":"…"}}`.

| Scenario | Outcome |
|---|---|
| Short message to an idle session | a turn starts; only in the destination's transcript |
| 3885 characters | arrived whole, not split |
| Request to create a file (auto mode) | file created |
| Message while Claude is working | read during the same turn (appears as `queue-operation`, not as a `user` line) |
| `/context` | **not executed**: arrives as text |
| Destination closed | connection refused, in no transcript |

Claude receives it as a “message from another session, not written by your user”: it doesn't count as consent and doesn't
approve permissions. According to the documentation a session that skips permissions holds it back. Not tested: modes
with permission requests, Windows 11 (the token is needed there), Linux. Codex has no similar
channel for already open sessions. It makes the `asyncRewake` hook above useless.

**Built into Nidō (contract 1.8) and tested with the real daemon**, same day, with the send done as
by the app (`POST …/text`):

| Scenario | Outcome |
|---|---|
| Two `command claude` in two folders | `send: true`, `sendVia: inbox` |
| Message to each | `sent` in 0.2 s; only in the destination's transcript |
| About 3900 characters | `sent`, a single message |
| Message while it works | `sent`, enters the answer in progress |
| `/context` | `fallback` with the reason, not written |
| Destination closed | `fallback`, in no transcript |
| Session of Claude's desktop app (Code) | `sent`, the message appears in the conversation. The session was announced to the test daemon with a hand-written `SessionStart`: it had no hooks |

Not tested: dictation through to a session, the mode with permission requests, the one that skips them
(`bypass`, blocked by the daemon), Windows 11, Linux.

#### Already open sessions show up without hooks

Before, Nidō knew a session only when one of its hooks announced it: one already open and idle was missing.
Now the daemon reads every second Claude Code's list of open sessions
(`<Claude config>/sessions/`, undocumented) and shows them right away (`tracking: seen`). Tested with the
real daemon and the app, same day:

| Scenario | Outcome |
|---|---|
| Daemon just started, no event | all open sessions appear, terminal and desktop app |
| Session without any hook (`--setting-sources user`), never used | appears; `sent`; then tokens arrive |
| First event of a session with hooks | moves to `hooks` |
| Session without hooks closed | disappears; a later send is an error and reaches no one |
| Send button in the window, two sessions in the same folder | says it was sent to proj-alfa; a single message, only in the chosen one |

**What isn't known about a session without hooks:** approvals, questions and subagents. Those need the
hooks installed.

### Linux, in the container

#### Real Claude Code on Linux

Test of 18 December in a Linux container, with Claude Code and the real daemon
(`agentctl serve` on an isolated data folder). Hooks aren't global: they were
passed with `claude --settings`, and for the ongoing conversation in
`.claude/settings.local.json`, hot-reloaded by Claude Code. The UI is the page
served by Vite and connected to the socket through a TCP bridge, seen in Chromium.
**It isn't the Tauri window**: `webkit2gtk-4.1` is missing here.

Tested with real sessions:

- a `claude -p` session is detected and appears with its name;
- the ongoing conversation appears, working, with the tool in use;
- a `general-purpose` subagent appears nested under the parent, with duration and avatar;
- a Bash permission is signaled. Without an answer it expires after 45 s and the command doesn't run;
- **approving** from the client (`POST /desk/v1/permissions/{id}`) runs the command exactly once,
  **denying** blocks it and Claude reports the refusal message; a second decision answers `409`;
- completion and session end are seen, with the last answer;
- with `endedKeepSeconds` at 20 s a finished session disappears from the tree after 20 s. The default
  value (600 s) wasn't waited for;
- a nonexistent model produces a real `StopFailure`: the daemon emits `needs_you` with reason
  `error` and detail `model_not_found`;
- a `--model haiku` session shows “n/a” instead of the cost;
- **from the UI's buttons** (Playwright in Chromium against the real daemon): “Approve” ran
  the command only once (`echo run >> file`, one line), “Deny” blocked it, the card shows
  “Approved” or “Denied”, and a second click right after didn't send a second decision;
- **global hooks**: with the hooks written by `install-hooks` into the `settings.json` of the configuration
  folder (`CLAUDE_CONFIG_DIR`), a `claude -p` session appears without `--settings`;
- **direct send** (`agentctl run claude`, two interactive sessions in a pty, folder already trusted):
  both show `send: true`; a message confirmed to A answers `sent`, A answers,
  B stays idle, and in A's transcript there is a single user message with that text. Not tested
  after switching the foreground window: there was no screen;
- **reduced motion**: with `prefers-reduced-motion` every avatar stays on a single frame in the
  compact, expanded and inspector views (40×34 and 60×51 px); without it, they animate. Tested with `desk-mock`.

Tested only with synthetic events, not with real Claude:

- the red “1 waiting for you” card, with the turn-failed title and the error text:
  the `StopFailure` event was sent to the hook on a fake session, because the real
  session closes right away.

Found and fixed:

- a session launched from another's shell (for example `claude -p`) showed as “app”, because
  the `claude` process above it was taken for the desktop app. On Linux the app doesn't exist: the
  name now counts only on macOS and Windows. With tests;
- the cost of `claude-haiku-5-5` was “≥ $0.00”: the price table only has `haiku 4.5` and the
  price of Haiku 5.5 isn't known. The UI shows “n/a” when the price is unknown and the total is zero.
  No need to add the price: costs are destined to disappear from the UI, and this
  fix with them. Meanwhile it can be set in `desk.prices` of `config.json`;
- the error notice's title was in English (“the turn failed”) inside an Italian UI: now the app writes it.

Fixed after the test (in the same branch):

- in `external` mode without `socketPath` the app used the mock's socket and showed invented
  sessions without saying so: now it uses the one where `serve` listens. With Rust tests;
- `npm run test:linux` now sets a UTF-8 locale by itself and, if the window doesn't appear, says so.

Decided: a tool that fails (for example reading a file that doesn't exist) is **not** an
error to signal. The notice comes only from `StopFailure`. Written in `docs/desk-protocol.md` and
pinned by a test.

#### Session started but silent (milestone 0.3, step 1)

Contract 1.3: `agentctl run` announces itself to the daemon (`POST /desk/v1/runs`) and the daemon lists it in
`Tree.pendingRuns` until the session sends the first hook. The app, after 8 s of silence, shows a
card saying Claude hasn't answered yet with the folder, a “?” in the pill and opens the pill once
for a few seconds. It doesn't read Claude's screen: it only says that the run exists and is silent.

Tested with **real Claude Code** on Linux, on 18 December, with a real `agentctl serve` and a folder never
seen by Claude (the “Do you trust this folder?” question, with “No, exit” preselected, was on screen):

- the run appears in `pendingRuns` 0.5 s after start and stays for the whole question (more than 12 s);
- after the answer the session appears after 20.8 s with `tracking: hooks` and `send: true`, and `pendingRuns`
  is empty again;
- with the session closed, `pendingRuns` stays empty.

Also tested: Go tests with a real `agentctl run` (`sleep` program) and a real daemon on a unix socket
(appears and disappears at the end of the run), refusal of invalid ids, folders and programs, order, two
announcements of the same run, a run whose socket doesn't answer, an absent daemon (the announcement never
slows startup). UI in Chromium with `agentctl desk-mock --silent-run`: card, “?” in the pill,
reduced motion. 96 frontend tests, `svelte-check` without errors.

Not verified: the card in the native Tauri window; macOS and Windows 11 (the announcement uses the unix socket,
which Windows 10 1803+ has, but it wasn't tested); Codex; the 8 s value on a slow computer (it is a
choice, not a measurement); a session that doesn't go through `agentctl run` (a terminal started by hand or
Claude's desktop app don't announce themselves).

#### Tools found and capabilities before the session (milestone 0.3, step 3)

Contract 1.4: `server.agents` says whether the daemon finds `claude` and `codex` on the computer. In Settings, rows
“Claude Code” and “Codex”, the app shows for each what it can do **before** a session exists: found, status, reading,
bring to front, copy, direct send. The daemon only looks whether the file is there (in `PATH` and a few usual folders),
it doesn't launch the tool.

Rules written in the code (`agentCapabilities`, with tests):

- a tool not found says “not found”, never “not installed”, and blocks everything except copy;
- **for Codex there is never a “yes”**: no real Codex was tried, so what would be a yes is “to be verified”;
- status and reading depend on the hooks (if missing, “to be verified” with the hooks' state);
- direct send, for Claude, is “partly”: only for sessions started by Nidō or with `agentctl run`.

Tested: with a real `agentctl serve` on Linux the daemon says `claude` found and `codex` not found, as it really is
(`codex` isn't in this container); with `PATH=/usr/bin:/bin` `claude` also shows as not found (the limit
written in the contract: a daemon started by an app can have a shorter `PATH`); with `claude` in `~/.local/bin`
and the same short `PATH` it shows as found. Go tests (order, answer held 10 s, `PATH`, usual folders, a
folder isn't the tool), frontend tests (102), UI in Chromium with `agentctl desk-mock --no-codex`.

After Codex's review: the folder list is shared with `agentctl run` (a tool “found” in
`~/.local/bin` also starts with a short `PATH`, with a test) and the daemon re-checks the list every 10 s, sending
the tree again if it changes (tested with a real `agentctl serve` and an open SSE client: `claude` from not found to
found after the file appeared).

Not verified: the native Tauri window; macOS and Windows (usual folders and `.cmd`/`.exe` not tried there);
any behavior of a real Codex; the tool's version (we don't read it).

Not verified: native Tauri window, Wayland, multiple monitors, Windows 11, Codex, Claude's desktop
app and a session already open before the hooks (not detected today: `tracking: seen` isn't there
yet). In the ongoing conversation the `PermissionRequest` hook was excluded.
In `go test ./...` three tests fail, already before the fix: `TestCompletionFromEachScript`
(`zsh` missing), `TestLiveSessionsFindsAHandStartedClaude` and `TestWatchedHandStartedSession`
(BSD `script` syntax).

#### Guided first run (milestone 0.3, step 4)

A card in the pill's quick panel, where permissions open too (since 23 December 2026; before, the app opened the
expanded view). In the demo it comes before the invented requests; a real permission or question comes before it, and the
card is there again after the answer. While the other daemon starts the card stays, with its button on “Starting…”, for
15 seconds at most. Looking at another window doesn't close it; Esc does, and the full panel has the card at the top of
the list. When a new daemon state says it is no longer needed, it goes away. `firstRunStep` (in `derive.ts`) decides what to ask, only from what the daemon and the
settings say:

| Case | What the card says | Actions |
|---|---|---|
| the app uses the fake daemon (this is how it starts) | “You are looking at a demo”: the sessions are invented | “Use my agents” (saves `daemonMode: serve`, the settings restart the daemon), “Stay in the demo” |
| real daemon, no tool found | “I can't find Claude Code or Codex” (doesn't mean not installed) | “See the demo”, “Not now” |
| real daemon, tool found, global hooks missing (`missing`, `partial`, `outdated`) | “Connect Nidō to your agents” | “Show what changes” (`POST /hooks/v1/install` with `dryRun`), then install the hooks (without `dryRun`), “Not now” |

Consent has two steps: the install button appears only after the preview and only if there is something to
change. The daemon writes the file with a backup of the previous one; the app shows the backup's path. The diff
lines are under “See the lines” and **the hooks token is hidden** (`maskHookToken`): the daemon's diff
contains the real token. Codex's `untrusted` isn't asked (trust is given in Codex); a tool that already has
a session with `tracking: hooks` isn't asked (the hooks work, maybe from a project). “Not now” closes
the card for good (`localStorage`, `nido.firstRun.done`). After installing, the result stays on the card
for 10 seconds or until it is closed; it waits for the person when a tool is left or the daemon adds a note; already open sessions don't use the hooks until reopened.

Tested:
- real daemon (`agentctl serve`, Linux) with a temporary `CLAUDE_CONFIG_DIR` that already had a theme and a user's
  `Stop` hook: the preview doesn't write; the installation writes, makes the `.bak` backup, keeps the user's theme and
  hook, state `installed`; the second time `changed: false`;
- `cargo test --test mock_daemon` (Rust client → `install_hooks`, preview, installation, unknown tool
  → 400) and `cargo check` of the Tauri core;
- UI in Chromium with `agentctl desk-mock --no-hooks` (the fake daemon shows no sessions until the hooks
  are “installed”, like the real one; it writes nothing) and vitest tests (`firstRunStep`, store, hidden token).

Not verified: the native Tauri window (`install_hooks` command, opening the expanded view, saving
`serve` from the button); moving from the demo to the real daemon inside the app; clean machine (step 5); macOS and
Windows 11; Codex (hooks and trust). From the browser
(`npm run dev`) with a real daemon `/hooks/v1` is only on the unix socket, not on loopback: installing doesn't work from there
(the error it gives wasn't tried); test it with `desk-mock`.

#### Short tour and dictation step (24 December 2026)

`Tour.svelte` and `lib/desk/tour.svelte.ts`. The offer takes the place of the first-run card, in the pill's quick panel or
at the top of the full one, after “Stay in the demo”, once the hooks are in, or when the real daemon needs nothing more after
“Use my agents”. “Not now” to the hooks doesn't offer it. Steps: who is waiting, a permission, a message, “Today” and
Settings, and dictation when `stt` isn't `off` (`off`: the build has no microphone, like the published 0.1.0).

- Each step rings the real thing with a dashed outline (`data-tour` on `<html>`), when it is on screen. The tour never calls
  the transport or the voice and never selects a session: for the message the person opens one.
- A real open permission or question leaves one line, “An agent is waiting for you”, and the step is back after the answer.
  The demo's requests don't count, and each step says they are made up. Behind the guided test the tour is hidden.
- Esc or “Skip the tour” ends it from any step; the focus goes to ⚙ (to the arrow, from the quick panel). `nido.tour.done` in
  `localStorage` keeps it away; Settings → “Tour” starts it again. Who has `nido.firstRun.done` already isn't offered it.
- “Set it up now” only opens Settings → Dictation. There “Download the model” is the only way the model is fetched: before,
  a build with `voice-download` fetched it by itself at start. Until then the core doesn't look for the microphone either. A
  model already in the `models/` folder is used as before.

Tested:
- vitest: offer, refusal, skip at every step, finish, no return, restart, earlier users, real request and question, build
  without dictation, no microphone and no download before the click;
- Chromium with `agentctl desk-mock` and a page that passes itself off as the app: demo and hooks paths, English and Italian,
  the three themes, keyboard only, Esc, reduced motion. The “real” requests there were the mock's, relabelled;
- the debug Tauri build in its own window on Linux (Xvfb, xfwm4, new profile, demo, no dictation): offer, four steps by keyboard,
  Esc, focus back on ⚙; `npm run test:linux` passes;
- `cargo test --workspace`, and the app core also with `voice-audio,voice-download`: with no model the build fetches nothing and
  doesn't look for the microphone.

Not tried: the native window with a person or with the real agents, macOS, Windows 11, a real Claude Code session during the tour, a real microphone, a
real download of the model, a screen reader.

#### “Something wrong?”: diagnosis and repair (P2, 22 December 2026)

A closed row in Settings (`Diagnosis.svelte`, logic in `lib/desk/diagnosis.svelte.ts`). Opening it asks
`GET /desk/v1/diagnosis` (contract 1.15) and says, for each check, “Fine”, “Problem” or “Can't tell”, with the next step:

| Check | Problem or doubt | From the app |
|---|---|---|
| connection to the service | doesn't answer, answers with an error, is older than 1.15 | the step to take; no repair |
| Claude Code | not found (doesn't mean not installed), version unknown or not tried: “Can't tell” | the step to take |
| hooks of Claude Code, and of Codex if it is found or has some | missing, partial, of an earlier version, running an `agentctl` that isn't there | “Show what changes”, then “Repair the hooks” |
| the same | settings that can't be read, Claude Code too old, no configuration folder, Codex's approval missing | the step to take; the file isn't written |
| open sessions no hook has spoken for | “Can't tell” | reopen them |

The repair is the installer of the first run, with its backup. Right before writing, the app asks for a second dry run: if it
differs from what was shown, it shows the new lines and asks again. It says “Repaired” only after a new check. When the service
doesn't answer, the app runs its own `agentctl desk-diagnose --checks`: same checks, no repair.

The installer used to remove a whole hooks group when one of Nidō's hooks was in it: a hook of someone else's in the same group was
lost. Now only Nidō's leaves the group, and the other commands are no longer rewritten with `&` escaped.

Tested (Linux container, Claude Code 2.1.356 used only for `--version`):
- Go, on temporary folders: healthy, missing, partial, `agentctl` gone, other tools' hooks kept, unreadable settings untouched,
  repair refused for an old Claude Code, folder that can't be written (run as an ordinary user: root skips it);
- vitest: the words of every state in both languages, repair refused, failed, not confirmed, file changed after the preview,
  service unreachable;
- Chromium with a real `agentctl serve` on a temporary `CLAUDE_CONFIG_DIR` (its socket bridged to loopback for the test): hooks
  missing, preview, repair with the keyboard, check; then partial, `agentctl` deleted and repaired again, broken file, service stopped;
- Chromium with `agentctl desk-mock` and `--broken-hooks unreadable` and `refused`; Italian and English, Essential and Paper;
- native window (debug build, Xvfb, no window manager), service absent: the checks made by the app's own `agentctl`.

Not verified: a real session after a repair; the repair from the native window; Codex; macOS; Windows 11.

#### + button (milestone 0.3, step 2)

In the expanded view, “+” (next to ⚙) opens the “New session” panel: tool (Claude Code or Codex), folder
(recent folders from the tree, plus a field for the full path) and “Open a terminal”. The Tauri core
(`open_session`) launches `agentctl open-terminal --cwd FOLDER -- claude|codex` (PR 23's command: no
shell, folder and program are arguments). **Succeeding means the system got the request to open the
window**, not that the tool started: the session appears in the tree at the first hook, and the first time in a
new folder Claude may first ask for theme and trust (step 1's silent-session card says so).

Rules in the code (`newSessionBlock`, `newSessionAgents`, with tests):
- in the demo and in the browser the panel opens but does nothing, and says why (the core refuses anyway: 409);
- a tool the daemon didn't find is off with “not found”; Codex is on but marked “to be verified”;
- the folder must be an absolute path of an existing folder (checked by the core).

**Choose folder…** (24 December 2026). The core's `choose_folder` command (`src-tauri/src/folder.rs`) opens the system's folder
window with the official `tauri-plugin-dialog` (MIT or Apache-2.0): `IFileOpenDialog` on Windows, `NSOpenPanel` on
macOS, GTK 3's on Linux, already used by Tauri. It brings in `rfd` (MIT), `tauri-plugin-fs` (never started) and
`objc2-uniform-type-identifiers`. The page has none of the plugin's permissions, only this command.
- The window belongs to the pill's, so it stays above it. It starts from the folder in the field, if it exists.
- While it is open (`store.choosingFolder`) the pill doesn't close and takes no clicks or Esc. The focus that comes
  back isn't taken for a click on a notification. In a browser the button isn't there.
- The path arrives as the system gave it, blanks at the ends included; a name that isn't Unicode is an error.
- The plugin gives the same answer for "cancelled" and for a window that Windows could not open: Nidō can't tell them apart.

Tried by a person on a Mac with Intel on 24 December 2026, with the workflow's disk image of `cd74af3`: the window opens and the
folder is chosen.

Tried on Linux in the native window (debug build, Xvfb, xfwm4, `agentctl desk-mock` as external daemon): start folder with
spaces and accents, cancel, choose, focus back on the button (Space opens the window again), tool and path kept, clicks and Esc
on the pill ignored meanwhile, a click on another app closes the pill afterwards. "Open a terminal" with fake terminal
and `claude` programs: the fake `claude` starts in the chosen folder. Not tried: Windows 11 (drive root and network paths
included), Wayland, a desktop portal, a real session opened this way, a screen reader.

Tested, **on Linux, with real Claude Code** (real `agentctl serve`, Xvfb with xterm as terminal, folder already trusted
so as not to press keys): hooks installed with step 4's endpoint (`outdated` → `installed`);
`agentctl open-terminal --cwd … -- claude` exits with 0; the session appears after 1.0 s with `tracking: hooks` and
`send: true`, empty `pendingRuns`; a direct send (`{"text": …, "submit": true}`) answers `sent` and Claude answers
“ok”. `cargo check` of the core; vitest tests of the panel; UI in Chromium (panel blocked in the browser).

Not verified: a real session from the button in the native window (only with fake programs, see above);
the untrusted folder (theme and trust question) opened from here; macOS (Terminal.app) and Windows 11 (Windows
Terminal / console: the command exists since PR 23, never tried there); **“the message reaches only the chosen session,
with two candidates”**: tried with a single session, not two; real Codex; a path with spaces or unusual
characters from the panel; `agentctl run` inside the new window assumes the daemon's usual socket: with a custom
socket in the settings the session doesn't announce itself.

#### Choosing a question's option from Nidō (milestone 0.4, step 6, direct send)

After the test with real Claude (below), the inspector can also **press** a question's option, but only for a
session started with `agentctl run` (`capabilities.choose`, contract 1.6). Choosing sends nothing: it asks for
a confirmation (press option 2, “Beta”, in session X? It can't be undone.) and only the confirmation sends
`POST /desk/v1/nodes/{id}/choice` with **the question and options as the person saw them** and the number. The daemon writes **a single
key**, the digit, without Enter and without paste, and refuses (`not_sent`) every doubt: the question or its options changed (even only in order), the option
isn't in the list, there is an open tool approval or another waiting node (the same digit would approve
a tool), the session isn't ours or has two terminals, the question isn't “one question, one answer” (a
form with several questions or a multiple-choice question: there the digit moves the tab or ticks a box, and the
key alone wouldn't answer: `choose` stays `false` and there is no button). There is no send to the foreground window nor
any second attempt: if something doesn't add up the question stays, and you answer in the tool. “Sent” doesn't say
the question is resolved: it disappears when the tool reports it.

Tested **with real Claude Code on Linux**, `agentctl run` inside tmux (key test: Claude Code 2.1.352):
- the key alone, without Enter, chooses and confirms the option: “2” → Beta, “1” → Alpha, and the model answers with
  the chosen label (twice, in two tests);
- **two sessions together, each with its question** (via the daemon's API, version 1.6, `choose: true` for both):
  a wrong question → `not_sent`; option 4 of 3 → `not_sent`; option 0 → 400; after the refusals both still
  wait; “2” to B → `sent`: B answers “Beta”, **A still waits with its dialog on screen**; a second
  press on B (nothing open) → `not_sent`; “1” to A → `sent`, A answers “Alpha”;
- vitest (store and rules), Go tests of the refusal rules (`choice_test.go`) and of the key (`run`), with the fix
  proven by removing each rule.

Not verified: questions with **several parts** or **multiple choice** (they can be read and copied, not pressed: the
rule is tested with a fake session, not with real Claude); questions with **more than 9 options** (the button exists only up to 9: a single key); the dialog's “Type something else”
option (it isn't in the list and isn't pressed); a press while the person types in the terminal (the digit would end up
in the text: the daemon doesn't see what is on screen, it only sees that the question is still open in the tree); the race
between answering in the tool and clicking to confirm; other versions of Claude Code (the key depends on how it draws the
dialog); Codex; macOS and Windows; the native Tauri window; the `choose_option` command from the real app.

#### Questions (milestone 0.4, step 6, reading part)

When a session asks a question with options (Claude Code's `AskUserQuestion`), the inspector (click on the node
that is waiting for you) shows it readably: the question, then the options **numbered as in the tool's dialog**
(`questionView`, with tests), each with its “Copy”, plus a button to copy question and options. **Nidō doesn't send the choice**:
you answer in the tool, pressing the number (D-B). For a question with several parts or a free answer the daemon
sends `kind: input` without options: the inspector says so and refers you to the tool.

Nothing changes in the contract: `attention.title` is the question, `attention.detail` has one option per line as
“label — description” (cut to 2000 characters: if it ends with “…” the app warns that the last one may be missing).
The title arrives from the daemon with a lowercase first letter. After Codex's review the daemon makes each option **a single line**:
a line break inside a label or a description becomes a space and an option without text becomes “(no text)”, so the numbers
shown are those of the tool's dialog (test `TestQuestionOptionsStayOneLineEach`, which fails without the fix).

Tested **with real Claude Code on Linux** (real `agentctl serve`, Xvfb with xterm, `agentctl open-terminal`): asked
via direct send to ask a question with two options, after 3 s the node is `needs_attention` with `kind: question`,
title “which test style do you prefer?”, `detail` “Table-driven — one table, many cases” and “One test per case — Each
case gets its own separate test”, `context` “question · 1 of 1”; the `needs_you` event with `reason: question` is in the
history. Vitest on the rules; UI in Chromium with the fake daemon.

Not verified: **direct send of the choice** (D-B: a test saying which key arrives where is needed first, and the
code isn't there); a multi-part question with real Claude (the daemon sends it as `input` by construction, I haven't
seen it); Codex questions; the native Tauri window; the “Copy” button on real clipboards (macOS, Windows).

#### “What happened while I was away?” summary (milestone 0.4, step 4)

At the top of the “Today” panel there is the summary. It is composed **by rules** (D-C: no model, nothing leaves the
computer) from the events the daemon remembers (`summarize`, with tests) and names only what the events contain:
work finished per project, permissions and questions asked, stops for errors, permissions closed (approved, denied,
expired, resolved in the tool), sub-agents finished, sessions closed. Without events it says nothing happened.
**Who is still waiting for you** is read from the current tree, not from events: an old question may already be answered.
There are no costs: the cost of “work finished” is that of the whole session up to then, and adding them would count it
twice.

The period can be chosen: “since I was away”, “last hour” or “since the daemon started”. “Away” means the Nidō window
without focus (or hidden) for at least a minute; the summary starts from there. The limit: the pill is always
in view, so “away” says “you didn't use Nidō”, not “you didn't look”. That is why the period can be changed. The
summary asks the daemon for its events on its own (up to 500), without the panel's filters; if the ring filled
up it says older ones are missing.

**It is read only if you ask** (D-D: voice only on request). The “Read the summary” button sends the voice engine
(`voice_read_text`, a new core command) the same lines you see, one sentence each, plus the notice that older events
were discarded when there is one. No reading starts by itself. It is a sentence about the project, not a status announcement nor an
agent's answer: the avatar doesn't animate, “Quiet” stops it (the same stop as the rest). With voice off or the
engine not ready the button is disabled and says why. Like every spoken reply, in silent mode it isn't heard.
The text is at most 4000 characters; empty or longer → 400 error.

Tested: vitest (rules, counts, project names, who is waiting from the tree, no costs, one-minute “away”
window, request with `since` and limit 500 without touching the panel's list); UI in Chromium with the fake
daemon (periods “last hour” and “since the daemon started”). Not verified: the native Tauri window (the webview's
focus and visibility signals); the “since I was away” period with a person really
away; events of real sessions; reading aloud with a real engine (Piper) and headphones: tested only with the fake voice (vitest, Chromium with the button disabled because there are no engines) and with `cargo test` (the command sends the sentence to the fake engine, refuses empty or too long text, does nothing without a ready voice).

#### Spend total (milestone 0.4, step 5): removed on 18 December 2026

> **No longer in the UI.** By the maintainer's decision (18 December 2026) the app no longer shows any dollar figure:
> many users have a subscription and don't pay per use, so the estimate is misleading. `SpendLine`, the cost per node
> and the related helpers were removed; the daemon keeps sending `costUsd` and `costExact` in the contract. The text
> below is the history of what was there and of the tests of that time, not the current behavior.

At the top of the list (expanded view) a line says the **estimated spend of the listed sessions**: the sum of the sessions'
costs (which already include subagents). It is an estimate from tokens and model price, not a bill. The line
doesn't hide what is missing (`costTotals`, with tests):
- “≥ $X” when at least one session has a model without a known price (`costExact: false` in one of its nodes): the figure is a minimum;
- “N with unknown model price” for sessions with a partial figure;
- “N without data” for those without a price and nothing counted: they are worth zero in the sum but don't read as
  “$0”; if they are all like that, the total is “n/a”.

The total concerns the sessions in the tree now (also recently closed ones), not “today”: the tree doesn't keep sessions
beyond a few minutes after closing and nothing goes to disk (D-A). That is why the line says “listed”.

Tested: vitest (sum, partial, no data, invalid number), UI in Chromium with the fake daemon
(“≥ $1.02 · 1 with unknown model price”). Not verified: the native Tauri window; costs of real sessions with
a model without a price (in the real daemon `costExact` stays `true` as long as the model is known: the only `false` case we
saw is in the mock); a sum with currencies or prices different from the daemon's price list.

#### “Today” panel (milestone 0.4, step 3)

In the expanded view, “◷” (next to “+”) opens “Today”: the events the daemon has in memory, most recent first, with
filters by type and session and text search. Since 22 December 2026 it opens on the summary and the last 8
main events; the full list with filters is behind “All, with search”. The Tauri core (`desk_history`) calls `GET /desk/v1/history`
(contract 1.5) and the daemon does the filtering: the panel keeps no copy of its own. It updates when a new
event arrives.

It always says where it starts from: “since HH:MM, when the daemon started, nothing is saved to disk” (decision D-A), and if
the ring filled up (`complete: false`) it says the older ones were discarded. It shows only what is in the
events (title, detail, folder): nothing is added or inferred. A daemon without the endpoint (404/405) gives a
separate message.

Tested: vitest tests of the computations (`historyRows`, `historyNote`, `historySessionOptions`) and of the store (only the last
requested answer counts, old daemon); `cargo test` of the client (URL building, special characters);
`cargo check` of the core; UI in Chromium with the fake daemon (64 events; filter by type: 12 of 12).

Not verified: the panel in the native Tauri window (`desk_history` command included); with a real daemon and
real sessions (only with the fake one); the order with several real sessions; the 500-event cap over a day's work;
search after a daemon restart (the list starts from zero, as decided).

#### Native Tauri window on Linux (Ubuntu 24.04)

Test of 18 December in the same container, after installing the dependencies with `apt`
(`libwebkit2gtk-4.1-dev` 2.52, `libgtk-3-dev`, `libayatana-appindicator3-dev`, `librsvg2-dev`,
`libxdo-dev`, `xvfb`, `xfwm4`, `xdotool`, `wmctrl`, `x11-utils`, `xmessage`). Built with
`npm run build:linux` (debug, `.deb` included).

- `npm run test:linux` **passes**: focus, recentering, opening, dragging, Esc, outside click and
  full screen on XFCE (xfwm4) under Xvfb. It needs a UTF-8 locale (`LANG=C.UTF-8`): with the container's
  default locale `xdotool` doesn't find the “Nidō” title and the test times out.
- The native app connected to the real daemon (`daemonMode: external` and `socketPath` in the settings,
  in `dev.nido.desktop/settings.json`) shows the ongoing conversation and a session with
  an error. Without `socketPath`, in `external` mode the app uses the socket where `serve` listens (as
  `agentctl desk-socket` says): before it used the mock's and showed invented sessions without saying so.
- **Wayland** (headless Weston 13, `GDK_BACKEND=wayland`): the app starts and shows the two sessions, but the
  pill isn't at the top center: the compositor positions it (in the test, below the bar, on the
  right). Always on top and centering can't be verified on Wayland with this
  setup. With `arboard` the clipboard falls back to the X11 protocol.
- **Multiple monitors**: not tested. Xvfb offers no virtual monitors via RandR, and two X screens joined with
  Xinerama aren't two monitors for GTK. It needs a server with several outputs (for example Xorg with the
  dummy driver) or a real machine.
- **Not tested**: installing the `.deb` on a clean machine, real screen, GPU.

#### Towards 0.2 · Debian 13 amd64 · Tauri and XFCE on X11

Local debug build based on `7560a9b` with the Linux changes, internal version
`0.1.0`. Debian accepts `nido` as the package identifier. The menu and the window
show Nidō. Package name and checksum verified, extracted binaries run
without a system installation. In the cloud GTK and WebKitGTK were extracted into a
private directory adapting the path of the WebKit processes. The test uses Xvfb at
1280×800, Xfwm4 and WebKit compositing disabled only in the test.

- The core starts its own `agentctl desk-mock` and the request on the socket returns
  the simulated sessions. The graphical test uses a second start with a slowed external mock.
- With a background window active, the pill centers without taking focus.
  Clicking the arrow opens the panel at 420×540. Unlocking and dragging move
  the center 140 pixels right and the window 120 pixels down.
  Xfwm4 can ignore the shrink during dragging. The Linux transport
  rechecks the size after the move. With the jump fix,
  the GTK container returns to 420×52 and the clickable area to 178×52 in the slow mock.
- On X11 separate resizing and repositioning moved the avatars
  for a few frames. The window keeps the panel's width and GTK
  clips the visible and clickable part. In three cycles with Esc, over 720 samples
  per build, the center of the owl's orange pixels went from about 596 to 473
  or 717 pixels. After the fix it stays between 594 and 599. The X11 test checks
  that during closing the left edge stays still and that on both sides of the
  pill the pointer reaches the window below. A recentering test
  under load failed. Two consecutive repetitions of the final test succeeded.
- Reopening, lock at center, Esc and first click on the window below succeeded.
  With the background window full screen the pill stays visible under the
  pointer and focus stays with the background window.
- `go vet ./...` and `go test ./...` passed without external adaptations. On Linux the
  folder detection uses procfs. The tests with a simulated process use
  util-linux syntax and the permission tests set the initial mode.
  Also passed: 90 Vitest tests, the Svelte check and 45 Rust tests of the Tauri workspace.
- Still to verify: installation on a clean system, multiple monitors, Wayland,
  voice and real sessions. To repeat the test on the extracted binary, pass to
  `npm run test:linux --` the absolute path of `usr/bin/nido`.

#### Towards 0.2 · `7560a9b` · Chrome and HTTP mock

- `npm run check` without errors or warnings, `npm test` with 90 tests passed and
  `npm run build` successful. `agentctl` built from the same commit.
- With `agentctl desk-mock --speed 0.1 --addr 127.0.0.1:7352` on a dedicated socket and
  `DESK_HTTP=http://127.0.0.1:7352 npm run dev -- --port 1431`, open
  `http://127.0.0.1:1431/?view=pill`. With the show-sessions button focused, Enter opens
  and Esc collapses. Focus stays on the button. Opening by click and “Collapse” also
  work. The first attempt to untick “Pin to top center”
  right after opening didn't change the state. With the panel open the following clicks
  removed and restored the tick. Repeat on a Mac during and after the animation.
- Go 1.26.12, `go vet ./...` successful. In `go test ./...` four tests failed.
  With `umask 0022` instead of `0077`, `TestDeckStatusLineAddAndRemove`
  and `TestInstallClaude` pass. For `TestLiveSessionsFindsAHandStartedClaude` and
  `TestWatchedHandStartedSession` it was necessary to translate the BSD call to
  `script` into `script -q -c` and replace `/usr/sbin/lsof` with `/usr/bin/lsof`
  through `go test -overlay`. With these temporary adaptations the
  claude and daemon packages pass. The tests simulate the Claude process with sleep.
- Claude Code and Codex's local sessions directory are missing in this environment.
  Still to verify on Tauri: focus between apps, the first outside click after collapsing,
  dragging between monitors, recentering and moving between full-screen Spaces.

#### Earlier tests

- `npm run build`, `npm run check` (svelte-check, 0 errors), `npm test` (vitest: sorting, timers,
  cost, capabilities, poses, pixel art copies).
- `cargo test --workspace` and `cargo clippy --workspace --all-targets` in `src-tauri/`, including
  `AGENTCTL=… cargo test --test mock_daemon` against a real `agentctl desk-mock` (socket and HTTP:
  tree, focus-target, text, 404, permission approved and then `409`).
- `cargo check --target x86_64-pc-windows-msvc` of the `desk-client` crate (the unix socket
  code for Windows compiles).
- `node scripts/build-sidecar.mjs --all`: agentctl built for all six triples.
- The real Tauri app under Xvfb: sidecar started, connection on the socket, click on “Approve” (the
  permission closes in the mock), compact view with resized window, sidecar restart after
  a `kill -9` and automatic reconnection, adoption of an already running mock.
- Screenshots with Playwright of the UI served by Vite and connected to the mock over HTTP
  (`npm run screenshots`), in `docs/screenshots/` (not committed).

#### Linux: first run with a real Claude Code (23 December 2026)

Ubuntu 24.04 container, debug build of the native app under Xvfb with Xfwm4, `agentctl` built with Go 1.27.5, Claude Code
2.1.357 in a terminal, model Haiku, an empty profile and a throwaway folder. Clicks and keys came from `xdotool`: no
real screen and no person. `npm run test:linux` passes on the same build.

| What | Result |
|---|---|
| First start | the demo, with the card in the full view |
| “Use my agents”, then “Show what changes” | the real service starts; nothing is written yet |
| “Install the Claude Code hooks” | written, and `agentctl hooks status` says installed |
| `agentctl run claude` in a new folder | “Claude has not answered yet: look at the terminal” while Claude asks for theme and trust |
| Permission for `touch approved.txt`, **Approve** in the pill | Claude goes on and the file is there; the pill closes again |
| Permission for `touch denied.txt`, **Deny** | Claude says it was denied; no file |
| Two sessions open, message sent to one | arrives once at that one, nothing at the other |
| `kill -9` of an idle Claude, and of one that was working | both shown as closed when looked at, 3 to 11 seconds later |

Not tried here: questions, the + button, dictation, Codex, Wayland.

**The card inside the pill, same day.** Same container and window, new profiles, English and Italian, the three themes: the
demo, “Use my agents”, “Show what changes”, “See the lines”, the installation, and the pill that closes by itself about 10
seconds later. The window stays 420 px wide and centred at every step. Esc closes the card, the arrow shows it in the panel.
“No tools found” and two tools at once are tried only with vitest; macOS and Windows not at all.

#### Linux: the round of answers with a real Claude Code (24 December 2026)

Commit `2f2098e`, Ubuntu 24.04 container, debug build of the native app under Xvfb (1280×800) with Xfwm4, real `agentctl serve`
(`daemonMode: external`), Claude Code 2.1.357, model Haiku, manual permission mode. Sessions opened with `agentctl run claude` in tmux,
one throwaway folder each, with Nidō's hooks only in that folder's `.claude/settings.json`. Clicks and keys came from `xdotool`: no
real screen and no person. Each outcome was read in the folder, in the session's log and in the service's history.

| What | Result |
|---|---|
| Two permissions and a question from three sessions | the pill offers “Answer one at a time (3 waiting)”; the permissions come first, by deadline |
| Double click on **Approve** | the first command runs once; the next request takes its place and ignores the second click, with the sign |
| Another click with the pointer still | ignored |
| Double click on option 2 of the question | that session gets “Green”, once |
| **Next** on a permission, then “Resume from the pending ones” | the skipped request comes back with its number |
| The request expires on screen (45 s) | the buttons go away and it says to answer in the tool; a click where Approve was does nothing |
| A question arrives during the round | “1 of 2” becomes “1 of 3”; the request on screen doesn't change |
| Enter held down on **Approve** for a second and a half, Tab pressed meanwhile | only the first request is approved |
| “No” in the terminal to the request on screen | it says it was answered in the tool; the focus goes to the heading |
| Written answer, Esc, a new round | the text is still there and nothing was sent; **Send** delivers it once |
| **Deny** | the command doesn't run and Claude says it was denied |
| Two subagents of one session, one permission each | **Deny** reaches the first only; the second stays open |

The interface was in English and, from the question arriving during the round to **Deny**, in Italian.

Found and fixed: some seconds after a request had expired, its title on screen changed from “Wants to run a command” to “Asks for
permission: run this command?”. Seen again in the window with the fix: the title stays. With a vitest test.

Seen, not changed: a “No” in the terminal runs no hook, so an expired request refused there stays “waiting” until the service reads the
end of the turn in the session's log, about 30 seconds later.

Not tried here: a real screen, a screen reader, reduced motion, a failed send, sessions not opened with `agentctl run`, Wayland, Codex.

#### Linux: a message held until the end of the turn, with a real Claude Code (26 December 2026)

Commit `b811358`, same container and method as the round of answers above: native debug build under Xvfb with Xfwm4, real `agentctl serve`,
Claude Code 2.1.358 (Haiku, manual permission mode), three sessions opened with `agentctl run claude` in tmux, clicks and keys from
`xdotool`. The long turns are `sleep` commands. Where a message arrived was counted in the logs of all three sessions.

| What | Result |
|---|---|
| “Send when it finishes”, panel closed, another window in front | arrives once at the chosen session at the end of its turn; nothing when another session finishes first |
| Double click on the button (90 and 280 ms) | one message held; the second click doesn't press Cancel, which appears there |
| The turn asks for a permission | the message waits; after **Approve** it goes at the end, once |
| The turn leaves a command in the background | the message waits for the command and for Claude's last answer, then goes once |
| Two messages held for two sessions | each keeps its own recipient |
| Esc in the terminal | a draft again after about 38 seconds, with the reason; **Edit**, then **Send**, delivers it once |
| Claude process ended | a draft again: “the session was closed”; nothing goes to the others |
| `agentctl serve` restarted | a draft again: “Nidō's service restarted”; nothing goes when that turn ends |
| **Cancel** | the message never goes |
| Text left unsent in that session's terminal | **it goes with the message**, joined in one prompt: “half a thoughtHELD-10 …” |

The interface was in English up to the restart, then in Italian.

Found and fixed: when the turn ended while the pointer was on its way to “Send when it finishes”, that button went away and Discard took
its place, so the click threw the draft away. Discard now comes first and doesn't move. Repeated in the window with the fix: the same
click does nothing and the text stays. With a vitest test on the order.

Seen, not changed: the text left in the terminal. The service types the message into the field and can't see what is already there.
Clearing the field first, as the written answers to questions do, would delete the person's words: it is a choice for the maintainer.

Not tried here: a turn that ends with an error, a prompt queued in the terminal, a dictated message, a send that fails, sessions not opened
with `agentctl run`, a real screen, Wayland, Codex.

#### Events that notify (22 December 2026)

Ubuntu 24.04 container, debug build of the native app under Xvfb with Xfwm4 and a private D-Bus session. The
service was a real `agentctl serve` with an empty profile. **Fake**: the hook events (invented payloads given to
`agentctl hook claude`, no Claude Code) and the receiver, a test program that owns
`org.freedesktop.Notifications` and writes down what arrives.

Each run gave the same three events: a turn that ends, a turn that fails, a permission for `npm test`.

| `settings.json` | Notifications that arrived |
|---|---|
| notifications on, saved before the choice existed | completion, error, permission |
| only permissions · only errors · only completions | only that one |
| none of the three, notifications on | none |
| notifications off (the default) | none |
| unreadable values for two kinds, completions off | error and permission, the two with a bad value; the rest of the file kept |

- In every run the permission was still open in the tree at the end, and the pill, where it was looked at, opened by itself.
- With all three silenced, a click on **Approve** in the pill answered the hook with `allow`; no notification.
- In the native settings, by keyboard: from “None” to permissions only, saved at once. A completion then didn't
  notify. After ending the process and starting the app again the choice was there, a permission notified, a completion didn't.
- Chromium with `agentctl desk-mock`, with the app's saving and notifying replaced by a stand-in: English and
  Italian, Essential, Paper and Sunset, only the keyboard, a save that fails (the box goes back and the reason is
  shown), reload. Names and states were read from the accessibility tree, not with a screen reader.
- `npm run test:linux` passes on the same build.
- **Not tested:** real Claude Code sessions, a real desktop's notification service, Windows 11, macOS.

### Windows 11 in a virtual machine

On 19 December, Windows 11 (10.0.26300) x86_64 in UTM, sources of `main` `77534bd`, without the
voice features. `npm ci`, `npm run sidecar` and `tauri build --debug --no-bundle` finish without
errors. The app opens; with “Use my agents” it starts `agentctl serve` and connects on the unix socket
(“Connected”). Claude Code wasn't installed: the first-run card says it can't find it.
At first start the Windows firewall asked for permission for `agentctl`, for the network
listener `:7352`.

With `--network-opt-in` (same Windows, daemon only, test data folders): without
`deviceAddr` it listens only on `127.0.0.1`; with `deviceAddr` in `config.json` it opens that port;
without the option it tries to open `:7352` on all interfaces. The whole app with the option wasn't
rebuilt there.

### Windows 11 in a virtual machine: tests with Claude Code and RSCode (19 December 2026)

**It is a virtual machine, not the work PC**, and the editor is **RSCode, not VS Code**: an outcome here doesn't prove it goes
the same way in VS Code. These are the tests of [docs/windows-prove.md](../docs/windows-prove.md), with synthetic
folders and messages.

| What | Version |
| --- | --- |
| Windows | 11 Home 10.0.26300, x86_64, in UTM; 1920 × 1200, scale 125% |
| Nidō | `main` `b8b6508`, debug build without voice |
| Claude Code (command line) | 2.1.353 |
| Claude Code plugin | 2.1.353, from Open VSX |
| Editor | RSCode 1.151.0.4 |
| Terminal | Windows Terminal 1.25.3521.0 with PowerShell 5.1 |

The keyboard and part of the pointer movements were simulated by a script in the virtual machine. The two “Approve” were
pressed by the maintainer.

| # | Outcome | Notes |
| --- | --- | --- |
| 1 | ok | `npm ci`, sidecar and build finish without errors (about 7 minutes). |
| 2 | ok | The pill stays above other windows. |
| 3 | ok | “Use my agents” leads to “Connected”; Claude Code is found. |
| 4 | ok | Preview, backup, hooks written. |
| 5 | ok | The + opens Windows Terminal and the session appears. |
| 6 | ok | With the other terminal in front the message arrives once at `alfa`, none at `beta`. |
| 7 | ok | With the session closed, the draft stays, nobody receives it and Nidō asks to choose again. |
| 8 | ok | Copy only, as expected; Nidō shows the command to reopen the session with sending. |
| 9 | ok, with a caveat | The message arrives once at the chosen `beta`, with two `beta` open. The profile loaded only because the test terminal inherited a permissive policy: with the default one (`Restricted`) PowerShell answers that running scripts is disabled on this system. |
| 10 | not tested | Claude's desktop app not installed. |
| 11 | ok | “Approve” creates the file, “Deny” blocks it. A request expired in Nidō stays open in the terminal. |
| 12 | ok | Second option chosen, with another terminal in front: that one arrives. |
| 13 | ok | The summary's counts match the tests done. |
| 14–15 | not tested | Build without voice. |
| 16 | partly ok | Right names on four little animals; at 150% nothing is cut off. After the scale change the closed pill stays about 50 pixels right of center until opened. Second monitor not tested. |
| 17 | ok, with a caveat | Claude works, in the terminal and in the plugin, but at every event shows a hook error (`connect ECONNREFUSED 127.0.0.1:7350`). “Quit” from the tray also stops the daemon. |
| 18 | partly | See below. |

**Test 18, plugin in RSCode.**

- **Appears** at the first message, with state and answer. `surface` is `unknown`: the plugin presents itself as `claude-vscode`,
  which `surfaceOfEntrypoint` doesn't know. Nidō writes “Claude, ?”.
- **Permissions**: approved and denied from Nidō, and the plugin respects the choice.
- **Send**: not there (`send=false`, `sendBlock="not_run"`), copy only. The plugin starts Claude by itself, without `agentctl run`,
  and the inbox on Windows isn't implemented. The advice shown speaks of “that terminal”, which doesn't exist here.
- **Bring to front**: with one RSCode window it works (two out of two). With two windows, `alfa` and `beta`, it
  opened `beta` for `alfa`'s session.

From the `desk-diagnose` report (not attached): `surface=unknown tracking=hooks`, chain
`claude.exe < bun.exe < rscode.exe`, without a window owner because `windowOwner` doesn't know `rscode`.

**Defects found on 19 December.** 1, 2, 3, 5 and 6 were fixed on 20 December ([retest](#windows-11-in-a-virtual-machine-retest-with-the-fixes-20-december-2026)); 4 too, [later the same day](#windows-11-the-white-rectangle-behind-the-pill-20-december-2026).

1. “Bring to front” picks the process's first window (`focus/win32.rs`). Windows Terminal and RSCode keep
   more than one in the same process, so another session's window can open.
2. If the daemon restarts, the list stays empty until a session sends an event: the search for already
   open sessions discards everything on Windows (`inbox/inbox_windows.go`, `usable` always answers no).
3. The preview of `agentctl uninstall-hooks claude` prints the hooks token in clear.
4. When Nidō loses focus, a white rectangle can appear behind the pill and the panel.
5. Two sessions in the same folder, without a title, differ only by duration.
6. ~~The refusal message Claude receives says “Nido”, not “Nidō”.~~ Fixed: `DenyMessage` in `broker.go` says “Nidō”.

### Windows 11 in a virtual machine: retest with the fixes (20 December 2026)

Same virtual machine and same programs, still **not the work PC** and **RSCode, not VS Code**. Debug build
without voice from a local copy with PRs #79, #80, #81, #82, #83 and #85 merged, then merged into `main` the same day. After
the test only one line of a test changed in #80.

| PR | Outcome | What was seen |
| --- | --- | --- |
| #79 right window | ok | Compiles on Windows. With several Windows Terminal windows in the same process the requested one comes forward, `alfa` then `beta`; in RSCode `alfa` comes forward with `beta` open. If the session's tab is hidden, or two sessions have no title, it moves nothing and says so. |
| #80 plugin | ok | `surface=editor`, written “editor”; the text says you can only copy. |
| #81 daemon restarted | ok | Open sessions come back, the plugin's too, as `seen` and without sending. With `beta` closed, only it disappears. Claude Code 2.1.353 writes `sessions/<pid>.json` with `startedAt` on Windows too. |
| #82 token | ok | The preview of `uninstall-hooks` doesn't contain the token. |
| #83 PowerShell policies | partly ok | `agentctl run claude` starts with `Restricted`. The + with `Restricted` wasn't tried. |
| #85 finishing | ok | Pill centered from 125% to 150% and back (maximum deviation half a pixel). Two untitled `beta`: “since 12:51” and “since 12:52”. The refusal says “Nidō”. |

Delivery retried: with two `beta` open and RSCode in front, the message arrives once at the chosen one and never at the other.
A “Deny” from the plugin also works after the daemon restart. Not retried: “Approve”, the white rectangle and the
hook errors with Nidō closed, fixed the same day (sections below). “Approve” with the new hooks isn't tested yet.

## Windows 11: the pill opens and closes without moving (19 December 2026)

Opening and closing, the window resized keeping the left edge still and only then
moved: with 125% scale the pill jumped sideways by 137 pixels for 4-20 ms (measured with
`GetWindowRect`). WebView2 also draws late after a width change. Now, as on Linux,
the window stays as wide as the open panel (420 points) and Windows clips it at the sides
(`SetWindowRgn`): opening and closing only the height changes. The clipping is redone if the window changes
size or scale.

Tested in a Windows 11 virtual machine (UTM), debug build without voice, 125% scale, with the real
daemon without sessions and with the demo: left edge and width fixed at every opening and closing, center
unchanged, points just outside the pill assigned to the window below, clipping recentered after a
resize from outside, large first-run window still 400 wide. The maintainer then
tried the build in the same virtual machine and confirms that by eye the jump is gone.
**Not** tested: other scales and changing scale or monitor with the app
open, unlocked pill dragged near an edge, physical Windows computer. On Linux and macOS the
behavior doesn't change in the code; not rebuilt on Linux.

## Nidō closed: no more hook errors in Claude (20 December 2026)

With Nidō closed Claude showed at every event an error such as `connect ECONNREFUSED 127.0.0.1:7350`. For an `http` hook it is
always so: the [documentation](https://code.claude.com/docs/en/hooks) has no option to silence it. Now the hooks start
`agentctl hook claude`, which with the daemon off exits with 0 and writes nothing. Claude starts it without a shell (`args`, since Claude Code
2.1.139; with an older version the installation stops and says so).

**Whoever already has the hooks** sees them as needing reinstallation and the welcome card returns once, even if it had been closed, with
the preview and the backup. Alternatively: `agentctl install-hooks claude`. The old ones work until then;
`uninstall-hooks` removes both kinds. The backups still contain the old token.

Tested on macOS 26 Intel with real Claude Code 2.1.353 (`claude -p`, temporary settings, isolated daemon):

| Case | http hook | command hook |
| --- | --- | --- |
| Daemon off, a turn with a command | 4 events out of 5 in error | no error |
| Daemon off, permission | — | no error, Claude asks by itself |
| “Deny” from Nidō | respected | respected |
| Wait expired (5 s) | — | no error, the request stays in Claude |
| Answer given elsewhere | in Nidō it disappears at the end of the turn | same |
| Daemon killed while waiting | — | no error, the request stays in Claude |

“Approve” is tested only in the Go tests. Cost per event on the same Mac (median of 60): http 0.4 ms; command 20 ms with the daemon
on and 26 ms off; with a shell in between 27 and 32 ms. Each tool Claude uses pays two.

Also tested on 20 December 2026 on Windows 11 **in a virtual machine, not on a physical PC**, with Claude Code 2.1.353, Windows
Terminal and the plugin in **RSCode, not VS Code** (debug build without voice, simulated keyboard and pointer):

| Case | Outcome |
| --- | --- |
| Cost per event | median 26–29 ms, 35–55 ms at `SessionStart`; the same with the daemon on, off or with the socket left by a forced close. With Git Bash in between it would be 85–102 ms |
| Switching from the card | comes back by itself; after installing 0 `http` hooks, 0 tokens, no duplicates, backup, `hooks status` says `installed` |
| Nidō closed, terminal | no error in 5 events, no flashing window, Claude asks for permission |
| Nidō closed, plugin in RSCode | no error, the plugin asks for permission |
| Nidō open, “Deny” | respected, Claude writes it was denied by Nidō |
| Nidō open, wait expired | the request stays in the terminal, nothing runs |
| Nidō open, question with options | second chosen, that one arrives |
| Nidō open, subagent | appears with state, duration and tokens |
| `uninstall-hooks claude` | on a copy of the settings, from old and new hooks: the previous content returns, no token on screen |

**Not tested on Windows:** “Approve” (the maintainer presses it), the plugin with Nidō open and the new hooks, VS Code, a physical PC.

## Closed by force: the service ends with the app (24 December 2026)

The app starts its service with `--stop-with-stdin`: it stops, cleanly, at the first byte on its standard input or when that
closes. The app holds the other end of that pipe and gives it to nobody, so when the app is gone, however it went, the system
closes it. No process is looked for by id or name. A window reload, a pause of the app or sleep don't close the pipe. When the app
closes or restarts its service it writes that byte, waits up to 3 seconds and only then kills its own child.

Before the fix (`b385012`) and after, on Ubuntu 24.04 in a container, debug build of the native app under Xvfb with a private D-Bus
session and an empty profile, app killed with `kill -9` and opened again (`npm run test:forced-close`):

| Case | Before | After |
| --- | --- | --- |
| Demo | the old service answers: the old demo goes on | new service, new demo |
| `agentctl serve` | the old service is used | new service |
| `agentctl serve`, then the app from another folder, as after an update | the old folder's service is used | the new folder's service |
| Demo, then another socket in the settings | no service at all: the old one keeps port 7351 | new service on the new socket |
| App ended with SIGTERM | the service stays | it ends |
| Service killed | started again | same |
| App paused for 8 s (SIGSTOP) | the service stays | same |
| Normal close (window) | service killed, its socket left behind | clean stop, no socket left |
| Normal close, service frozen | — | killed after 3 s |
| “Use my agents” from the demo | — | the demo ends, `agentctl serve` starts |
| Service started by hand, demo and real | used, left running | same |
| Second copy of the app, on another D-Bus session, killed | — | the first copy's service stays; if the first is killed, the second starts its own |

Go tests with the real `agentctl` cover the rest: a permission waiting when the service ends goes back to Claude with no decision,
and an `agentctl run` session (with a stand-in for Claude) goes on and can be sent to from the next service. A second `desk-mock`
no longer takes the socket of one that answers.

**Left by an earlier Nidō.** A service started by a version without this fix can't be told apart from one started by hand, so it is
used and never stopped, as before. **Settings → Daemon and connection** now says so, and how to end it. Tried with the app of `b385012`
killed and this one opened: the old service was used and left running.

**Not tried:** macOS and Windows 11 (only `go vet` of the backend), real sleep, a real Claude Code session across the forced close.

## Closed after an error: the reason stays until it is read (24 December 2026)

A session that closes on an error nobody has read stays in the list, closed, with the reason in words. Opening it or
**Mark as read** (“Segna come letto”) dismisses it; then it leaves like any closed session, 10 minutes later. The pill
shows a triangle and the number of such sessions. The limits are 5 sessions and 24 hours; “Today” keeps the reason. The
rules are in [desk-protocol.md](../docs/desk-protocol.md) (§4, “Closed after an error”). In the demo:
`agentctl desk-mock --closed-error`.

Before, with a real `claude -p`, the error was never on screen at all: the session closed about 20 ms after it, before the service had
sent the tree. Only “Today” had it, as a code (`model_not_found`).

| Case | How (Linux, Ubuntu 24.04 in a container) | Outcome |
| --- | --- | --- |
| `claude -p` with a model that doesn't exist | Claude Code 2.1.358, real `agentctl serve`, hooks only in a test project | closed, with Claude's sentence; `seen` takes it away |
| `claude -p` that ends well | as above | closed, no reason |
| Claude killed while working | as above, `kill -9` | closed, no reason |
| 8 failures in a row | as above | the last 5 in the list, all 8 in the history |
| Text sent to the closed session | as above | refused: the session has ended |
| Service restarted | as above | no session, nothing about the error in its folder |
| Hook order | the same Claude Code, without the service: test hooks that only write the time, `StopFailure` slowed down | Claude Code doesn't wait for it and kills it on its way out. An end that overtakes the error is covered by a Go test; a killed hook leaves a plain closed session |
| List, details, pill, “Today”, keyboard, reload | Chromium with the mock, English and Italian, three themes | reason shown and dismissed, never counted as waiting, the pill stays closed |
| App before this change, new service | Chromium with the mock | closed row, no reason and no way to dismiss it |

**Not tried:** the native window, macOS, Windows 11, interactive and VS Code sessions, two computers really paired (only
Go tests and vitest), this app with an older service (only vitest).

## A bird for each project (24 December 2026)

A project, that is a session's folder, gets a bird the first time it is seen and keeps it. The first is the tool's usual one, then
those not on screen and least used; after eight projects the plumage changes too. The person changes it from a session's menu →
"Change the bird", for every session of that project. "A bird for each project" in Settings goes back to the owl for Claude and the
blue bird for Codex. While it is on, the list and the session's panel write "Claude" or "Codex" before the folder. The pill doesn't.

- **Saved** in the webview's `localStorage` (`nido.birds`), with a fingerprint of the folder and not its path. At most 200 projects:
  the oldest goes first, never one the person changed. The demo's projects aren't saved.
- **A paired computer** sends no path: there the folder's name counts, so two folders with the same name share a bird.
- **Memory:** at most 128 strips of frames are kept, about 20 MB, as many as the seven birds of before could take.
- **The usual birds are the same:** 3,780 frames of the owl, the blue bird and the five chicks (every pose, with and without the
  note) are identical to those of `5fd347f`.

Tried on Linux in Chromium, with the mock (three themes, two languages, arrows, Esc, focus back on the menu button, reduced motion)
and with a real `agentctl serve` and invented hook events: nine projects, nine different birds; one changed, kept after a reload;
back to one bird per tool. In the native window (Ubuntu 24.04, debug build, Xvfb and xfwm4, real `agentctl serve`, invented events):
four projects, four birds; with one of them changed in the saved value, closed and opened again, the changed one is
there and the others are the same. `npm run test:linux` passes.

**Not tried:** a real Claude Code or Codex session, macOS, Windows 11, the Touch Bar, a paired computer, a screen reader.

## Windows 11: the white rectangle behind the pill (20 December 2026)

In the virtual machine, when Nidō lost focus, a white rectangle could appear behind the pill and the panel.
**Cause, measured:** it is the Windows title bar, as large as the whole window. With `decorations: false`
tao 0.38 hides it (it answers `WM_NCCALCSIZE`) but leaves `WS_CAPTION` in the style; at every focus change
(`WM_NCACTIVATE`) Windows redraws it. The surface under the webview is transparent, so that drawing shows until
something repaints it.

Now (`never_paint_frame` in `window.rs`):

- the window no longer has `WS_CAPTION`, not even when tao rewrites the style. `WS_THICKFRAME` stays: it is needed to resize;
- `WM_NCACTIVATE` goes on with `lParam = -1`, which per the
  [documentation](https://learn.microsoft.com/en-us/windows/win32/winmsg/wm-ncactivate) means “don't repaint”;
- `WM_NCPAINT`, `0xAE` and `0xAF` end there (the last two aren't documented, Chromium stops them too).

The messages alone weren't enough: in the large first-run window, which isn't clipped, the bar still showed
under the buttons. Position, size and clipping don't change.

Tested on 20 December 2026 on Windows 11 **in a virtual machine, not on a physical PC** (1920 × 1200, debug build without voice,
simulated pointer):

| Test | Before | After |
| --- | --- | --- |
| Pill open, then click on another dark window, 10 times | white 10 times out of 10, up to 21,600 pixels, for an instant | never |
| Focus change with the large first-run window | — | no trace of the bar |
| Eight seconds after “Deny” | — | no white |
| Light and dark app theme, 3 times each | — | no white |
| 150% scale and back to 125%, 3 times each | — | no white, center within a pixel |
| Left edge and width, opening and closing | 697–1222 | 697–1222 |
| Large window resized from the right edge | — | works |

Not tested: the instant of closing after “Deny” and “Approve”, dragging the large window, multiple monitors, a physical PC.

## Not verified

- **Windows 11**: tested only in a virtual machine (above), never on a physical PC. Voice, multiple monitors, VS Code and
  Claude's desktop app remain to be tried, as does “Approve” with the new hooks. macOS Intel is verified (above); macOS Apple Silicon isn't.
- **Tray on Linux**: the container has no D-Bus bus. On macOS the tray works.
- **Wayland**: known limitation, work postponed (see “Known limitations and postponed work” in
  [docs/PRODUCT.md](../docs/PRODUCT.md)). The pill isn't centered at the top and bringing to front isn't
  guaranteed: the compositor decides.
- **Transparency and always-on-top on Windows and Wayland**, multiple monitors and different DPIs. On macOS
  transparency, always-on-top and Spaces work; full screen doesn't (B1).
- **Clipboard from the core** (`tauri-plugin-clipboard-manager`, after B3): not tested on macOS or
  Windows; the Linux container has no clipboard server to check.
- **Real sessions on macOS still to try**: Codex; two sessions in the same terminal; two
  conversations in the Claude app; global hooks instead of project ones; native bring to front (Phase 3).
- **Closed by force on macOS and Windows**: the service now ends with the app
  ([how and where it was tried](#closed-by-force-the-service-ends-with-the-app-24-december-2026)), but only Linux was tried.

## Contract 1.1

The requests made with the first version of the app are in contract 1.1
(`docs/desk-protocol.md`):

1. **Session capabilities**: `Session.capabilities` (`status`, `answer`, `focus`, `copy`, `send`).
   The UI shows them as the daemon says them (`capabilities()` in `src/lib/desk/derive.ts`), and
   infers them cautiously only from a 1.0 daemon. `send: true` says **before** sending that
   `text` will answer `sent`.
2. **§5, `fallback: clipboard`**: now it only means “copied”. The app copies and says so; it doesn't paste
   and doesn't press Enter in the active window.
3. **The real daemon's socket**: at startup the app asks `agentctl desk-socket` where
   `serve` will listen (`ask_serve_socket` in `src-tauri/src/lib.rs`). If it doesn't answer, the old
   path in `<temp>` remains; the path can always be set by hand.
4. **Full answer**: `GET /desk/v1/nodes/{id}/answer`. The app doesn't use it yet: reading
   aloud will arrive with the voice integration.

## Questions: one click, free answer, no “Copy”

19 December 2026, contract 1.10. The waiting-for-you question card shows the options as clickable rows and, below,
the field for a free answer (the “Type something else” entry of Claude Code's dialog). A click answers right away:
there is no confirmation any more, and there are no “Copy” buttons. Where the daemon can't press, a line says to
answer in the terminal (or in Claude's app). The other buttons of the details have the same light style and the
focus ring of [DESIGN-RULES.md](../docs/DESIGN-RULES.md). The delivery rules are in
[desk-protocol.md](../docs/desk-protocol.md#answering-a-question-post-choice-16).

| Test | How | Outcome |
|---|---|---|
| How the dialog behaves | Claude Code 2.1.353 on macOS in a pseudo-terminal, keys sent by hand | the free field's digit opens it only if it is empty, otherwise it submits it; a paste goes into the field from any row; ctrl+k and ctrl+u empty it (in short bursts); Esc calls no hook but writes the result in the transcript |
| Free answer, two sessions | test `agentctl serve` (separate data and ports, hooks only in those sessions), two `agentctl run claude`, real UI in headless Chrome | two lines with accents and “/” arrive as written at the chosen session; the other stays waiting |
| Draft already in the terminal's field | as above | only Nidō's text arrives |
| Double click on an option | as above | a single key, Claude receives the option, nothing in the prompt |
| Question closed with Esc in the terminal | as above | “Not sent”, the text stays, nothing appears in the terminal |
| Answer given in the terminal while writing in Nidō | as above | the question disappears, the text stays with a note that the question is gone |

**Not tested:** Windows 11, the native Tauri window (including keyboard focus on the field in the pill),
Linux for the free answer, options with a preview (the tried CLI refuses them), answers of thousands of characters.
**Known limitations:** after Esc in the terminal the card stays until the session starts again; if the cursor in the terminal
is already in the free field, an option's digit ends up in the text instead of choosing it (as before).
