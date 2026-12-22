# Proposal · Claude Code cloud sessions in Nidō

**19 December 2026 · Proposal, not approved.** Nothing below is implemented.
The parts about Claude Code's documentation were read on 19/12/2026 on
code.claude.com. On the Mac option B gave a negative result; a cloud session linked to the Mac does
appear (see [Tests](#tests) and option F).

## The problem

On the Mac, Nidō doesn't show the Claude Code sessions that run in the cloud: those opened on
claude.ai/code, from the Claude app or with `claude --cloud`. For someone who splits work between local
sessions and cloud sessions, the pill gives an incomplete picture: a cloud session can be waiting for
an answer without Nidō saying so.

## What Nidō sees today (read in the code)

Nidō finds a Claude Code session in three ways, all local:

| Source | Where | What it needs |
| --- | --- | --- |
| Claude Code hooks | `backend/internal/desk/tree.go`, `hookchain.go` | a `claude` process on the machine sending events to the daemon on loopback |
| Open session files | `backend/internal/desk/inbox/inbox.go` (`scan`) | `<config>/sessions/<pid>.json`, with the process alive and the user's message socket |
| `claude agents --json` | `backend/internal/claude/live.go` (`ActiveSessions`) | the local CLI; Nidō reads only the `interactive` and `background` entries that have a `sessionId` and a folder |

A cloud session runs in a container on Anthropic's servers. On the Mac it has no process,
no file in `sessions/`, no socket, and its hooks run in the container. So none of the
three sources sees it. `docs/roadmap.md` already records this limit.

## What Claude Code offers (from the documentation, to verify)

- **Listing.** No documented public command or API lists cloud sessions with their
  status. The picker of `claude --teleport` (without an id) and of `/teleport` shows them, but only
  interactively. The documentation doesn't say whether `claude agents --json` includes cloud
  sessions.
- **Teleport.** `claude --teleport` resumes a cloud session in the local terminal, as a
  copy: further work stays local. It needs the same checkout of the repository, a clean
  git state, the session's branch already pushed and the claude.ai login (not an API key).
- **Sending.** `claude -p --cloud <session-id> "…"` queues a message in an existing cloud
  session (`--remote` is a deprecated alias).
- **Hooks in the cloud.** The hooks in the repository's `.claude/settings.json` run in the container,
  for single-repository sessions. Outbound network depends on the environment (none,
  limited or full) and goes through a proxy.
- **Remote Control** goes the other way: it brings a Mac session to claude.ai or
  the Claude app. It doesn't help with this problem.

## Options

### A · Teleport, no code

Whoever wants to follow a cloud session with Nidō resumes it with `claude --teleport`. From then on it is a
terminal session and Nidō sees it like the others.

- Pro: no work, no new credentials.
- Con: the session stops being cloud; the original session carries on by itself and
  Nidō doesn't see it. It's a workaround, not the solution.

### B · Read the list from the local CLI (recommended as a first step)

If a version of Claude Code exposes cloud sessions in machine-readable output
(for example new entries in `claude agents --json`), Nidō adds them as **read-only**
cards: name, folder or repository, status if any, and an "Open" action that leads to the session
in the Claude app or on claude.ai.

- Pro: the login stays with the CLI; the daemon keeps no token and opens no new connections; it follows
  the pattern already used for background sessions.
- Con: it depends on output that isn't documented today. If it's missing, the option doesn't
  exist until Claude Code adds it.

### C · Send with `claude -p --cloud` (after B)

Direct send becomes a separate capability, only for a cloud session chosen from B's
list, with its exact id:

- dictation stays as it is: editable transcript, indicated session, explicit send;
- Nidō runs `claude -p --cloud <id>` and shows "sent" only if the command ends without
  errors; an error exit keeps the draft and asks to choose the session again;
- no fallback to the foreground window or the clipboard;
- tool approvals stay out: Nidō doesn't get them from the cloud.

To verify: that the message arrives exactly once, and what happens if the session is
finished or archived.

### F · Cloud sessions linked to the Mac (first step in contract 1.9)

When a cloud session links to a folder on the Mac, the Claude app starts a
`claude --attach-serve` process there, and that process's hooks reach Nidō like those of a local
session. No new network or credentials needed. Contract 1.9 (`docs/desk-protocol.md`, "Cloud sessions") does this:

- **surface:** the daemon recognizes the `served:` id and marks the session `surface: "cloud"`.
  The app writes "cloud" next to the folder;
- **status:** the session is `working` while a command runs on the Mac. It returns to `idle` 90 s after
  the last event, if no command is in progress, and returns to `working` at the next command.
  `idle` here means "not working on this computer", not "finished";
- **capabilities:** focus, send and choice are off (`sendBlock: "cloud"`). Nidō explains that you
  can only copy the text and paste it into the Claude app or claude.ai.

- **name:** without a title, the app calls it "cloud session" (in the pill "<folder> · cloud
  session") instead of "main".

Tested with Go tests and vitest, not yet with the real daemon on the Mac. Still open:

- **real title, tokens, cost and waiting for an answer:** they aren't on the Mac (see Tests). Only
  claude.ai has them, so they only arrive with option E, which requires your login in the daemon and
  is currently rejected. Whether to reopen it is to be decided;
- **real test:** repeat with this branch's daemon on the Mac and on Windows 11. The
  `interactive` entry that `claude agents --json` shows for the same process didn't appear
  in the tree (its session file has no socket).

It only covers the sessions the person links to the Mac, not all cloud sessions.

### D · Hooks in the container that call the Mac (rejected)

The container would have to reach the Mac from outside: it needs an open port or a relay, and
the cloud proxy blocks it for hosts not on the list. It would also go against the security
model (`docs/protocol.md`): nothing on the network without TLS 1.3 and a device certificate.

### E · claude.ai API with the user's login (rejected)

It is undocumented, so it can change without notice. The daemon would have to keep or read an
account token and open connections to the Internet. Not worth it for a pilot.

## Tests

| Date | OS | Claude Code | Test | Result |
| --- | --- | --- | --- | --- |
| 19/12/2026 | macOS | 2.1.353 | `claude agents --json` with an active cloud session | **Doesn't appear.** The list has only two `interactive` entries with a local `pid`; the fields are `cwd`, `kind`, `name`, `pid`, `sessionId`, `startedAt`, `status`. |
| 19/12/2026 | macOS | 2.1.353 | `claude agents --help` | `--json` lists active "interactive and background" sessions; `--all` only adds finished background sessions. No option for cloud. |
| 19/12/2026 | macOS | 2.1.353 | Cloud session linked to a folder on the Mac (Remote Control, "use my computer") | **Nidō sees it.** The Claude app starts `claude --attach-serve cse_…` on the Mac, one process for each linked session. Its hooks reach the daemon: a node `claude:served:session_…` (the cloud session's id) appears in the tree, in state `working`, with the activity of the command the session runs on the Mac. Empty title, tokens and cost at zero. In `claude agents --json` the same process appears as `interactive`, with a local `pid` and `status` `null`. |
| 19/12/2026 | macOS | 2.1.353 | Local data of a linked cloud session: `~/.claude` and the JSON files of `~/Library/Application Support/Claude` | **No title, tokens or waiting status.** For the `--attach-serve` process there is no transcript (only `session-env` and `file-history`); the session file has a generated name (`<folder>-<n>`); none of the app's JSON files contains the cloud session id. The app's IndexedDB and Local Storage weren't opened (internal format). The global hook payload the daemon receives has no title and the transcript can't be read: empty title, tokens at zero. |
| 19/12/2026 | macOS | 2.1.353 | Project hooks (`settings.local.json`) to capture the payload | **Failed.** A cloud session can't change Claude Code's settings on the Mac. A project hook must be accepted with `claude apply-project-settings`, and takes effect only after relinking the folder. It runs in a sandbox that can't write to `/tmp` or the project folder, and its output doesn't return to the session. For cloud sessions only `PreToolUse` runs, not `PostToolUse`. |

With this version option B isn't viable for cloud sessions that aren't linked
to the Mac. Those linked to a folder on the Mac already arrive, through hooks (option F).
Not tested: teleport, sending with `--cloud`, Windows. Not verified: whether the status goes back to
`idle` at the end of a turn, whether commands the session runs in the container also arrive, and why
the session id has the `served:` prefix (it seems to come from the hook payload: Nidō's
code doesn't add it).

## Proposal

1. **Check on the Mac (S).** With two active cloud sessions, one working and one idle:
   - save the output of `claude agents --json` (without real data in the repository) and see whether
     they appear, with which `kind` and which fields;
   - try `claude --teleport` on one of the two;
   - try `claude -p --cloud <id> "test message"` and see whether it arrives exactly once.
   Note the Claude Code version. Repeat on Windows 11.
2. **If they appear: read-only cloud cards (M).** Contract and code in the same change,
   with a single owner: a field that distinguishes `local` from `cloud` in
   `backend/internal/desk/api/`, `desktop/contract/` and `docs/desk-protocol.md`, the mock in
   `agentctl desk-mock` and the UI. In the pill a cloud session has its own mark and doesn't
   promise actions it doesn't have (terminal focus, approvals, reading the answer).
3. **Then: sending with `--cloud` (M),** as in C, with the tests of the Verification section of
   `AGENTS.md`: two candidate sessions, a change of foreground window, a single arrival.
4. **If they don't appear (the case with 2.1.353):** document teleport (A) in the user guide and reopen the
   question when Claude Code exposes a readable list.

## Questions for you

- Do cloud sessions matter for the company pilot, or is after 0.4 enough?
- Are you OK with a read-only card with "Open", without sending, as a first step?
- Is sending with `claude -p --cloud` acceptable as a separate capability, or do you want it only after a
  test on the Mac and on Windows?
