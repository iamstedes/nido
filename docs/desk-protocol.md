# Nidō — the `/desk/v1` protocol

The contract between the daemon (`agentctl`) and the desktop app: what it serves and what it accepts. It is versioned
(`apiVersion` **1.16**) and lives in three places that must change together, **in a single PR to
`main`, with a single owner**:

- `backend/internal/desk/api/api.go`: the Go types;
- `desktop/contract/desk-api.ts`: the same types in TypeScript;
- this document. The examples marked `<!-- example: … -->` are checked by a test
  (`backend/internal/desk/api/contract_test.go`), which also checks that the Go and TypeScript fields
  match.

Upstream's `/v1` API doesn't change: everything the fork adds lives here.

**Versions.** The minor goes up when fields, endpoints or values are added; the major when something
changes or disappears. Clients **ignore the fields they don't know**, so a newer daemon doesn't
break an older app. New in 1.1: `Session.tracking` and `Session.capabilities`,
`GET /desk/v1/nodes/{nodeId}/answer`, `tool` and `costExact` in `JournalEvent`, the hook status
`outdated`, and `fallback: clipboard`, which now means only "copied" (§5). New in 1.2: the `kind`
`attention_cleared` in `JournalEvent`. New in 1.3: `Tree.pendingRuns` (sessions started with
`agentctl run` that no hook has spoken for yet) and `POST /desk/v1/runs`, with which `agentctl run`
announces itself (§4, "Session started but silent"). New in 1.4: `Server.agents`, which tools (Claude Code,
Codex) the daemon finds on the computer before any session exists (§4, "Agents found"). New in 1.5:
`GET /desk/v1/history`, the journal events the daemon keeps in memory, filterable (§4, "Event history"). New in 1.6: `POST /desk/v1/nodes/{nodeId}/choice`, to pick a question's option
with a single key, and `capabilities.choose` (§4, "Answering a question"). New in 1.7:
`capabilities.sendBlock`, why you can't send to a session, and `server.agentctl`, the path of the
daemon that the app puts in the commands it shows (§5, "Direct send"). New in 1.8: sending to a
hand-opened Claude Code session, through its message inbox (`capabilities.sendVia: "inbox"`,
§5, "Sending to the session's inbox"), `sendBlock: "bypass"`, `fallback: "check"` and already open
sessions in the tree (`tracking: "seen"`). New in 1.9: `surface: "cloud"`, a Claude Code cloud
session linked to a folder of this computer, and `sendBlock: "cloud"` (§4, "Cloud sessions"). New in
1.10: a question can also be answered in your own words (`ChoiceRequest.text`,
`capabilities.chooseText`), and the daemon presses nothing if the session log says the question is closed
(§5, "Answering a question"). New in 1.11: the Claude Code version, of each session
(`Session.agentVersion`, `Session.versionTested`) and installed (`AgentInfo.version`, `AgentInfo.versionTested`), and
the list of tested versions (`Server.claudeTested`): all optional fields (§4, "Claude Code version"). New
in 1.12: `surface: "editor"`, the Claude Code plugin in VS Code or a derived editor (§4, "Editor
plugin"). New in 1.13: `Node.repeat`, optional, a hint that an agent keeps repeating the same command
that keeps failing (§4, "Spinning its wheels"). New in 1.14: `PermissionRequest.change`, optional, the lines a file
tool would add and remove (§4, "What a permission would change"). New in 1.15: `GET /desk/v1/diagnosis`, what is
wrong with the tools and the hooks (§5, "Diagnosis in the app"). New in 1.16: a closed session keeps the error it
ended with, in its parent's `attention`, until `POST /desk/v1/nodes/{nodeId}/seen` says it was read (§4, "Closed
after an error").

For development there's a mock daemon that follows this contract: `agentctl desk-mock` (§6).

## 1. Transport and security

| | |
|---|---|
| App ↔ daemon | HTTP/1.1 on the daemon's **unix socket** (Windows 10 1803+ supports them). No network port, no cookie: trusting the socket is trusting the user, as for upstream's menu bar app |
| Claude hook → daemon | `agentctl hook claude` (`command` hook with `args`, no shell) → `POST /desk/v1/hooks/claude` on the unix socket. If the daemon is off it exits with 0 without writing anything: Claude carries on by itself |
| Claude http hooks (earlier versions) | `POST /desk/v1/hooks/claude` on the **loopback** listener (`127.0.0.1`), with the token in the `X-Desk-Token` header. Nidō no longer installs them, but the ones already written keep working until you move to the new ones. Only the right host and an absent `Origin`, or one equal to the host, are accepted, as for upstream's `/mcp` |
| Codex hook → daemon | `agentctl hook codex` (`command` hook) → `POST /desk/v1/hooks/codex` on the unix socket |
| Internal header of `command` hooks | `agentctl hook` sends `X-Desk-Hook-Chain` (the processes above the hook, read while the hook is still running: PID and name, from the parent up) with `SessionStart` (for Codex also with `UserPromptSubmit`), to find the session's process. It is between `agentctl` and the daemon: accepted **only on the unix socket**, never on the http loopback; the app doesn't use it |
| `X-Desk-Run` | the `agentctl run` run id, sent by the `SessionStart` hook; accepted only on the unix socket. The daemon → run channel is private (`<data dir>/runs/<id>.sock`, 0600) and is not part of /desk/v1 |
| Never | on the network listener (`:7352` in the fork) |

**The network stays closed.** The app starts the daemon with `agentctl serve --network-opt-in`: the network
listener opens only if `config.json` contains `deviceAddr` or there is already a paired and approved
device or computer (a USB board that isn't approved doesn't count). Without that, only the unix socket and the loopback remain, and on Windows
the firewall asks nothing about the daemon. To pair the first device: write
`"deviceAddr": ":7352"` in `config.json` and restart the app. `agentctl serve` started by hand doesn't change.
The app also passes `--stop-with-stdin`, to `desk-mock` too: the service stops when its standard input closes, that is
when the app ends, however it ends.
`agentctl doctor` and the web dashboard's "Network" switch read only `config.json`: without
`deviceAddr` they can show the network as on even though this daemon isn't listening.

**Where the socket is.** `agentctl serve` listens on `<data dir>/agentd.sock`: on macOS and
Linux `~/.local/share/nido`, on Windows `%LOCALAPPDATA%\nido`,
or `$AGENTSTERM_HOME` if set. If the path is longer than 100 bytes, the socket goes in a
shorter folder of the user's own: on Linux `/run/user/<uid>`, where the system makes one, otherwise the
temporary folder. The sockets of `agentctl run` follow the same rule. On macOS and Linux the app, `agentctl` and the hooks connect only to a socket
that belongs to the same user. The app doesn't rebuild the path by itself: it asks `agentctl desk-socket`,
which prints the exact path with the same rules (and the same `AGENTSTERM_HOME`) that
`serve` will use.

Errors are `{"error": "message"}` with a 4xx/5xx status, as in `/v1`.

## 2. Endpoints

| Method | Path | Body | Response |
|---|---|---|---|
| GET | `/desk/v1/tree` | — | `200` `Tree` |
| GET | `/desk/v1/events` | — | SSE (§3) |
| POST | `/desk/v1/permissions/{id}` | `Decision` | `204`; `400` invalid decision; `404` unknown; `409` no longer open (already decided, expired or answered in the app) |
| POST | `/desk/v1/runs` | `RunAnnounce` | `204`; `400` invalid id, folder or program. Unix socket only: `agentctl run` sends it when it starts, never the app. Since 1.3 |
| POST | `/desk/v1/nodes/{nodeId}/focus-target` | — | `200` `FocusTarget`: the app does the focusing (§5) |
| POST | `/desk/v1/nodes/{nodeId}/seen` | — | `204`: the person read the node's error; `404` unknown node. Unix socket only. Since 1.16 |
| POST | `/desk/v1/nodes/{nodeId}/text` | `TextRequest` | `200` `TextResult`; `400` empty text or over 4000 bytes |
| POST | `/desk/v1/nodes/{nodeId}/choice` | `ChoiceRequest` | `200` `ChoiceResult` (`sent`, or `not_sent` with the reason); `400` neither an option from 1 to 9 nor a text of 1–4000 bytes, or both; `404` unknown node. Unix socket only. Since 1.6 |
| GET | `/desk/v1/nodes/{nodeId}/answer` | — | `200` `Answer` (§5); `404` unknown node. Since 1.1 |
| GET | `/desk/v1/history` | `?since=&until=&kind=&session=&node=&q=&limit=` | `200` `History` (§4); `400` invalid parameter. Since 1.5 |
| GET | `/desk/v1/diagnosis` | — | `200` `Diagnosis` (§5); it may take a few seconds, because it asks `claude --version`. Unix socket only, never for paired computers. Since 1.15 |
| GET | `/hooks/v1/status` | — | `200` `{"claude": "...", "codex": "..."}` |
| POST | `/hooks/v1/install`, `/hooks/v1/uninstall` | `{"tool": "claude"\|"codex", "dryRun": bool}` | like `agentctl install-hooks`: **the app always asks for confirmation** before calling them without `dryRun`. Response `200` `Change` (`tool`, `file`, `changed`, `written`, `backup`, `diff`, `note`; type `HooksChange` in the app's `transport.ts`: it is not among the types of the `api` package). In `diff` the value of the hook token (`X-Desk-Token`) is replaced with `…`, also in `agentctl`'s printout. Unix socket only, not on the loopback |

Node ids contain `/` (`<session>/<agent_id>`) and go in the path as they are:
the action is always the **last** segment.

## 3. Events (`GET /desk/v1/events`)

`text/event-stream`. On connection a `tree` event arrives right away. If the client sends
`Last-Event-ID: <seq>`, the `journal` events after that `seq` that the daemon still has follow
(it keeps 500). Then:

| Event | `id` | `data` | When |
|---|---|---|---|
| `tree` | — | full `Tree` | after every change, at most every ~150 ms (no deltas) |
| `journal` | `seq` | `JournalEvent` | right away, one per fact |
| `permission` | — | `PermissionRequest` | when a request opens and when it closes |

Plus a `: ping` comment every 15 s. The client reconnects with a backoff from 1 to 10 s and considers
a connection dead if it gets no bytes for over 40 s, as for `/v1`.

**Rule for the app:** the state to show comes **only** from `tree`; `journal` and `permission` are
for voice, notifications and animations. State is not rebuilt from events.

## 4. Types

### Tree, Session, Node

<!-- example: Tree -->
```json
{
  "server": { "version": "0.3.0", "apiVersion": "1.16", "claudeTested": "2.1.346, 2.1.352, 2.1.353", "time": "2026-12-10T14:34:36Z", "agentctl": "/usr/local/bin/agentctl",
              "hooksClaude": "installed", "hooksCodex": "untrusted",
              "agents": [ { "harness": "claude", "found": true, "version": "2.1.353", "versionTested": "yes" }, { "harness": "codex", "found": false } ] },
  "sessions": [
    {
      "key": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10",
      "harness": "claude", "surface": "desktop",
      "cwd": "/home/user/dev/checkout-api", "folder": "checkout-api",
      "title": "Fix refresh token race", "rootId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10",
      "startedAt": "2026-12-10T14:34:24Z", "lastActive": "2026-12-10T14:34:36Z",
      "costUsd": 0.149276, "tokens": { "input": 134, "output": 1590, "cacheRead": 67200, "cacheWrite": 20700 },
      "tracking": "hooks",
      "capabilities": { "status": true, "answer": true, "focus": true, "copy": true, "send": false, "sendBlock": "not_run" },
      "nodes": [
        {
          "id": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "parentId": "",
          "sessionKey": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "depth": 0,
          "agentType": "main", "role": "main",
          "title": "fix the refresh token race in session.ts",
          "state": "working", "stateSince": "2026-12-10T14:34:24Z",
          "activity": { "tool": "Task", "detail": "subagents at work" }, "attention": null,
          "model": "claude-opus-5-5",
          "tokens": { "input": 76, "output": 960, "cacheRead": 40800, "cacheWrite": 10800 },
          "costUsd": 0.081664, "costExact": true,
          "startedAt": "2026-12-10T14:34:24Z", "endedAt": null, "activeMs": 0
        },
        {
          "id": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10/b72d0c5a91e3f6a28",
          "parentId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10",
          "sessionKey": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "depth": 1,
          "agentType": "general-purpose", "role": "coder",
          "title": "write the regression test for the refresh token",
          "state": "needs_attention", "stateSince": "2026-12-10T14:34:35Z",
          "activity": null,
          "attention": { "kind": "permission", "title": "run this command?",
                         "detail": "npm test -- src/auth/session.test.ts",
                         "context": "bash · ~/dev/checkout-api", "requestId": "pr_e376a4e6b72a" },
          "model": "claude-opus-5-5",
          "tokens": { "input": 58, "output": 630, "cacheRead": 26400, "cacheWrite": 9900 },
          "costUsd": 0.067612, "costExact": true,
          "startedAt": "2026-12-10T14:34:28Z", "endedAt": null, "activeMs": 7000
        }
      ]
    }
  ],
  "permissions": [
    {
      "id": "pr_e376a4e6b72a",
      "nodeId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10/b72d0c5a91e3f6a28",
      "sessionKey": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "harness": "claude",
      "tool": "Bash", "title": "run this command?",
      "detail": "npm test -- src/auth/session.test.ts", "context": "bash · ~/dev/checkout-api",
      "createdAt": "2026-12-10T14:34:35Z", "expiresAt": "2026-12-10T14:35:20Z", "state": "open"
    }
  ],
  "journalSeq": 4,
  "pendingRuns": [
    { "id": "0123456789abcdef", "program": "claude", "cwd": "/home/user/dev/new-folder",
      "folder": "new-folder", "since": "2026-12-10T14:34:30Z" }
  ]
}
```

Rules:

- **Order:** sessions from the most recent; nodes with the parent first, then subagents in start
  order, each subagent nested right after its own parent (`depth` for indentation).
- **States** (`state`):

  | State | Parent | Subagent |
  |---|---|---|
  | `working` | it is working on a turn, or its turn is over but it has subagents at work | between `SubagentStart` and `SubagentStop` |
  | `needs_attention` | permission, question, free input or error (`attention` says which) | same, if the request comes from it |
  | `completed` | turn over, no active subagent, not looked at yet | after `SubagentStop`; stays visible a few minutes |
  | `idle` | waiting for a new prompt, already looked at | archived |

- **Timers:** with `endedAt` at `null` the app shows `server.time − startedAt`, advancing with its own
  clock between one `tree` and the next; with `endedAt` set it shows the final duration.
- **Costs:** a node's `costUsd` is its own only; the session's includes all subagents. With
  `costExact: false` the model's price is unknown: show "≥".
- **Where the state comes from** (`tracking`, 1.1): `hooks` if the session's hooks arrive;
  `seen` (1.8) if the daemon found it among the sessions Claude Code has open
  (`<Claude config>/sessions/`, undocumented format) and no hook has reported it yet: for
  example a session opened before Nidō and left idle. Of a `seen` session we know whether it is working or
  idle, folder, surface, process and, from the transcript, title, tokens and permission mode;
  **approvals, questions and subagents don't arrive** until a hook speaks, which brings it to `hooks`.
  It disappears when closed. `claude -p` and sessions started by a program don't appear. Codex: no.
  Open and reachable are two different things: on Windows the session appears (live process, born before
  the session started, because Windows reuses pids) but has no inbox the deck knows how to use,
  so `send` is `false`. On macOS and Linux the inbox socket is still needed even to appear.
- **Capabilities** (`capabilities`, 1.1): what the deck can really do with the session **now**.
  They are kept separate on purpose: copying or bringing to the front is not sending
  (`docs/VOICE-PILOT.md`).

  | Field | `true` means |
  |---|---|
  | `status` | the state is kept up to date by hooks |
  | `answer` | `GET …/answer` can return a final answer |
  | `focus` | the daemon knows the process: the app can try to bring it to the front |
  | `copy` | the app can copy a draft for this session (always `true`) |
  | `send` | `POST …/text` delivers the text to **this** session and answers `sent`. With `false` it answers `fallback`. In the real daemon it is `true` for a session started with `agentctl run`, or a Claude Code session with its message inbox (macOS and Linux), still open and with no approval or question pending; for subagents it is always `false` (you send to the main agent) |
  | `sendVia` | (1.8) how the text arrives when `send` is `true`: absent, in the `agentctl run` terminal; `inbox`, in the session's inbox (§5) |
  | `sendBlock` | (1.7) why `send` is `false`; absent when it is `true`: `not_run` (no `agentctl run` terminal holds it and there is no inbox: for example Windows or Codex), `bypass` (1.8: it skips permission prompts, Claude Code would hold the message back), `two_runs` (two hold it), `connecting` (a terminal is connecting), `restarted` (the daemon restarted and the session hasn't had a turn yet), `waiting` (approval or question pending), `ended`, `cloud` (1.9: cloud session, the deck has no way to write to it) |
  | `choose` | a question with options is pending and `POST …/choice` can press an option in **this** session (1.6): session started with `agentctl run`, a single terminal, the question is the only thing pending and no tool approval is open |
  | `chooseText` | (1.10) …and it can also write the person's answer in that dialog's free field ("Type something else"): Claude Code only, under the conditions of `choose` and with options without previews; absent when `false` |

- **Editor plugin** (`surface: "editor"`, 1.12): the transcript has `entrypoint: "claude-vscode"`, both in VS
  Code and in a derived editor (seen in RSCode on Windows 11, not in VS Code). The plugin starts Claude by itself: there is
  no terminal to close and reopen with `agentctl run`. Without an inbox (for example on Windows) `send` is
  `false` with `sendBlock: "not_run"`: the app says the text can only be copied and shows no commands. Until the
  transcript has been read the session can show as `cli`, from the process chain.
- **Cloud sessions** (`surface: "cloud"`, 1.9): a Claude Code session running in the cloud that the
  person linked to a folder of this computer. The Claude app starts
  `claude --attach-serve` here to run its commands, and that process's hooks reach the daemon with a
  `session_id` that begins with `served:` (seen with Claude Code 2.1.353 on macOS; undocumented), hence
  the key `claude:served:session_…`. These hooks report **only the commands run on this computer**:
  no end of turn, questions, approvals given in the cloud or subagents. So the daemon sets it
  `idle` after 90 s without events when it has no more commands in progress (it counts them by `tool_use_id`, even if they
  overlap; after 30 minutes without events even with a command left open), and puts it back to `working` at the
  next command:
  `idle` means "not working on this computer", not "finished". Title, tokens and cost stay
  empty. `capabilities`: `focus`, `send` and `choose` are `false`, with `sendBlock: "cloud"`. Cloud
  sessions not linked to this computer don't appear.
- **When a session appears**: at the first hook that arrives. In the CLI it is `SessionStart` (`command`
  hook), so the session is there even before the first prompt, with `surface: unknown`. In the
  Claude desktop app, on Windows 11, it appears only at the first prompt (on macOS to be confirmed): the app must not
  expect to see a desktop app session before the user writes.
- **Closed session** (`ended`): `true` after `SessionEnd`, or, for a Claude session followed by its
  hooks, once its process is gone: a killed Claude runs no `SessionEnd` (journal `session_ended` in
  both cases, once). A later prompt, tool call or permission request reopens it. The session
  stays in the tree for `endedKeepSeconds` (daemon config, default 600 s) so the app can
  show it as closed, then disappears from the tree. Its nodes are no longer `working` nor
  `needs_attention`; `capabilities.status` and `capabilities.focus` are `false`. The app must not
  offer it as a recipient for text.
- **Closed after an error** (1.16). When a session closes on an error nobody has seen, the `attention` of its parent
  stays, with `kind: "error"`. This is the only case of `attention` without `needs_attention`: the session is `ended`,
  its nodes are `completed` or `idle`, nothing can be answered or sent, and the app must not count it among those
  waiting. The error is read when the app sends `seen`, or `focus-target`; from then the session stays
  `endedKeepSeconds` more, like one that has just ended.
  - Nothing stays if the turn after the error went on, if the error was read while the session was open, or if the
    session was closed from its own prompt (`SessionEnd` with reason `prompt_input_exit`, `clear` or `logout`): the
    error was on that screen. A process that just disappears is closed with no reason, unless an error came before.
  - At most **5** unread ones: a newer one drops the oldest from the tree. Each stays at most `quietDropHours` (default
    24 h) after the session's last event. They are in memory only and don't survive a restart of the daemon.
  - Claude Code runs `SessionEnd` without waiting for the `StopFailure` hook: an error that arrives up to 5 s after
    the end still counts. If Claude Code kills the hook on its way out, the daemon never learns of the error.
  - The journal has the error as before (`needs_you`, `reason: "error"`), read or not.
  - A paired computer sees the reason but has no `seen` (`404`): there the app remembers what was read until it
    restarts. An older app shows the session as closed, without the reason and without a way to read it: the row stays
    until the limits above.
- **Hook status** (`hooksClaude`, `hooksCodex`): describes **only the global hooks**
  (`~/.claude/settings.json`, `~/.codex/hooks.json`); project hooks are not read, so
  with only project hooks the status is `missing` or `partial`. Values: `installed`; `missing`; `partial` (only
  some of the events); `outdated` (the http hooks of an earlier version, or another path
  of `agentctl`: `install-hooks` must be run again, 1.1); for Codex only `untrusted` (installed but not
  yet approved in Codex).
- **Roles** (`role`) for the avatar: `main`, `explore`, `coder`, `reviewer`, `planner`, `generic`. The
  `agentType → role` map lives in the daemon and is configurable.

### Spinning its wheels (`Node.repeat`, 1.13)

The same tool, with the same input, failed at least **3 times in a row** in the same node (parent or
subagent). It is a **hint**, not an error and not a request: `state`, `attention` and journal don't change, and the app
doesn't notify or open anything. The field is absent when there is nothing to say and in daemons older than 1.13.

<!-- example: Repeat -->
```json
{ "tool": "Bash", "failures": 4 }
```

`failures` counts failures, not attempts in progress. The threshold is in a single constant (`RepeatThreshold`,
`backend/internal/desk/repeat.go`).

A Bash command that exits with a non-zero code arrives as `PostToolUseFailure`, with `tool_input` and `error:
"Exit code 1…"` (recorded with Claude Code 2.1.346 on macOS, `testdata/`). The rules:

| Event in the node | Streak |
|---|---|
| `PostToolUseFailure`, same tool and same input | +1 |
| `PostToolUseFailure` of another call | restarts from 1 with that one |
| `PostToolUse` of the same call | reset |
| `PostToolUse` of a tool that may have changed something: file edit, **another command**, subagent, answer to a question, MCP tool | reset |
| `PostToolUse` of a tool that only reads or takes notes (`Read`, `Grep`, `Glob`, `WebFetch`, `TodoWrite`…) | unchanged |
| `is_interrupt: true` (the person stopped it), Claude app tools (`mcp__ccd_…`) | unchanged |
| new user prompt (parent only), end of turn, end of session | reset |

- **"Same input"**: the same fields with the same values, in any order. For Bash and PowerShell
  `description` doesn't count, since the model rewrites it every time.
- **Privacy**: of the command the daemon keeps only a hash, in memory. Nothing on disk, and the contract carries only the
  tool name and the number.
- **Limits**: better to miss a loop than to call normal work that. A loop where the agent
  changes command every time, runs another one successfully between attempts, or hides the error
  (`npm test || true`) isn't seen. Edits made by another node or by hand in the editor don't reset the streak. Codex has no
  failure event: for it the field never arrives.

### Agents found (`server.agents`, 1.4)

Even before a session, the app must be able to say what it can do with Claude Code and with Codex: it needs to know
whether they are there. `server.agents` is a list of two entries, always in this order (`claude`, `codex`), each with
`found`.

- `found: true`: the command (`claude`, `codex`) is in the daemon's `PATH` or in a folder where it usually
  ends up (`~/.local/bin`, `~/.claude/local`, `~/.npm-global/bin`, `~/.bun/bin`, `~/.volta/bin`,
  `/opt/homebrew/bin`, `/usr/local/bin`; on Windows also `%APPDATA%\npm`). It must be a file, not a
  folder.
- `found: false` means **"not found there"**, not "not installed": a tool in an unusual place
  isn't seen, and a daemon started by an app (the Dock, the Start menu) often has a shorter `PATH` than a
  terminal. The app words it that way and never says "not installed".
- To know whether it is there, the daemon only checks whether the file exists. (Since 1.11 it runs `claude --version`, once,
  for the version: see below.) The answer
  is kept for 10 seconds and the daemon rechecks it by itself: if it changes (a tool installed while the app is
  open) the tree is sent again, without reconnecting.
- The same list of folders applies to `agentctl run` (package `internal/desk/agentpath`): what the
  daemon calls "found" is what `agentctl run` can start, even if the window's `PATH` is short.
- A daemon older than 1.4 doesn't send `agents`: the app treats it as "don't know".

### Claude Code version (1.11)

Nidō depends on **undocumented** parts of Claude Code (`claude agents --json`, the list of open
sessions, the inbox, the transcript format, the terminal menus), and Claude Code changes version often.
The daemon says which version it sees and whether it is among the **tested** ones, so the app can warn that a problem
may come from there. All fields are optional and only for Claude Code: Codex leaves them empty.

| Field | What it is |
| --- | --- |
| `Session.agentVersion` | The version read from the `version` field of the session's transcript lines (undocumented). More reliable than the `claude` in the `PATH`: the desktop app and the VS Code plugin use their own binary. Absent if the transcript doesn't say or can't be read. |
| `Session.versionTested` | `"yes"` or `"no"`; absent if the version is unknown. |
| `AgentInfo.version` | What `claude --version` answers (`harness: "claude"` only, only if found). The daemon asks once, with a 3-second limit, when it finds the tool (at startup or when it appears), not on every request. Absent if it doesn't answer. |
| `AgentInfo.versionTested` | As above. |
| `Server.claudeTested` | The tested versions, to show: the list ("2.1.346, 2.1.352, 2.1.353") or, if long, "first–last". |

Rule: a version is **tested** if it is in the daemon's list (`backend/internal/desk/claudeversions.go`),
which contains only versions with a real test written down in [PRODUCT.md](PRODUCT.md) or in the
[desktop log](../desktop/README.md). A version older than the minimum tested or newer than the
maximum is "untested"; the comparison is semantic (major.minor.patch), not of strings. No online check.
A daemon older than 1.11 doesn't send these fields: the app shows nothing.

### Event history (`GET /desk/v1/history`, 1.5)

The journal events (`JournalEvent`, above) that the daemon still has, filtered: to search "who asked
me for a permission at 2 pm" without scrolling the list. **It lives only in memory**: the daemon writes
no history file (decision D-A, `docs/PLAN.md` §10), so "today" means **"since the
daemon has been on"** and a restart clears it. The daemon keeps the last 500 events: with many events the
oldest drop out.

Parameters (all optional, ANDed):

| Parameter | Value |
|---|---|
| `since`, `until` | RFC 3339 time; `since` inclusive, `until` exclusive |
| `kind` | one or more journal `kind`s, comma-separated (`needs_you,task_done`) |
| `session`, `node` | session key, node id |
| `q` | free text, case-insensitive, searched in the event's `kind`, title, detail, folder, agent type, role, reason and tool. At most 200 bytes |
| `limit` | from 1 to 500, 100 if missing; with more results the **most recent** remain |

Response (`History`):

<!-- example: History -->
```json
{
  "events": [
    { "seq": 41, "at": "2026-12-10T14:34:41Z", "kind": "needs_you", "nodeId": "claude:3f1c/b72d",
      "sessionKey": "claude:3f1c", "harness": "claude", "folder": "checkout-api",
      "agentType": "general-purpose", "role": "coder", "title": "write the test",
      "reason": "permission", "detail": "npm test", "requestId": "pr_01", "tool": "Bash" }
  ],
  "total": 1,
  "startedAt": "2026-12-10T14:30:02Z",
  "firstSeq": 1,
  "complete": true
}
```

- `events`: oldest first; empty (`[]`), never absent.
- `total`: how many events match, before `limit`.
- `startedAt`: when the daemon started. **The app writes it** next to the history ("since 14:30").
- `firstSeq`: the `seq` of the oldest event still in memory; `0` if there are none.
- `complete`: `false` if older events have dropped out of memory. With `complete: true` the history
  is whole, from the daemon's start; with `false` it is only the latest part and the app must say so.
- A daemon older than 1.5 answers `404`: the app treats the history as "unavailable".
- An unknown `kind`, an invalid time or a non-numeric `limit` give `400`.

### Session started but silent (`pendingRuns`, 1.3)

The first time Claude Code is opened in a new folder, Claude asks for theme and trust **before** it
can run a hook: the daemon knows nothing about the session and, without something else, the pill would stay
silent. That is why `agentctl run` announces itself: as soon as the program has started it sends
`POST /desk/v1/runs` on the unix socket and the daemon puts it in `pendingRuns`.

<!-- example: RunAnnounce -->
```json
{ "run": "0123456789abcdef", "program": "claude", "cwd": "/home/user/dev/new-folder" }
```

- A `PendingRun` (`id`, `program`, `cwd`, `folder`, `since`) **leaves** the list at the first
  `SessionStart` of that run, or when the run ends (even if the person answers "No,
  exit"). The `SessionEnd` of a session that had already started doesn't put it back.
- `program` is just the file name (`claude`, `codex`), without path; `cwd` is absolute.
- The daemon **does not** look at the program's screen and doesn't know what it is waiting for: it only says that the run
  exists and hasn't spoken yet. It may be the question about theme and trust, a slow start or hooks
  not installed.
- **How long to wait is up to the app:** the window between start and first hook is normally one or two
  seconds, so the app shows the notice only if `server.time − since` exceeds a threshold (8 s in the
  first version; see `desktop/src/lib/desk/derive.ts`). The text says the program hasn't
  answered yet and to look at the terminal, not that it is asking for trust.
- A daemon older than 1.3 doesn't send `pendingRuns`: the app treats it as an empty list.
- If the daemon isn't there when the run starts, the announcement is silently lost: the run works as
  always and will appear at the first session. The announcement never delays startup.

### PermissionRequest and Decision

A request is `open` until a `Decision` arrives or `expiresAt` passes (default 45 s, D5). On
expiry the daemon doesn't answer the hook and the app decides with its window (`expired`). If
the agent proceeds earlier, because the user answered in the app, it becomes `answered_elsewhere`.

<!-- example: Decision -->
```json
{ "decision": "deny", "message": "Don't run the tests now", "by": "voice" }
```

### What a permission would change (`PermissionRequest.change`, 1.14)

For `Edit`, `Write` and `NotebookEdit` (not a cell's deletion) the request carries the change, to read before deciding.
`detail` stays the file's path.

| `kind` | `lines` |
|---|---|
| `edit`, `edit_all` | the passage replaced, once or everywhere in the file; `added` and `removed` count one replacement |
| `create` | the content of a file that isn't there yet |
| `overwrite` | the new content compared with the file on disk |
| `write` | only the new content: the file couldn't be compared (over 1 MB, not UTF-8 text, a relative or network path, not readable) |
| `cell` | only the notebook cell's new content: its old one isn't in the call |

- `op` is `same`, `add`, `remove` or `gap` (unchanged lines left out). Two unchanged lines are kept around each change.
- At most 200 lines, 12,000 characters, 400 per line. `hidden` counts the changed lines left out or cut: the app says so.
- Secrets are hidden as in `detail`; characters that reorder or hide text are written as `<U+202E>`. Line ends aren't compared.
- The daemon reads the file only when the request arrives: it says what would change then.
- It isn't in the journal, in the history or in Telegram's messages. A paired computer that sees the request sees it too.
- Absent for the other tools, for Codex (its patch is in `detail`) and in daemons older than 1.14: the app shows the path only.

<!-- example: Change -->
```json
{
  "kind": "edit", "added": 1, "removed": 1,
  "lines": [
    { "op": "same", "text": "for (const item of items) {" },
    { "op": "remove", "text": "  sum += item.price;" },
    { "op": "add", "text": "  sum += item.price * item.quantity;" },
    { "op": "same", "text": "}" }
  ]
}
```

### JournalEvent

The events to announce. The daemon deduplicates them: a single `needs_you` per request, even if several
hooks report it.

| `kind` | When | Extra fields |
|---|---|---|
| `subagent_started` | `SubagentStart` | — |
| `subagent_done` | `SubagentStop` | `durationMs`, `costUsd` (of the subagent), `costExact` |
| `needs_you` | permission, question, input or error | `reason`, `detail`, `requestId` (if the deck can answer), `tool` (for a permission: the tool asking for it) |
| `permission_closed` | request decided, expired or answered elsewhere | `reason` = the new state, `requestId`: **drop the announcements still queued for that request** |
| `attention_cleared` (1.2) | the node no longer needs you for the reason announced by a `needs_you` **without** `requestId` (a question or permission you answered in the tool, an input given): it arrives with the next `PostToolUse` or `PreToolUse`, `UserPromptSubmit`, `Stop`, `SubagentStop` or `SessionEnd` | `reason` = the closed reason (`question`, `permission` or `input`, never `error`): **drop the `needs_you` announcements still queued for that node with that `reason`**. Requests with `requestId` always close with `permission_closed` |
| `task_done` | parent `Stop` **with no subagents in the background** | `durationMs`, `costUsd` (of the whole session), `costExact` |
| `session_ended` | `SessionEnd`, or the Claude process of the session is gone | — |

An **error** (`reason: "error"`) comes only from `StopFailure`: the turn itself failed (for example
`model_not_found`). A tool that fails (`PostToolUseFailure`: a missing file, a command
that exits with 1) is part of a normal turn, because the agent reads the error and carries on: the node stays
`working` and there is no `attention` nor `needs_you`. Tested with a real `StopFailure` and pinned by
`TestToolFailureIsNotAnError`. The `detail` is the sentence Claude Code shows (`last_assistant_message`), or the error's
code when there is none; redacted, 1000 characters at most.

<!-- example: JournalEvent -->
```json
{
  "seq": 5, "at": "2026-12-10T14:34:38Z", "kind": "subagent_done",
  "nodeId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10/a1f3c9e07b2d44e10",
  "sessionKey": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "harness": "claude",
  "folder": "checkout-api", "agentType": "Explore", "role": "explore",
  "title": "map the payment retry paths", "durationMs": 11000, "costUsd": 0.077,
  "costExact": true
}
```

<!-- example: JournalEvent -->
```json
{
  "seq": 4, "at": "2026-12-10T14:34:35Z", "kind": "needs_you",
  "nodeId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10/b72d0c5a91e3f6a28",
  "sessionKey": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "harness": "claude",
  "folder": "checkout-api", "agentType": "general-purpose", "role": "coder",
  "title": "write the regression test for the refresh token",
  "reason": "permission", "detail": "npm test -- src/auth/session.test.ts", "requestId": "pr_e376a4e6b72a",
  "tool": "Bash"
}
```

## 5. Focus and text

**The app does the focusing**: right after a click it is the foreground process, so on Windows it can
hand over the foreground. The daemon only says where to look.

<!-- example: FocusTarget -->
```json
{
  "kind": "terminal", "pid": 4242, "cwd": "/home/user/dev/shop-web",
  "processChain": [ { "pid": 4242, "name": "node" }, { "pid": 4100, "name": "pwsh.exe" },
                    { "pid": 3900, "name": "WindowsTerminal.exe" } ]
}
```

`kind`: `claude-desktop` / `codex-desktop` (the app is activated, not the single session), `terminal`
(walk up `processChain` to the first window), `unknown`. `deepLink` (for example
`codex://threads/<id>`), when present, is opened first.

On Windows, Terminal and editors keep several windows in the same process. With several windows the app chooses
by title: the session's (if no other open one has the same), then the folder name as a
whole part of the title. If it isn't sure it brings nothing forward and says so. For the Claude and
Codex desktop apps it brings the topmost window forward: it promises the app, not the conversation.

<!-- example: TextRequest -->
```json
{ "text": "add the logout test too", "submit": true }
```

<!-- example: TextResult -->
```json
{ "status": "fallback", "fallback": "clipboard",
  "reason": "the deck can't send to this session yet: the app copies the text, you paste it" }
```

Only `sent` means the text arrived, once, at the indicated session. With `fallback: check`
(1.8) the text was written to the inbox but the session didn't confirm it: it may still arrive. The app
**copies** nothing, keeps the draft and asks you to look at the session before resending. With
`fallback: clipboard` the app **copies** the text and says so ("copied: paste it into the session yourself"),
keeping the draft. It may offer, as a separate action, to bring the session to the front, but
**it does not paste or press Enter** in the active window: the active window could be
another session (`AGENTS.md`, `docs/VOICE-PILOT.md`). Up to 1.0 the contract said "copy,
bring to the front and paste": no longer. Exception: a message waiting for the end of the turn
("Send when it finishes") is not copied, it just goes back to being a draft.

Before sending, `capabilities.send` says which of the two answers to expect; `fallback` remains
possible even with `send: true` (for example if the terminal closes at that moment). If the node
is gone (`404`), the app keeps the draft and asks for a new recipient.

### Direct send: `agentctl run`

To be able to send from Nidō, start Claude with `agentctl run claude [arguments]` instead of `claude`:
it works as always; Nidō sends only to that session and only while it is open.

**Opening a session ready to go.** `agentctl open-terminal [--cwd FOLDER] [--] [claude [arguments]]`
opens a **new** terminal window in the folder (by default the current one) with
`agentctl run claude [arguments]` inside, and returns right away without waiting for the session. The program, if you
don't name one, is `claude`. It is the command Nidō's "+" uses (`open_session` in the Tauri core).

| System | Window |
|---|---|
| macOS | Terminal: a temporary `.command` script is opened (0700, in the private folder `<data dir>/launch`) and deletes itself. No AppleScript or Accessibility permissions needed |
| Windows | Windows Terminal (`wt.exe -w new new-tab`) if present, otherwise a new console |
| Linux | `x-terminal-emulator -e`, if present (best effort) |

The folder and the arguments never go through the shell, Terminal, `wt.exe` or `cmd.exe`: they are
written to a private file (`<data dir>/launch/<id>.json`, 0600), and the window runs only
`agentctl run --launch <id>`. That command reads the file once, deletes it and refuses a
file older than 2 minutes. A folder with quotes, `;` or `&` in its name stays a name.
`--print` shows in JSON what would be opened, without opening anything. Exit code 0: the window was
requested from the system; non-zero: nothing was opened, the reason is on stderr.

**Claude typed by hand: `agentctl install-shell`.** A session can receive text only if its terminal belongs to
`agentctl run`. For hand-typed `claude`s to qualify too, once:

```sh
agentctl install-shell            # shows the change and asks for confirmation; --dry-run only shows it
agentctl uninstall-shell          # removes it
```

It adds to the shell's startup file (`zsh`: `~/.zshrc`, or `$ZDOTDIR/.zshrc`; `bash`: `~/.bashrc`, on macOS
the first of `~/.bash_profile`, `~/.bash_login`, `~/.profile`) a marked block with the `claude` function,
after a backup copy of the file. It applies to terminals opened afterwards; an already open session doesn't change.

- In a pipe or a script `claude` stays `claude`. If `agentctl` disappears (app moved or removed), too.
- If the file already defines `claude` (an alias or a function), the command writes nothing and says so.
- `agentctl run claude -p` (or `--print`) doesn't create the fake terminal: in that mode Claude doesn't read
  keys, a message would be lost.
- `command claude` starts Claude without Nidō, once.

**Windows.** The command doesn't write the PowerShell profile. If you want, add the function yourself
(`notepad $PROFILE`); `agentctl` must be in the `PATH`, otherwise write the full path.

```powershell
function claude { agentctl run claude @args }
# to launch claude without Nidō once: & (Get-Command claude -CommandType Application)[0]
```

With the default Windows execution policy (`Restricted`; read it with `Get-ExecutionPolicy`)
PowerShell **doesn't load the profile**: on opening it answers that running scripts is disabled,
`claude` starts without Nidō and the session stays "copy only". Nidō doesn't change this policy. Without
changing it:

- open the session from Nidō's **+**;
- or, in PowerShell, type `agentctl run claude` (with the full path if it isn't in the `PATH`):
  it is a program, not a script, and doesn't go through the profile.

If you prefer the profile, the policy can be loosened for your user only with
`Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`. It is your security choice: from then on
scripts written on the computer run, not just this one. On a work PC the policy may be
imposed by the company, and then the command has no effect.

**A session already open without `agentctl run`** receives text in its inbox (below). To send it
commands and options too, close it (`/exit`) and resume it with `agentctl run claude --resume <id>`, which
continues the same conversation: the app shows the command, with the `server.agentctl` path, when
`sendBlock` is `not_run` (see the
[approaches tried](../desktop/README.md)).

**Whose run it is.** The started program receives the run id in its environment, and the processes it launches
inherit it too: a `claude -p` run by Claude in the Bash tool would send the same id with another
session, and the message for that one would end up in the wrong terminal. That is why `agentctl hook`, at
`SessionStart`, checks that the process chain leads to the run's program without going through another
shell, and only then sends `X-Desk-Run`. If it can't check, it doesn't send it: the session stays "copy
only".

**Daemon restart.** Each run remembers the session its hook told it. A starting daemon asks them
and reconnects them; the session reappears at its first hook and becomes sendable again after the first
`UserPromptSubmit` or `Stop` (before that `sendBlock: restarted`): while the daemon was away a
permission window may have opened that it didn't see. Runs started with an older `agentctl` can't say it.

The text arrives as a paste (bracketed paste) followed by a single Enter if `submit` is `true`.
It answers `fallback` (the app copies the text and keeps the draft), with the reason in `reason`, when:

- the session wasn't started with `agentctl run` (or its `SessionStart` hook didn't arrive);
- the `agentctl run` terminal was closed, or doesn't respond;
- the same session is open in two `agentctl run`s, or a second terminal is still connecting:
  it isn't known which to write to;
- the session has ended;
- the daemon restarted and the session hasn't had a prompt or a finished turn yet;
- in the session a tool approval or a question is pending (even if Nidō's wait
  has expired and the window is still in the terminal): the text could answer in your place. You
  answer first, then send. Waiting for input (`input`) or an error doesn't block;
- the node is a subagent: you send to the main agent;
- the text contains control characters (ESC and the like; only newline and tab are allowed);
- the text has several lines but the session hasn't enabled bracketed paste;
- the text was delivered but no confirmation arrived: the daemon doesn't retry, check the
  session before resending.

### Sending to the session's inbox (1.8)

A Claude Code session that no `agentctl run` holds is reached through the inbox it opens by itself
([cross-session messaging](https://code.claude.com/docs/en/cross-session-messaging)): one socket per session.
The daemon doesn't type in the terminal and doesn't bring windows forward. The socket path is read from
`<Claude config>/sessions/<pid>.json`: **that file's format is undocumented**. If it is missing or changes, the
session isn't reachable and stays "copy only".

- The inbox counts only if the file of a **single** live session has that id, the process exists and the socket belongs to
  whoever uses the daemon.
- The line written is `{"type":"user","message":{"role":"user","content":"…"}}`.
- `sent` only after the session's transcript records the queued message (within 5 s). Otherwise
  `fallback: check`.
- Claude reads it as a message **from another session, not from the person**: it doesn't count as consent and doesn't
  approve permissions. Approvals stay on the hooks.
- A `/…` command arrives as text and isn't executed: the daemon answers `fallback` and doesn't write it.
  `choose` is `false`. Commands and options require `agentctl run`.
- `submit: false` doesn't exist for the inbox: `fallback`.
- If the session's last known mode is `bypassPermissions`, `send` is `false` (`sendBlock: bypass`).
- **Windows**: according to the Claude Code documentation (v2.1.234 or later) the inbox is a named pipe per
  session, which closes every connection whose **first line** isn't `{"type":"auth","token":"…"}`. The key
  (`CLAUDE_CODE_MESSAGING_TOKEN`, with the path `CLAUDE_CODE_MESSAGING_SOCKET`) is given **only to the hooks and to the
  Bash commands of the session**, not to the `sessions/<pid>.json` file. So on Windows the daemon writes only
  to sessions whose hook (`agentctl hook`, a child of the session) handed it socket and key
  on the local unix socket (headers `X-Desk-Inbox-Socket` and `X-Desk-Inbox-Token`, Claude only, never on the
  http hooks' loopback listener). The key stays **only in memory** in the daemon: it isn't written, neither to logs,
  nor to the journal, nor in any API response. It counts only if it arrived after the session started
  (a resumed session has a new pipe and key), the path must be a local pipe (`\\.\pipe\…`), and after
  sending the same rule as on other systems applies: `sent` only if the transcript records the message. A
  session opened before the hooks were installed, or that hasn't run one since a daemon
  restart, stays "copy only" until its next hook. The contract doesn't change (`sendVia: inbox`).
  **Status: tested only with Go tests on Linux (a unix socket plays the pipe) and compiled for Windows; the
  real format of the file, the pipe name and the authentication line on Windows 11 is not tested.**
  Steps for the test: [windows-prove.md](windows-prove.md), test 19.
  **Codex**: has no inbox.

Security: the inbox is opened by Claude Code, not Nidō, and whoever runs as the same user can already write to it. Nidō
opens nothing to the network: `POST …/text` exists only on the daemon's local socket.

### Answering a question (`POST …/choice`, 1.6)

A question with options (`attention.kind: "question"`, `attention.title` the question, `attention.detail` **one line
per option**, "label — description", with a newline inside an option turned into a space and an empty option
rendered "(no text)") can be settled in the tool. With `capabilities.choose` the app presses the option **on click,
without a second confirmation** (D-B of the [0.4 plan](PLAN.md), decided on 19 December 2026). With
`capabilities.chooseText` (1.10) it also sends the answer the person wrote. Without it, it shows the options and says to
answer in the tool.

`ChoiceRequest`: `question` is the question as the person saw it (`attention.title`), `detail` is the options
as they saw them (`attention.detail`: with the same options in another order nothing is pressed). Then **only
one** of:

- `option`, the number from 1 to 9 of the line in `attention.detail`, the same number as in the tool's dialog;
- `text` (1.10), from 1 to 4000 bytes, without control characters (newlines and tabs allowed).

Only **a question with one answer** is answered: for a form (several questions) or a multiple-choice question the
daemon presses nothing and `capabilities.choose` stays `false`.

<!-- example: ChoiceRequest -->
```json
{ "question": "which test style do you prefer?", "detail": "Table-driven — one test with many cases\nOne test per case", "option": 2 }
```

<!-- example: ChoiceRequest -->
```json
{ "question": "which test style do you prefer?", "detail": "Table-driven — one test with many cases\nOne test per case", "text": "No tests, just a manual check" }
```

<!-- example: ChoiceResult -->
```json
{ "status": "not_sent", "reason": "the question changed: look at it again" }
```

**What the daemon writes** (through `agentctl run`):

- with `option`, **a single key**, the digit, with no Enter and no paste (`choose` operation);
- with `text`, the `reply` operation: a test paste, which moves the cursor to the free field from any row;
  the keys that clear the field (ctrl+k and ctrl+u), because it may contain a draft left in the terminal; the text
  as a paste (bracketed paste); a single Enter. After every paste the program must redraw: if it doesn't,
  nothing else is written and **Enter is not pressed**. The free field's digit isn't used: on an already filled field
  it would immediately submit what it contains.

**Any doubt is a `not_sent`** (the same digit in a permission dialog approves a tool, and a text with
Enter outside the dialog would be a new message):

- the node no longer asks a question, or the question or options differ from those seen;
- the **session log** (transcript) already has that question's result: it is the case of Esc in the terminal, which
  calls no hook and leaves the question in the tree until the next turn. For `text` the log must also show
  the question: if it can't be read, nothing is written;
- an answer to that question has already been sent from Nidō (a double click doesn't press twice). If sending failed
  without sending anything, you can retry;
- `option` isn't a line of the list, or the question has no options (multi-part questions arrive as
  `kind: input`, without options: they are answered in the tool);
- `text` with options that have a preview (the dialog is different) or with an `agentctl run` opened by a version
  before 1.10;
- a tool approval is open in the session, or another node besides this one is waiting;
- the session isn't an `agentctl run` one, has two terminals, or has ended.

Only `sent` means the keys arrived, once. It doesn't mean the question got the answer:
you see that when the tool reports it (the attention disappears from the tree). The app keeps the written text
until it is `sent`, even if the question changes or disappears. Tested with real Claude Code: the digit alone picks
the option (Linux 2.1.352 and macOS 2.1.353); free text, even over several lines and with a draft already in the field,
arrives as written (macOS 2.1.353). **Not tested on Windows.** A daemon older than 1.6 answers `404` or
`405`; one older than 1.10 answers `400` to `text`, and the app doesn't offer it because `chooseText` is missing.

### Answer (1.1)

The node's last final answer, **whole**, to read aloud or show. `lastMessage`
in the `Tree` remains a preview of at most 1000 characters.

<!-- example: Answer -->
```json
{
  "nodeId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10",
  "text": "## Done\n\nThe token check now happens after login. Tests and review ok.",
  "plain": "Done\nThe token check now happens after login. Tests and review ok.",
  "complete": true, "source": "hook", "at": "2026-12-10T14:35:40Z"
}
```

- `text` is as written (markdown), with secrets masked; `plain` is the same without
  code fences, separator lines, table rows and heading `#`: it is the one to read.
- `source`: `hook` (the final message of `Stop` or `SubagentStop`, whole), `transcript` (read from the
  transcript; reserved, not used today), `preview` (only `lastMessage` is known), `none` (no
  answer yet: `text` is empty).
- `complete: false` if the text was cut at 64 KiB or is only a preview. In that case the
  voice says so ("I only have a preview").

### Diagnosis in the app (`GET /desk/v1/diagnosis`, 1.15)

What Settings → "Something wrong?" shows. `hooksClaude` isn't enough for it: `outdated` doesn't tell a moved `agentctl`
from an older kind of hook, and a settings file that isn't JSON reads as `missing`. Everything is read when asked, and
nothing is changed.

<!-- example: Diagnosis -->
```json
{
  "agentctl": "/usr/local/bin/agentctl",
  "claude": { "found": true, "path": "/usr/local/bin/claude", "version": "2.1.353", "versionTested": "yes" },
  "claudeTested": "2.1.346, 2.1.352, 2.1.353",
  "hooks": [
    { "harness": "claude", "file": "/home/user/.claude/settings.json", "status": "outdated",
      "missingProgram": "/old/place/agentctl", "repairable": true }
  ]
}
```

- `hooks` describes the **global** hooks only, as `hooksClaude` does. Codex is in the list when it is found or has hooks of
  Nidō's.
- `status` has one value more than `hooksClaude`: `unreadable`, the file is there but can't be read as settings (not
  JSON, comments, no permission). Nidō never writes such a file.
- `missingProgram` can come with any `status`: `installed` too, when the daemon's own `agentctl` was moved after it started.
- `repairable` is the outcome of the installer's dry run. When something is wrong and it is `false`, `reason` says why
  (`untrusted` has none: the approval is given in Codex).
- **Repair** is `POST /hooks/v1/install`, with `dryRun` first. The app asks for confirmation, compares a second dry run with
  what the person saw, writes, and asks for the diagnosis again: only that says whether it worked.
- When the daemon doesn't answer, or is older than 1.15, the app runs its own `agentctl desk-diagnose --checks`, which prints
  the same `Diagnosis` without asking the daemon. There is no repair in that case.

### Diagnosis (`agentctl desk-diagnose`)

It isn't part of the contract: it is a read-only command to understand **how Nidō interprets** the
sessions of a computer. It writes no settings, installs no hooks, sends nothing to sessions and
opens no ports. It uses only `GET /desk/v1/tree`, `GET /desk/v1/history` and `POST …/focus-target` (which
answers with the process chain and brings nothing to the front). `focus-target` also marks the
session as seen, and a `completed` session would go back to `idle`: for those the command doesn't ask.

```sh
agentctl desk-diagnose [--out FILE] [--json] [--history 50] [--socket PATH]
agentctl desk-diagnose --checks           # only the Diagnosis above, as JSON; the daemon isn't asked
```

Without `--out` it prints to stdout; `--json` gives the structured version. Sections: system, Claude Code
(path and `claude --version`), hooks (global and project settings), daemon (contract and, for each
session: harness, `surface`, `tracking`, state, `capabilities`, `sendVia`, `sendBlock`, focus-target),
`claude` processes with their parents, last history events. A section that can't be
read says "unavailable: reason"; without a daemon the command still succeeds.

What it doesn't contain: prompt or answer text, transcripts, hook tokens, environment variables.
Session titles become a short hash; in paths the user folder is `~` (or
`%USERPROFILE%` on Windows) and the user name is `<user>`; of the history only type, session,
time and harness remain.

## 6. Mock daemon

```sh
cd backend && go build -o agentctl ./cmd/nido/agentctl
./agentctl desk-mock                      # socket: <tmp>/nido-mock.sock and http://127.0.0.1:7351
./agentctl desk-mock --speed 4            # the scenario four times faster
./agentctl desk-mock --focus-pid 12345    # a real process at the head of the terminal focus-target
./agentctl desk-mock --no-codex           # Codex "not found" (`server.agents`)
./agentctl desk-mock --no-hooks           # no hooks installed and no session; POST /hooks/v1/install "installs" them (writes nothing)
./agentctl desk-mock --broken-hooks moved # Claude's hooks broken, for the diagnosis: partial, moved, unreadable, refused (the repair fails)
./agentctl desk-mock --question           # in addition, a terminal session with a question that stays open
./agentctl desk-mock --silent-run         # in addition, a run started 20 s ago that hasn't spoken yet (`pendingRuns`)
./agentctl desk-mock --loop               # in addition, a session that repeats a failing command (`repeat`): 3 to 8 times, then an edit and start over
./agentctl desk-mock --closed-error       # in addition, a session closed on an error nobody has read yet
curl --unix-socket /tmp/nido-mock.sock http://x/desk/v1/tree
```

The scenario repeats about every 75 s (at speed 1):

1. a Claude session (desktop app) starts; the parent works;
2. at 3, 4 and 6 s three subagents start: `Explore` (explore), `general-purpose` (coder) and
   `code-reviewer` (reviewer);
3. at 9 s the parent's turn ends, but it stays `working` for the children;
4. at 11 s the coder asks for a permission (`npm test …`). You can answer with
   `POST /desk/v1/permissions/{id}`; if nobody answers within 45 s it expires, and 5 s later "someone
   answers in the app";
5. at 18 s the reviewer asks a question (`needs_you` with `reason: question`, without `requestId`: the deck
   can't answer); at 21 s "someone answers in the tool" and `attention_cleared` arrives with
   `reason: question`;
6. explore finishes at 14 s, reviewer at 26 s, coder 8 s after the permission;
7. all done: `task_done`, the parent is `completed`, after 20 s `idle`, after another 12 s it starts again
   with a new session.

There is also a Codex (CLI) session sitting `idle`. In the mock daemon that session plays a
session started with `agentctl run`: it has `capabilities.send: true` and `/nodes/…/text` answers `sent`; the
Claude session (desktop app) plays a session reached through the inbox (`sendVia: "inbox"`, `choose: false`). `GET …/answer` returns
`lastMessage` as the whole answer (`source: hook`). The mock daemon emits no `tracking: seen`
sessions.

`POST …/focus-target` gives a process chain with synthetic names, different per operating system:
for the terminal `node → pwsh.exe → WindowsTerminal.exe` (Windows and Linux) or `node → zsh → login →
Terminal` (macOS), for the app `Claude.exe` or `Claude`; for Codex there is also `deepLink`. The PIDs are
fake, so the app's native focus doesn't find the window and says so. To test it for real,
`--focus-pid <pid>` (or `AGENTS_DESK_MOCK_FOCUS_PID`) puts a real process, for example that of
a terminal window opened on purpose, at the head of the terminal sessions' chain.
