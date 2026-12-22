//! Serde types for the parts of the `/desk/v1` contract the voice uses.
//!
//! They mirror `desktop/contract/desk-api.ts` and `backend/internal/desk/api/api.go`
//! field by field, and reject unknown fields so that a contract change shows up
//! as a failing test here instead of silently dropped data.

use serde::{Deserialize, Serialize};

/// Agent harness.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Harness {
    Claude,
    Codex,
}

/// Avatar role of a node.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Role {
    Main,
    Explore,
    Coder,
    Reviewer,
    Planner,
    Generic,
}

impl Role {
    /// Key used in the templates file (`[ruoli]` table).
    pub fn key(self) -> &'static str {
        match self {
            Role::Main => "main",
            Role::Explore => "explore",
            Role::Coder => "coder",
            Role::Reviewer => "reviewer",
            Role::Planner => "planner",
            Role::Generic => "generic",
        }
    }
}

/// `JournalEvent.kind`.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, PartialOrd, Ord, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum JournalKind {
    SubagentStarted,
    SubagentDone,
    NeedsYou,
    PermissionClosed,
    /// 1.2: a `needs_you` without a request id is over (answered in the tool).
    AttentionCleared,
    TaskDone,
    SessionEnded,
}

impl JournalKind {
    pub const ALL: [JournalKind; 7] = [
        JournalKind::SubagentStarted,
        JournalKind::SubagentDone,
        JournalKind::NeedsYou,
        JournalKind::PermissionClosed,
        JournalKind::AttentionCleared,
        JournalKind::TaskDone,
        JournalKind::SessionEnded,
    ];

    pub fn as_str(self) -> &'static str {
        match self {
            JournalKind::SubagentStarted => "subagent_started",
            JournalKind::SubagentDone => "subagent_done",
            JournalKind::NeedsYou => "needs_you",
            JournalKind::PermissionClosed => "permission_closed",
            JournalKind::AttentionCleared => "attention_cleared",
            JournalKind::TaskDone => "task_done",
            JournalKind::SessionEnded => "session_ended",
        }
    }
}

/// The SSE `journal` event: something worth announcing. Unknown fields are
/// ignored: a newer daemon (contract 1.x) may add some.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct JournalEvent {
    pub seq: i64,
    pub at: String,
    pub kind: JournalKind,
    pub node_id: String,
    pub session_key: String,
    pub harness: Harness,
    pub folder: String,
    pub agent_type: String,
    pub role: Role,
    pub title: String,
    /// needs_you: permission | question | input | error; permission_closed: the request's new state.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reason: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub detail: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub request_id: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub duration_ms: Option<i64>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub cost_usd: Option<f64>,
    /// needs_you for a permission: the tool that asks (contract 1.1).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub tool: Option<String>,
    /// subagent_done, task_done: `false` when a model's price is unknown, so
    /// the cost is a lower bound (contract 1.1).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub cost_exact: Option<bool>,
}

/// `PermissionRequest.state`.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum PermissionState {
    Open,
    Allowed,
    Denied,
    Expired,
    AnsweredElsewhere,
}

/// Who decided a permission request.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum DecidedBy {
    Deck,
    Voice,
    App,
    Timeout,
}

/// The SSE `permission` event (sent when a request opens and when it closes).
/// Unknown fields are ignored, as for `JournalEvent`.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase")]
pub struct PermissionRequest {
    pub id: String,
    pub node_id: String,
    pub session_key: String,
    pub harness: Harness,
    pub tool: String,
    pub title: String,
    pub detail: String,
    pub context: String,
    pub created_at: String,
    pub expires_at: String,
    pub state: PermissionState,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub decided_by: Option<DecidedBy>,
}

/// `Decision.decision`.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum DecisionKind {
    Allow,
    Deny,
}

/// `Decision.by`.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum DecisionBy {
    Deck,
    Voice,
}

/// Body of `POST /desk/v1/permissions/{id}`.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Decision {
    pub decision: DecisionKind,
    /// Deny only.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub message: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub by: Option<DecisionBy>,
}

impl Decision {
    /// An approval given by voice.
    pub fn voice_allow() -> Self {
        Decision { decision: DecisionKind::Allow, message: None, by: Some(DecisionBy::Voice) }
    }

    /// A denial given by voice, with the spoken reason if any.
    pub fn voice_deny(message: Option<String>) -> Self {
        Decision {
            decision: DecisionKind::Deny,
            message: message.filter(|m| !m.trim().is_empty()),
            by: Some(DecisionBy::Voice),
        }
    }
}

/// Where an `Answer` comes from (contract 1.1).
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum AnswerSource {
    /// The final message of `Stop` or `SubagentStop`, whole.
    Hook,
    /// Read from the transcript (reserved).
    Transcript,
    /// Only `lastMessage` is known.
    Preview,
    /// No answer yet: `text` is empty.
    None,
}

/// `GET /desk/v1/nodes/{nodeId}/answer` (contract 1.1): a node's last final
/// answer. `plain` is the text to read aloud.
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct Answer {
    pub node_id: String,
    pub text: String,
    pub plain: String,
    /// False when cut at 64 KiB or when it is only a preview.
    pub complete: bool,
    pub source: AnswerSource,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub at: Option<String>,
}

impl Answer {
    /// Whether this is the whole final answer, to be read as such.
    pub fn is_final(&self) -> bool {
        self.complete
            && matches!(self.source, AnswerSource::Hook | AnswerSource::Transcript)
            && !self.plain.trim().is_empty()
    }
}
