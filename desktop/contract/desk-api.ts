// Contract between the Nidō daemon (agentctl, /desk/v1) and
// the app. Mirrors backend/internal/desk/api/api.go field by field;
// docs/desk-protocol.md describes it. Change all three together, in the
// integration branch only.

export const DESK_API_VERSION = "1.16";

/** Times are RFC 3339 strings (UTC). For live timers use Server.time, not the local clock. */
export type Time = string;

export type State = "working" | "needs_attention" | "completed" | "idle";
export type Harness = "claude" | "codex";
export type Surface = "desktop" | "cli" | "unknown"
  | "cloud" // 1.9: a cloud session connected to a folder of this computer; its hooks tell only of the commands run here
  | "editor"; // 1.12: the Claude Code plugin of VS Code or of an editor built on it
export type Role = "main" | "explore" | "coder" | "reviewer" | "planner" | "generic";
/** outdated: an older Nidō's http hooks, or another agentctl path: install again (1.1). */
export type HooksStatus = "installed" | "missing" | "partial" | "outdated" | "untrusted";
/** hooks: events arrive; seen: found open, no hook yet (only working or idle; no approvals or subagents). 1.1 */
export type Tracking = "hooks" | "seen";

/** GET /desk/v1/tree, and the data of the SSE "tree" event. */
export interface Tree {
  server: Server;
  sessions: SessionTree[]; // most recently active first
  permissions: PermissionRequest[]; // open ones, oldest first
  journalSeq: number; // seq of the latest journal event (0: none yet)
  // Sessions `agentctl run` started that no hook has reported yet (the tool may wait for an
  // answer in its terminal). Oldest first. 1.3. A daemon older than 1.3 leaves it out.
  pendingRuns: PendingRun[];
}

// One `agentctl run` whose session has not reported. It leaves the list when the first hook
// arrives or the run ends. 1.3
export interface PendingRun {
  id: string; // the run id
  program: string; // what it runs, by file name: "claude", "codex"
  cwd: string; // the folder it started in
  folder: string; // its last element, for display
  since: string; // ISO time the run announced itself (the daemon's clock, like server.time)
}

// POST /desk/v1/runs: sent by `agentctl run` on the unix socket. 1.3
export interface RunAnnounce {
  run: string;
  program: string;
  cwd: string;
}

export interface Server {
  version: string;
  apiVersion: string;
  time: Time; // the daemon's clock
  hooksClaude: HooksStatus;
  hooksCodex: HooksStatus;
  // Which tools the daemon finds on this computer, before any session exists: Claude Code and
  // Codex, in that order. 1.4. A daemon older than 1.4 leaves it out.
  agents: AgentInfo[];
  // The daemon's own binary, absolute: what the app puts in the commands it shows. 1.7
  agentctl?: string;
  // The Claude Code versions tried with this build, to show in the app: "2.1.346, 2.1.352, 2.1.353" or "first–last". 1.11
  claudeTested?: string;
}

// GET /desk/v1/history: the journal events the daemon still holds, filtered. In memory only: "today"
// means "since the daemon started". 1.5
export interface History {
  events: JournalEvent[]; // oldest first; with a limit, the most recent ones
  total: number; // how many events matched, before the limit
  startedAt: Time; // when the daemon started
  firstSeq: number; // seq of the oldest event still held; 0 when it holds none
  complete: boolean; // false: older events were dropped from memory
}

// One tool the deck can start or follow. `found: false` means "not found on the daemon's PATH or
// in a usual install folder", not "not installed". 1.4
export interface AgentInfo {
  harness: Harness;
  found: boolean;
  // What `claude --version` says; "" or absent: not asked or not known. Never set for Codex. 1.11
  version?: string;
  versionTested?: VersionTested; // 1.11
}

/** Whether a Claude Code version has been tried with Nidō: "yes", "no", or absent when unknown. 1.11 */
export type VersionTested = "yes" | "no";

export interface Session {
  key: string; // "claude:<session_id>" | "codex:<session_id>"
  harness: Harness;
  surface: Surface;
  cwd: string;
  folder: string;
  title: string; // may be ""
  deckId?: string; // the upstream /v1 Agent id
  rootId: string;
  pid?: number;
  startedAt: Time;
  lastActive: Time;
  costUsd: number; // parent + all subagents
  tokens: Tokens; // parent + all subagents
  ended?: boolean;
  tracking: Tracking; // 1.1
  capabilities: Capabilities; // 1.1
  // The Claude Code version that wrote the session's transcript (not the one on the PATH); absent when unknown. Claude only. 1.11
  agentVersion?: string;
  versionTested?: VersionTested; // 1.11
}

/** What the deck can really do with a session now. Copying or focusing is not sending. 1.1 */
export interface Capabilities {
  status: boolean; // its state is live
  answer: boolean; // GET …/answer can return a final answer
  focus: boolean; // focus-target knows its process
  copy: boolean; // the app may copy a draft for it
  send: boolean; // POST …/text delivers to exactly this session ("sent")
  choose: boolean; // a question with options waits and POST …/choice can press one in exactly this session (1.6)
  chooseText?: boolean; // …and can also type the person's own answer into that dialog's free-text field (1.10)
  sendBlock?: SendBlock; // why send is false; left out when it is true. 1.7
  /** How a text reaches the session when send is true; left out: its `agentctl run` terminal. 1.8 */
  sendVia?: "inbox"; // the session's own inbox: arrives as another session's message, no slash commands, choose is false
}

/**
 * Why a session can't be sent to. 1.7
 * not_run: no `agentctl run` terminal holds it; two_runs: two do; connecting: one is connecting;
 * restarted: the daemon restarted, until the next prompt or end of turn; waiting: an approval or a
 * question waits in it; ended: the session is over.
 */
export type SendBlock = "not_run" | "two_runs" | "connecting" | "restarted" | "waiting" | "ended"
  | "bypass" // 1.8: it skips permission prompts, the tool would hold an inbox message
  | "cloud"; // 1.9: a cloud session: the deck has no way to write to it

/** A session with its nodes: the parent first, then subagents in launch order (nested ones after their parent). */
export interface SessionTree extends Session {
  nodes: Node[];
}

export interface Node {
  id: string; // parent: the session key; subagent: "<session key>/<agent_id>"
  parentId: string; // "" for the parent
  sessionKey: string;
  depth: number; // 0 parent, 1 its subagents…
  agentType: string; // "main" for the parent
  role: Role;
  title: string;
  state: State;
  stateSince: Time;
  activity: Activity | null; // only while working
  // Only while needs_attention; since 1.16 also the unread error (kind "error") a closed session
  // ended with, on its parent. POST /desk/v1/nodes/{nodeId}/seen → 204 marks it read.
  attention: Attention | null;
  model?: string;
  tokens: Tokens; // its own (a parent's excludes its subagents)
  costUsd: number;
  costExact: boolean; // false: unknown model price, cost is an underestimate
  startedAt: Time;
  endedAt: Time | null; // null: still running, show a live timer
  activeMs: number;
  lastMessage?: string;
  repeat?: Repeat; // 1.13: it may be going in circles; a hint, the state does not change
}

/** The same call (tool and input) that keeps failing: how many times in a row. Never the input itself. 1.13 */
export interface Repeat {
  tool: string; // tool_name: "Bash", "Edit"…
  failures: number; // 3 or more
}

export interface Activity {
  tool: string;
  detail: string;
}

export interface Attention {
  kind: "permission" | "question" | "input" | "error";
  title: string;
  detail: string;
  context: string;
  requestId?: string; // an open PermissionRequest the deck can answer
}

export interface Tokens {
  input: number;
  output: number;
  cacheRead: number;
  cacheWrite: number;
}

export type PermissionState = "open" | "allowed" | "denied" | "expired" | "answered_elsewhere";

/** Also the data of the SSE "permission" event (sent when one opens and when it closes). */
export interface PermissionRequest {
  id: string;
  nodeId: string;
  sessionKey: string;
  harness: Harness;
  tool: string;
  title: string;
  detail: string;
  context: string;
  createdAt: Time;
  expiresAt: Time; // after it, the tool's own dialog takes over
  state: PermissionState;
  decidedBy?: "deck" | "voice" | "app" | "timeout";
  change?: Change; // 1.14: what the call would do to a file; absent when it touches none, or the daemon can't say
}

/** What a file tool would write, as a diff to read before deciding. Secrets are hidden as in `detail`. 1.14 */
export interface Change {
  /** `overwrite` is compared with the file on disk; `write` could not be, and `cell` is a notebook's: only what they will hold. */
  kind: "edit" | "edit_all" | "create" | "overwrite" | "write" | "cell";
  added: number; // lines, in the whole change
  removed: number;
  lines: ChangeLine[];
  hidden?: number; // changed lines not in `lines`, or cut there
}

export interface ChangeLine {
  op: "same" | "add" | "remove" | "gap"; // gap: unchanged lines left out here
  text: string;
}

/** POST /desk/v1/permissions/{id} → 204; 404 unknown; 409 no longer open; 400 bad decision. */
export interface Decision {
  decision: "allow" | "deny";
  message?: string; // deny only
  by?: "deck" | "voice";
}

export type JournalKind =
  | "subagent_started"
  | "subagent_done"
  | "needs_you"
  | "permission_closed"
  | "attention_cleared" // 1.2
  | "task_done"
  | "session_ended";

/** The SSE "journal" event (its SSE id is seq): what is worth announcing. */
export interface JournalEvent {
  seq: number;
  at: Time;
  kind: JournalKind;
  nodeId: string;
  sessionKey: string;
  harness: Harness;
  folder: string;
  agentType: string;
  role: Role;
  title: string;
  reason?: string; // needs_you: permission | question | input | error; permission_closed: the request's new state
  detail?: string;
  requestId?: string;
  durationMs?: number;
  costUsd?: number;
  tool?: string; // needs_you for a permission: tool_name (1.1)
  costExact?: boolean; // subagent_done, task_done: false = lower bound (1.1)
}

/** POST /desk/v1/nodes/{nodeId}/choice (1.6): the person's answer to a question: `option` or, since 1.10, `text`; never both. */
export interface ChoiceRequest {
  question: string; // the question as the person saw it (Attention.title): a different one now means not sent
  detail: string; // the options as the person saw them (Attention.detail): other options now mean not sent
  option?: number; // 1 to 9, the line of Attention.detail it names
  text?: string; // 1..4000 bytes, typed into the dialog's "Type something else" and sent with Enter (1.10)
}

export interface ChoiceResult {
  status: "sent" | "not_sent";
  reason?: string; // why it was not sent
}

/** POST /desk/v1/nodes/{nodeId}/focus-target (node ids contain "/": the action is the last path segment). */
export interface FocusTarget {
  kind: "claude-desktop" | "codex-desktop" | "terminal" | "unknown";
  pid?: number;
  processChain?: Process[]; // from the tool up to the first process with a window
  cwd: string;
  deepLink?: string;
}

export interface Process {
  pid: number;
  name: string;
}

/** POST /desk/v1/nodes/{nodeId}/text */
export interface TextRequest {
  text: string; // 1..4000 bytes
  submit?: boolean;
}

export interface TextResult {
  status: "sent" | "fallback";
  /** clipboard: the app copies the text and says so; never pastes or types into a window.
   *  check (1.8): written to the session but not confirmed: copy nothing, look at the session first. */
  fallback?: "clipboard" | "check";
  reason?: string;
}

/** GET /desk/v1/nodes/{nodeId}/answer: the last final answer, whole. 1.1 */
export interface Answer {
  nodeId: string;
  text: string; // markdown, redacted; "" when none
  plain: string; // the same for speech
  complete: boolean; // false: cut at 64 KiB, or only a preview
  source: "hook" | "transcript" | "preview" | "none";
  at?: Time;
}

export interface ApiError {
  error: string;
}

/** SSE events on GET /desk/v1/events. */
export type DeskEvent =
  | { event: "tree"; data: Tree }
  | { event: "journal"; id: string; data: JournalEvent }
  | { event: "permission"; data: PermissionRequest };

// GET /desk/v1/diagnosis: what the daemon finds wrong with its tools and hooks. Read when asked,
// never cached; nothing is changed. 1.15
export interface Diagnosis {
  agentctl: string; // the program that answers, which a repair would put in the hooks
  claude: ClaudeCheck;
  claudeTested: string; // as Server.claudeTested
  hooks: HooksCheck[]; // Claude Code, then Codex when it is found or has hooks
}

/** The Claude Code of this computer. `found: false` doesn't mean "not installed": see AgentInfo. 1.15 */
export interface ClaudeCheck {
  found: boolean;
  path?: string;
  version?: string; // absent when it didn't say
  versionTested?: VersionTested;
}

/** The state of one tool's global hooks. 1.15 */
export interface HooksCheck {
  harness: Harness;
  file: string; // the settings file
  status: HooksStatus | "unreadable"; // unreadable: the file is there but can't be read as settings; it is never written
  missing?: string[]; // partial: the events without a hook
  missingProgram?: string; // an agentctl the hooks run that isn't there, or can't be run
  repairable: boolean; // something is wrong and POST /hooks/v1/install would put it right
  reason?: string; // why it wouldn't, in the person's language
}
