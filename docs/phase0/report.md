# Phase 0 — report

Status: **partial**. The checks made in the development container (Linux, Claude Code CLI 2.1.341,
non-interactive mode `-p`) are complete. On macOS 26 Intel the Claude Code CLI
(interactive) and the Claude desktop app are done: see [macOS 26 Intel](#macos-26-intel-12122026). The Desk daemon
is checked for real on macOS (see [daemon check](#macos-26-intel-daemon-check-pr-8)). Still missing are
Windows 11 and Codex (CLI and app): they are done with the [runbook](README.md).

## Tools produced

| What | Where |
|---|---|
| `agentctl hook-probe serve`: HTTP endpoint on loopback, records every Claude hook and answers permissions according to a policy (empty, allow, deny, with a wait) | `backend/internal/desk/cli/probe.go`, `backend/internal/desk/probe/` |
| `agentctl hook-probe codex`: `command` hook for Codex, same recording and same answers | same |
| `hook-probe setup-project`: creates a test folder with **project** hooks (doesn't touch global files) and the scenarios in `PROBE.md` | same, `project.go` |
| `hook-probe summary` and `hook-probe anonymize` | same |
| First real fixture (29 events, parent and 2 subagents, denied permissions) | `backend/internal/desk/testdata/claude-cli-linux-2.1.341-subagents.jsonl` |
| macOS 26 fixtures: interactive CLI 2.1.346 (124 events) and desktop app, Claude Code 2.1.345 (63 events), scenarios S1–S8 | `backend/internal/desk/testdata/claude-cli-macos-2.1.346-scenarios.jsonl`, `claude-desktop-macos-2.1.345-scenarios.jsonl` |

The daemon compiles for `windows/amd64`, `windows/arm64`, `darwin/arm64` and `darwin/amd64`. A test
daemon (`AGENTSTERM_HOME`, port 7350) starts and answers `status` and `ls` (checked on Linux).

## Verified facts

### Claude Code (CLI 2.1.341, Linux, `-p`)

| # | Fact | Consequence for the plan |
|---|---|---|
| F1 | `http` hooks arrive for `UserPromptSubmit`, `PreToolUse`, `PermissionRequest`, `PostToolUse`, `SubagentStart`, `SubagentStop`, `Stop` and `SessionEnd` | contract §3.1 holds |
| F2 | **`SessionStart` doesn't arrive with an `http` hook, but does with a `command` one** (same session, same settings file) | the Session is created at the first event received. If `source` and `model` are needed, **one only** `command` hook (`agentctl hook claude`) is added on `SessionStart`. The plan is updated |
| F3 | Subagent events have `agent_id` (17 hex characters, **without** the `agent-` prefix of the doc's example) and `agent_type` (`Explore`) | the child node's id is `agent_id` as it is |
| F4 | `SubagentStop` carries `agent_transcript_path` = `<session>/subagents/agent-<agent_id>.jsonl` and `last_assistant_message` | child tokens from its file; the voice sentence from the final message |
| F5 | **H8 confirmed**: the main transcript contains 0 subagent messages; their usage (input, output, cache) is only in the `subagents/` files. In the test: parent 1,664 output tokens, children 929 + 1,113 | upstream **underestimates the cost** of sessions with subagents; `usage.go` (Phase 1) sums them |
| F6 | Next to the subagent transcript are `.meta.json` (`agentType`, `description`, `toolUseId`, `spawnDepth`, `requestShape: background`, `model`) and `.prefix.json` | node title and role; `spawnDepth` indicates nested subagents, to support in the tree |
| F7 | `Stop` carries `background_tasks`: `[{id, type:"subagent", status:"running", description}]` while subagents work, `[]` when they finish | **"main task finished" = `Stop` with empty `background_tasks`** (no heuristics) |
| F8 | With background subagents there are several turns: `Stop` (children still active) → `UserPromptSubmit` (a child's completion notification, injected as a turn) → `Stop` … | `UserPromptSubmit` isn't always your prompt: it must be recognized (`<task-notification>`) so as not to announce a "new task" |
| F9 | The hook's `deny` answer to `PermissionRequest` blocks the tool in subagents too; the model sees it as "blocked by a hook" and carries on (H5 in CLI) | deny from the deck works; the message must be written knowing the model reads it |
| F10 | `PermissionRequest` carries `permission_suggestions` (e.g. `setMode acceptEdits`, `addRules` for Bash) | in future: "always allow" from the deck. Not in the MVP |
| F11 | The hooks' HTTP client is `axios`, with `Content-Type: application/json`, and sends no `Origin`. Upstream's loopback listener (`server.go`, `webHandler`) **refuses** writes without an `Origin` equal to the host; the only exception is `/mcp`, which accepts an absent `Origin` and authenticates with a token | `/desk/v1/hooks/claude` must be handled like `/mcp`: host check, absent or equal `Origin`, token in the header |

### Codex (sources `openai/codex`, `codex-rs/hooks` and `codex-rs/protocol`, read on 10/12/2026)

| # | Fact | Consequence |
|---|---|---|
| F12 | Handler types: `command`, `mcp_tool`, `prompt`, `agent`. **No `http`** | `agentctl hook codex` (already decided, D3) |
| F13 | **H6 resolved.** `hooks.json` = `{"description"?, "hooks": {"<Event>": [{"matcher"?, "hooks": [{"type":"command", "command", "commandWindows"?, "timeout"?, "async"?, "statusMessage"?, "onFailure"?}]}]}}`. The root refuses unknown fields | `install-hooks` must generate exactly this; `async: true` for events that don't ask for an answer |
| F14 | Events: `PreModelRequest`, `PostModelRequest`, `PreToolUse`, `PermissionRequest`, `PostToolUse`, `PreCompact`, `PostCompact`, `SessionStart`, `SessionEnd`, `UserPromptSubmit`, `SubagentStart`, `SubagentStop`, `Stop`, `Interrupt` | state machine almost equal to Claude's; `Interrupt` replaces upstream's inference about interrupted turns |
| F15 | On Windows the command runs with `cmd.exe /C "<command>"`, elsewhere with `sh -lc` | path of the `.exe` in quotes; no dependency on bash |
| F16 | Hooks are read from `hooks.json` or from the `hooks` table of `config.toml` at every configuration level, **including the project one** (`.codex/`) | Phase 0 uses project hooks; in production `~/.codex/hooks.json` |
| F17 | **H7 partly.** Trust is saved in `config.toml` as `[hooks.state."<key>"]` with `trusted_hash`/`enabled`; the key is like `file:<path>/hooks.json:<event>:<group>:<handler>`. An administrator can impose `allow_managed_hooks_only` | `hooks status` can read whether the user approved the deck's hooks. **Changing the command changes the hash**: an update that moves `agentctl.exe` requires a new approval → stable path of the executable |
| F18 | `PermissionRequest` → output `hookSpecificOutput.decision.behavior` = `allow`/`deny` (+ `message`). `updatedInput`, `updatedPermissions` and `interrupt` are reserved and make the hook fail | the deck sends only `behavior` and `message` |
| F19 | Codex's `SubagentStop` has `agent_transcript_path` and `last_assistant_message` (may be null); `SubagentStart` has `agent_id`, `agent_type`, `turn_id` | same tree model as Claude |

## macOS 26 Intel (12/12/2026)

Intel Mac (x86_64), macOS 26.7, without Homebrew. Go 1.27.5 from go.dev's official archive.
Surfaces tried: **Claude Code CLI 2.1.346** in interactive mode (official installer) and
**Claude desktop app, Code tab** (which uses its own copy of Claude Code, 2.1.345). Project
hooks only, in a new test folder. The test didn't modify global files; the modification date of
`~/.claude/settings.json` changed during the CLI's initial setup at first
run (theme, login), which the CLI does itself. Codex not tried.
Fixtures: `backend/internal/desk/testdata/claude-cli-macos-2.1.346-scenarios.jsonl` (124 events) and
`claude-desktop-macos-2.1.345-scenarios.jsonl` (63 events).

### Build, tests and daemon

- `go build`, `go vet ./...`: clean. `go test ./...`: **all 42 packages pass**, including
  `internal/daemon` (`TestWatchedHandStartedSession`) and `cmd/agentctl` (`TestCompletionFromEachScript`)
  which failed in the Linux container: there it was the environment, not the code.
- 30 tests skipped, all for the environment: no `tmux`; no mbedTLS 3 (the Bluetooth "with
  the kit" tests build a simulated board that looks for it where Homebrew puts it); live or hardware tests
  off by default (`ORCA_LIVE`, `ITERM_LIVE`, `KEYCHAIN_TEST`, `DECK_LINK_HW_PORT`, …).
- Test daemon (`AGENTSTERM_HOME`, `localAddr` 127.0.0.1:7350, empty `deviceAddr`): starts,
  declares itself a "test deck" (doesn't watch other apps), `status` and `ls` answer through the unix
  socket, listens only on loopback, stops with SIGTERM. After stopping, the `agentd.sock` file remains
  in the data folder (the `.pid` doesn't).

### Verified facts

| # | Fact | Surface | Consequence |
|---|---|---|---|
| M1 | **Project `http` hooks fire in the desktop app** as in the CLI: same events, same fields, same client (`axios/1.15.2`, without `Origin`) | app | H1 confirmed on macOS; F11 applies to the app too |
| M2 | **`SessionStart` via `http` doesn't arrive** in either the interactive CLI or the app | CLI, app | H14: it doesn't depend on `-p`. F2's solution stays (a `command` hook) |
| M3 | Extra fields compared to Linux: `model`, `effort.level`, `context_window.context_window_size`, `prompt_id`, `scratchpad_dir` in tool and end-of-turn events; `session_crons` in `Stop` | CLI, app | `model` already arrives from tool events: `SessionStart` isn't needed to show it |
| M4 | `Notification` arrives: `auth_success` at login, `idle_prompt` after ~60 s of waiting, `permission_prompt` **6 s after** the permission window stays open. In the app the text names the tool ("…permission to use Write") | CLI, app | H13 confirmed. `permission_prompt` also arrives for questions (M10): it doesn't distinguish permission and question |
| M5 | With an empty hook answer the terminal's or app's permission window appears | CLI, app | H3 confirmed |
| M6 | **The window appears while the hook is still waiting** (CLI: after ~2 s with the hook waiting 30 s; app: user's answer 7 s after `PermissionRequest`). Whoever answers first wins: if the user answers, the tool starts right away; **the hook's HTTP request stays open** until its expiry and the late answer has no visible effect (verified in the CLI; in the app that request's record is missing, probably because the probe was restarted before expiry). If the hook answers (`allow`/`deny`), **the window closes by itself** | CLI, app | H4 disproved. The deck doesn't "block" the window: it is a second place to answer. The daemon doesn't get a "the user answered" signal: it infers it from `PostToolUse` of the same `tool_use_id` (or from the next turn) and must close its request |
| M7 | Background subagent with a permission: **in the app** the window appears right away (answer 1.8 s after `PermissionRequest`); **in the CLI** the user saw it only after ~25 s, towards the end of the 30 s wait; three permissions of three subagents appeared together | CLI, app | to understand (see "To try"): hypothesis, the CLI queues subagents' requests |
| M8 | `deny` with message: the tool shows "Denied by the Nidō hook probe" / "Denied by PermissionRequest hook", the session continues. **After the deny neither `PermissionDenied` nor `PostToolUseFailure` arrives**, even if configured | CLI, app | H5 confirmed. The daemon must remember by itself what it denied |
| M9 | An approval choice in the terminal can change mode mid-turn: `permission_mode` goes from `default` (in `PreToolUse`) to `auto` (in `PostToolUse` of the same tool) | CLI | the current mode is read from each event |
| M10 | **`AskUserQuestion` goes through `PermissionRequest`** (`tool_name: AskUserQuestion`, questions in `tool_input`, without `permission_suggestions`); the question appears right away; the chosen answer arrives in `PostToolUse.tool_response.answers` (`{question text: label}`) | CLI, app | the deck **must not** answer these requests with `allow`/`deny` like a permission; it can show the question and read the answer |
| M11 | **"Orphan" `SubagentStop`s**: without `SubagentStart`, with empty `agent_type` and an `agent_transcript_path` that doesn't exist on disk. Internal functions produce them: the suggestion of the next prompt (after almost every `Stop`; `last_assistant_message` is the suggested text), the recap after ~2 min of inactivity, the `/compact` summary | CLI, app | ignore them: they aren't children. Recognizable by empty `agent_type` and no `SubagentStart` |
| M12 | Subagents start **in the background** by default: `PostToolUse` of `Agent` right away with `status: async_launched`; parent `Stop` with `background_tasks` (`type: subagent`, `running`). The end of each child: `SubagentStop` → `UserPromptSubmit` with `<task-notification>` → `Stop`. The last `Stop` has `background_tasks: []`. In a child's `SubagentStop`, `background_tasks` still lists that child as `running` | CLI, app | F7 and F8 confirmed on macOS |
| M13 | `background_tasks` also contains `Bash` commands launched in the background (`type: shell`, `command`) | CLI | "finished" = empty `background_tasks`, of any type |
| M14 | **Interruption** (Esc in the CLI, stop in the app): **no event**: no `Stop`, no `StopFailure`, no `Notification`. Closing: `SessionEnd` with `reason: prompt_input_exit` (`/exit`) or `other` (session deleted by the app). `/compact`: `PreCompact` (`trigger: manual`) → orphan `SubagentStop` → `PostCompact` with `compact_summary`, without `Stop` | CLI, app | Claude Code has no `Interrupt` (Codex does, F14): without inference from the transcript or a timeout an interrupted session stays "working" |
| M15 | H8 on macOS: the main transcript has 0 lines from subagents; each child has `subagents/agent-<id>.jsonl` and `.meta.json` (`spawnDepth: 1`, `requestShape: background`). Hidden subagents (M11) have no file | CLI | like F5–F6 |
| M16 | Desktop or CLI: every transcript line has `entrypoint` = `cli` or `claude-desktop`. Processes: the app runs `Claude.app/…/MacOS/Claude` → `Claude.app/Contents/Helpers/disclaimer` → `~/Library/Application Support/Claude/claude-code/<version>/…/claude`, a copy of Claude Code **separate** from the one installed for the CLI (different versions) | CLI, app | H9 resolved on macOS |
| M17 | App only: `UserPromptSubmit` carries **`session_title`** (from the second prompt), the title shown in the sidebar. The app adds its own MCP tools (e.g. `mcp__ccd_turn__update_plan`, with `mcp_server`), which generate `PreToolUse`/`PostToolUse` | app | conversation title to choose the recipient by voice; the app's MCP tools must be filtered out of announcements |
| M18 | Deleting a session in the app **deletes its transcript**: only `<id>.desktop-released.json` with `{"reason": "delete"}` remains | app | the deck can't reread a deleted session |
| M19 | `claude agents --json` lists active sessions with `pid`, `cwd`, `kind: interactive`, `sessionId`, `name` (title), `status` (`busy`), `startedAt`. `kind` doesn't distinguish the app from the CLI | CLI | for the surface use M16 |
| M20 | Codex on this Mac: the Codex app is **inside `ChatGPT.app`** (`Codex Framework.framework`), with its own CLI (`codex-cli 0.177.1`, `ChatGPT.app/Contents/Resources/codex-cli/`) running as `app-server` and `exec-server`. No `codex` in the `PATH` | — | detection of Codex processes on macOS must look there too |

Note: `last_assistant_message` reports what the model says, not the real state. In three tests
(two in the CLI, one in the app) the agent said `note.txt` already existed, although it had been deleted.

### Differences from Linux (container, CLI 2.1.341 `-p`)

- The two tests that failed on Linux (`TestWatchedHandStartedSession`, `TestCompletionFromEachScript`)
  pass: they depended on the container's environment.
- In interactive mode `Notification` (never seen in `-p`), permission windows and questions
  arrive; `SessionStart` via `http` is missing as in `-p`.
- Extra events and fields (M3); the orphan `SubagentStop`s (M11) didn't appear in `-p`.
- Subagents start in the background by default even without asking.
- `agent_id` always has 17 characters; in all tests on macOS it starts with `a`.

### To try

- **Codex** (CLI and app): not tried. So as not to write to the real `~/.codex/config.toml` (hook
  trust goes there, F17), use a test `CODEX_HOME` with a separate login.
- **M7**: why in the CLI a background subagent's permission window appears only towards
  the end of the hook's wait. Targeted test: background subagent with `--hold 60s` and note
  when the window appears; then the same with a foreground subagent.
- **H8 in the app**: repeat S3 in an app session that isn't deleted and count the tokens.
- **Interruption**: confirm that after Esc or stop really nothing arrives, even later, and
  what appears in the transcript (for the inference). The end of a background `sleep 90` after
  an interruption generated no events.
- S2 with `--hold 0s` and S3/S6 in the app not repeated (the CLI gave the same results as the
  repeated scenarios).
- `claude agents --json` with CLI and app sessions open together (only one was seen, in the app).
- Hooks from the global `~/.claude/settings.json` (production) instead of the project one.

## macOS 26 Intel: daemon check (PR #8)

12/12/2026, same Mac. Real Desk daemon (`agentctl serve` from the integration branch at merge
`a926418`, contract 1.2) in test mode (`AGENTSTERM_HOME`, `localAddr` 127.0.0.1:7350,
empty `deviceAddr`). Hooks: the `hooks` block printed by `agentctl install-hooks claude --dry-run`,
copied into the `.claude/settings.local.json` of a new test folder (a `command` hook on
`SessionStart`, the others `http` with `X-Desk-Token`). Global files not modified (fingerprint of
`~/.claude/settings.json` equal before and after; `~/.codex/hooks.json` absent). Observed
`GET /desk/v1/events` (recorded for the whole test) and `GET /desk/v1/tree`.

Surfaces: interactive **Claude Code CLI 2.1.346** and **desktop app, Code tab**, one session
each in the same folder. Model `claude-opus-5-5`. Codex not tried. One interface
at a time: the test doesn't cover two candidate sessions open together, nor sending text.

### Result

| Scenario | Expected | CLI | App |
|---|---|---|---|
| a) simple turn | one `task_done`, no ghost `subagent_done` (M11), right surface (M16), model, title | **ok**: one `task_done`, no child, `surface: cli`, model and titles present | **ok**: same, `surface: desktop` |
| b) permission answered in the tool | `needs_you(permission)` → `permission_closed answered_elsewhere` → node `working` (M6); late decision `409` not applied | **ok** (answer after 7 s; `working` 1 s before `task_done`); late `POST` `allow` → `409` "answered in the agent's own dialog; this decision was not applied", file written once | **ok**, same (answer after 6 s; late `POST` `deny` → `409`) |
| c) deny from the deck | the tool stops, the node isn't left hanging (M8) | **ok**: `POST` `deny` → `204`, `permission_closed denied`, node `working` right away, the terminal shows the `message` ("Error: prova", "Denied by PermissionRequest hook"). Follow-up: see V1 and V2 | **ok**: `204`, `permission_closed denied`, `task_done` 2 s later (prompt asked to stop) |
| d) question (`AskUserQuestion`) | `needs_you(question)` without `requestId`, then `attention_cleared(question)`; the deck doesn't decide (M10) | **ok**: no entry in `permissions`, `detail` with the options, `attention_cleared` on the answer | **ok**, same |
| e1) two `Explore` subagents in the background | two child nodes, `task_done` only at the end (M12) | **ok**: 2 `async_launched`, 2 `subagent_started`/`subagent_done`, parent `working` until a single `task_done` | **ok**, same |
| e2) `sleep 60` in the background | no `task_done` while the command runs (M13) | **ok**: `working` with `activity` "1 background command running" for 60 s, `task_done` at the end (`durationMs` 62464) | **ok** (`durationMs` 62989) |
| f) interruption (Esc / stop) | no `task_done`; the node leaves `working` when the transcript shows the interruption (M14) | **ok**: `idle` **31 s** after the line "[Request interrupted by user for tool use]" | **ok**: `idle` **32 s** after; the lines the app adds after the interruption don't confuse it |
| `/exit` | `session_ended` | **ok** | not tried (app session left open) |

Differences between CLI and app: none in the daemon's behavior. The cost of the simplest turn
(a) is higher in the app ($0.185 against $0.085), consistent with the MCP tools the app adds (M17):
a hypothesis, not measured.

### Observations and possible bugs

| # | What | Events | Status |
|---|---|---|---|
| V1 | In the CLI a **"No" in the permission window is an interruption** (the transcript writes "[Request interrupted by user for tool use]"): no hook. If the deck's request had already expired, the node stays `needs_attention` (permission without `requestId`) until the transcript reread closes it | `needs_you` Bash 21:45:02 → `permission_closed expired` 21:45:47 → "No" 21:46:17 (transcript) → `idle` 21:46:48, no `task_done` | correct behavior, closing after 31 s as in f). The "No" in the app not tried |
| V2 | **After a deny from the deck, the agent looked for the cause by itself**: an `ls` of the folder and then `find .claude -type f -exec … cat …`, which would have read the hooks file **with the token**. Stopped by the user at the permission window | `needs_you` Bash with `detail` "find …/.claude -type f …" | **risk**: in production the token is in `~/.claude/settings.json`, readable by the agent. Proposal: a deny `message` that tells the model not to investigate the block |
| V3 | The session's cost didn't grow with the final turn after a background command in the CLI (stuck at $0.3626 after e2's `task_done`, then growing again with f); in the app it grew | tree before and after `task_done` | **hypothesis**, to verify against the transcript |
| V4 | Before the first prompt the session is already there (from `SessionStart`'s `command` hook) with `surface: unknown`, `idle`, model known; it becomes `cli`/`desktop` at the first prompt | first `tree` | expected; the UI must accept `unknown` |
| V5 | `activity` appears (`Bash`, `Task` "N background command running") only for tools that last: with `Read` and `Write` of a few ms the tree never shows it | `tree` every ~150 ms | expected, not a bug |

No new fixture: the daemon doesn't record raw hooks, and the scenarios repeat those already
covered by `claude-cli-macos-2.1.346-scenarios.jsonl` and `claude-desktop-macos-2.1.345-scenarios.jsonl`.
This test's journal isn't saved in the repository (it contains local paths and prompts).

To do: the same round on Windows 11 + Claude Code (see the following section); the "No" in the app;
two candidate sessions open together with sending text; `/exit` and closing in the app.

## Windows 11: daemon check

13/12/2026. Procedure: [README.md](README.md) §8, sections 8.1–8.8, on a new clone of the branch
that was then the integration branch (commit `2fb8e5d`). Desk daemon in test mode
(`AGENTSTERM_HOME` in a test folder, `localAddr` 127.0.0.1:7350, empty `deviceAddr`), hooks
in the `.claude/settings.local.json` of a new project folder, obtained from
`install-hooks claude --dry-run` with `CLAUDE_CONFIG_DIR` on an empty folder (which stayed empty). The token
doesn't appear in this report. Codex not tried.

### Environment

| | |
|---|---|
| Windows | 11 Pro 26H2, build 10.0.26300 |
| Claude Code | CLI 2.1.346 (official installer); desktop app, Code tab |
| Model | `claude-opus-5-5` |
| Go | 1.27.4 (installed with `winget`; the module asks for 1.24.1) |
| git / curl.exe | 2.54.0 / 8.23.0, with the `UnixSockets` feature |
| `bash` in the PATH | `System32\bash.exe` (WSL). Git Bash exists but isn't in the PATH |
| User name | no accented letters (the accented socket case of 8.6 wasn't tried) |

`go vet ./...` clean; `agentctl.exe` built. The daemon starts, `agentctl status` answers, `curl.exe
--unix-socket` reads the tree. `desk-socket` prints `%USERPROFILE%\nido-desk\deck\agentd.sock` (43
bytes, under the limit of 100). `agentd.log` isn't in the test folder.

**Global files**: `%USERPROFILE%\.codex\hooks.json` not touched (last modification before the test,
no trace of the daemon). `%USERPROFILE%\.claude\settings.json`: the fingerprint is **not** equal to
8.1's, but there is no trace of the daemon (no `nido-desk`, `desk/v1`, `X-Desk-Token`, `7350`).
Changes observed: one between 8.1 and the first run, during Claude Code's installation (cause not
verified), and one at the CLI's first run, which added the `theme` key, as 8.1 expects.
`%LOCALAPPDATA%\nido-desktop` doesn't exist.

The app and CLI sessions weren't in windows of the same type: the first CLI ran in the
Terminal panel of the Claude desktop app (see W3); the 8.6 checks were repeated in
Windows Terminal.

### Result

| Scenario | Expected | CLI | App |
|---|---|---|---|
| a) simple turn | one `task_done`, no `subagent_done`, surface, model, title | **ok**: `surface: cli`, `claude-opus-5-5`, title from the first prompt | **ok**: `surface: desktop`; the session appears only at the first prompt (W2) |
| b) permission answered in the tool | `needs_you(permission)` → `permission_closed answered_elsewhere`; late `POST` `409` | **ok**: late `POST` `allow` → `409` "answered in the agent's own dialog; this decision was not applied", file written once | **ok**, same |
| c) deny from the deck | `204`, `permission_closed denied`, node not left hanging | **ok**: `204`, `denied`, `task_done` 2 s later, file not created. V2: not reported by the user | **ok**, same. V2: not reported by the user |
| d) question | `needs_you(question)` without `requestId`, `attention_cleared` | **ok**: no entry in `permissions` | **ok**, same |
| e1) two subagents | 2 `subagent_started`/`subagent_done`, one `task_done` | **ok** | **ok**; in addition each subagent opened a `needs_you(permission)`, closed `answered_elsewhere` (not in the CLI) |
| e2) background command | `working` with "1 background command running" ~60 s, one `task_done` | **ok**: ~62 s, one `task_done` (`durationMs` 65316) | **ok**: ~62 s (`durationMs` 67289) |
| f) interruption | no `task_done`; `idle` ~30 s later | **not obtained**: no `task_done`, but the node stayed `working` for more than 2 minutes (W4) | **ok**: `idle` 30.6 s after the transcript's interruption line, no `task_done` |
| `/exit` | `session_ended` | **ok** | not tried |

### Checks 8.6 and 8.7

- **SessionStart** (CLI): the session was in the tree **before** the first prompt (`surface: unknown`, `idle`,
  `model: claude-opus-5-5`, `journalSeq: 0`): the `command` hook started. No error to report,
  `claude --debug` wasn't used.
- **Socket**: user name without accents; `status` and `curl.exe --unix-socket` work.
- **`Bash` shell**: the tool is called `Bash`; `Start-Sleep 60` stayed in the background ~62 s,
  consistent with a PowerShell shell (hypothesis: the real shell wasn't read).
- **focus-target** (W3): CLI in the app's Terminal panel, CLI in Windows Terminal and app all give
  `{"kind":"unknown","cwd":…}`, without `processChain`, even after the first turn. `capabilities.focus` is
  `false`. Real chains: `claude.exe ← powershell.exe ← claude.exe (app) ← explorer.exe` and `claude.exe ←
  powershell.exe ← WindowsTerminal.exe ← explorer.exe`.
- **V3** (cost after e2's final turn): the cost rises after `task_done`, CLI from 0.4586 to 0.4705
  within 5 s, app from 0.6057 to 0.6220 within 5 s, then still until +22 s. The last `assistant` line of the
  transcript is 13 ms (CLI) and 20 ms (app) **before** `task_done`: usage after `Stop` doesn't arrive from
  a new `assistant` line.
- **Processes**: 49 processes exported (`processes.csv`, not in the repository). In the CLI in Windows
  Terminal the chain reaches `WindowsTerminal.exe`, but the daemon doesn't report it (W3).

### Tests (`go test ./...`)

49 failed tests in 16 packages out of 41 (25 ok); no panic. Packages: `cmd/agentctl` (2),
`internal/accounts` (3), `admin` (6), `ble` (12), `claude` (4), `daemon` (7), `desk` (2), `desk/api` (1),
`devices` (2), `herdr` (1), `link` (2), `pki` (1), `queue` (1), `serial` (1), `telegram` (3), `update` (1).
The Desk ones were read:

- `desk.TestWindowsHookCommands`: `bash -c: exit status 1` with `System32`'s WSL `bash` first in the
  PATH; **passes** with `C:\Program Files\Git\bin` first in the PATH (verified).
- `desk.TestInstallClaude`: `install_test.go:67: mode -rw-rw-rw-`; the test expects `0644`.
- `desk/api.TestDocExamples`: `contract_test.go:43: only 0 examples found`. `desk-protocol.md` has CRLF line
  endings (`core.autocrlf=true`) and the test looks for <code>```json\n</code>: a compatible hypothesis, not tried.
- `cmd/agentctl.TestNextStatusLine` and `TestDevicesResetStartsOver`, and the other packages, **not
  analyzed**: they are upstream's or not Desk.

### Problems found

| # | What | Message / evidence | Status |
|---|---|---|---|
| W1 | `go test` fails on Windows in three Desk tests | see above: `exit status 1`, `mode -rw-rw-rw-`, `only 0 examples found` | test or environment; not fixed |
| W2 | In the app the session appears only at the first prompt, not before as in the CLI | first event at 09:19:39Z, already with `task_done` | to confirm (not tried without a prompt). On macOS (V4) the session was there before the first prompt, but the report doesn't distinguish CLI and app. Hypothesis: the app starts the Claude Code process only at the first message, or doesn't run `SessionStart`'s `command` hook. Documented in `desk-protocol.md` §4 ("When a session appears"): the app must not expect a desktop app session before the first prompt. To try: open a session in the app without writing, check `claude.exe` in the processes and the tree |
| W3 | `focus-target` gives `kind: unknown` without `processChain` for CLI and app, even in Windows Terminal | `{"kind":"unknown","cwd":"%USERPROFILE%\\nido-desk-project"}`, `capabilities.focus: false`. The code (`focus.go`) returns `unknown` if the PID is 0; the PID comes from `SessionPID` (`internal/daemon/desk.go`), which searches the daemon's "reported" sessions | hypothesis: the list isn't populated by the test daemon (`hooksClaude: missing`); not verified |
| W4 | CLI: after Esc the node doesn't go `idle` | `working` from the prompt (09:11:59Z) for more than 2 minutes, no `task_done`; in the transcript only `api-request` after the prompt. In the app `idle` after 30.6 s | not cleanly reproduced; the Esc may not have reached the CLI (hypothesis) |
| W5 | Closed sessions stay in the tree | `session_ended` present, but the node stays `idle` (`bb2fadf8`, `f6cd3023`) | observed |
| W6 | The CLI doesn't show streaming text: "forging" for a minute and then all at once | reported by the user | not related to the daemon |

The journal, `processes.csv` and `gotest.txt` aren't in the repository: they contain local paths and prompts.

## Hypotheses: status

| # | Hypothesis | Status |
|---|---|---|
| H1 | `http` hooks fire in the Claude desktop app (Windows, macOS) | **confirmed on macOS** (M1, project hooks); to verify on Windows |
| H2 | The Codex app runs user hooks | to verify |
| H3 | `PermissionRequest` with empty answer → the app's window appears | **confirmed on macOS**, CLI and app (M5) |
| H4 | The window doesn't appear while the hook waits | **disproved on macOS**: it appears in parallel, whoever answers first wins (M6); exception to understand for subagents in the CLI (M7) |
| H5 | `deny` with `message` | **confirmed** in CLI Linux (F9) and on macOS in CLI and app (M8) |
| H6 | Format of Codex's `hooks.json` | **resolved** (F13) |
| H7 | Trust of Codex hooks | **partly** (F17): how it appears in the app remains |
| H8 | Subagent usage excluded from the main transcript | **confirmed in CLI** Linux (F5) and macOS (M15); in the desktop app to recheck (the test's transcript was deleted with the session) |
| H9 | Telling Desktop from CLI | **resolved on macOS** (M16): the transcript's `entrypoint` and the process path |
| H10 | Piper voice `it_IT-serena-high` | to verify (outside this environment's network) |
| H11 | Unix socket from Rust on Windows | to verify in Phase 2; the socket from Go is tried with `status` (runbook §2) |
| H12 | `codex://threads/<id>` on Windows | to verify |
| H13 (new) | `Notification` notifications (`permission_prompt`, `idle_prompt`, `agent_needs_input`) arrive in interactive mode | **confirmed on macOS** for `permission_prompt`, `idle_prompt`, `auth_success` (M4); `agent_needs_input` not seen |
| H14 (new) | `SessionStart` via `http` isn't supported in any mode, or only in `-p` | **confirmed on macOS**: it arrives neither in interactive CLI nor in the app (M2) |

## Tests

- `go vet ./...`: clean.
- `go test ./...`: all packages pass except `internal/daemon` (`TestWatchedHandStartedSession`),
  which fails in this container even without the fork's changes (it depends on process
  scanning). On macOS 26 Intel it passes; to recheck on Windows.
  `cmd/agentctl` (`TestCompletionFromEachScript`) also fails here, already before the fork: the
  container has no `zsh`.
- `go test ./internal/desk/...`: 10 probe tests, green.
