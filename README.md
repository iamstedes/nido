<h1 align="center">Nidō</h1>

<p align="center"><strong>Your coding agents, one glance away.</strong></p>

<p align="center">
A small pill at the top of your screen that shows what every Claude Code session is doing,<br>
tells you which one is waiting, and lets you answer without leaving your editor.
</p>

<p align="center"><img src="desktop/docs/screenshots/readme/hero.webp" width="880" alt="The Nidō pill above an editor. An agent asks to run npm test, the pill opens with Approve and Deny, a click approves it and the pill closes again"></p>

<p align="center">
<a href="#what-it-does">What it does</a> ·
<a href="#download">Download</a> ·
<a href="#build-it-yourself">Build it</a> ·
<a href="#what-works-today">What works today</a> ·
<a href="#how-it-works">How it works</a> ·
<a href="#docs">Docs</a>
</p>

> [!NOTE]
> Nidō is an early personal project, and the installers are still test versions. The interface speaks English and
> Italian: it follows your system's language, and you can change it in the settings. Voice commands
> are understood in Italian only.

## What it does

Run three agents at once and one of them is usually stuck in a tab you aren't looking at,
waiting for a yes. Nidō keeps them all in one place.

### See who's working and who needs you

<img align="right" src="desktop/docs/screenshots/readme/sessions.webp" width="340" alt="The open panel with two sessions: a Claude session with three subagents at work, and a paused Codex session">

Every session is a pixel bird, and the chicks are its subagents, dressed for their role.

- **At rest** it's just the pill. Hover over a bird for its name.
- **Click a bird** to see what it's doing.
- **Open the list** for every session: Claude or Codex, its folder, its subagents and elapsed time.
- **A question mark** appears over the bird that needs you, and the pill opens by itself.
- **A red triangle** means a session closed after an error. The reason stays in the list until you read it.

<br clear="right">

### Give every project its bird

<img align="right" src="desktop/docs/screenshots/readme/birds.webp" width="340" alt="Choosing the bird of the checkout-api project: eight species and seven plumages, with the toucan chosen">

- **Each project gets its own**: owl, blue bird, barn owl, penguin, toucan, robin, parakeet or mallard.
  It keeps the bird, and the chicks take its colour.
- **Change it** from a session's menu, **Change the bird**. There are seven plumages too.
- **Prefer one bird per tool?** In the settings, turn off **A bird for each project**: an orange owl
  for Claude Code, a blue bird for Codex.
- **Choose a theme** in the settings: black, light or purple.

<br clear="right">

### Answer from where you are

<img align="right" src="desktop/docs/screenshots/readme/question.webp" width="340" alt="A question from a session, with two options and a field to write your own answer">

- **Approve or deny** a command after reading exactly what it wants to run.
- **Pick an option** or write your own reply when Claude asks a question. This works in sessions
  started from Nidō; for the others, you read the question here and answer in Claude.
- **Ignore it** and the request stays open. If you don't decide in 45 seconds, Claude asks you
  in its own window as usual.

Clicks in the first moments after the pill opens by itself are ignored, to avoid approving
something by accident.

<br clear="right">

### Send the next step

<img align="right" src="desktop/docs/screenshots/readme/follow-up.webp" width="340" alt="A follow-up for the checkout-api session, with buttons to send it now, send it when the agent finishes, or discard it">

- **Start a session** with **+**: pick the tool, choose the folder in your system's own window, and
  Nidō opens a terminal there.
- **Send now**, or have Nidō hold the message until the agent finishes its turn.
- **Pass an answer along**: turn one session's last reply into a draft for another.
- **Dictate it** if you prefer. Dictation is optional and is transcribed on your computer.

A message goes only to the session you chose, never to whichever window happens to be in front.
If that session closes, your draft stays. If Nidō can't send to a session, it says so and offers
to copy the text.

<br clear="right">

### Use the Touch Bar

On a MacBook Pro that has one, the Touch Bar shows the agent that matters most right now: its bird,
the session's name and what it's doing.

<p align="center"><img src="desktop/docs/screenshots/touch-bar/permission.png" width="880" alt="The Touch Bar with Nidō in Italian: a session wants to run npm test, with the buttons Approva (Approve) and Nega (Deny)"></p>

- **Approve or deny** with a touch when an agent asks for permission.
- **See how many sessions are open** the rest of the time.
- **Turn it off** in the settings if you'd rather not have it.

macOS shows it only while Nidō is the active app. If you're in your editor when a request arrives,
click the pill first. [More about the Touch Bar](docs/touch-bar.md).

## Download

**0.1.1 "Fledgling"**, a test version, without dictation:

| Your computer | File |
|---|---|
| Windows 11 (x64) | [Installer](https://github.com/tinyoddthings/nido/releases/download/desktop-v0.1.1-fledgling/Nido_0.1.1-fledgling_x64-setup.exe) |
| Mac with Apple Silicon (M1 or later) | [Disk image](https://github.com/tinyoddthings/nido/releases/download/desktop-v0.1.1-fledgling/Nido_0.1.1-fledgling_macos-apple-silicon.dmg) |
| Mac with Intel | [Disk image](https://github.com/tinyoddthings/nido/releases/download/desktop-v0.1.1-fledgling/Nido_0.1.1-fledgling_macos-intel.dmg) |
| Linux | [Build it yourself](#build-it-yourself) |

The app isn't signed yet, so your system warns you the first time:

- **Windows** may show "Windows protected your PC". Choose **More info**, then **Run anyway**.
- **macOS** may block it. Drag Nidō into Applications and open it once, then go to
  **System Settings → Privacy & Security → Open Anyway**.

To check a file before opening it, compare it with `SHA256SUMS` on the
[release page](https://github.com/tinyoddthings/nido/releases/tag/desktop-v0.1.1-fledgling), which also lists what hasn't been tested.

Nidō starts with a demo, so you can look around without connecting anything. When you're ready,
choose **Use my agents**. Nidō shows you the hooks it wants to add to your
Claude Code settings, makes a backup, and installs them only if you agree. Then it offers a short tour,
which only points: it never approves, answers or sends.

**Updating from 0.1.0?** Quit Nidō, then install the new version over it. On a Mac, drag it into
Applications and choose **Replace**, so only one copy is left.

Something doesn't work? In the settings, **Something wrong?** checks the connection and the hooks, and can
repair the hooks. If that isn't enough, [open an issue](https://github.com/tinyoddthings/nido/issues/new) with your system,
your Claude Code version and where you run it: terminal, desktop app or VS Code.

## Build it yourself

You need [Go](https://go.dev/dl/) 1.27.5 or later, Node 22 and stable [Rust](https://rustup.rs/), plus the
[Tauri system packages](https://v2.tauri.app/start/prerequisites/) for your system.

```sh
git clone https://github.com/tinyoddthings/nido.git
cd nido/desktop
npm ci
npm run sidecar      # builds the Go daemon
npm run tauri dev    # opens Nidō
```

Step-by-step guides: [Windows 11](docs/windows-prove.md) ·
[Debian and XFCE](desktop/README.md#linux-debian-13-and-xfce) ·
[the app in detail](desktop/README.md)

## What works today

Tested with real Claude Code sessions, unless noted.

| | macOS (Intel) | Windows 11 | Linux (X11) |
|---|:---:|:---:|:---:|
| See sessions and their state | ✅ | ✅ ¹ | ✅ |
| Approve or deny a command | ✅ | ✅ ¹ | ✅ |
| Pick an answer to a question ² | ✅ | ✅ ¹ | ✅ |
| Send a message to a session started from Nidō | ✅ | ✅ ¹ | ✅ |
| Send a message to a session that was already open | ✅ | not tested | not tested |
| Dictation | ✅ | not tested | not tested |

¹ In a virtual machine, not yet on a physical PC.<br>
² In sessions started from Nidō.

**Tried with real Claude Code on Linux only:** answering several requests in a row.

**Tested only with the demo or made-up sessions so far:** sending when the agent finishes, passing an answer
to another session, the tour, and the Touch Bar (state and **Approve**, on a 16-inch MacBook Pro from 2019).

**New in 0.1.1:** choosing the folder in the system's window was tried on Linux and on a Mac with Intel. The
birds were tried on Linux with made-up sessions. The reason after an error was read from a real Claude Code
on Linux, but its look only with the demo.

**Not tested yet:** 0.1.1 on Windows, beyond installing and removing it, **Deny** on the Touch Bar, the
Claude plugin in VS Code, Macs with Apple Silicon,
and real Codex sessions beyond detecting that Codex is installed. On Wayland the pill opens, but the
system decides where it goes.

The full record, with dates and versions, is in [docs/PRODUCT.md](docs/PRODUCT.md#test-status).

## How it works

```mermaid
flowchart LR
  A[Claude Code<br>Codex] -- hooks --> B[agentctl<br>Go daemon]
  B <-- local socket --> C[Nidō<br>Tauri + Svelte]
```

Claude Code and Codex call Nidō's hooks when something happens. A small Go daemon turns those
events into a tree of sessions and subagents, and holds each permission request until you decide.
The app shows that tree and sends your answers back.

The daemon the app starts listens only on your computer unless you turn on network access, and it ends
with the app. The history of the day stays in memory and is gone when the daemon stops.

| Folder | What's inside |
|---|---|
| [`desktop/`](desktop/README.md) | The app: Svelte interface, Rust core and [dictation](desktop/crates/deck-voice/README.md) |
| [`backend/`](docs/desk-backend.md) | `agentctl`, the Go daemon and command line |
| [`docs/`](docs) | Product direction, protocol and test records |

## Docs

- [Product direction and roadmap](docs/PRODUCT.md)
- [The protocol between daemon and app](docs/desk-protocol.md)
- [How the daemon works](docs/desk-backend.md)
- [Nidō on the Touch Bar](docs/touch-bar.md)
- [Finishing rules for the interface](docs/DESIGN-RULES.md)
- [Reporting a security problem](SECURITY.md)
- [Notes for coding agents](AGENTS.md)

To work on the interface, start the demo daemon and open it in a browser:

```sh
(cd backend && go build -o agentctl ./cmd/nido/agentctl && ./agentctl desk-mock) &
cd desktop && npm run dev    # http://127.0.0.1:1420/?view=pill
```

## Licence and credits

Nidō's own code is under the [MIT licence](LICENSE). Parts that come from other projects keep their
own terms: see [third-party licences](THIRD-PARTY-LICENSES.md).

The birds' motion uses code from [Pixelcore](https://github.com/xikhar/pixelcore).
The images on this page show the real interface with made-up sessions.
