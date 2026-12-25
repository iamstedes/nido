# Testing Nidō on Windows 11

What already exists: the daemon with a real Claude Code on a real Windows 11 (phase 0, 13 December: hooks, permissions,
questions, subagents, [report](phase0/report.md)) and the app built and started in a virtual
machine without Claude Code (19 December, [log](../desktop/README.md)).
The whole app with a real Claude Code has been tried only in a virtual machine, with RSCode instead of VS Code
([results](../desktop/README.md)).
**It has not been tried yet on the work PC or with VS Code.** This is the list of tests, in
order: if one of the first three fails, stop there and note the error. Use a test folder with no work
data (for example `C:\nido-test\alfa` and `C:\nido-test\beta`).

## 0. What the PC needs

In PowerShell (skip what you already have):

```powershell
winget install Git.Git
winget install GoLang.Go
winget install OpenJS.NodeJS.LTS
winget install Rustlang.Rustup
winget install Microsoft.VisualStudio.2022.BuildTools
winget install Kitware.CMake
winget install LLVM.LLVM
```

In the Build Tools installer choose **"Desktop development with C++"**. CMake and LLVM
are needed only for dictation. Windows 11 already has WebView2. Close and reopen PowerShell at the end.

## 1. Build

```powershell
git clone https://github.com/tinyoddthings/nido.git
cd nido\desktop
npm ci
npm run sidecar
npm run tauri build -- --debug --no-bundle --features voice-audio,voice-whisper-rs,voice-download
```

`voice-download` downloads the whisper model from Settings → Dictation → "Download the model" (about 490 MB for `small`) and keeps it only if
its hash is the one pinned in the code. The app is `src-tauri\target\debug\nido.exe`, with `agentctl.exe`
next to it.

### Installer

`npm run tauri build -- --bundles nsis` (with the same `--features` if you want dictation) creates
`src-tauri\target\release\bundle\nsis\Nido_<version>_x64-setup.exe`: per user, without administrator, **not
signed**, in Italian or English depending on the language of Windows. Name, icon and images are in
`desktop/src-tauri/tauri.windows.conf.json` and `desktop/src-tauri/installer/`. The folder is `Nido`, without "ō",
because the path ends up in Claude's hooks and a path with that character hasn't been tried.

Uninstalling **does not remove the hooks**: first run
`& "$env:LOCALAPPDATA\Nido\agentctl.exe" uninstall-hooks claude`.

**Tested on 21 December 2026:** installer built on Linux with `cargo-xwin`; the first two pages seen in Wine, in
Italian and in English. The complete installation, the uninstallation and the app **have not been tried on Windows**.
For dictation, from Linux you need Clang 19 or later and the static C++ runtime for everything (`+crt-static`,
`build.windows.staticVCRuntime: false` and whisper.cpp with `/MT`).

## Guided test: the five important tests

Inside Nidō: **Settings → "Guided test" → "Start"**. It never starts by itself. It shows one test at a time and
covers rows 5–6, 11, 12, 18 and 19 of the table below, in the part that concerns these actions:

1. open a session and Nidō sees it (first round: Claude plugin of VS Code);
2. answer a permission from Nidō;
3. answer a multiple choice question;
4. send a message with two sessions open, switching window;
5. "Bring to front".

The guide only watches: you send, approve and answer, with the usual buttons. You can skip a test, leave and
resume from the settings, also after closing Nidō.

- **"Verified by Nidō"** is only what the events say: the session appeared, the permission was decided from
  here, the question closed, the daemon reports the message as delivered.
- **"Told by you"** is the rest: how many times the message arrived, whether the other session got it, which
  window came forward. A message that left is never enough to say "passed".
- **"Not possible here"** is a limit Nidō knows. In the VS Code plugin it is expected for the question (you read it,
  you answer in Claude) and, if the inbox doesn't work, for sending (copy only).

At the end press **"Copy the report"** and paste it where you keep the results. It holds system, versions of Nidō and
Claude Code, state of the hooks, session type, outcome and reason of each test. It holds no texts, commands, titles,
folders, paths, names or identifiers, and Nidō doesn't send it. With the demo it says "FAKE": it doesn't count as a test.
If the daemon is built with `npm run sidecar`, its version is "dev": add the commit yourself.

**State: the guide has been tried only with vitest and in Chromium with `agentctl desk-mock`, not with a real Claude
Code nor on Windows.** The other rows of the table are still filled in by hand.

## Tests

Mark **ok**, **no** or **not tried**, and for the "no" copy the error message. Don't copy the hooks' token.

| # | Test | Expected | Result and notes |
|---|---|---|---|
| 1 | The build finishes | no errors | |
| 2 | The app opens and the pill shows | pill above the other windows | |
| 3 | At first run press "Use my agents" | the app connects to the real daemon (the riskiest point: the connection uses a unix socket never tried on Windows) | |
| 4 | "Show what changes", then "Install the Claude Code hooks". They apply to **all** Claude sessions on the PC | "Done: hooks written to …" | |
| 5 | **+** button on folder `alfa` | Windows Terminal opens with Claude, and the session appears in Nidō | |
| 6 | Second session on `beta`. Write a message for `alfa`, switch to another window, press "Send" | arrives **once** at `alfa`, nothing at `beta` | |
| 7 | Write for `beta`, close its session, press "Send" | the draft stays, nobody gets the text | |
| 8 | Open `claude` by hand in a terminal and send it a message from Nidō | without test 19 **copy only**; with the hooks installed and test 19, direct send | |
| 9 | Add the function below to `$PROFILE`, open a new terminal, type `claude`, send from Nidō | direct send | |
| 10 | Session in the Claude desktop app | appears at the first message; note whether there is a send | |
| 11 | Make Claude ask for a permission | it appears in Nidō too and your click counts | |
| 12 | Make Claude ask a single choice question and use "Choose" | the answer arrives right | |
| 13 | "Today" and "What happened while I was away?" after a couple of jobs | the events are there and read well | |
| 14 | Dictation: hold the shortcut with another window in front, say a sentence with an English term | right draft, sent only if you press "Send" | |
| 15 | Press and release without speaking | no draft | |
| 16 | Window: hover over the little animals; screen scale at 150%; second monitor if there is one | name on the right animal, no cut windows | |
| 17 | Close the daemon and use Claude | Claude works normally | |
| 18 | Session in the Claude plugin of VS Code: make Claude work, then make it ask for a permission | appears in Nidō; note what the session is called, whether the permission can be approved from Nidō, whether there is a send and whether "Bring to front" opens the right VS Code window. With the session still open run `agentctl.exe desk-diagnose --out nido-diagnosis.txt` and attach the file | |
| 19 | **Inbox on Windows** (send without `agentctl run`). Hooks installed (test 4). Open **after** the hooks a session in the Claude plugin of RSCode/VS Code (then, in separate tests, `claude` by hand and the desktop app). Have Claude do a first job, so a hook runs. From Nidō send "inbox test one" to the session. Then with two sessions open, switch to another window and send again. Then resume the session (`claude --resume`) and send again. With `claude --version` ≥ 2.1.234 | the session shows "send" (`desk-diagnose`: `sendVia: inbox`); the message arrives **once** at the chosen session and at no other; Claude reads it as a message from another session; after resuming, the send works only after its first hook. Note: the pipe path in `/status` ("Peer address", without token), whether `fallback: check` appears, whether `sessions/<pid>.json` has `messagingSocketPath`. **Never copy the token.** | |
| 20 | **Closed by force.** Without `agentctl serve` started by hand: in Task Manager → Details end `nido.exe` with "End task" (not "End process tree"), look for `agentctl.exe`, open Nidō again. Once in the demo and once with your agents | `agentctl.exe` goes away within 5 seconds; the reopened Nidō has a new one and in **Settings → Daemon and connection** says "running" | |

Function for test 9 (`notepad $PROFILE`; `agentctl` must be in `PATH`, otherwise write the full
path):

```powershell
function claude { agentctl run claude @args }
```

With Windows' default policy (`Get-ExecutionPolicy` says `Restricted`) the profile **does not load** and
PowerShell says so when the terminal opens. Write it in the result of test 9, without changing the policy;
you can still send by opening the session from **+** (test 5) or typing `agentctl run claude`. Loosening
the policy is the choice of whoever uses the PC
([details](desk-protocol.md)).

## At the end

With the VS Code session still open, run `agentctl.exe desk-diagnose --out nido-diagnosis.txt` and attach the file: it says how Nidō sees the sessions (hooks, processes, capabilities, latest events). It is read-only and holds no prompts, answers, session titles or the hooks' token; have a look before sending it.

If you don't want to keep Nidō on that PC, remove the hooks (`agentctl.exe uninstall-hooks claude`) and the line added to `$PROFILE`.

With the results, also write the version of Windows, of Claude Code (`claude --version`) and which terminal you used.
