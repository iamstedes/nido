# A backend that is all Nidō's

Status: 22 December 2026. This document says where the backend's code comes from, why it stays in
Go, how it is rewritten and what remains from others. It is not legal advice.

> **This is the new repo.** The document was written in the previous, private repo, now `nido-archivio`. The
> old backend, `scripts/repo-pulito/`, `NIDO_OLD_BACKEND` and the other folders it names are there, not here.
> "This repo", further down, is the archive.

## In short

- The backend started from `brushknight/agents-deck` (commit `7a3fd0e`), where no
  license was found. Without a license, as a rule, that code can't be redistributed.
- The desktop app uses a small part of it. Our 10,500 lines in `backend/internal/desk/` (tests
  excluded) lean on a few Agents Deck packages: those are the ones to replace.
- **Choice: stay in Go.** Rust would consume less, but the difference isn't noticeable and would cost the
  conversion of code already tested with real Claude Code.
- The new program is written and lives in `backend/cmd/nido/agentctl`, next to the old one. From this PR the app
  builds the new one; `NIDO_OLD_BACKEND=1 npm run sidecar` still builds the old one. Nothing is deleted.
- The goal is a **new repo, with a new history**, where only our own stuff or third-party stuff with
  a clear license goes in. This repo stays private, as an archive.

## Owner's decisions

Reported on 22 December 2026.

- It gets rewritten. No license is asked of the author of Agents Deck.
- We start again from a clean repo, to be created only when the rewrite is ready and with an explicit yes.
- **Kept, rewritten from scratch:** Telegram and more computers.
- **Menu bar:** no separate app. A panel that opens from the Nidō icon, inside the desktop
  app, is enough. The old Flutter app doesn't go into the new repo.
- **Not going into the new repo:** boards, firmware and Deck Link, web dashboard, old installation and
  old updates, other terminals (tmux, iTerm2, Orca, herdr, cmux: the owner doesn't use them).
  Nothing is deleted here.
- **Colors:** the black "Essenziale" theme as base, other themes selectable in settings. Done in PR #104.
- **Later, maybe:** an Apple Watch app. Not built now, but access from other
  devices must be designed so that it could serve it.

## Inventory

How it was checked: `git ls-tree -r 7a3fd0e` for imported files, the history of every file, the
imports, and a line-by-line comparison between our files and the imported ones.

| Part | Where it comes from | Needed by the desktop app | What is done with it |
| --- | --- | --- | --- |
| `internal/desk/**` | ours | yes | kept; the few similar spots are rewritten (below) |
| `cmd/agentctl/desk*.go`, `launch_streams_*.go` | ours | yes | kept; now `internal/desk/cli` |
| `internal/pricing/openai.go` | ours, on Agents Deck types | yes (Codex prices) | the table is now in `internal/desk/rates` |
| `internal/claude/settingsdoc.go`, `internal/daemon/desk.go` | ours, but bridges to Agents Deck code | only in the old program | don't go into the new one |
| `internal/{paths,proc,redact,claude,codex,model,pricing,store}` | Agents Deck | yes, in part | **rewritten**: see "Sources" |
| `cmd/agentctl/main.go`, `internal/{daemon,server}` | Agents Deck | only `serve`, socket and token | **rewritten** small |
| `internal/{link,admin,telegram,node,ble,serial,firmware,flash,devices,pets,tmux,iterm2,orca,herdr,cmux…}` | Agents Deck | no | out of the new program |
| `clients/`, `firmware/`, `proto/`, web dashboard | Agents Deck, with a few changes of ours | no | untouched; see the decisions above |

Of `agentctl` the app calls only `serve`, `desk-mock`, `desk-socket` and `open-terminal`, plus
`/desk/v1/*` and `/hooks/v1/install`. It doesn't use `/v1`.

**Similar spots in our files.** The comparison found no long copied blocks. The longest runs of
identical lines were 3–6 lines: the functions that write JSON in `http.go` and
`mock/http.go`, the process list in `procs_windows.go`, the start of `event.go`, some helpers in
`tree.go`, `install.go` and in the tests. They were rewritten. Running the
comparison again, the longest run is 5 lines (attributes of a hook in a test); the others are names from the
`/desk/v1` contract, fields of Claude Code's JSON or common Go forms.

## Go or Rust

Measurements taken on Linux amd64, in a container, on 22 December 2026, with the first two columns
remeasured together at the end. The "Rust prototype" answers on
a socket and nothing else: it doesn't do the real work, so it is the **minimum** Rust could reach.

| Measure | old `agentctl` (Go) | new `agentctl` (Go) | Rust prototype |
| --- | --- | --- | --- |
| Program size | 17.9 MB | 8.5 MB | 0.9 MB |
| From start to first response | 30 ms | 21 ms | 8 ms |
| Memory at rest (RSS) | 19.5 MB | 10.2 MB | 3.3 MB |
| CPU at rest | about 0.3% of a core | about 0.2% | about 0.1% |
| `PreToolUse` hook, median / 95th | 4.9 / 5.7 ms | 3.2 / 4.4 ms | 1.6 / 2.1 ms |
| `SessionStart` hook, median / 95th | 10.3 / 12.5 ms | 3.9 / 4.7 ms | 2.2 / 2.6 ms |
| Hook with service off, median / 95th | 4.1 / 5.0 ms | 2.8 / 3.9 ms | 1.4 / 1.8 ms |

Windows and macOS were not measured.

| What matters | Go | Rust |
| --- | --- | --- |
| Socket, pipe and pseudo-terminal on Windows, macOS, Linux | already written by us and tested | to be rewritten, ConPTY included |
| Building for six systems from one computer | yes, without a C compiler | needs a machine or tools per system |
| Daemon inside the app | no, separate process | possible; but hooks and `agentctl run` must work with the app closed too, so a separate program is needed anyway |
| Work (estimate) | replace the Agents Deck packages | the same, plus about 10,500 lines of code and 8,500 of tests to convert |
| Risk | low: the tested logic stays the same | high: permissions, sending and session recognition all to be retested on Windows, macOS and Linux |

Other languages: C# and Node carry a heavier runtime; Zig and C++ give
nothing more than Rust here. They weren't tried.

**Recommendation: Go.** One or two milliseconds per hook and about 7 MB aren't noticeable next to Claude
Code. A good part of the old program's weight wasn't Go: it was the Agents Deck parts Nidō doesn't
use. With those removed, size and memory halved.

## How it is rewritten

Translating or renaming isn't enough: it would remain a derived work. So:

- every new part starts from the required behavior (the `/desk/v1` contract, our tests and documents,
  official documentation, formats observed with invented data);
- the original file isn't kept open while writing the replacement; for the inventory
  provenance, imports and signatures used were looked at;
- the old program may be **run** to compare results, not read;
- a test fails if the new program imports, even indirectly, an Agents Deck package.

A limit to state clearly: whoever writes has seen names, signatures and documents of the old code, and our
files already used it. It is not a "clean room" with two separate teams.

### Sources of each part

Paths inside `backend/internal/desk/`, except the last.

| New part | What it does | Where it comes from |
| --- | --- | --- |
| `home` | data folder, socket, `config.json` | paths the app and users already use, our documents |
| `secrets` | hides keys and tokens in texts | public key formats; results compared by running the old function |
| `jsondoc` | changes a settings file without touching the rest | JSON specification, our hook installation tests |
| `procs` | process list, programs without a window | documentation of Linux `/proc`, `ps`, Win32 APIs |
| `wording` | permission request texts | `/desk/v1` contract, Claude Code hook documentation (`tool_input` fields) |
| `rates` | prices and costs | official Claude pricing page of 22 December 2026; OpenAI table already ours, **not** reverified (site unreachable) |
| `claudelog`, `codexlog` | tokens, model, title and end of turn from logs | `docs/phase0/report.md`, our anonymized recordings, invented lines |
| `webio` | JSON responses and event stream | `docs/desk-protocol.md`, SSE specification |
| `service` | the service: socket, single instance, old http hooks | `docs/desk-protocol.md`, `sidecar.rs`, behavior of the old program when run |
| `cli` | commands | our `cmd/agentctl/desk*.go`, moved |
| `telegram`, `cli/telegram.go` | notices and replies on Telegram | [official bot documentation](https://core.telegram.org/bots/api), `/desk/v1` contract; the old Telegram code wasn't opened |
| `client`, `computers`, `cli/computers.go` | more computers | `/desk/v1` contract, Go standard library documentation (`crypto/tls`); the old code (`node`, `devices`, `server`) wasn't opened |
| `backend/cmd/nido/agentctl` | the program | commands used by the app and the hooks |

### Security of the new service

- It listens only on a socket of the computer, closed to other users (on Windows the protection of the
  user's folder applies). It opens a network port only after `agentctl computers share`, and answers only to
  paired computers ([security](computers.md#security)). `--network-opt-in` is accepted and does nothing.
- If the token of an old Nidō's http hooks already exists, it also listens on `127.0.0.1` only for
  those hooks, with token and `Host` and `Origin` checks. Without a token it doesn't listen.
- It calls Telegram only after pairing a chat ([security](telegram.md#security)).
- Permissions work as before: without an answer from the user, Claude Code decides.

### Stages

1. **Done.** Base packages and reading of the Claude Code and Codex logs, with their tests.
2. **Done.** `internal/desk` uses only the new packages; similar spots rewritten.
3. **Done.** New service and new program, with the boundary test (`boundary_test.go`).
4. **Partly done.** Tests on Linux and measurements (below). Tests with real Claude Code are missing.
5. **Done.** The app builds the new program. On 22 December the owner asked to finish the work
   without waiting for the Windows 11 tests, which are still to be done before trusting it.
6. **Written, to be tried with a real bot.** [Telegram](telegram.md): off until the user turns it on;
   a permission is approved only from the paired chat.
7. **Written, to be tried between two real computers.** [More computers](computers.md): off at first, paired one
   by one, authenticated and encrypted link.
8. **Done** in PR #104: panel opened from the Nidō icon.
9. **Prepared.** New repo: `scripts/repo-pulito/esporta.py` creates the copy ([how](#creating-the-new-repo)).
   Decided by the owner on 22 December: the new repo is called `nido`, private, and this one becomes
   `nido-archivio`. To be done after merging this PR and when no other work is using this repo.

## What goes into the new repo

Only what is on this list goes in. "Ours" means the file wasn't in the imported commit and
the line-by-line comparison with all imported files found no copied parts, except where written.
The comparison finds copies, not paraphrases.

| What | Provenance | Before copying it |
| --- | --- | --- |
| `backend/internal/desk/` | ours | nothing: copied alone it builds and passes the tests |
| `backend/cmd/nido/` | ours | nothing |
| `backend/go.mod` | to be written new | no external dependency; new module path |
| `desktop/`, except the rows below | ours | check the README when copying |
| `desktop/src/app.css`, `desktop/src/themes.css` | ours: the Agents Deck palette was replaced by the three themes (PR #104) | nothing |
| `desktop/src/lib/pixel/avatar.ts` | ours: pose selection is rewritten and `poses.ts` is gone (PR #111) | nothing |
| the four fonts in `desktop/` | third party, OFL license | bring the license text too |
| icons in `desktop/src-tauri/icons/` | redrawn for Nidō | nothing |
| `docs/`: PRODUCT, PLAN, VOICE-PILOT, DESIGN-RULES, CLOUD-SESSIONS, BACKEND-NOSTRO, desk-protocol, desk-backend, desk-voice-app, telegram, computers, github-claude, ram-mac-test, voice-mic-test, windows-prove, `phase0/` | ours | remove references to what doesn't go in |
| `docs/design-references/` | ours; they cite projects with MIT and Apache-2.0 licenses | `icone-prima-dopo/`: the "before" images show the old icons, they don't go in. `decepticon-vincoli.md` is a study of ours, useful but not necessary |
| `.github/workflows/`: `desktop.yml`, `desktop-release.yml`, `claude.yml`; `.github/scripts/desktop_release.py` and its test; of `docs/releasing.md` only the part about the app | ours | the tool does it |
| `.agents/` | ours | nothing |
| `README.md`, `LICENSE`, `THIRD-PARTY-LICENSES.md` | ours, since PR #104; the comparison finds no original parts | the tool removes the lines about what doesn't go in |
| `AGENTS.md`, `REPO-MAP.md`, `.gitignore`, PR template | wholly or partly Agents Deck's, or full of references to what doesn't go in | written new, in `scripts/repo-pulito/file/`. `ci.yml` isn't needed: `desktop.yml` is enough |

Everything else doesn't go in. In particular:

- `backend/` outside the two folders above, `clients/`, `firmware/`, `proto/`, `packaging/`,
  `docs/images/` and the documents about boards, phone, link and releases: they come from Agents Deck.
  Their `packaging/linux/copyright` says so too: "License: none-yet".
- `DECK.md` is Agents Deck's original README with the name changed: 337 identical lines out of 337.
- `install.sh` and `backend/internal/update/release.pub` contain the **public key with which Agents
  Deck signs its updates**. It must not be in the new repo: a program that uses it trusts
  other people's updates.

### Creating the new repo

```sh
python3 scripts/repo-pulito/esporta.py ../nido-pulito --repo iamstedes/nido
```

It copies the files on the list, changes the Go module path and puts in the newly written files. It stops with an
error if it finds an imported file, eight consecutive lines identical to one of those, a broken link or a reference to the
old program. It creates no repo and sends nothing over the network. Then, inside the folder: backend, app and
Rust tests, `git init` and a first commit without the history from here.

## What has been tested

| System | Tested | Not tested |
| --- | --- | --- |
| Linux (container) | tests of the whole backend; Rust client tests against the new program's mock; new program copied alone into another folder: builds and passes the tests; the 216 hook recordings in `testdata/` sent to the old and new service; copy for the new repo: builds and passes backend and interface tests; real app on Xvfb with XFCE and the new service, started by it: a permission from a fake hook, arriving from a second paired service, appears and is approved with a click | real Claude Code and Codex |
| Windows 11 | only compilation and static checks | everything else; the process list and single instance, which are new, should be tried first |
| macOS | only compilation and static checks | everything else |

In the comparison over the recordings the session tree, tokens, hook responses and history
were equal after every event, not counting times and identifiers. Two texts differ,
rewritten on purpose: the question to create a file and the sentence during compaction.

### Test on Windows 11

In PowerShell, with the tools of [windows-prove.md](windows-prove.md) (CMake and LLVM aren't
needed: there's no dictation here). Stop at the first step that doesn't give the expected result and copy
the error.

**A. Prepare**

| # | What you do | What you must see |
| --- | --- | --- |
| 1 | Close Nidō from its icon ("Quit") and close the Claude Code sessions | the pill disappears |
| 2 | From the repo folder: `git fetch origin`, `git switch main`, `git pull` | no error |
| 3 | `cd desktop`, then `npm ci` | no error |
| 4 | `npm run sidecar` | a line with `./cmd/nido/agentctl`. If there is `./cmd/agentctl`, it is the old one |
| 5 | `npm run tauri build -- --debug --no-bundle` | finishes without errors |
| 6 | `$a = ".\src-tauri\target\debug\agentctl.exe"; & $a help` | the first line is "agentctl: Nidō on this computer" |
| 7 | `& $a status` | "the service is not running". If it says it is running, the old service is still going |

**B. New service with Claude Code in the VS Code plugin**

| # | What you do | What you must see |
| --- | --- | --- |
| 8 | `.\src-tauri\target\debug\nido.exe`; if asked, "Use my agents" | the pill opens and reports no connection errors |
| 9 | In another PowerShell window, again from `desktop`: type `$a = …` from step 6 again, then `& $a status` | "the service is running" |
| 10 | `& $a install-hooks claude`, read the change and answer `y` | "written". Applies to all Claude Code sessions on the PC |
| 11 | Open VS Code on a test folder and have Claude do a short job | the session appears in Nidō, working and then done |
| 12 | Have it ask a permission, for example "create the file prova.txt", and approve from Nidō | Claude carries on without asking again |
| 13 | Repeat and deny from Nidō | the file isn't created |
| 14 | With two sessions open, write to one from Nidō | it arrives once, only to that one. If sending isn't possible, Nidō says so |
| 15 | Close Nidō with "Quit" and use Claude in VS Code | Claude works as always |
| 16 | Reopen Nidō as in step 8. Click the Nidō icon near the clock, then click again | the first opens the panel with the agents, the second closes it |
| 17 | Right-click the icon, "Settings", change "Theme" | the colors change right away |
| 18 | Close Nidō with "Quit" and reopen it | the open sessions come back and the theme is the chosen one |

**C. Telegram**, only if part B went well. Nidō must be open.

| # | What you do | What you must see |
| --- | --- | --- |
| 19 | `& $a telegram setup` and follow the steps | on the computer "Connected", on the phone "Connected to Nidō" |
| 20 | Have Claude ask a permission and press **Approve** on the phone within 45 seconds | Claude carries on; the message becomes "Approved" |
| 21 | Repeat and press **Deny** | Claude doesn't do it; the message becomes "Denied" |
| 22 | Have it ask a permission and don't answer | after 45 seconds "Time's up"; you answer in VS Code |
| 23 | Have a job finish and press "Read the answer" | the text of the last answer arrives |
| 24 | Reply to that message with a text | "Delivered" and the text arrives once, or the reason it wasn't sent |
| 25 | `/pause`, then another job, then `/resume` | no notice during the pause |

**D. Go back to how it was**

| # | What you do | What you must see |
| --- | --- | --- |
| 26 | If you don't want to keep Telegram: `& $a telegram off` | "Telegram is disconnected" |
| 27 | `& $a uninstall-hooks claude`, answer `y`, then close Nidō | "written" |
| 28 | Open the previous Nidō and reinstall the hooks from "Settings", "Claude Code" section | the sessions appear again |

With the results, note the Windows version, `claude --version` and the plugin version. Don't copy the bot
token.

On macOS and Linux, from `desktop/`: `npm run sidecar && npm run tauri dev`.

**E. More computers**, if you have two: follow [computers.md](computers.md). Have the
first ask a permission and approve it from the second; then `computers revoke`, and check that the sessions disappear.

## What is lost moving to the new program

The new `agentctl` only serves the desktop app. The old menu bar app, phone, boards and
web dashboard talk to the old one and don't work without it. Telegram and linked computers are new and must be
connected again with `agentctl telegram setup` and `agentctl computers`. The two
services use the same folder and the same socket, so only one runs at a time.

## What remains open

- The git history of this repo still contains the original code, as do the folders that weren't
  touched. That is why the new repo is needed.
- The old `agentctl` remains a work based on Agents Deck, even though it now uses our packages.
- This work reduces the problem; only a lawyer can say whether it solves it entirely.
