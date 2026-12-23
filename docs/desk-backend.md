# Nidō backend (`internal/desk`)

How the daemon (`agentctl serve`) serves the [`/desk/v1`](desk-protocol.md) contract. References: [PLAN.md](PLAN.md) §2–§4 and facts F1–F19 of the [Phase 0 report](phase0/report.md).

## What it does

1. **Receives the global hooks.** Claude Code starts `agentctl hook claude` at every event: a `command` hook with `args`, so without a shell, which goes through the unix socket (`POST /desk/v1/hooks/claude`). If the daemon is off it exits with 0 and writes nothing, so Claude shows no errors and asks for permissions itself. With an `http` hook, with the daemon off, sessions served to claude.ai reject commands too ([PLAN.md](PLAN.md)). It needs Claude Code 2.1.139 or later: with an older one `install-hooks` stops. The `http` hooks of earlier versions still work, on the loopback listener (`127.0.0.1:7350`) with the token in the `X-Desk-Token` header (file `desk-hook-token` in the data folder); the listener checks the host and accepts an `Origin` that is absent or equal to the host, as it does for `/mcp` (F11). The status calls them `outdated` and `install-hooks` replaces them. Codex sends everything with `agentctl hook codex`, which goes through the unix socket (`POST /desk/v1/hooks/codex`).
2. **Builds the tree.** Each session is born at the first event received, of any kind. The parent is node `<harness>:<session_id>`, each subagent is `<session>/<agent_id>`. A subagent goes under whoever launched it: the `PostToolUse` of the `Agent` tool says so (`tool_response.agentId`), or the `toolUseId` of its `meta.json`, or the first `Agent` call of the same type not yet matched. So nested subagents end up in the right place too (`depth`).
3. **Mediates permissions.** A `PermissionRequest` stays open until a decision arrives from the deck or the wait expires (`desk.permissionWaitSeconds`, 45 s by default). The first decision wins; later ones get `409`. The request closes as `answered_elsewhere` when the agent goes on without it (`PostToolUse`, `PermissionDenied`, a new `PreToolUse` of the same node, `Stop`, `SessionEnd`) or when the tool closes the hook's connection. On expiry the answer is empty: the tool decides with its own dialog. The answer holds only `behavior` and `message`, never `updatedInput`, `updatedPermissions` or `interrupt` (F18).
4. **Counts tokens and costs per node.** The parent reads its own transcript. A Claude subagent reads its `subagents/agent-<id>.jsonl`, because the main transcript doesn't hold its usage (F5). Reading is incremental: `internal/desk/claudelog` and `internal/desk/codexlog`. The session's cost is the parent's plus the children's, including subagents removed from the tree at a new task. Prices come from `internal/desk/rates` (Claude and OpenAI). `costExact` is `false` if a model has no known price. Rates can be overridden in `desk.prices`.
5. **Keeps the journal.** Each event has a growing `seq`; the daemon keeps 500. An identical `needs_you` within the next 10 s is discarded. The `GET /desk/v1/events` stream resumes from `Last-Event-ID`.
6. **Passes sessions to `/v1`.** A hook from a Claude session that `/v1` doesn't know adds it as an external agent, with the same id `syncLive` would use, and runs it through `claude.Apply`. So `/v1` sees it as `waiting` too. `syncLive` doesn't remove it while its hooks arrive. Sessions started by the deck (tmux) already have their hooks and aren't touched.

## States

| Event | Effect |
|---|---|
| `UserPromptSubmit` | parent `working`. If the prompt is a `<task-notification>` (F8) the task continues: title and timer don't change |
| `PreToolUse` | node `working` with the activity; `AskUserQuestion` leads to `needs_attention` (`question`) |
| `PermissionRequest` | node `needs_attention` (`permission`), request open in the broker. No request is opened for `AskUserQuestion` |
| `Notification` | `permission_prompt` leads to `permission`, `elicitation_dialog` and `agent_needs_input` lead to `input`; nothing if the node is already waiting. `idle_prompt` closes a turn left open |
| `SubagentStart` / `SubagentStop` | child `working` / `completed` with `lastMessage`, duration and cost |
| `Stop` | the turn is over. The task ends (`completed`, `task_done`) only if `background_tasks` is empty (F7) **and** there is no background subagent result still to be read. Otherwise the parent stays `working` |
| `StopFailure` | parent `needs_attention` (`error`) |
| `PreCompact` / `PostCompact`, `SessionStart` with `compact` | activity "Compact", then the previous state |
| `SessionEnd`, or no hook at all and the Claude process is gone (checked on the daemon's timer) | requests closed, nodes `completed`, session `ended`; it leaves the tree after 10 minutes |
| Codex without `background_tasks` | the task ends with the last `SubagentStop` after the parent's `Stop`; `Interrupt` sets the parent to `idle` |

A `completed` node becomes `idle` after a while (subagent 5 minutes, parent 10), or when the app asks for its `focus-target`. A parent left `working` after its turn, with nothing left to wait for, closes after 90 s without events.

## Commands

```sh
agentctl install-hooks [claude|codex|all] [--dry-run] [--yes]
agentctl uninstall-hooks [claude|codex|all] [--dry-run] [--yes]
agentctl hooks status
agentctl hook claude|codex          # run by Claude and Codex, not by people
```

- `install-hooks` writes only the deck's groups in `~/.claude/settings.json` (or `$CLAUDE_CONFIG_DIR`) and in `~/.codex/hooks.json` (or `$CODEX_HOME`). It recognises its own groups by the URL `…/desk/v1/hooks/claude` or the command `agentctl … hook claude|codex`. A second run changes nothing. Before writing it makes a backup `settings.json.desk-YYYYMMDD-HHMMSS.bak` (with `-2`, `-3`… if in the same second), writes atomically and keeps the order of the keys. Without `--yes` it asks for confirmation; `--dry-run` shows the diff and writes nothing.
- For Codex, events that need no answer have `async: true`. `hooks status` says `untrusted` until Codex has approved the hooks, that is until `config.toml` has a table `[hooks.state."…hooks.json:<event>:<group>:<handler>"]` with a `trusted_hash` for each one (F17).
- `agentctl hook codex|claude` always exits with 0, within 2 s if the daemon isn't there. It writes to stdout only the decision of a `PermissionRequest`. It uses no shell.
- The data folder is `~/.local/share/nido` (on Windows `%LOCALAPPDATA%\nido`) and the loopback port is `7350`. Nothing listens on the network until `agentctl computers share`, by default on `:7353` ([several computers](computers.md)).

## Configuration (`config.json`, block `desk`)

```json
{ "desk": { "permissionWaitSeconds": 45, "subagentKeepSeconds": 300, "completedKeepSeconds": 600,
            "endedKeepSeconds": 600, "quietDropHours": 24,
            "roles": { "security-auditor": "reviewer" },
            "prices": { "gpt-5.5-codex": { "input": 1.25, "output": 10, "cacheRead": 0.125 } } } }
```

## Known limits

- `surface` and `focus-target` depend on the session's PID, which comes from `claude agents --json` (in the old `agentctl` an upstream watcher reads it, in the new one `internal/desk/service`, after the files of the open sessions; it is missing without the `claude` CLI). The type (`desktop`/`cli`) is inferred from the process chain (H9): **to be verified** on real Windows and macOS. Codex has no PID: the deep link `codex://threads/<id>` remains.
- Sessions already open before `install-hooks` appear in the tree only at their first hook. Claude reads the hooks when the session starts: it probably has to be reopened (to be verified).
- `nodes/{id}/text` always answers `fallback: clipboard`: there is no direct send yet (Phase 5). Copying is not sending.
- `lastMessage` is a preview of at most 1,000 characters (see [VOICE-PILOT.md](VOICE-PILOT.md)).
- Codex: not verified whether the parent's rollout includes the subagents' usage (possible double counting). With `async: true` the order of events isn't guaranteed. The format of the trust key was read from the sources and not tried.
- A Claude account other than the default one (upstream `accounts`) gets no hooks: `install-hooks` writes only in the current configuration folder.
- The first read of a very long transcript slows the processing of later events; hooks are still answered at once.
