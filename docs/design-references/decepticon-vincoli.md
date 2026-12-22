# Agent constraints. What Nidō can learn from Decepticon

The priority proposed for Nidō is to enforce limits at the point where the action starts.
A capability shown in the pill describes the observed state. The daemon or the core can
check the constraint again when they receive the request. The two cases to start from are
the cloud sessions of PR #63 and voice approvals in the pilot.

## Sources and scope of the study

Static study of the public repo `BitterSecurity/Decepticon`, Apache-2.0, at `06c5d4e7`.
The README distinguishes the distributed Python CLI from the Rust preview. The scope fix
of PR #1458 is after tag `v2.0.0`. For Nidō the `work` checkout
(`e882f7b`), remote `main` (`77534bd`), the published branches and the PRs open at the time of the
study were read. The tests on real sessions cited here come from the two repositories. The study
did not run Decepticon nor repeat Nidō's tests.
[License](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/LICENSE) ·
[README](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/README.md) ·
[Comparison with the tag](https://github.com/BitterSecurity/Decepticon/compare/v2.0.0...30b09daef5313bb98623d89965c5d8a6335b9aaa)

## How Decepticon enforces constraints

- **Rules of engagement.** The operator chooses targets and exclusions, reviews the normalized
  scope and confirms it. The launcher writes `plan/roe.json`. The Soundwave planner
  can prepare a separate draft. Its filesystem backend refuses writes and changes
  to the confirmed file. The operator's importer, external to the agent's tools,
  asks for confirmation and only creates a missing file. It refuses an already existing destination
  or a symlink. In the managed OpenShell variant the sandbox receives a readable copy,
  while the source of authorization stays on the host.
  [Flow](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/engagement-workflow.md#L10-L54) ·
  [Filesystem backend](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/packages/decepticon/decepticon/middleware/filesystem.py#L208-L254) ·
  [Import](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/roe-provisioning.md#L13-L45) ·
  [Managed copy](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/verification/openshell-managed-start-20261105.md#L3-L9)
- **Perimeter and incident.** OpenShell applies the network policy compiled from the rules
  of engagement. The runtime rechecks admission before execution and the middleware
  suspends work outside the authorized windows at the next check. The bug of
  #1458 concerned Python tools making requests outside the sandbox, through
  a check that could let them go with missing or unusable rules. The fix
  unifies the check, refuses when there is no usable scope and checks every
  redirect. The lesson is to look for all the paths that produce the same effect and
  check each at the point where it acts.
  [Enforcement](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/security/roe-machine-enforcement.md#L8-L81) ·
  [PR #1458](https://github.com/BitterSecurity/Decepticon/pull/1458)
- **Sandbox and sessions.** Compose's Kali service is on `sandbox-net`. LiteLLM and
  PostgreSQL are on the management network, while LangGraph and Neo4j are on both. The
  current launcher prepares the OpenShell gateway, the default provider in the source. In the
  shared Kali service the per-engagement mount separates workspaces, while processes,
  `/tmp` and tmux history stay shared. tmux sessions keep directory and environment
  between calls, support background work and write logs in `.sessions/`. For the
  Kali service the architecture guide indicates HTTP transport and the absence of the Docker
  socket mount in LangGraph. The README still describes the previous transport.
  [Architecture](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/architecture.md#L8-L55) ·
  [Launcher](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/clients/launcher/cmd/start.go#L465-L480) ·
  [Isolation](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/security/sandbox-isolation.md#L14-L65) ·
  [Sessions and logs](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/agent-file-conventions.md#L121-L154)
- **Approvals.** The initial confirmation authorizes the scope. Human control over
  individual actions is optional and off by default. If on, it intercepts actions based on the
  technique or tool name. The high-impact rules cited deny on expiry,
  while the informational rule for Bash allows. Calls without a match go through.
  The documented policy uses impact categories. A general distinction between
  reversible and irreversible actions isn't documented.
  [Approval policy](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/security/hitl-approval.md#L15-L102)
- **Audit.** Transcripts and checkpoints, OPPLAN, artifacts, tmux logs and supervisor
  refusals allow a partial reconstruction. With human control on, JSONL files
  correlate requests and decisions by ID. The enforcement guide says the old
  `audit/roe-decisions.jsonl` was removed, even though the threat model still cites it.
  A single, complete chain of decisions isn't documented.
  [Session contract](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/design/engagement-session-contract.md#L14-L49) ·
  [Approval records](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/security/hitl-approval.md#L104-L115) ·
  [Removal of the record](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/security/roe-machine-enforcement.md#L17-L26)

## What already holds in Nidō

- **Permissions.** Approve and Deny are tied to the ID shown. The broker accepts the first
  closure and refuses late answers. After 45 seconds by default, the hook receives an
  empty answer and the decision goes back to the native dialog. The journal keeps opening and
  closing by ID, with redacted detail at opening and state at closing. A closure
  `answered_elsewhere` leaves the native outcome unknown. The last 500 events stay in
  RAM until the daemon restarts.
  [Broker](../../backend/internal/desk/broker.go) · [Configuration](../../backend/internal/desk/config.go) ·
  [Journal](../../backend/internal/desk/journal.go)
- **Send and choice.** `agentctl run` targets the terminal of the selected session and the
  daemon rechecks pending waits before writing. The choice goes through a separate endpoint
  and requires a confirmation in the UI. The daemon rechecks question and options, accepts only
  a single-answer question and refuses if something else is pending. Between the last check and
  the keypress a race window remains. For hand-opened Claude Code sessions, the inbox
  uses a socket per session and the daemon refuses recognized `/` commands, send without submit,
  known pending waits and `bypassPermissions` when known. The code checks uniqueness, live process
  and ownership of the Unix socket. The format of the file giving its path is internal to
  Claude. `sent` from the inbox attests queuing in the transcript. Without that evidence
  the draft stays and the outcome must be checked before resending. The repo documents tests of the
  inbox on macOS. Windows and Codex remain without that channel.
  [Send and choice](../../backend/internal/desk/runs.go) ·
  [Inbox](../desk-protocol.md#sending-to-the-sessions-inbox-18) ·
  [Recorded tests](../../desktop/README.md)
- **Voice.** Free text produces a draft with a recipient. A separate action, the
  button or a command such as "invia" (send) or "conferma" (confirm), starts the send. If the recipient disappears
  the draft stays. The microphone also goes through the command parser. The pilot's UI saves
  `voiceApprovals: false`, the router blocks with the flag off and the dispatcher checks
  again. The core still accepts the flag on and, in that case, a single approval
  can go without a second "conferma". Focus also has an immediate voice command.
  [Router](../../desktop/crates/deck-voice/src/router.rs) ·
  [Dispatcher](../../desktop/src-tauri/src/voice/mod.rs) ·
  [Tauri settings](../../desktop/src-tauri/src/voice/commands.rs)
- **Capabilities.** The daemon computes `send`, `sendVia`, `sendBlock` and `choose` from the observed
  state. Send and choice have checks at action time. `focus` is more indicative:
  the PID helps find the window, then resolved by the endpoint. In #63 `surface: cloud`
  turns off `focus`, `send` and `choose` among the reported capabilities. The diff read leaves the
  corresponding endpoints without an explicit refusal for that surface.
  [Capabilities](../../backend/internal/desk/answer.go) ·
  [Endpoint](../../backend/internal/desk/http.go) · [Diff #63](https://github.com/iamstedes/nido-archivio/pull/63/files)

The remote `main` read includes [#61](https://github.com/iamstedes/nido-archivio/pull/61), which
hides reading aloud, leaving dictation. The other open PRs read were
[#62](https://github.com/iamstedes/nido-archivio/pull/62) for the Windows tests,
[#64](https://github.com/iamstedes/nido-archivio/pull/64) for Whisper loading and transcript
reading, and [#65](https://github.com/iamstedes/nido-archivio/pull/65) for the opt-in of the device
listener in the daemon started by the app.

## Proposed priorities and verification criteria

1. **Enforce cloud capabilities in the daemon.** The first case is #63. A cloud session
   offered as "copy only" must receive an explicit refusal even if send, choice
   or focus are requested directly at the endpoint. A compatible local session must
   keep the same actions. Medium cost. Too broad a check can remove valid actions
   from local sessions just detected or still being classified.
2. **Disable voice approvals in the pilot's core.** With already saved settings
   that enable the flag, "approva" (approve), "nega" (deny) and "approva tutto" (approve all) must produce zero requests
   to the broker. "Invia" must keep delivering the confirmed draft to the chosen session.
   Low or medium cost to cover saved configuration and regressions on the voice path.
   A block applied to the whole router could break sending or the other voice commands.

Put off persistent history until there is a concrete need to reconstruct decisions
after a restart. Correlation in RAM costs little. Writing to disk requires a choice
about data and retention, and external outcomes must be able to stay unknown. Discard per-session
sandboxes and network rules: they would require controlling the environment of agents that Nidō
must be able to follow even when they are already open.
