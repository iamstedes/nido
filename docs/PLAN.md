| 3 | **Actual capabilities** (done). Contract **1.4**: `server.agents` (the daemon finds `claude` and `codex`). In Settings, "Tools": for each one found, status, reading, bring to front, copy, direct send, **before** any session. For Codex no "yes" until tested with a real one. | `backend/internal/desk/agents.go`, `derive.ts`, `AgentsPanel.svelte` | No "yes" the daemon hasn't verified; "not found" says what is missing. | Real for detection on Linux; Codex detection only; macOS and Windows to try |
# Nidō — desktop implementation plan

For product decisions, the 0.2–1.0 milestones and test status, start from
[Nidō's roadmap](PRODUCT.md). The phases below keep the original technical planning.

The current work uses a single Tauri app for Linux, Windows 11 and macOS. On Linux
the initial reference is Debian 13 with XFCE on X11. To reproduce the tests see
[Linux build and testing](../desktop/README.md#linux-debian-13-and-xfce). Check the same revision on
each system before declaring feature parity.

> Plan for Windows 11 and macOS 26: desktop overlay (Tauri) with a
> parent → subagents tree, inspector, permissions from the deck, window focus and voice (Piper + whisper.cpp).
>
> **Initial plan approved** (§7). For the starting checks and parallel work see [phase0/report.md](phase0/report.md) and §7.1.
> The "Phase 0" notes in this document report what has already been verified.
> **Base analyzed:** starting code at commit `7a3fd0e` (6 December 2026).

## Legend

Every statement in the document has one of three labels:

- **[V-code]**: verified by reading the upstream code (I name the file).
- **[V-doc]**: verified against the official documentation or the tool's sources (Claude Code: *Hooks*
  page on code.claude.com; Codex: sources of `openai/codex`, `codex-rs/hooks`, read on 10/12/2026).
- **[HYPOTHESIS]**: to verify in Phase 0.

---

## 0. Things to know before approving

Before the plan, five discoveries that change some decisions already taken:

1. **License [V-code].** At the analyzed commit upstream contains no `LICENSE` file, and
   `packaging/linux/copyright` explicitly says `License: none-yet — The repository has no licence
   file yet`. You wrote that the license is verified: maybe there is an agreement with the author or a license
   added afterwards. Without a license "all rights reserved" applies, and GitHub allows forking but not
   modifying or redistributing. I ask you to confirm it before Phase 0 (see Open questions, D1).
2. **Codex has no HTTP hooks [V-doc].** In `codex-rs/hooks` the handler types are only `command`,
   `mcp_tool`, `prompt` and `agent`. So for Codex ingestion goes through a `command` hook that launches
   `agentctl.exe hook codex`: it is a Go binary, so no bash, and it works natively on Windows.
   For Claude the `http` hooks remain, as decided.
3. **Codex has more events than those listed [V-doc]:** `SessionStart`, `UserPromptSubmit`,
   `PreToolUse`, `PermissionRequest`, `PostToolUse`, `PreCompact`, `PostCompact`, `SubagentStart`,
   `SubagentStop`, `Stop`, `Interrupt` (plus `SessionEnd`). This allows a state machine almost
   equal to Claude's.
4. **Upstream today receives no hooks from hand-started sessions [V-code].** `agentctl hook` forwards
   the event only if `AGENTSTERM_ID` is present (`cmd/agentctl/main.go:314`), that is only for agents
   the deck starts in tmux. External sessions, including the Claude desktop app, are only
   "observed" through transcripts and `claude agents --json`, and the upstream roadmap says so: *"needs you"
   isn't visible without hooks*. So global hooks are really the new part of the fork.
5. **On Windows upstream neither starts nor controls agents [V-code].** `internal/tmux/run_windows.go`
   returns `ErrUnsupported`, `processTTYs` on Windows is empty and there's no focus. On the other hand
   **the daemon compiles** for `windows/amd64` and `darwin/arm64` (verified here with `CGO_ENABLED=0 go build`).

---

## 1. Current architecture of nido (summary)

### 1.1 Components

| Part | What it does | Reuse in the fork |
|---|---|---|
| `backend/cmd/agentctl` | a single binary: daemon (`serve`), CLI, `hook`, `statusline`, `mcp`, `install` as a service | **yes**, extended |
| `backend/internal/daemon` | orchestration: watchers (live, codex, orca, herdr, cmux), actions (answer, focus, interrupt), `Hook()` | **yes**, with extensions in separate files |
| `backend/internal/claude` | `hooks.go` (state machine from hooks), `transcript.go` (JSONL tail, tokens, cost, model, last answer), `subagents.go` (subagent lifecycle from the transcript), `live.go` (`claude agents --json`, process scan) | **yes**, almost all |
| `backend/internal/codex` | Codex app and CLI threads from the `~/.codex/sessions/…/rollout-*.jsonl` rollouts (sqlite3 optional, absent on Windows) | **yes** |
| `backend/internal/store` | `Entry` (Agent + internal state), persistence, `Subscribe()` for SSE, "Needs you" grid, time worked (`worked.go`) | **yes** |
| `backend/internal/model` | v1 protocol wire types (`Agent`, `Prompt`, `Subagent`, `Tokens`…) | **yes**, unchanged |
| `backend/internal/server` | `/v1` API on three listeners: unix socket (hooks, CLI, app), `127.0.0.1:7340` (web, cookie) and `:7341` (TLS 1.3 with client certificate) | **yes** + new `/desk/v1` namespace |
| `backend/internal/pricing` | Claude rates per million tokens, cost and context window | **yes** + OpenAI rates |
| `backend/internal/proc` | processes, `Open()`, CPU, with `_windows.go` variants | **yes** |
| `backend/internal/web/static` | `deck-core.js`, `pets.js`, `pet-poses.js`: pixel art in **pure JS, without DOM** | **yes**, in the Tauri UI (if the license allows) |
| `clients/flutter`, `clients/macos`, `firmware/`, `link/`, `ble/`, `telegram/` | Flutter UI, menu bar app, ESP32 boards, Deck Link, Telegram | **no**: they stay in the repo, intact and out of the build, to ease merges from upstream |
| `packaging/windows/nido.iss` | per-user Inno Setup installer, without administrator | to be replaced by Tauri's bundler (Phase 6) |

### 1.2 Model and states [V-code]

- `model.Agent`: `id`, `status` (`starting | running | waiting | idle | error | exited`), `activity`
  (tool and detail), `waiting` (`Prompt` with `kind` `permission | question | input` and options),
  `tokens` (input, output, cacheRead, cacheWrite), `context`, `costUsd`, `turns`, `unseen` (turn
  finished and not looked at yet), `subagents[]`, `startedAt`, `statusSince`, `lastActive`.
- **Subagents are not agents**: `model.Subagent` has only `{id, title, type, tool}` and appears
  only while it works. It has no tokens, cost, duration or state of its own. The lifecycle is rebuilt
  from the main transcript (`async_launched`, `task-notification`, `resumedAgentId`) and from the files
  `<session>/subagents/agent-<id>.jsonl` with `.meta.json` (`agentType`, `description`).
- The transitions are in `claude.Apply` (`hooks.go`): `UserPromptSubmit`/`PreToolUse` lead to
  `running`, `PermissionRequest` and `Notification(permission_prompt | elicitation_dialog)` lead to
  `waiting`, `Stop` leads to `idle` + `unseen` (or stays `running` if there are background
  subagents), `SessionEnd` leads to `exited`. Events with `agent_id` are attributed to the
  subagent and don't change the parent's state, except attention requests.
- `claude.Settle` closes the turns that hooks didn't close, by reading the transcript (Esc, lost
  hooks).

### 1.3 API and events [V-code, `docs/protocol.md`]

- `GET /v1/state` and `GET /v1/events` (SSE): a `state` event with **the full state** at every
  change (debounce of about 150 ms), plus `: ping` every 15 s. There are no deltas.
- Actions: `POST /v1/agents/{id}/answer | prompt | focus | interrupt | dismiss`.
  `answer` **types the key in the terminal** (tmux, herdr, cmux, Orca). For external sessions
  it returns an error.
- Upstream rule (`AGENTS.md`): every new field of `Agent` or `/v1` endpoint requires the
  corresponding one in `link.proto`, otherwise a test fails. **That is why the fork doesn't touch `/v1`.**
- There is already a safe way to modify Claude's `settings.json`: `claude/accountstatus.go`
  preserves key order, backs up to `settings.json.nido.bak` and writes
  atomically. I reuse it for `install-hooks`.

### 1.4 State on Windows [V-code + README]

| Function | Upstream Windows |
|---|---|
| daemon build, service at startup, updates, unix socket (`%LOCALAPPDATA%\nido\agentd.sock`) | yes (never tried on a real PC) |
| observed Claude sessions (`claude agents --json`, or processes via PowerShell) | yes, without TTY |
| starting agents, typing into terminals, jumping to the window | **no** |
| tray app | **no** (opens the browser) |

### 1.5 Tests

`go vet ./...` is clean. `go test ./...` passes in 34 packages out of 35. Here only
`daemon/TestWatchedHandStartedSession` fails, which depends on the process scan in the container: it is an
environment problem, not a code one. To recheck on real macOS and Windows in Phase 0.

---

## 2. Target architecture

### 2.1 Diagram

```mermaid
flowchart LR
  subgraph Tools["Agents (Windows / macOS)"]
    CD["Claude Desktop app<br/>(Code tab)"]
    CC["Claude Code CLI"]
    XD["Codex app"]
    XC["Codex CLI"]
  end

  subgraph Disk["Local files"]
    CT["~/.claude/projects/**/*.jsonl<br/>+ subagents/agent-*.jsonl"]
    XT["~/.codex/sessions/**/rollout-*.jsonl"]
  end

  subgraph Daemon["agentctl serve (Go, sidecar)"]
    HIN["/desk/v1/hooks/claude<br/>(HTTP, loopback + token)"]
    HCX["/desk/v1/hooks/codex<br/>(unix socket)"]
    PERM["Permission broker<br/>(pending requests + timeout)"]
    TREE["internal/desk: tree<br/>Session → Agent(parent_id)"]
    UP["upstream: store + claude.Apply<br/>+ Tail + Subagents + codex"]
    EVJ["Event journal<br/>(subagent_done, needs_you, task_done)"]
    SSE["/desk/v1/events (SSE)<br/>+ /v1 unchanged"]
  end

  subgraph App["Nidō (Tauri)"]
    RS["Rust core: SSE client (unix socket),<br/>tray, hotkey, focus Win32/AppKit"]
    UI["Webview: pixel-art overlay,<br/>tree, inspector"]
    TTS["TTS queue → Piper"]
    STT["PTT → whisper.cpp → command router"]
  end

  CD & CC -- "http hook" --> HIN
  XD & XC -- "command hook:<br/>agentctl hook codex" --> HCX
  CD & CC -. writes .-> CT
  XD & XC -. writes .-> XT
  CT & XT -. tail .-> UP
  HIN & HCX --> UP --> TREE --> EVJ --> SSE
  HIN & HCX <--> PERM
  SSE --> RS --> UI
  RS --> TTS
  STT --> RS -- "decision / text" --> PERM
  RS -- "window focus" --> CD & CC & XD & XC
```

### 2.2 Decisions (yours, with the clarifications that emerged)

| # | Decision | Clarification |
|---|---|---|
| 1 | Tauri 2 shell | The Rust core talks to the daemon **through the unix socket**, which also exists on Windows 10 1803+ [V-code], and forwards events to the webview. This way no cookies, exposed ports or pairing are needed: it is the same trust model as upstream's menu bar app. |
| 2 | Daemon as a sidecar | Upstream installs `agentctl` as a **login service**, active even with the app closed. As a sidecar the daemon lives only with the app. When the daemon is down, a Claude HTTP hook fails non-blockingly and Claude carries on normally [V-doc]; `agentctl hook codex` exits right away with 0. I propose the sidecar as default and the login service as an option (D4). **The fork uses its own data folder and ports** (e.g. `nido`, `127.0.0.1:7350`), so it can coexist with an installed original nido. |
| 3 | Global hooks | Claude: `type: "command"` with `agentctl hook claude` since 20 December 2026 (before `type: "http"`: with the daemon off Claude showed an error at every event, see §3.1). Codex: `type: "command"` with `agentctl hook codex` (see §0.2). |
| 4 | Tokens from transcripts | `claude.Tail` is reused on the main transcript **and on every `subagents/agent-<id>.jsonl`** (exact path in `SubagentStop.agent_transcript_path` [V-doc]). For Codex `token_count` is read from the rollouts. |
| 5 | Permissions from the deck | The HTTP request's response, or the stdout of `agentctl hook codex`, is used. On expiry it answers 2xx with an empty body, or exit 0 without output: **[HYPOTHESIS]** the app then shows its own dialog (the doc doesn't say so explicitly). |
| 6 | Window focus | **The Tauri process** does it, not the daemon. A click on the deck makes the app the foreground process, and on Windows the foreground process can hand over the foreground (`AllowSetForegroundWindow` and `SetForegroundWindow`): it is the most reliable way around the foreground lock. The daemon only provides the target (app type, PID, process chain). |
| 7–8 | Piper, whisper.cpp | In the Tauri process, behind the `TtsEngine` and `SttEngine` interfaces. |

### 2.3 New and modified modules

The principle: **add files, don't rewrite them.** Changes to upstream files are small and
isolated (registration of watchers, routes and commands).

```
backend/
  internal/desk/                 NEW: everything specific to the fork
    tree.go                      Session → Agent tree, derived states, timers
    claudehook.go                Claude event → tree mapping (+ forwarding to claude.Apply)
    codexhook.go                 Codex event → tree mapping
    broker.go                    pending permission requests (channels, timeouts, cancellation)
    journal.go                   semantic events for voice and notifications (ring buffer + progressive id)
    usage.go                     tokens and cost per subagent (tail of the subagents/ files)
    roles.go                     agent_type → role/avatar (configurable)
    install.go                   install-hooks / uninstall-hooks (reuses settingsDoc + backup)
    server.go                    /desk/v1/* routes (registered by server.go with 3 lines)
  internal/codex/hooks.go        NEW: parsing of Codex hook payloads
  internal/pricing/openai.go     NEW: GPT/Codex rates (table overridable from config)
  cmd/agentctl/desk.go           NEW: `hook codex`, `hook claude` (fallback), `install-hooks`,
                                 `uninstall-hooks`, `hooks status`
  internal/daemon/desk.go        NEW: connects desk.Tree to the store and the watchers
  internal/server/server.go      MINIMAL CHANGE: mounts /desk/v1 on unix and loopback
  cmd/agentctl/main.go           MINIMAL CHANGE: starts desk, new subcommands
desktop/                         NEW: Tauri 2 app
  src-tauri/
    src/daemon.rs                sidecar start, health check, restart
    src/sse.rs                   SSE client on unix socket → Tauri events
    src/focus/{windows,macos}.rs window focus
    src/voice/tts/{mod,piper}.rs TtsEngine trait + queue
    src/voice/stt/{mod,whisper}.rs SttEngine trait + PTT
    src/input/{pty,clipboard}.rs text sending
    tauri.conf.json              sidecar `binaries/agentctl-<triple>`, tray, always-on-top
  src/                           UI (TypeScript + Svelte 5 + Vite)
    lib/pixel/                   reuse of pets.js / deck-core.js (see D1)
    components/{Deck,AgentNode,Inspector,PermissionCard,Settings}.svelte
  resources/voices/, models/     downloaded at first start, not in the repo
docs/PLAN.md, docs/desk-protocol.md, docs/phase0-report.md
```

### 2.4 Tree model

```go
// internal/desk/tree.go
type Session struct {
    Key       string    // "claude:<session_id>" | "codex:<session_id>"
    Harness   string    // claude | codex
    Surface   string    // desktop | cli | unknown   (from Phase 0: how to tell them apart)
    Cwd       string
    DeckID    string    // id of the corresponding upstream Agent (links /v1 and /desk/v1)
    RootID    string    // id of the parent node
    PID       int       // from `claude agents --json` / process scan; 0 if unknown
}

type Node struct {
    ID         string     // root: "<sessionKey>"; subagent: "<sessionKey>/<agent_id>"
    ParentID   string     // "" for the parent
    SessionKey string
    AgentType  string     // "Explore", "general-purpose", "Plan", custom…; "main" for the parent
    Role       string     // explore | coder | reviewer | planner | generic (roles.go)
    Title      string     // task description (meta.json / SubagentStart / prompt)
    State      DeskState  // WORKING | NEEDS_ATTENTION | COMPLETED | IDLE
    Activity   *model.Activity
    Attention  *Attention // reason, prompt, open permission request
    Tokens     model.Tokens
    CostUSD    float64
    CostExact  bool       // false if the model isn't in the table
    StartedAt  time.Time
    EndedAt    time.Time  // zero if in progress → live timer
    ActiveFor  time.Duration // actual time in WORKING (for the parent: worked.go)
    Transcript string
    LastMessage string    // last_assistant_message of SubagentStop/Stop
}
```

**State mapping.** Upstream remains the source of truth for the parent:

| DeskState | Parent (from `model.Agent`) | Subagent |
|---|---|---|
| `WORKING` | `starting`, `running` (also `Background`) | between `SubagentStart` and `SubagentStop`, with no open requests |
| `NEEDS_ATTENTION` | `waiting` (permission, question, input) or `error` | event asking for attention with its `agent_id` (upstream `WaitAgent`) |
| `COMPLETED` | `idle` + `unseen` (turn finished, not yet seen) or `exited` | after `SubagentStop`, stays visible N minutes (configurable), then archived |
| `IDLE` | `idle` already seen | — |

---

## 3. Event contract

### 3.1 Claude Code input (HTTP hook) — [V-doc] unless indicated

> **Changed on 20 December 2026.** All events now use a `command` hook with `args`
> (`agentctl`, `["hook", "claude"]`) towards the unix socket. The `http` configuration below is the
> previous one: it still works and `install-hooks` replaces it. Reason: with an `http` hook a
> refused connection is always a visible error in Claude and the documentation offers no option
> to silence it; in a session served to claude.ai it even blocks commands (below). Events, fields and responses don't change.

Configuration written by `install-hooks` into `~/.claude/settings.json`, **only with your explicit
consent**:

```jsonc
{
  "hooks": {
    "PermissionRequest": [{ "matcher": "*", "hooks": [{
      "type": "http",
      "url": "http://127.0.0.1:7350/desk/v1/hooks/claude",
      "headers": { "X-Desk-Token": "<generated token>" },  // literal: see R5
      "timeout": 90                                          // > the deck's wait (default 45 s)
    }]}],
    "PreToolUse":  [{ "matcher": "*", "hooks": [{ "type": "command", "command": "\"…agentctl\" hook claude", "timeout": 10 }]}],
    // since 20 December 2026 PreToolUse also goes through agentctl: see below
    "SessionStart": [{ "hooks": [{ "type": "command", "command": "\"…agentctl\" hook claude", "timeout": 5 }]}]
    // Phase 0 (F2): SessionStart doesn't arrive with an http hook, only with a command one
    // + UserPromptSubmit, PostToolUse, PostToolUseFailure, PermissionDenied, Notification,
    //   SubagentStart, SubagentStop, Stop, StopFailure, PreCompact, PostCompact, SessionEnd
  }
}
```

- Every added group carries a marker (URL `…/desk/v1/hooks/claude`) that lets
  `uninstall-hooks` remove **only** its own groups and leave the user's hooks intact.
- Every `command` group of the deck is recognized by `agentctl … hook claude`, for the same reason.
- `onFailure` is **never** set: with the default, a failure blocks nothing [V-doc]. **Exception
  verified on 20 December 2026 on macOS:** in a session served to claude.ai (a cloud session
  using the Mac via Remote Control) an `http` `PreToolUse` hook that doesn't find the daemon (Nidō closed
  or `daemonMode: external` without a service) blocks every command with "gave no verdict"; with the daemon
  on the command goes through. That is why `PreToolUse` goes through `agentctl hook claude`, which with the
  service off exits right away (0, no output: about 6 ms on Linux). The same
  day the other events went through it too (note at the top of this section). After the update `hooks status` says `outdated` until the
  hooks are reinstalled.
- Common fields [V-doc]: `session_id`, `prompt_id`, `transcript_path`, `cwd`, `permission_mode`,
  `hook_event_name`, `agent_id` and `agent_type` (present when the event comes from a subagent).

| Event | Fields used | Effect on the tree | Journal |
|---|---|---|---|
| `SessionStart` (`command` hook, F2) | `source`, `model`, `agent_type`, `session_title` | enriches the Session; the Session is born anyway **at the first event of any type**; `source=compact` closes compaction | — |
| `UserPromptSubmit` | `prompt` | parent → WORKING; `lastPrompt` (with secret redaction, already in upstream) | — |
| `PreToolUse` | `tool_name`, `tool_input`, `tool_use_id`, `agent_id` | node activity (parent or subagent); `AskUserQuestion` → NEEDS_ATTENTION | — |
| `PermissionRequest` | `tool_name`, `tool_input`, `permission_suggestions`, `agent_id` | node → NEEDS_ATTENTION; **the request stays open in the broker** | `needs_you` |
| `PermissionDenied` | | closes the open request | — |
| `PostToolUse` / `PostToolUseFailure` | `tool_use_id`, `agent_id` | closes the wait (answer given elsewhere), activity reset | — |
| `Notification` | `notification_type` ∈ {`permission_prompt`, `elicitation_dialog`, `agent_needs_input`, `idle_prompt`, `agent_completed`…}, `message` | attention or idle (like `claude.Apply`) | `needs_you` (deduplicated) |
| `SubagentStart` | `agent_id`, `agent_type` | creates a WORKING child node, `StartedAt` | `subagent_started` (not announced by default) |
| `SubagentStop` | `agent_id`, `agent_type`, `agent_transcript_path`, `last_assistant_message`, `background_tasks` | child → COMPLETED, `EndedAt`, final token tail | `subagent_done` |
| `Stop` | `last_assistant_message`, `background_tasks` | empty `background_tasks` → parent COMPLETED; otherwise stays WORKING for the children (F7) | `task_done` only with empty `background_tasks` |
| `StopFailure` | | parent → NEEDS_ATTENTION (error) | `needs_you` (error) |
| `PreCompact` / `PostCompact` | `trigger` | "Compact" activity | — |
| `SessionEnd` | `reason` | parent → COMPLETED/exited; open children are closed | — |

Phase 0 note: `UserPromptSubmit` also arrives for the completion notifications of background subagents
(`<task-notification>`, F8): they must be recognized and not treated as a new prompt.

**HTTP response**

- All events except `PermissionRequest`: `204`/`200` with empty body, within a few milliseconds
  (processing is asynchronous).
- `PermissionRequest`: the response stays pending until a decision arrives from the deck or time
  runs out.
  - allow: `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"}}}`
  - deny: `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"deny","message":"Denied from the deck"}}}`
    (the deny format follows the documented fields; the doc gives no complete example → verify in Phase 0)
  - deck timeout, deck closed or error: `200` with empty body, that is "no decision".
    **[HYPOTHESIS H3]** the app then shows its dialog.
  - No `updatedPermissions` ("always allow") in the MVP: it would write to the user's
    settings. Possible later, as an explicit option.

### 3.2 Codex input (command hook) — [V-doc] from the `codex-rs/hooks` sources

```jsonc
// ~/.codex/hooks.json (on Windows %USERPROFILE%\.codex\hooks.json; or CODEX_HOME)
{ "hooks": {
    "PermissionRequest": [{ "hooks": [{ "type": "command",
        "command": "\"C:\\…\\agentctl.exe\" hook codex", "timeout": 90 }]}],
    "SessionStart": […], "UserPromptSubmit": […], "PreToolUse": […], "PostToolUse": […],
    "SubagentStart": […], "SubagentStop": […], "Stop": […], "PreCompact": […], "PostCompact": […]
} }
```

- Format of `hooks.json` **[V-doc, Phase 0 F13]**: `{"description"?, "hooks": {"<Event>": [{"matcher"?,
  "hooks": [{"type": "command", "command", "commandWindows"?, "timeout"?, "async"?, "statusMessage"?,
  "onFailure"?}]}]}}`. For events that ask for no response `"async": true` is used.
- Trust: changing the command changes the hash and requires a new approval (F17), so
  `agentctl` must stay at a stable path from one update to the next.
- **Trust [V-doc]:** Codex computes a hash of unmanaged hooks and runs them only after
  the user's approval (`hook_trusted_hash`, `bypass_hook_trust`). An administrator can
  impose `allow_managed_hooks_only` in `requirements.toml`. `install-hooks` says so clearly and
  `hooks status` shows whether Codex approved them **[HYPOTHESIS H7: how to read it]**.
- Payload: `PermissionRequest` → `session_id`, `cwd`, `model`, `permission_mode`, `agent_id`,
  `agent_type`, tool and input. `SubagentStart` → `agent_id`, `agent_type`, `transcript_path`,
  `turn_id`. `SubagentStop` → in addition `agent_transcript_path`, `last_assistant_message`,
  `stop_hook_active`.
- Output for `PermissionRequest`: `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"|"deny","message":"…"}}}`.
  `updatedInput`, `updatedPermissions` and `interrupt` are **reserved** and Codex refuses them. They must not be sent.
- `agentctl hook codex`: reads stdin (max 1 MiB) and POSTs it to the unix socket
  (`/desk/v1/hooks/codex`). For `PermissionRequest` it waits for the response and writes it to stdout; for
  everything else it writes nothing. **It always exits with 0**, and within 2 s if the daemon doesn't answer.
  It uses no shell or bash.

### 3.3 Output towards the UI — `/desk/v1` (only unix socket and loopback, never on the network)

| Method | Path | Content |
|---|---|---|
| GET | `/desk/v1/tree` | `{ sessions: [Session & { nodes: Node[] }], journalSeq }` |
| GET | `/desk/v1/events` | SSE: `tree` (full state, 150 ms debounce, like upstream), `journal` (one semantic event at a time, with `seq`), `permission` (request opened or closed) |
| POST | `/desk/v1/permissions/{reqId}` | `{"decision":"allow"\|"deny","message"?}` → `204`; `409` if already closed or expired |
| POST | `/desk/v1/nodes/{id}/focus-target` | `{kind: "claude-desktop"\|"codex-desktop"\|"terminal", pid, processChain[], cwd}`: Tauri does the focusing |
| POST | `/desk/v1/nodes/{id}/text` | `{"text": "..."}` → the PTY if the session is managed by the deck (§5), otherwise `422` with `fallback: "clipboard"` |
| POST | `/hooks/v1/install`, `/hooks/v1/uninstall`, GET `/hooks/v1/status` | like the CLI; the UI always asks for confirmation before writing |
| POST | `/desk/v1/hooks/claude` | hook input (loopback only, `X-Desk-Token` header) |
| POST | `/desk/v1/hooks/codex` | hook input (unix socket only) |

Journal event:

```jsonc
{ "seq": 412, "at": "2026-12-10T14:03:11Z",
  "kind": "subagent_done" | "needs_you" | "task_done" | "subagent_started" | "error",
  "nodeId": "claude:3f…/agent-def456", "sessionKey": "claude:3f…",
  "agentType": "Explore", "role": "explore", "title": "map the retry paths",
  "reason": "permission" | "question" | "input" | "error" | null,
  "detail": "npm test",   // already redacted
  "durationMs": 81234, "costUsd": 0.42 }
```

`/v1` stays **identical**, so upstream's web interface keeps working on the same
daemon.

---

## 4. Roadmap

Indicative estimates for one person: S ≤ 2 days, M 3–5, L 1–2 weeks.

### Phase 0 — Initial checks (M)

**Goal:** to know what really arrives before writing logic.

**Tasks**

1. Repo preparation (after your approval): import upstream with history
   (`git remote add upstream …`, merge with `--allow-unrelated-histories` into the fork's `main`),
   so future merges from upstream stay simple. Add `docs/PLAN.md`.
2. Build and test of the daemon **on a real Windows 11** and on macOS 26: `go build`, `go vet`, `go test ./...`
   (noting the tests that depend on tmux or pty). Start `agentctl serve` and check the unix
   socket on Windows.
3. `agentctl hook-probe`: a **temporary** command in a separate file, which opens an HTTP endpoint on
   loopback and saves every raw payload, headers included, into `probe/<date>.jsonl`. For Codex
   it uses a `command` that saves stdin.
4. With your explicit permission, file by file: configure the hooks **in a test profile**.
   For Claude `CLAUDE_CONFIG_DIR` pointed at a test folder is best, if the desktop app
   honors it; otherwise the real `settings.json` with backup. For Codex, a test `CODEX_HOME`.
5. Scenarios to record in each of the four cases (Claude Desktop, Claude CLI, Codex app, Codex CLI)
   on both OSes:
   - simple prompt, then tool, then Stop;
   - permission request: **does the app's window appear while the hook is waiting?** What happens
     if I answer from the app? And if the hook answers empty, allow or deny? (H3, H4)
   - 2–3 subagents in parallel, one in background, one asking a permission;
   - question (AskUserQuestion), compaction, interruption with Esc, closing.
6. Transcripts: where subagent files end up (Claude: `<session>/subagents/agent-*.jsonl` and
   `.meta.json` [V-code]; Codex: separate rollouts? linked to the parent how?), whether **subagent
   usage is included or excluded** from the main transcript (H8), and how to tell Desktop from CLI
   (`entrypoint` field? parent process?) (H9).
7. PIDs and windows: `claude agents --json` on Windows (with `pid`), process chain up to the
   window (Windows Terminal, conhost, VS Code), Claude app process and Codex app process.
8. Voice: test Piper with the Italian voice (existence of `it_IT-serena-high`, H10) and latency;
   whisper.cpp `small` and `medium` on the two PCs.

**Output:** `docs/phase0-report.md`, with an event × surface × OS table (arrives / doesn't arrive /
fields), the anonymized fixtures in `backend/internal/desk/testdata/` (no real paths, names or
hosts, as `AGENTS.md` asks) and the decisions updated.

**Acceptance criteria:** every hypothesis H1–H12 is confirmed or disproved, with a test;
the daemon runs on real Windows; there are fixtures for every event used in Phase 1.

**Risks:** the Codex app doesn't run user hooks or requires approval at every change;
the Claude desktop app ignores `CLAUDE_CONFIG_DIR` (then we work on the real file, with backup).

### Phase 1 — Backend (L)

**Goal:** the daemon exposes a correct tree in real time and mediates permissions.

**Tasks**

1. `internal/desk`: `tree.go`, `claudehook.go` and `codexhook.go`, which map the payload onto a
   common internal event and then onto the tree.
2. Automatic adoption: a hook from an unknown session creates the upstream `Entry` as an external
   observed session (`External: true`, `tool: claude|codex`), reusing the logic of
   `AddLive`/`syncLive`, and passes it to `claude.Apply`. So `/v1` too finally sees `waiting`.
   Duplicates with `syncLive` are avoided via `SessionID`.
3. `broker.go`: `reqId → chan Decision` map, configurable wait (default 45 s, < hook
   timeout), cancellation on `PostToolUse`, `PermissionDenied` or `SessionEnd`, a single decision
   (the first wins).
4. `usage.go`: incremental tail of subagent transcripts (same code as `claude.Tail` on
   a shadow `Entry`), cost per node and tree total. For Codex, `token_count` from rollouts.
5. `pricing/openai.go` and rate overrides from `config.json`; `CostExact=false` for unknown
   models.
6. `journal.go`: deduplication (same `needs_you` from `Notification` and from `PermissionRequest`),
   500-event ring, monotonic `seq`, SSE resume with `Last-Event-ID`.
7. Timers: `StartedAt`/`EndedAt` per node; for the parent, actual time from `worked.go`.
8. `install-hooks` / `uninstall-hooks` / `hooks status`:
   - idempotent: a second run changes nothing;
   - timestamped backup before every write (`settings.json.desk-YYYYMMDD-HHMMSS.bak`),
     atomic write, key order preserved (reuse of `settingsDoc`);
   - only touches the groups with the deck's marker; `--dry-run` shows the diff;
   - **no write without `--yes` or interactive confirmation.**
9. Configuration: port, data folder, permission wait, subagent archiving, role
   map.
10. `docs/desk-protocol.md`.

**Files:** `backend/internal/desk/*` (new), `internal/codex/hooks.go`, `internal/pricing/openai.go`,
`cmd/agentctl/desk.go`, few-line changes to `internal/server/server.go` and
`cmd/agentctl/main.go`.

**Acceptance criteria**

- Tests with real Phase 0 fixtures: for every scenario, the expected state sequence of parent and
  children (table-driven tests).
- Broker tests: allow, deny, timeout → empty response, answer given from the app → canceled,
  double decision → `409`.
- `install-hooks` on example files: idempotent, keeps the user's hooks and keys, `uninstall`
  brings the file back to one equivalent to the original.
- `go vet ./...` and `go test ./...` green on Linux, macOS and Windows (CI); unchanged upstream tests
  pass.
- Overhead: less than 5 ms per non-blocking hook on the daemon.

**Risks:** format changes in transcripts or hooks (mitigation: tolerant parsing and tests
on fixtures); double counting when the same event arrives from the hook and the transcript.

### Phase 2 — Tauri app MVP (L)

**Goal:** the always-visible overlay showing the tree.

**Tasks**

1. Tauri 2 scaffold in `desktop/`, with `agentctl` as `externalBin` (sidecar) for triples
   `x86_64-pc-windows-msvc`, `aarch64-pc-windows-msvc`, `aarch64-apple-darwin`, `x86_64-apple-darwin`.
2. `daemon.rs`: start with the fork's data folder, health check on the socket, restart with backoff,
   stop on close (or leave the service active, D4).
3. `sse.rs`: HTTP client on unix socket (`hyper` + `tokio::net::UnixStream`; on Windows
   `uds_windows` or a named pipe **[HYPOTHESIS H11]**: if the unix socket doesn't work from Rust, fall back
   to loopback with a token), reconnection with 1→10 s backoff and 40 s watchdog (like upstream).
4. Overlay window: no decorations, `alwaysOnTop`, transparent, draggable, position
   remembered, a single pill that expands to show the tree. Tray with aggregate state (orange
   icon if someone is waiting for you), show/hide, settings, quit.
5. UI: session card → parent at the top, children indented; avatar per role (reused pixel art, or
   new if D1 doesn't allow it), state badge, live timer, cost.
6. Inspector: tokens in/out/cache read/cache write, cost (with "estimate"), duration, attention with
   reason and detail, actions (in Phase 2 the approve/deny buttons are disabled).

**Acceptance criteria:** with 1 parent and 5 real subagents states update in under 1 s;
the timer advances; after a daemon restart the overlay reconnects by itself; idle consumption under
1% CPU and 150 MB of RAM (app + daemon); works on Windows 11 and macOS 26.
Measurement of 19 December 2026 on an Intel Mac ([details](ram-mac-test.md#result-of-19-december-2026-intel-mac)):
at rest app + daemon 46–86 MB, rising to about 165–172 MB counting the window's WebKit
processes; right after a dictation about 368 MB, until the model is freed (5 minutes).

**Risks:** transparency and always-on-top with several monitors and different DPIs on Windows; macOS hiding
always-on-top windows in full-screen Spaces (`NSWindowCollectionBehavior` to adjust).

### Phase 3 — Attention and actions (M) — *closes the MVP*

**Tasks**

1. Approve/deny in the inspector and in the card ("needs you" highlighted), with an expiry
   countdown; when it expires the card says "answer in the app".
2. Focus:
   - Windows (`windows` crate): PID → windows map with `EnumWindows` and
     `GetWindowThreadProcessId`; for CLIs walk up the parent chain (`CreateToolhelp32Snapshot`)
     to a process with a visible window (Windows Terminal, conhost, Code). Then
     `ShowWindow(SW_RESTORE)` + `SetForegroundWindow`, called while the deck is in the foreground. As a
     backup: `AttachThreadInput` on the foreground thread, or the simulated ALT key trick.
   - macOS (`objc2-app-kit`): `NSRunningApplication(processIdentifier:).activate(options:)`. For
     CLIs activate the terminal app and, for iTerm2, the tab via TTY, reusing upstream's
     logic (`iterm2`) through the daemon.
   - Desktop apps: the **app** is brought to the front, not the single session. For Codex there is also
     the deep link `codex://threads/<id>` [V-code: `focusExternal`], maybe on Windows too **[H12]**.
3. System notifications (`tauri-plugin-notification`) for `needs_you` and `task_done`; a click opens
   the node's inspector.

**Acceptance criteria:** a permission approved from the deck unblocks the session in under 1 s, both
in Claude Desktop and in Codex, on both OSes; on expiry the app's window appears;
focus works for Claude Desktop, Codex app, Windows Terminal and macOS Terminal/iTerm2.

**Risks:** Windows foreground lock (mitigated by acting from the process that just received the click);
if the app's window appears anyway during the wait (H4), the same permission could be
decided twice. The broker cancels the request when `PostToolUse` arrives.

### Phase 4 — Voice output (M)

**Tasks**

1. `trait TtsEngine { fn synth(&self, text, voice) -> Result<Pcm>; }`; Piper implementation as
   a sidecar (`piper.exe` or `piper`, `.onnx` + `.json` voice downloaded at first use with
   SHA-256 verification); playback with `rodio`.
2. Queue: one announcement at a time, priority (`needs_you` > `task_done` > `subagent_done`), merging
   of bursts ("three subagents are done"), dropping announcements that became useless (for
   example a permission already decided), rate limit.
3. Italian templates (`desktop/src-tauri/voice/it.toml`), for example:
   - `subagent_done`: "{ruolo} ha finito: {titolo_breve}." ({role} is done: {short title}.)
   - `needs_you` (permission): "{agente} chiede il permesso di {azione}." ({agent} asks permission to {action}.)
   - `task_done`: "Il task principale di {progetto} è finito, in {durata}." (The main task of {project} is done, in {duration}.)
4. "Speaking" avatar: the UI receives `speaking{nodeId, start/end}` from the queue.
5. Settings: events to announce, silent (and temporary mute from the tray), volume, voice.

**Acceptance criteria:** no overlap with 10 events in 2 s; latency from event to
voice under 1.5 s on both PCs; changing engine requires only a new implementation of the
trait.

**Risks:** voice size (60–120 MB for a `high`); pronunciation quality of technical
names (mitigation: text normalization, for example `npm` → "enne pi emme").

### Phase 5 — Voice input (L)

**Tasks**

1. Push-to-talk with `tauri-plugin-global-shortcut` (pressed and released states), audio capture with
   `cpal` at 16 kHz mono, simple VAD to trim silences.
2. `trait SttEngine`; whisper.cpp through `whisper-rs` (or `whisper-cli` sidecar), with model
   `base`, `small` or `medium` chosen from the hardware and downloaded at first use. Language `it`.
3. Command router: short grammar before free text ("approva" approve, "nega" deny, "approva tutto"
   approve all with confirmation, "focus", "silenzio" quiet, "ripeti" repeat). If there is an open permission on the selected node, it goes
   to the broker.
4. Free text to the selected agent:
   - **CLI sessions managed by the deck:** `agentctl run claude|codex …` starts them in its own PTY
     (ConPTY on Windows, pty on macOS), which forwards input and output to the user's terminal and
     lets the deck write to it. It is the only reliable, cross-platform way;
   - **hand-started CLI sessions:** on macOS reuse iTerm2 (upstream API), on Windows
     `AttachConsole` + `WriteConsoleInput` in an **experimental** way; otherwise fall back to the
     next point;
   - **desktop apps: EXPERIMENTAL.** Text in the clipboard, app focus and simulated paste
     (`SendInput` Ctrl+V / `CGEvent` Cmd+V), **without automatic Enter** by default. On macOS
     Accessibility permissions are needed; the previous clipboard is restored.
5. Visual (and voice, if on) confirmation of the recognized text before sending, with 2 s to
   cancel.

**Acceptance criteria:** "approva" and "nega" work 95% of the time in a quiet room;
command transcription under 2 s with `small` on a modern CPU; sending to the deck-managed CLI
works on both OSes; sending to the desktop app is marked as experimental in the UI.

**Risks:** microphone permissions on macOS (entitlement and `NSMicrophoneUsageDescription`);
the simulated paste can end up in the wrong field; antivirus or EDR on Windows blocking
`SendInput` or `WriteConsoleInput`.

### Phase 6 — Distribution (M)

**Tasks:** Tauri bundler (Windows: per-user NSIS, without administrator, as upstream does today;
macOS: universal `.dmg`), auto start (`tauri-plugin-autostart`), updates
(`tauri-plugin-updater` with an Ed25519 key; a single channel for app and sidecar, replacing upstream's
updater), optional signing (Authenticode, Developer ID + notarization), CI on
`windows-latest` and `macos-latest`. On uninstall, `uninstall-hooks` is offered **with confirmation**.

**Acceptance criteria:** clean install on a Windows 11 VM and on a Mac without development
tools; update between two versions; uninstall that leaves no active hooks (or says so).

**Risks:** SmartScreen and Gatekeeper without signing; voice and STT models don't go in the installer
(size), they are downloaded at first use.

---

## 5. Cross-cutting risks

| # | Risk | Impact | Mitigation |
|---|---|---|---|
| R1 | Upstream license absent (§0.1) | blocks redistribution and pixel art reuse | the author's written confirmation or permission (D1) |
| R2 | The app's permission window doesn't appear while the hook waits (H3/H4) | delay if the user doesn't look at the deck | short wait (45 s, configurable), visible countdown, immediate voice announcement |
| R3 | Hook and transcript formats change often (fast-moving tools) | wrong states | tolerant parsing, versioned fixtures, `hooks status` showing the tool version |
| R4 | The Codex app doesn't run user hooks or requires approval | no live Codex | fallback to the rollout watcher already in upstream (state without permissions) |
| R5 | Literal token in `settings.json` | a local process could send fake events; an agent too can read the token from `settings.json` (in the Mac check, after a deny, the agent looked for the cause in the `.claude/` files by itself). Limited impact: the token only allows sending hooks, not reading or deciding; the worst case is fake events or requests in the deck | endpoint on loopback only, narrow-scope token (can only send hooks, not read or act), rotation with `install-hooks --rotate`; the deny message asks the model not to investigate the block nor read the hook configuration |
| R6 | Double counting of tokens (parent and subagents) | inflated costs | verify H8 in Phase 0 and a dedicated test |
| R7 | Merge conflicts with upstream | maintenance | changes confined to `internal/desk` and `desktop/`; few-line patches to `server.go`/`main.go`; periodic merge |
| R8 | Focus on Windows (foreground lock, Windows Terminal with several tabs) | the window is activated, not the tab | state it; for tabs `wt.exe focus-tab` is evaluated later |
| R9 | Daemon as sidecar: no state with the app closed | history is lost | optional login service (D4); state is rebuilt from the transcripts anyway |

## 6. Hypotheses to verify in Phase 0

| # | Hypothesis |
|---|---|
| H1 | The `http` hooks of `~/.claude/settings.json` fire in the Claude desktop app on **Windows and macOS** (the doc says "Desktop app" in general) |
| H2 | The Codex app (Windows and macOS) runs the hooks of `~/.codex/hooks.json` like the CLI |
| H3 | `PermissionRequest` with an empty response brings up the normal permission window (Claude and Codex) |
| H4 | The permission window **doesn't** appear while the hook is waiting (or it appears and "the first wins") |
| H5 | `deny` with `message` is shown to Claude and Codex as the reason, without interrupting the session |
| H6 | Exact structure of Codex's `hooks.json` (matcher, name of the timeout field) |
| H7 | How Codex hook trust is seen and granted from the app and the CLI |
| H8 | Subagent token usage is **excluded** from Claude's main transcript (only in `subagents/`); Codex: how subagents are recorded in rollouts |
| H9 | How to tell a Desktop session from a CLI one (payload or transcript field, parent process) |
| H10 | The Piper voice `it_IT-serena-high` exists: in the catalog I know there are `it_IT-paola-medium` and `it_IT-riccardo-x_low`, to check |
| H11 | The unix socket works from Rust on Windows (otherwise loopback with token) |
| H12 | `codex://threads/<id>` works on Windows too |

## 7. Decisions (10/12/2026)

| # | Decision |
|---|---|
| D1 | License: confirmed by the user, proceed |
| D2 | Upstream history imported into the repo; Flutter, firmware and the like stay intact but out of the build |
| D3 | Codex via `command` hooks (`agentctl hook codex`): forced, Codex has no HTTP hooks |
| D4 | Daemon as a **sidecar** (stops with the app), with a setting to keep it as a login service |
| D5 | Wait on permissions **45 s** (configurable), then the app decides with its window |
| D6 | Phase 0 with project hooks in a test folder; no global file touched |
| D7 | UI in **Svelte 5 + TypeScript + Vite** (proposed default, accepted) |
| D8 | Roles: explore, coder, reviewer, planner, generic; configurable `agent_type → role` map (proposed default, accepted) |
| D9 | UI in Italian, with texts in a translation file from the start (proposed default, accepted). Since December 2026 the UI is in English and Italian |

## 7.1 Parallel work

The contract between daemon and app is in [desk-protocol.md](desk-protocol.md), with a mock daemon
(`agentctl desk-mock`) that follows it. **`main` is the working branch**: every session starts from `main`,
works on its own branch and opens a PR to `main`. Up to milestone 0.3 it used an integration
branch: it is now level with `main` and no longer used.

| Session | Branch | Work | Folders |
|---|---|---|---|
| A — Backend | `claude/desk-backend` | Phase 1 | `backend/internal/desk/` (except `api/`, `mock/`, `probe/`), `backend/cmd/agentctl/desk*.go` |
| B — App | `claude/desk-app` | Phase 2 on the mock daemon | `desktop/` (except `desktop/crates/`) |
| C — Voice | `claude/desk-voice` | Phase 4 and Phase 5 prototype | `desktop/crates/deck-voice/` |

The contract (`backend/internal/desk/api`, `desktop/contract/`, `docs/desk-protocol.md`) changes only
with a PR to `main`, with a single owner.

## 8. Next steps

Follow the [next product check](PRODUCT.md#next-check) and the criteria of the
[voice pilot](VOICE-PILOT.md). Record results with simulator and real sessions separately.

The [comparison with Decepticon](design-references/decepticon-vincoli.md) collects the reasoning
and the verification criteria proposed for the limits of cloud sessions and voice approvals.

## 9. Milestone 0.3 · First run and sessions (plan)

Goal from [PRODUCT.md](PRODUCT.md#milestones): on a clean machine you reach the first
session or a demo in about a minute; the + button chooses project and agent; Claude and Codex
show the capabilities really available. Start from Claude Code; Codex follows without blocking.

**Base.** Branch `claude/laughing-curie-8496yr`, brought to `a648607` (integration branch after
PR 29). This milestone's PRs targeted the integration branch; steps 1–4 are on `main`
(PRs 31 and 32).

**Dependency.** The + opens a session with `agentctl open-terminal`, which is in draft
PR #23 (daemon and contract, another owner's area).
In step 2 PR 23 is a prerequisite: it must be merged first, or the + stays behind `capabilities.send`
and opens nothing. I don't rewrite it from here.

| Step | What | Where | Exit criterion | Type of test |
|---|---|---|---|---|
| 1 | **First start of Claude in a new folder** (done, route 2). `agentctl run` announces itself to the daemon (`POST /desk/v1/runs`, contract **1.3**) and the daemon lists the run in `Tree.pendingRuns` until the first hook arrives. After 8 s of silence the pill says "Claude hasn't answered yet: look at the terminal". It doesn't read Claude's screen, doesn't write to `~/.claude`, doesn't answer the trust question by itself. | `backend/internal/desk/` (+ contract), `desktop/src/` | With a new folder the pill isn't silent: it says what is needed and where. | Done with real Claude Code on Linux; native window, macOS and Windows to try |
| 2 | **+ button** (done on Linux with real Claude; native window, macOS and Windows to try). Choose folder and agent, then `open-terminal`. An agent not installed is disabled with the reason. | `desktop/src/components/`, `desktop/src-tauri/` | The + opens a session that appears in the tree and can receive a send. With two candidates, the message reaches only the chosen one. | Real Linux; macOS and Windows to try |
| 3 | **Actual capabilities.** Show for Claude and Codex: installed, hooks connected, direct send, reading, focus. Each limit next to the action. | `Capabilities.svelte`, `derive.ts` | No "yes" the daemon hasn't verified; not installed says what is missing. | Real for Claude; Codex detection only |
| 4 | **Guided first run and demo** (done for Claude's hooks and the demo → real agents switch; Codex and clean machine to try). Detect Claude and Codex, explain permissions, offer the hooks (`install-hooks`) with explicit consent, microphone optional. A short tour and an optional dictation step follow (24 December 2026, demo only). Without agents, demo on request. | `desktop/src/`, `agentctl install-hooks` | From a freshly installed app to the first session or the demo without terminal or socket by hand. | Mock + Linux; **clean machine to be tried by the user** |
| 5 | **Measure the minute.** Time from installation to the first session or demo. | `.deb`, README | Time and steps recorded in PRODUCT.md. | Clean environment: not available in this container |

**Order.** 1 → 3 → 4 → 2 (the + after PR 23) → 5. One step = one small PR, each with
the list of what is really verified, what is mock and what remains to try.

**Out of this milestone.** Sessions opened before the hooks (`tracking: seen`), Wayland,
error after closing (0.4), voice.

**Risks.** Step 1 doesn't depend on Claude Code's output (it doesn't read it), but the 8 s threshold is a choice, not a measurement. A terminal started by hand doesn't announce itself. The order of steps 2 and 4 depends on PR 23.

## 10. Milestone 0.4 · Conversation and history (plan)

Goal from [PRODUCT.md](PRODUCT.md#milestones): reading, dictation, confirmed send, answering
questions and summaries work with several sessions; I can search today's events and tell
estimated costs from missing data. This is a plan: what is done is in the "Status" line below.

**Status.** Step 2 done (PR to `main`): `GET /desk/v1/history`, contract 1.5, on the in-memory
ring (500 events, no file). Tested with Go tests, mock and a real daemon on Linux (filters,
wrong parameters → 400, no history file). Not tested: real sessions with many events,
the 500 cap measured over a day's work.

Step 3 done (PR to `main`): "Today" panel (◷) with filters and search, which says "since HH:MM, since the daemon has been on" and whether older ones were dropped. Tested with vitest, the client's `cargo test` and Chromium + mock daemon; **not** in the native Tauri window nor with real sessions.

Step 6, revised on 19 December (contract 1.10): no confirmation nor "Copy", options as clickable rows and free answer, tested with real Claude Code on macOS; see [protocol](desk-protocol.md#answering-a-question-post-choice-16). What follows is the previous state. Step 6, reading part, done (PR to `main`): the inspector shows the question and the numbered options, with "Copy"; no sending of the choice and no contract change. Tested with real Claude Code on Linux and with vitest. **Direct send of the choice** (D-B) done after the test: the number key is enough (real Claude Code on Linux), contract 1.6 (`POST …/choice`, `capabilities.choose`), with explicit confirmation and a refusal for every doubt; tested with two sessions together, the key reaches only the chosen one. Not tested: multiple parts, more than 9 options, macOS, Windows, Codex, native window.

Step 4 done (PR to `main`): "What happened while I was away?" summary at the top of "Today", composed by rules from events, with a selectable period; who is still waiting for you comes from the tree; no costs; reading aloud only on request, from the "Read the summary" button (`voice_read_text` command, D-D); to be listened to with a real engine. Tested with vitest and Chromium + mock daemon; **not** in the native window nor with real sessions.

Step 5 done (PR to `main`): "Estimated spend of the listed sessions" line with "≥", "price unknown" and "no data". Tested with vitest and Chromium + mock daemon; **not** in the native window nor with a real model without a price.

**Base.** `main` (0.3 included). Every step is a small PR to `main`, with the list of what is
really verified, what is mock and what remains to try. The shared contract changes in a single PR,
with a single owner (see section 7.1).

**Before starting.** 0.3 isn't closed: the tests in the native Tauri window (first-run
screen and +), on macOS and Windows 11, and step 5 (the minute on a clean machine) are missing. They
don't block the steps below that are in the daemon, but steps 1 and 6 need your computer.

### What is there already and what is missing (read in the code, not assumed)

| Item | Today | Missing |
|---|---|---|
| Reading | `GET /desk/v1/nodes/{id}/answer` (whole answer from the `Stop` hook), `voice_read_answer` | Try it over the whole cycle with several sessions; always distinguish preview (`lastMessage`) and whole answer |
| Dictation and confirmed send | Editable draft, recipient choice, send only after confirmation, tests with two Claude sessions on Linux (text, no microphone) | The full cycle with a real microphone on the same build, with two candidates |
| Questions | Read in Nidō, with numbered options (step 6) and "Copy", and settled in the tool (state at the milestone's opening) | No way to answer from Nidō (direct send: only after the test, D-B) |
| History | Ring of 500 events **in memory** (`JournalKeep`), lost on daemon restart; `GET /desk/v1/history` (1.5) filters and searches it | Cap to measure (D-A: no disk); the app uses it from step 3 |
| Summary | Nothing | "What happened while I was away?" |
| Costs | `costUsd` and `costExact` per node and per event; with `costExact: false` the app writes "≥"; "n/a" when absent; since step 5 a total that says what is missing | Total for a period (needs history: today only listed sessions) |

### Decisions

| | Decision | Proposal | Why it matters |
|---|---|---|---|
| D-A | Does history go to disk? | **No (decided on 18 December).** No file, no history on disk: events stay in memory in the daemon while it is on and are lost on restart | A permission can contain a command you asked to run: we don't write it to disk. Consequence: "today's events" means "since the daemon has been on", and the app says so |
| D-B | Are questions answered from Nidō? | **As proposed (decided).** Not right away: first question and options readable and copy of the answer; direct send only after a test with real Claude showing which key arrives where. **Revised on 19 December 2026**: after the test, the user decided that **a click on the option answers right away, without confirmation**, that one can also write one's own answer and that there is no "Copy" | It is a send into a tool screen we don't control. Keep it separate from permissions and dictated text. Instead of confirmation: the daemon refuses if the question changed or closed and accepts only one answer per question |
| D-C | Is the summary text composed by daemon/app or written by a model? | **Rules, for now (decided on 18 December; can be revisited).** Composed by rules on events: no model, no data sent off the computer | The pilot keeps audio and transcription local; a summary with an external model would be a product choice |
| D-D | Is the summary also read aloud? | **As proposed (decided).** Only on request, never as an automatic announcement; separate from status announcements and from reading an agent's answer | Rule already written in AGENTS.md |

### Steps

| Step | What | Where | Exit criterion | Type of test |
|---|---|---|---|---|
| 1 | **Voice cycle with several sessions.** Dictate to a session, switch window, confirm: the message arrives exactly once at the chosen one, with two candidates. Reading the whole answer, with a preview marked as such | tests only, no new code foreseen | A confirmed message arrives once at the chosen session; destination gone or ambiguous → draft kept | **Your computer** (microphone, windows). In the container only with fake voice |
| 2 | **In-memory history** (D-A: no disk). `GET /desk/v1/history?since=&kind=&session=&q=` (contract **1.5**) on the ring the daemon already keeps; the cap (500 events today) is to be decided by measuring with real sessions. The answer says where it starts from and whether the ring filled up | `backend/internal/desk/`, contract | Search filters by session, type and text; the answer says whether older events are missing; the daemon writes no history file | Go tests + real daemon on Linux |
| 3 | **"Today" panel.** List of events since daemon start (the label says so) with filters and search, from the app | `desktop/src/` | I find "who asked me a permission at 2 pm" without leaving Nidō | Mock + real daemon; native window to try |
| 4 | **"What happened while I was away?" summary** (D-C, D-D). Finished work, blocks, pending decisions, estimated spend, computed from events since the last time I looked | `derive.ts` (+ voice on request) | The summary names only what is in the events; without events it says nothing happened | Tests on synthetic data, then with real Claude |
| 5 | **Costs: estimated, exact, missing.** Every total says how much is exact, how much estimated (≥) and for how many sessions there is no data | `derive.ts`, cost components | No total without saying what is missing; no invented number | Tests on synthetic data |
| 6 | **Questions** (D-B). First: question and options readable, copy of the answer. Then, only after a test with real Claude, direct send of the choice to managed sessions (since 19 December without confirmation, D-B) | contract (if a field for options is needed), daemon, app | An open question can be understood from Nidō without opening the terminal; direct send, if it comes, is demonstrated with a real question | Real Claude (Linux) for the reading part; direct send **only after** the test |

**Order.** 2 → 3 → 5 → 4 → 6, with 1 in parallel as soon as you have the computer. Steps 2 and 6 touch the
contract: one PR at a time, one owner.

**Out of this milestone.** Wayland, sessions opened before the hooks (`tracking: seen`), real Codex,
automatic updates, installation on a clean machine (1.0).

**Risks.** Without disk, a daemon restart erases history and "today" can be less than a day: the app must say so, not let it be assumed. A
summary built by rules may say little: better little and true. A question's options aren't
in today's contract: a new field might be needed, and therefore a version change. Sending
a choice into a tool screen depends on how Claude Code draws that screen
and can change with one of its versions.
