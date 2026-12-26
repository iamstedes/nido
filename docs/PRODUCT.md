# Nidō — product vision and roadmap

**19 December 2026 · Towards 0.2.** On the Intel Mac the Pixel pill opens and closes
without the sideways jump in the test with the simulator. The next step is to repeat the flow
with two real sessions, keeping focus and recipient under control.

[Test status](#test-status) · [Milestones](#milestones) · [Next check](#next-check)

## What it is for

Nidō is a comfortable place to see the state of your Claude Code sessions and answer quickly,
without moving from one tab to another. While I write code, I understand at a glance who is working
and who is waiting for me. From there I answer a permission, a question or with a short follow-up.

It is a personal project, for developers: anyone who wants to can try it. Voice is not the centre
(decision of 19 December 2026). **Dictation** remains as an optional shortcut. **Reading
aloud** is off and paused.

> Nidō — Your agents, one glance away.
>
> See them. Hear them. Guide them.

**To be revisited (19 December 2026):** the motto "See them. Hear them. Guide them." puts voice
at the centre, and that is no longer so. It stays here until a new one is chosen.

These are two message proposals. The hypothesis to validate is that state, subagents and
permissions in the same place reduce context switches. Judging the advantage over
other products needs tests with users and an up-to-date comparison.

**Reference scenario.** I work in VS Code and have three Claude Code sessions open, one in the
terminal and one in the desktop app. I look at the pill: the backend is waiting for a permission and the frontend
has a question. I approve the permission and pick the option without changing window. Then I write to the backend
"Continue with the tests", check the recipient and press "Send". If my hands are busy, I can
dictate it. At the end of the day I look at "Today".
This scenario guides development. The test table tells which steps are available.

## One pill, five states

| State | What I see and can do |
| --- | --- |
| Rest | A discreet pill at the top. I can unlock it, drag it and bring it back to the centre. |
| Work | Characters and indicators follow the activity. On hover only the pointed character grows and its name appears. A click opens its details. When a session gives its final answer the pill's border lights up for 2 seconds, without opening, and its mark stays lit until I open it (23 December 2026; tried in Chromium with the mock, not yet in the native window). |
| Attention | I see project, agent, reason and time available. I can approve or deny a permission. For questions, the goal is to choose an answer in the pill; today the pill opens by itself and shows the question with its options. Where the daemon allows it (`capabilities.choose`, a single choice question of a session started with `agentctl run`) a click on the option answers at once, without confirmation, and you can write an answer of your own (decision of 19 December 2026); otherwise you answer in Claude. No "Copy". The automatic opening is from 18 December 2026, not yet seen on a real desktop. When the pill has opened by itself, a click on the answers or on Approve/Deny is ignored in the first 400 ms and until the pointer has moved in the panel; with the keyboard only the delay counts. The ignored click isn't silent: the control shakes for 260 ms and shows a dashed border (only the border with "Reduce motion"), and a screen reader reads "Click ignored: the request had just opened. Try again.". If the person opens it (click or keyboard), there is no delay for what was already there (decision of 19 December 2026). A request that arrives with the panel already open waits 400 ms instead, with mouse and keyboard. In all views, a mouse click is also ignored in the 400 ms after another control appeared under the still pointer: moving the pointer or waiting is enough, and the keyboard is untouched. A second click within half a second on "Approve", "Deny" or "Send" doesn't count, and a held Enter presses a button only once. |
| Interaction | I write a short follow-up, check the recipient and confirm the send. Or dictation: I see when the microphone listens and edit the transcription before confirming. |
| Exploration | I open the list, follow the relation between session and subagents, look at times, tokens and details. |

**Interaction rules.** Hovering leaves the panel closed.
Collapse and Esc keep the draft and leave the requests pending. While closing
the centre stays still and the freed areas become clickable again. No action changes
recipient while the person is choosing it.

**Chosen identity.** Dark glass, professional and minimal typography, original Pixel
characters. Each project has its own bird, one of eight species in seven plumages (24 December 2026): it gets one
by itself and the person can change it. Tool and folder are written in the list and in the session's panel. The chicks'
accessories tell the roles apart, and their colour is their family's. In Settings the person can go back to one bird
per tool: an orange owl for Claude, a blue bird for Codex. Short springy motion, stable indicators, state readable
even without colour or animation. Keep in the foreground who is waiting and what to do.
Move technical capabilities into the details and show next to the action the relevant limit,
for example "Direct send not available for this session".

## Test status

### In short (20 December 2026)

One row per capability, one column per system. **Real**: tried with a real Claude Code. **Daemon only**: real Claude,
but without the Nidō app (Windows: phase 0, 13 December, CLI and desktop app,
[report](phase0/report.md)). **Fake**: only tests, mock or browser.
**No**: doesn't exist or doesn't work. **—**: not tried. **VM**: Windows 11 in a virtual machine with a real Claude Code, not the
work PC ([tests](../desktop/README.md)). Details are in the table that follows and in the
[desktop log](../desktop/README.md).

| Capability | Linux (X11) | macOS Intel | Windows 11 |
| --- | --- | --- | --- |
| Pill: open and close without jumps | Real (Xvfb) | Real (mock) | Real (virtual machine, mock) |
| Sessions and state | Real | Real | Real (VM), also after a daemon restart |
| Subagents | Real | Real | Daemon only |
| Permissions: approve or deny from Nidō | Real | Real | Real (VM, terminal and plugin in RSCode) |
| Permissions: read the lines a file edit would change (1.14) | Fake (Go tests, vitest, Chromium with `desk-mock --edit`); never with a real Claude nor in the native window | — | — |
| Questions: read them in Nidō | Real | Real | Real (VM) |
| Questions: pick an option (`agentctl run`) | Real | Real (with the confirmation, removed on 19 December) | Real (VM) |
| Accidental clicks on the pill that opened by itself | Fake (vitest, Chromium) | — | Real (VM, simulated pointer) |
| Round of answers (several requests, one at a time) | Real (Xvfb), 24 December ([test](../desktop/README.md#linux-the-round-of-answers-with-a-real-claude-code-24-december-2026)) | — | — |
| Questions: written answer (1.10) | Real (Xvfb), 24 December, one answer, sent from the round ([test](../desktop/README.md#linux-the-round-of-answers-with-a-real-claude-code-24-december-2026)) | Real (interface in Chrome) | — |
| Send: session opened from + | Real | Real | Real (VM) |
| Send: `claude` typed by hand (`install-shell`) | — | Real | Real (VM) with the profile written by hand; with Windows' default policy the profile doesn't load (`agentctl run claude` does) |
| Send: already open session, desktop app too (inbox, 1.8) | — | Real | Fake (Go tests on Linux with a socket in place of the pipe; compiled for Windows). Not tried with the real pipe: see test 19 of [windows-prove.md](windows-prove.md) |
| Message held in Nidō: goes at the end of the turn | Real (Xvfb), 26 December; text left unsent in the terminal goes with it ([test](../desktop/README.md#linux-a-message-held-until-the-end-of-the-turn-with-a-real-claude-code-26-december-2026)) | — | — |
| Handoff: a session's answer as a draft for another | Fake (vitest, Chromium with the mock) | — | — |
| Simplified panel (one thing at a time, "…", "Details") | Fake (vitest, Chromium with the mock) | — | — |
| Simplified list (one row per session, subagents behind a click) | Fake (vitest, Chromium with the mock) | — | — |
| Simplified Settings and "Today" (closed rows, main events) | Fake (vitest, `cargo test`, Chromium with the mock) | — | — |
| Choice of the events that notify (22 December) | Native window under Xvfb, real `agentctl serve`, invented hook events, notifications read on D-Bus by a test listener; never with a real Claude nor on a real desktop ([test](../desktop/README.md)) | — | — |
| Guided test (five tests, report to copy) | Fake (vitest, Chromium with the mock); never used with a real Claude nor in the native window | — | — |
| Bring to front | No | Not confirmed (synthetic click refused) | Real (VM): if unsure of the window it doesn't move it and says so |
| Dictation | — | Real (real microphone) | — |
| Reading aloud | Off | Off | Off |
| Guided first run | Real (Xvfb), 23 December ([test](../desktop/README.md#linux-first-run-with-a-real-claude-code-23-december-2026)) | Only "Not now" seen | Real (VM) |
| Short tour after the first run, dictation step | Fake (vitest, Chromium with the mock; the tour also in the real window under Xvfb, with the demo) | — | — |
| "Today" and history | Real daemon, fake interface | Real | Real (VM) |
| Cloud sessions (1.9) | — | Real (the end of the turn is missing) | — |
| Claude Code version notice (1.11) | Fake (Go tests and vitest, mock) | — | — |
| "Going in circles" hint (1.13) | Fake (Go tests, also with a Bash error recorded by a real Claude; mock in Chromium). A real loop never seen | — | — |
| Panel opened from the icon (menu bar, tray) | Fake (vitest, Chromium); in the tray only from the menu item | — | — |
| Diagnosis and repair of the hooks (Settings → "Something wrong?", 1.15) | Real `agentctl serve` on a temporary configuration folder, interface in Chromium; in the native window (Xvfb) only the checks with the service stopped. No real session after a repair | — | — |
| A bird for each project (24 December) | Fake (vitest; Chromium with the mock, and with a real `agentctl serve` and invented hook events); the native window on XFCE/X11 under Xvfb ([test](../desktop/README.md#a-bird-for-each-project-24-december-2026)) | — | — |
| Choice of theme (Essential, Paper, Sunset) | Fake (vitest, Chromium; 22 December also in the real window, XFCE/X11 under Xvfb) | — | — |
| Touch Bar: state, Approve and Deny while Nidō has the focus ([details](touch-bar.md)) | — | Real 16" 2019 with the mock: state, Approve by touch (reported by the maintainer). Deny and real sessions not tried | — |
| Interface in English and Italian | Fake (vitest, Chromium with the mock); native window and tray not tried | — | — |
| Killed session shown as closed | Real (Xvfb), 23 December, idle and working ([test](../desktop/README.md#linux-first-run-with-a-real-claude-code-23-december-2026)) | Fake (Go tests) | — |
| Session closed after an error: the reason stays until it is read (1.16) | Service: real `claude -p` and `agentctl serve`, 24 December. Interface: fake (Chromium with `desk-mock --closed-error`), not in the native window ([test](../desktop/README.md#closed-after-an-error-the-reason-stays-until-it-is-read-24-december-2026)) | — | — |
| App closed by force and reopened: new service, current data | Real (Xvfb), 24 December, demo and `agentctl serve` ([test](../desktop/README.md#closed-by-force-the-service-ends-with-the-app-24-december-2026)) | — | — |
| **Claude plugin for VS Code** | — | — | — in VS Code. In RSCode (VM): state and permissions yes, send no |
| Codex | Detection only | — | — |

The VS Code plugin is among the session types to cover (decision of 19 December 2026, [pilot](VOICE-PILOT.md)),
and is how the maintainer works. On 19 December the same plugin was tried in **RSCode** (a compatible editor,
not VS Code) in the virtual machine: the session appears, permissions are approved and denied from Nidō, there is no send,
Nidō calls it "editor" and "Bring to front" opens the right window even if the editor has two ([retest of 20
December](../desktop/README.md)). In VS Code it hasn't been tried yet.

### Details

| Area | Evidence as of 18 December | What remains open |
| --- | --- | --- |
| Linux | Debian 13 amd64, XFCE/X11 on Xvfb. Debug Tauri build from `7560a9b` with local changes. With the mock the sideways jump was gone in three measured cycles. Initial focus, dragging, recentring, Esc, outside click and full screen overlap passed. On 18 December, on Ubuntu 24.04, `npm run test:linux` passes on the Pixel build and the native app shows real Claude sessions ([details](../desktop/README.md)). On Wayland (headless Weston) the app starts but the compositor picks the position. | Installing the .deb on a clean machine, a real screen, several monitors and centring on Wayland, and voice. |
| Single pill | #27 and #28 merged into the desktop branch. Collapse, Esc and lock in the centre. On macOS, with another app in front, a click opens the pill (#53; [test](../desktop/README.md), fake sessions). | The rest of focus between applications, a mouse or trackpad click made by a person, free dragging, several monitors and full screen. |
| Identity and motion | #29, build `9a1fb03` on macOS Intel with `desk-mock`. Verified click on the subagent, Collapse and Esc. The user confirmed the jump is gone. On 19 December, in a Windows 11 virtual machine at 125%, the sideways shift of the window on opening and closing was fixed, measured on the window and confirmed by eye by the user ([test](../desktop/README.md)). | At the time of the test the PR is open. Repeat with real load, reduced motion and Windows 11. |
| Sessions and permissions | On the Intel Mac, [earlier tests with Claude Code](../desktop/README.md) in terminal and desktop app, with project hooks. Permissions addressed to the right session. On Linux, on 18 December, with a real `agentctl serve` and real Claude Code sessions ([details](../desktop/README.md)): detection, subagent, permission notice, approval and denial from the buttons, global hooks, direct send with two sessions, completion, session end, removal after retention and a `model_not_found` error. On 19 December, on macOS with Claude Code 2.1.353 and the daemon of a test build, a **cloud session connected to a folder of the Mac** appears in the tree through the hooks of the `claude --attach-serve` process, with commands run on the Mac; the end of its turn doesn't arrive ([details](CLOUD-SESSIONS.md)). Contract 1.9 marks it `cloud`, puts it back to `idle` 90 s after the last command and blocks its focus and send: tried with Go tests and vitest, not yet with the real daemon. | Repeat on the Pixel build. Real Codex, global hooks and Windows 11 to be verified. Questions with options are read in Nidō (numbered options, #43): tried with a real Claude Code on Linux, which sends `kind: question` with title and options; in a session started with `agentctl run` you can also pick the option from Nidō, then with an explicit confirmation, removed on 19 December together with "Copy": the daemon presses a single number key (#46, contract 1.6). Tried with a real Claude Code on Linux (2.1.352), with two sessions asking together: the key reaches only the chosen one, the other stays waiting, a second press and a changed question are refused. Forms with several questions and multiple choice are not pressed (they are read): the rule is tried with a fake session, not with a real Claude. For other sessions you resolve in the tool. On Linux the native window and a session already open before the hooks remain to be tried. On 19 December, on macOS with Claude Code 2.1.353, a test daemon and two sessions asking together, with the interface in headless Chrome: the free answer ("Type something else", contract 1.10) arrives as written only to the chosen session, even with a draft already in the terminal's field; a double click on an option presses once; after Esc in the terminal Nidō writes nothing and keeps the text; if you answer in the terminal while typing, the text stays in Nidō. Not seen: the native window, Windows 11, more than 9 options, options with preview (the CLI tried refuses them), other versions of Claude Code. |
| Accidental clicks | On 19 December: vitest tests on the rule (`open-guard.test.ts`) and a test in Chromium with `agentctl desk-mock --question` and Playwright, reduced motion: click right after opening ignored, with the sign visible (class and animation, no animation with reduced motion) and the `aria-live` line read; click after 400 ms without pointer movement ignored; keyboard after 400 ms accepted; pointer moved in the panel plus wait accepted, and a double click sends a single answer. On 25 December, in Chromium with the mock: on a question the wait started at the first click instead of the opening, so that click or Enter was always ignored; fixed, and the four cases above tried again for questions and permissions. | With system notifications on, a click on **Approve** in the pill also opened the full view (reported on macOS on 22 December): fixed, covered by vitest, and confirmed by the maintainer in the native window on macOS Intel (development build from `baf0f8f`, Approve and Deny, notifications on, another window in front). In the same test Nidō starts as a pill and stays one, and ▴ goes back to it. On macOS the full view opened from the pill was cut by 10 points on each side (seen in a screenshot of the native window on 22 December): fixed and seen whole in a second one. **Not tried in the native window** (Tauri, macOS, Windows, Linux), where the pointer and the resizing window behave differently. Not tried with a real click arriving while the pill opens. The rules with the panel already open (arriving request, control appearing under the still pointer, double click) are tried with vitest and in Chromium with a fake daemon, on 22 December; held Enter only in Chromium. |
| Start and send | The [daemon](desk-protocol.md) supports sessions managed through `agentctl run`. #23 (`agentctl open-terminal`) is merged and the + button opens the session from Nidō. On Linux, with a real Claude Code: the session opened from + appears after about 1 s with direct send available, and a send answers `sent` ([details](../desktop/README.md)). On 18 December, on macOS 26.7.4 Intel with Claude Code 2.1.346 and the native Tauri window (build `a2fb175`, project hooks), + opens Terminal.app and the session appears after about 12 s with direct send; with two managed sessions, a draft confirmed with TextEdit in front arrives **once** only at the chosen one; if the session disappears the draft stays and goes to no one else; for a session without `agentctl run` "Copy" neither pastes nor sends ([details](../desktop/README.md)). The second terminal was opened from a shell with the same command, not from the panel. On the same Mac (Claude Code 2.1.352), for hand-typed `claude`: `agentctl install-shell` (preview and confirmation) routes them through `agentctl run`; with three real sessions in Terminal.app the message arrives **once** only at the chosen one, also with TextEdit in front, after a daemon restart and after `--resume`; the session without `agentctl run` answers `fallback` with the reason (contract 1.7, `sendBlock`) ([details](../desktop/README.md)). Since contract 1.8 a Claude Code session **opened without** `agentctl run` receives the text in its inbox (`sendVia: inbox`, macOS): with a real daemon, `sent` only to the chosen destination, also while it works and in the Claude desktop app; `/` commands and option picking remain for `agentctl run` sessions ([details](../desktop/README.md)). | A `claude` typed by hand by a person, the "why can't it be sent" box in the native window, iTerm2, bash, PowerShell (the command doesn't write the profile). The session inbox (1.8) with voice, on Windows 11 and Linux. Windows 11. The second session opened from + (not from the shell). An untrusted folder opened from +. "Bring to front" on macOS with a real click: with the synthetic click it answered "macOS did not activate Terminale". |
| Voice | Dictation, synthesis and drafts exist. The maintainer tried the microphone separately. On 18 December on macOS 26.7.4 Intel, build from `main` `850e244` with in-process whisper and the `small` model (pinned hash verified): with the **real microphone** two Italian sentences were recognised without errors, the confirmed draft arrived **once** at the chosen Claude session and at no other, with two candidates ([details](../desktop/README.md)). There was no synthesis (Piper not installed): "Read" and the announcements aren't heard. **Since 19 December reading aloud is hidden** ("Read" buttons, read summary, announcements, Piper voice): the maintainer heard the system voice and samples of Supertonic 3 and Piper and accepts none. Dictation remains. The natural voice is paused: local, for Windows, macOS and Linux, and expressive. The code is still there, turned off by one switch in the app (`lib/voice/features.ts`) and one in the core (`voice/engines.rs`). Memory (19 December, same Mac, release build with `small-q5_1`, [details](ram-mac-test.md)): the model enters memory at dictation and leaves after 5 minutes; app, daemon and WebKit together about 92 MB at start, 368 MB right after a dictation, 165–172 MB at rest after an hour. | Quality and memory of `small-q5_1` against `small` with a real voice; the memory peak during transcription on the Mac (since 20 December: on Linux from 680 to 394–562 MB; on the Mac the first margin, 128, made a short sentence repeat, the 256 margin is not tried there yet); Apple Silicon. Latency from release to draft; changing window before "Send" (not recorded in the log); permission denied, press without speaking, over 30 s, shortcut taken, `base` against `small`, "approve" by voice; voice with Windows 11; reading aloud, when it reopens. |
| Our own backend | On 22 December, on Linux in a container: the new `agentctl`, without Agents Deck code, passes the tests and gives the same results as the old one on the hook recordings ([details](BACKEND-NOSTRO.md)). The app now builds the new one. The same day, on macOS 26.7.5 Intel with a release build from `75e9c42` and real Claude Code sessions, the maintainer reports that detection, approval, sending a message and dictation work (reported, no log kept). On 23 December, on Linux under Xvfb with a real Claude Code: first run, approval, denial, sending and a killed session ([test](../desktop/README.md#linux-first-run-with-a-real-claude-code-23-december-2026)). | The same tests on Windows 11. [Telegram](telegram.md) is tried only with a fake server, [several computers](computers.md) only between two services on the same machine. |
| Installation and tokens | Local build and Intel DMG verified with the mock. Tokens available per agent. The interface no longer shows costs in dollars (decision of 18 December 2026): many people have a subscription, don't pay per use, and a figure in dollars would mislead. The daemon keeps sending `costUsd` and `costExact`; the UI doesn't use them. Guided first run card (demo or real agents, hooks with preview and confirmation) tried in the browser with the mock and, for hook installation, with a real Claude Code on Linux. History **in memory** (`GET /desk/v1/history`, contract 1.5, nothing on disk): tried with Go tests, a real daemon on Linux and the "Today" panel in the browser with the mock. "What happened while I was away?" summary composed by rules: tried with vitest and in the browser with the mock (the spending row there was removed on 18 December 2026). | On the native macOS window (18 December, real Claude) "Choose" (explicit confirmation, a single key, Claude answers with the chosen option) and the "Today" panel with search were seen. Still to see, in the native window, the first run card (only "Not now" seen) and the summary with events (only the empty state seen); on Linux "Today" too. A question's options (one per row), full height panels and link text are fixed ([test](../desktop/README.md), fake sessions): to check again with a real Claude and on Windows and Linux. The first minute on a clean machine. The cap of 500 events on a real working day. History after a daemon restart (by choice it doesn't exist). Reading the summary aloud: from the "Read the summary" button (on request only), tried with the fake voice and `cargo test`; to be heard with Piper on a Mac. Distribution on the three systems. |

## Milestones

Versions are proposed targets. The phases of the [technical plan](PLAN.md) describe
the implementation work and may proceed in parallel.

| Target | When we can call it reached |
| --- | --- |
| 0.2 · Pill and identity | The Pixel pill stays stable and usable by mouse and keyboard. Switching between apps, closing, dragging and returning to the centre work without stealing focus or intercepting outside clicks. |
| 0.3 · First run and sessions | On a clean machine you reach the first session or a demo in about a minute. The + button lets you choose project and agent. Claude and Codex show the capabilities actually available. |
| 0.4 · Conversation and history | Dictation (optional), confirmed send, answers to questions and summaries work with several sessions. I can search today's events (since the daemon started: history doesn't go to disk) and tell missing data apart. No cost in dollars in the interface (decision of 18 December 2026). |
| 1.0 · Distribution | Installation, update, diagnosis and recovery tried on Linux, macOS and Windows 11. Accessibility, errors, permissions and demo material verified on the distributed build. |

### Order of work

- **P0.** Stability and focus, first run, real sessions, reliable delivery. First test:
  Windows 11 + VS Code plugin, then terminal and desktop app (decision of 19 December 2026).
  Try managed sending right away.
- **P1.** Consolidate the Pixel identity, answer questions and build the history.
  Dictation stays secondary; reading aloud is paused. For "What happened while I was away?" start
  from local events and report finished work, blocks, waiting decisions. No estimated spend: the interface shows no costs.
- **P2.** Automatic updates, diagnosis and repair of hooks or connection. Diagnosis and repair of the **hooks** are in the app
  since 22 December 2026 ([details](../desktop/README.md)). For the **connection** the app only says what is wrong and which
  step to take: it already restarts its own service by itself.
  Consider an iPhone companion to see who is waiting away from the desk.
- **P3.** Advanced avatar customisation. Species and plumage of each project's bird: done on 24 December 2026.

**Desired first run.** I install the app and a character welcomes me in the pill.
Nidō detects Claude Code and Codex, explains permissions and proposes which to connect.
I can choose the voice and try the microphone or skip the step.
If I have no agents available, a demo starts on request. No compilation,
terminal command or manual socket configuration.

**Concentration.** Choose which events interrupt work among permissions, errors
and blocks, completions, all or none. When silent, requests can still be looked at.
Built for the system notifications (Settings → "Events that notify"): off at the start, and all three kinds
once turned on. The pill opening by itself is a separate decision and doesn't follow this choice.
Automatic voice announcements are off at the start.

**Linux trial of `7560a9b`.** In Chrome with `desk-mock`, Enter and Esc open and
collapse the pill keeping focus on "Show sessions". To retry: the first click
on "Pin to top center" during the opening. The [desktop log](../desktop/README.md)
tells these tests apart from the native checks still open.

### Known limits and postponed work

- **Claude Code versions.** Nidō depends on undocumented parts of Claude Code, and it changes often.
  Since contract 1.11 the daemon tells each session's version (read from the transcript) and the installed one
  (`claude --version`), and whether it is among the tried ones: `2.1.346`, `2.1.352`, `2.1.353`, `2.1.357`, the only ones with a
  real test written here or in the [desktop log](../desktop/README.md). In Settings → Claude Code and in a
  session's details a line says the version isn't tried; nothing appears in the pill. Tried with
  Go tests (comparison, transcript, fake executable) and vitest, and in the browser with `agentctl desk-mock`; **not with
  a real daemon and Claude Code**, and the transcript's `version` field isn't documented. The list is
  updated by hand when a new version has a real test.

- **Wayland: position and foreground.** On Wayland a window doesn't choose where to be nor whether
  to stay above others: the compositor decides. With Weston (headless) the app starts and shows the
  sessions, but the pill isn't centred at the top. On X11 it works ([test](../desktop/README.md)).
  It is a **known limit** and doesn't block development. **Postponed work**, to resume after a test
  on a real machine with GNOME or KDE:
  1. try the app on real GNOME and KDE and note where the pill ends up;
  2. consider starting it as an X11 app (XWayland) under Wayland: cheap, but it may blur with
     fractional scaling and doesn't solve global shortcuts;
  3. consider `layer-shell` (overlay anchored at the top centre): works on KDE, sway and Hyprland,
     not on GNOME, and needs native Rust work.

- **Session already open before the hooks** (done for Claude, contract 1.8, `tracking: seen`). The
  daemon reads Claude Code's list of open sessions, which isn't documented: the session appears
  at once, with working or stopped, title and tokens, and receives text in its inbox. Approvals, questions and
  subagents arrive only with the hooks. Codex stays excluded.
- **First start of Claude Code in a new folder** (milestone 0.3, step 1: done for sessions
  started with `agentctl run`). Claude asks for theme and trust, with "No, exit" preselected, before it can
  run a hook. Now `agentctl run` announces itself to the daemon (contract 1.3, `pendingRuns`) and,
  after 8 s of silence, the pill says "Claude has not answered yet: look at the terminal". Tried
  with a real Claude Code on Linux ([details](../desktop/README.md)).
  Still open: the native window, macOS and Windows 11, and the guided first run that accompanies the
  person (step 4 of the plan, now partly done: see below). A terminal started by hand or the Claude desktop app don't announce themselves.
- **Capabilities before the session** (milestone 0.3, step 3: done for detection). Settings →
  "Claude Code" and "Codex" say what can be done before a session (contract 1.4,
  `server.agents`). For Codex every "yes" is "to be verified" until there is a test with a real Codex. "Not
  found" doesn't mean "not installed": a daemon started by an app may have a shorter `PATH`
  ([details](../desktop/README.md)).
- **Guided first run** (milestone 0.3, step 4: partly done). The app starts on the fake daemon, so
  at first run it says "You are looking at a demo" and offers "Use my agents". With a real daemon that finds
  Claude Code or Codex without global hooks, it proposes installing them: first "Show what changes" (dry
  run), then "Install the hooks", with a backup made by the daemon. If it finds neither,
  it says so and offers the demo. Since 24 December 2026, after "Stay in the demo" or once the hooks are in, it offers
  a **short tour** of four steps on the real window (who is waiting, a permission, a message to the chosen session,
  "Today" and Settings), and a fifth on **dictation** only in the builds that have it. The tour only points: it doesn't
  approve, answer, send or choose a session. A real request comes first, and the tour goes on after the answer; in the
  demo every step says that the sessions are made up. Skipped or finished, it comes back only from Settings → "Tour"; who had
  finished the first run before doesn't see it. The transcription model is downloaded only from the button in
  Settings → Dictation, no longer by itself at start. Tried in Chromium with the mock, and the tour also in the native
  window on Linux (Xvfb) with the demo; **not** with a real session, microphone or download, nor on macOS and Windows ([details](../desktop/README.md#short-tour-and-dictation-step-24-december-2026)). From the first test on Windows 11: with the card closed
  the panel stayed open, with no visible return to the pill. Since 23 December 2026 the card is inside
  the pill, which closes by itself about 10 seconds after the installation. Tried in the native window on Linux
  (Xvfb, new profile, real daemon); **not** tried in this form: a physical clean machine, macOS, Windows, Codex
  ([details](../desktop/README.md)).
- **"+" button** (milestone 0.3, step 2: partly done). Expanded view: tool and folder, then
  `agentctl open-terminal`. Tried on Linux with a real Claude Code (xterm in Xvfb): the session
  appears after 1 s and a direct send arrives. Not tried: a real session from the native window, macOS, Windows 11,
  Codex, the untrusted folder, and the message with **two** candidate sessions. In the demo it opens nothing
  ([details](../desktop/README.md)).
  Since 24 December 2026 "Choose folder…" opens the system's own folder window and fills the field; nothing starts
  until "Open a terminal". While it is open the pill stays as it is and takes no clicks; then the focus goes
  back to the button. Tried in the native window on Linux (X11, Xvfb with xfwm4, fake daemon) and by a person on
  a Mac with Intel; **not** on Windows 11 or Wayland.
- **Error after the session closes** (done on Linux, 24 December 2026). A session that closed on an error nobody has
  read stays in the list, closed, with the reason, until the person opens it or presses "Mark as read"; the pill shows
  a triangle and how many. It is not a request: it isn't counted among those waiting and the pill doesn't open for it.
  At most 5, for 24 hours; "Today" keeps the reason. No system notification for an error whose session closes within
  2 seconds, as before. macOS, Windows 11 and the native window not tried
  ([details](../desktop/README.md#closed-after-an-error-the-reason-stays-until-it-is-read-24-december-2026)).
- **App closed by force** (done on Linux, 24 December 2026). The service the app starts, demo or real, now ends
  with it, so reopening Nidō shows current data. A service started by hand, or by another copy of the app, is used and never
  stopped. One left by an earlier Nidō can't be told apart from it: the settings say so and how to end it. macOS and Windows 11 not
  tried ([details](../desktop/README.md#closed-by-force-the-service-ends-with-the-app-24-december-2026)).
- **Go tests on Linux.** `go vet ./... && go test ./...` passes on Linux (Debian, util-linux `script`),
  without `zsh` installed. The two tests that use `script`
  (`TestLiveSessionsFindsAHandStartedClaude`, `TestWatchedHandStartedSession`) already use the
  util-linux syntax on Linux and run. Of `TestCompletionFromEachScript` the `zsh` subcases are
  skipped if `zsh` isn't there; with `zsh` installed they run, but weren't tried here. No
  production code touched.
- **Several monitors, Windows 11, macOS with the Pixel build, Codex, Claude desktop app, `.deb` on a
  clean machine, focus on the agent's window.** Not tried: see the
  [test status](#test-status).

## Next check

The first target is **Windows 11 + Claude plugin for VS Code** (the maintainer's main system,
decision of 19 December 2026). Linux remains for everyday development. Repeat the checks on the
same revision in dedicated sessions, recording each system's results separately.

1. On Windows 11 open **Settings → "Guided test"**: it walks through the five important tests and prepares a
   report to copy, without work data, that separates "verified by Nidō" from "told by you". A report made with
   the demo says "FAKE" and doesn't change the table above.
   For the rest follow [windows-prove.md](windows-prove.md), starting with the basic tests and then
   test 18 (VS Code): session name, permission approved from Nidō, send, "Bring to front".
   Then terminal and Claude desktop app, local and cloud. **Send in the plugin without `agentctl run`** (inbox
   on Windows, written on 21 December 2026 following Claude Code's documentation, never tried with the real
   pipe): test 19. If the pipe doesn't accept the authentication line or its name isn't the one the hook
   sees, the session stays "copy only" or answers `fallback: check`; the test log is needed.
2. On macOS Intel open two test Claude Code sessions, one managed and one already active.
   Open a subagent, collapse with a draft or permission pending and click at once in the other app.
   Also check dragging, recentring and full screen.
3. Change window before confirming. Check that a single message arrives at the
   selected session. If the destination disappears or is ambiguous, keep the draft.
   Copy, focus and paste don't attest delivery. A permission's approval stays separate.
4. A minimal test with Codex on Mac is optional. The [pilot](VOICE-PILOT.md) needs Claude Code;
   Codex is part of the product goal and doesn't block the pilot.
5. Record here build, system, client, kind of test and result when the status changes.
   Keep reproducible details in the [desktop verification log](../desktop/README.md).
