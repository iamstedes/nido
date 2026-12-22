//! The announcement queue: decides what to say and when. It is a pure state
//! machine (the caller passes the time), so every rule is testable without
//! audio or threads. `service::VoiceService` drives it.
//!
//! Rules:
//! - one announcement at a time, with `min_gap` of silence between two;
//! - priority `needs_you` > `task_done` > `subagent_done` > the rest;
//! - `subagent_done` waits `merge_window` and is merged with the others
//!   pending ("tre subagenti hanno finito");
//! - `permission_closed` (or a closed `permission` event) drops the pending
//!   `needs_you` of that request and stops it if it is being spoken;
//! - `attention_cleared` does the same for a `needs_you` without a request id:
//!   those of that node with that reason;
//! - at most `max_per_minute` announcements, `needs_you` excepted; what waits
//!   longer than its `max_age` is dropped;
//! - silent mode and a temporary mute drop events instead of queueing them;
//! - which kinds (and which `needs_you` reasons) are announced is configurable.
//!
//! Automatic announcements are **off by default** (docs/VOICE-PILOT.md):
//! with `auto_announce: false` journal events only keep the permission
//! bookkeeping up to date, and only replies and readbacks the user asked for
//! are spoken. Turning them on is an explicit choice in the settings.

use crate::templates::Templates;
use crate::types::{JournalEvent, JournalKind, PermissionRequest, PermissionState};
use serde::{Deserialize, Serialize};
use std::collections::{HashMap, HashSet, VecDeque};
use std::time::{Duration, Instant};

/// What gets announced and how often. Loadable from TOML or JSON.
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct QueueConfig {
    /// Announce journal events on their own. Off by default: the user turns it on.
    pub auto_announce: bool,
    /// Kinds to announce (when `auto_announce` is on). `subagent_started` is off by default.
    pub announce: Vec<JournalKind>,
    /// `needs_you` reasons to announce (permission, question, input, error).
    pub needs_you_reasons: Vec<String>,
    /// Say the cost in `task_done`.
    pub announce_cost: bool,
    /// How long a `subagent_done` waits for others to merge with.
    pub merge_window_ms: u64,
    /// Silence between two announcements.
    pub min_gap_ms: u64,
    /// Announcements per rolling minute, `needs_you` and replies excepted.
    pub max_per_minute: usize,
    /// How long an announcement may wait before it is dropped, by kind.
    pub max_age_ms: MaxAge,
    /// Start in silent mode.
    pub silent: bool,
}

#[derive(Debug, Clone, Copy, PartialEq, Serialize, Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct MaxAge {
    pub needs_you: u64,
    pub task_done: u64,
    pub subagent_done: u64,
    pub other: u64,
}

impl Default for MaxAge {
    fn default() -> Self {
        MaxAge { needs_you: 120_000, task_done: 60_000, subagent_done: 20_000, other: 15_000 }
    }
}

impl Default for QueueConfig {
    fn default() -> Self {
        QueueConfig {
            auto_announce: false,
            announce: vec![JournalKind::NeedsYou, JournalKind::TaskDone, JournalKind::SubagentDone],
            needs_you_reasons: ["permission", "question", "input", "error"].map(String::from).to_vec(),
            announce_cost: true,
            merge_window_ms: 700,
            min_gap_ms: 300,
            max_per_minute: 12,
            max_age_ms: MaxAge::default(),
            silent: false,
        }
    }
}

impl QueueConfig {
    /// The defaults with automatic announcements turned on.
    pub fn announcing() -> Self {
        QueueConfig { auto_announce: true, ..QueueConfig::default() }
    }
}

/// Announcement priority, highest first when sorted descending.
#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord, Hash, Serialize)]
pub enum Priority {
    Other = 0,
    SubagentDone = 1,
    TaskDone = 2,
    NeedsYou = 3,
    /// Replies to voice commands: the user is waiting for them.
    Reply = 4,
}

impl Priority {
    fn of(kind: JournalKind) -> Self {
        match kind {
            JournalKind::NeedsYou => Priority::NeedsYou,
            JournalKind::TaskDone => Priority::TaskDone,
            JournalKind::SubagentDone => Priority::SubagentDone,
            _ => Priority::Other,
        }
    }
}

/// Something ready to be spoken.
#[derive(Debug, Clone, PartialEq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Announcement {
    pub text: String,
    pub priority: Priority,
    /// Nodes that "speak" (more than one for a merged burst; none for replies).
    pub node_ids: Vec<String>,
    /// The permission request it is about, if any.
    pub request_id: Option<String>,
    /// Journal sequence numbers it covers.
    pub seqs: Vec<i64>,
    /// A readback of an agent's answer (`voice://readback` in the app), not a status or a reply.
    pub readback: bool,
}

#[derive(Debug, Clone)]
enum Item {
    Event(JournalEvent),
    Reply { text: String, node_id: Option<String>, readback: bool },
    Again(Announcement),
}

#[derive(Debug, Clone)]
struct Pending {
    item: Item,
    priority: Priority,
    queued: Instant,
}

/// Why an event was not queued (for logs and the demo).
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Skip {
    /// Automatic announcements are off.
    AutoOff,
    KindOff,
    ReasonOff,
    Silent,
    Muted,
    AlreadyClosed,
    Duplicate,
    NotAnnounced,
}

/// Result of feeding an event.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Fed {
    Queued,
    Skipped(Skip),
    /// A request closed: pending announcements for it were dropped (count),
    /// and the one being spoken must stop if it is about this request.
    Closed {
        request_id: String,
        dropped: usize,
    },
    /// A `needs_you` without a request id is over (`attention_cleared`):
    /// pending ones of that node and reason were dropped, and the one being
    /// spoken must stop if it is about that node.
    Cleared {
        node_id: String,
        dropped: usize,
    },
}

const CLOSED_MEMORY: usize = 512;

/// The queue.
#[derive(Debug)]
pub struct Announcer {
    cfg: QueueConfig,
    templates: Templates,
    pending: Vec<Pending>,
    /// Tools of permission requests seen on the `permission` stream.
    tools: HashMap<String, String>,
    closed: VecDeque<String>,
    closed_set: HashSet<String>,
    announced_requests: VecDeque<String>,
    speaking: Option<Announcement>,
    last_end: Option<Instant>,
    recent: VecDeque<Instant>,
    last_spoken: Option<Announcement>,
    muted_until: Option<Instant>,
    muted_forever: bool,
    silent: bool,
}

impl Announcer {
    pub fn new(cfg: QueueConfig, templates: Templates) -> Self {
        let silent = cfg.silent;
        Announcer {
            cfg,
            templates,
            pending: Vec::new(),
            tools: HashMap::new(),
            closed: VecDeque::new(),
            closed_set: HashSet::new(),
            announced_requests: VecDeque::new(),
            speaking: None,
            last_end: None,
            recent: VecDeque::new(),
            last_spoken: None,
            muted_until: None,
            muted_forever: false,
            silent,
        }
    }

    pub fn config(&self) -> &QueueConfig {
        &self.cfg
    }

    pub fn set_config(&mut self, cfg: QueueConfig) {
        self.silent = cfg.silent;
        self.cfg = cfg;
    }

    pub fn templates(&self) -> &Templates {
        &self.templates
    }

    /// Silent mode: nothing is announced until it is turned off.
    pub fn set_silent(&mut self, silent: bool) {
        self.silent = silent;
        if silent {
            self.pending.retain(|p| p.priority == Priority::Reply);
        }
    }

    pub fn is_silent(&self) -> bool {
        self.silent
    }

    /// Temporary mute (`None`: until `unmute`). Pending announcements are dropped.
    pub fn mute(&mut self, for_: Option<Duration>, now: Instant) {
        match for_ {
            Some(d) => self.muted_until = Some(now + d),
            None => self.muted_forever = true,
        }
        self.pending.retain(|p| p.priority == Priority::Reply);
    }

    pub fn unmute(&mut self) {
        self.muted_until = None;
        self.muted_forever = false;
    }

    pub fn is_muted(&self, now: Instant) -> bool {
        self.muted_forever || self.muted_until.is_some_and(|t| now < t)
    }

    /// A `journal` event.
    pub fn on_journal(&mut self, ev: JournalEvent, now: Instant) -> Fed {
        if ev.kind == JournalKind::PermissionClosed {
            return match ev.request_id {
                Some(id) => self.close(id),
                None => Fed::Skipped(Skip::NotAnnounced),
            };
        }
        if ev.kind == JournalKind::AttentionCleared {
            let reason = ev.reason.clone();
            let before = self.pending.len();
            self.pending.retain(|p| {
                !matches!(&p.item, Item::Event(e) if e.kind == JournalKind::NeedsYou
                    && e.request_id.is_none() && e.node_id == ev.node_id && e.reason == reason)
            });
            return Fed::Cleared { node_id: ev.node_id, dropped: before - self.pending.len() };
        }
        if !self.cfg.auto_announce {
            return Fed::Skipped(Skip::AutoOff);
        }
        if !self.cfg.announce.contains(&ev.kind) {
            return Fed::Skipped(Skip::KindOff);
        }
        if ev.kind == JournalKind::NeedsYou {
            let reason = ev.reason.as_deref().unwrap_or("");
            if !self.cfg.needs_you_reasons.iter().any(|r| r == reason) {
                return Fed::Skipped(Skip::ReasonOff);
            }
            if let Some(id) = &ev.request_id {
                if self.closed_set.contains(id) {
                    return Fed::Skipped(Skip::AlreadyClosed);
                }
                // The daemon deduplicates, but a reconnection replays the journal.
                if self.announced_requests.contains(id) {
                    return Fed::Skipped(Skip::Duplicate);
                }
                remember(&mut self.announced_requests, id.clone());
            }
        }
        if self
            .pending
            .iter()
            .any(|p| matches!(&p.item, Item::Event(e) if e.seq == ev.seq && e.session_key == ev.session_key))
        {
            return Fed::Skipped(Skip::Duplicate);
        }
        if self.silent {
            return Fed::Skipped(Skip::Silent);
        }
        if self.is_muted(now) {
            return Fed::Skipped(Skip::Muted);
        }
        let priority = Priority::of(ev.kind);
        self.pending.push(Pending { item: Item::Event(ev), priority, queued: now });
        Fed::Queued
    }

    /// A `permission` event: remembers the tool, and closes the request when
    /// it is no longer open.
    pub fn on_permission(&mut self, p: &PermissionRequest) -> Fed {
        if p.state == PermissionState::Open {
            if self.tools.len() > CLOSED_MEMORY {
                self.tools.clear();
            }
            self.tools.insert(p.id.clone(), p.tool.clone());
            Fed::Skipped(Skip::NotAnnounced)
        } else {
            self.close(p.id.clone())
        }
    }

    fn close(&mut self, id: String) -> Fed {
        self.tools.remove(&id);
        let before = self.pending.len();
        self.pending.retain(|p| request_of(&p.item) != Some(id.as_str()));
        let dropped = before - self.pending.len();
        if !self.closed_set.contains(&id) {
            self.closed_set.insert(id.clone());
            self.closed.push_back(id.clone());
            if self.closed.len() > CLOSED_MEMORY {
                if let Some(old) = self.closed.pop_front() {
                    self.closed_set.remove(&old);
                }
            }
        }
        Fed::Closed { request_id: id, dropped }
    }

    /// Whether `request_id` has been closed.
    pub fn is_closed(&self, request_id: &str) -> bool {
        self.closed_set.contains(request_id)
    }

    /// A spoken reply to a voice command. Replies ignore mute and the rate
    /// limit (the user just spoke), but not silent mode.
    pub fn reply(&mut self, text: impl Into<String>, node_id: Option<String>, now: Instant) {
        if self.silent {
            return;
        }
        self.pending.push(Pending {
            item: Item::Reply { text: text.into(), node_id, readback: false },
            priority: Priority::Reply,
            queued: now,
        });
    }

    /// Queues the readback of an agent's answer, asked by the user: spoken
    /// like a reply, but flagged so the app can show it and stop it.
    pub fn readback(&mut self, text: impl Into<String>, node_id: String, now: Instant) {
        if self.silent {
            return;
        }
        self.pending.push(Pending {
            item: Item::Reply { text: text.into(), node_id: Some(node_id), readback: true },
            priority: Priority::Reply,
            queued: now,
        });
    }

    /// Queues the announcement being spoken, or else the last one, again
    /// ("ripeti"). Returns false if there is none.
    pub fn repeat(&mut self, now: Instant) -> bool {
        let current = self.speaking.clone().filter(|a| a.priority != Priority::Reply);
        match current.or_else(|| self.last_spoken.clone()) {
            Some(mut a) => {
                a.priority = Priority::Reply;
                self.pending.push(Pending { item: Item::Again(a), priority: Priority::Reply, queued: now });
                true
            }
            None => false,
        }
    }

    /// The announcement being spoken, if any.
    pub fn speaking(&self) -> Option<&Announcement> {
        self.speaking.as_ref()
    }

    /// Call when playback of the current announcement ends (or is stopped).
    pub fn finished(&mut self, now: Instant) {
        if let Some(a) = self.speaking.take() {
            if a.priority != Priority::Reply {
                self.last_spoken = Some(a);
            }
        }
        self.last_end = Some(now);
    }

    /// Pending items, highest priority first (for display).
    pub fn pending_len(&self) -> usize {
        self.pending.len()
    }

    /// The next announcement to speak now, if any. Marks it as speaking:
    /// call `finished` when it ends.
    pub fn next(&mut self, now: Instant) -> Option<Announcement> {
        if self.speaking.is_some() {
            return None;
        }
        self.expire(now);
        if let Some(end) = self.last_end {
            if now < end + Duration::from_millis(self.cfg.min_gap_ms) {
                return None;
            }
        }
        while self.recent.front().is_some_and(|t| now.duration_since(*t) >= Duration::from_secs(60)) {
            self.recent.pop_front();
        }
        let rate_full = self.recent.len() >= self.cfg.max_per_minute;

        let idx = self.pick(now, rate_full)?;
        let p = self.pending.remove(idx);
        let a = match p.item {
            Item::Reply { text, node_id, readback } => Announcement {
                text,
                priority: Priority::Reply,
                node_ids: node_id.into_iter().collect(),
                request_id: None,
                seqs: vec![],
                readback,
            },
            Item::Again(a) => a,
            Item::Event(ev) if ev.kind == JournalKind::SubagentDone => {
                // Merge every pending subagent_done into this one.
                let mut burst = vec![ev];
                let mut i = 0;
                while i < self.pending.len() {
                    if matches!(&self.pending[i].item, Item::Event(e) if e.kind == JournalKind::SubagentDone) {
                        if let Item::Event(e) = self.pending.remove(i).item {
                            burst.push(e);
                        }
                    } else {
                        i += 1;
                    }
                }
                burst.sort_by_key(|e| e.seq);
                Announcement {
                    text: self.templates.burst(&burst).unwrap_or_default(),
                    priority: Priority::SubagentDone,
                    node_ids: burst.iter().map(|e| e.node_id.clone()).collect(),
                    request_id: None,
                    seqs: burst.iter().map(|e| e.seq).collect(),
                    readback: false,
                }
            }
            Item::Event(mut ev) => {
                if ev.kind == JournalKind::TaskDone && !self.cfg.announce_cost {
                    ev.cost_usd = None;
                }
                // The journal names the tool since contract 1.1; before, only
                // the `permission` event did.
                let tool = ev
                    .tool
                    .as_deref()
                    .or_else(|| ev.request_id.as_ref().and_then(|id| self.tools.get(id)).map(String::as_str));
                Announcement {
                    text: self.templates.event(&ev, tool).unwrap_or_default(),
                    priority: p.priority,
                    node_ids: vec![ev.node_id.clone()],
                    request_id: ev.request_id.clone(),
                    seqs: vec![ev.seq],
                    readback: false,
                }
            }
        };
        if a.text.trim().is_empty() {
            return self.next(now);
        }
        if a.priority != Priority::Reply && a.priority != Priority::NeedsYou {
            self.recent.push_back(now);
        }
        self.speaking = Some(a.clone());
        Some(a)
    }

    /// Highest priority, then oldest; `subagent_done` only after its merge
    /// window; low priorities wait while the rate limit is full.
    fn pick(&self, now: Instant, rate_full: bool) -> Option<usize> {
        let window = Duration::from_millis(self.cfg.merge_window_ms);
        self.pending
            .iter()
            .enumerate()
            .filter(|(_, p)| {
                let exempt = p.priority >= Priority::NeedsYou;
                if rate_full && !exempt {
                    return false;
                }
                !(matches!(&p.item, Item::Event(e) if e.kind == JournalKind::SubagentDone) && now < p.queued + window)
            })
            .min_by(|(ia, a), (ib, b)| b.priority.cmp(&a.priority).then(a.queued.cmp(&b.queued)).then(ia.cmp(ib)))
            .map(|(i, _)| i)
    }

    fn expire(&mut self, now: Instant) {
        if self.muted_until.is_some_and(|t| now >= t) {
            self.muted_until = None;
        }
        let ages = self.cfg.max_age_ms;
        self.pending.retain(|p| {
            let max = match p.priority {
                Priority::Reply => 30_000,
                Priority::NeedsYou => ages.needs_you,
                Priority::TaskDone => ages.task_done,
                Priority::SubagentDone => ages.subagent_done,
                Priority::Other => ages.other,
            };
            now.duration_since(p.queued) < Duration::from_millis(max)
        });
    }

    /// When `next` may have something new to return, so a driver can sleep
    /// until then. `None`: nothing pending.
    pub fn next_wakeup(&self, now: Instant) -> Option<Instant> {
        if self.pending.is_empty() || self.speaking.is_some() {
            return None;
        }
        let mut t = self.last_end.map(|e| e + Duration::from_millis(self.cfg.min_gap_ms)).unwrap_or(now);
        let window = Duration::from_millis(self.cfg.merge_window_ms);
        let earliest = self
            .pending
            .iter()
            .map(|p| match &p.item {
                Item::Event(e) if e.kind == JournalKind::SubagentDone => p.queued + window,
                _ => p.queued,
            })
            .min()
            .unwrap_or(now);
        t = t.max(earliest);
        let rate_full = self.recent.len() >= self.cfg.max_per_minute;
        if rate_full && self.pending.iter().all(|p| p.priority < Priority::NeedsYou) {
            if let Some(first) = self.recent.front() {
                t = t.max(*first + Duration::from_secs(60));
            }
        }
        Some(t.max(now))
    }
}

fn request_of(item: &Item) -> Option<&str> {
    match item {
        Item::Event(e) => e.request_id.as_deref(),
        Item::Again(a) => a.request_id.as_deref(),
        Item::Reply { .. } => None,
    }
}

fn remember(q: &mut VecDeque<String>, id: String) {
    q.push_back(id);
    if q.len() > CLOSED_MEMORY {
        q.pop_front();
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::types::{Harness, Role};

    fn ev(seq: i64, kind: JournalKind, node: &str) -> JournalEvent {
        JournalEvent {
            seq,
            at: "2026-12-10T14:34:38Z".into(),
            kind,
            node_id: format!("claude:s1/{node}"),
            session_key: "claude:s1".into(),
            harness: Harness::Claude,
            folder: "checkout-api".into(),
            agent_type: "Explore".into(),
            role: Role::Explore,
            title: format!("compito {node}"),
            reason: None,
            detail: None,
            request_id: None,
            duration_ms: Some(5000),
            cost_usd: Some(0.02),
            tool: None,
            cost_exact: None,
        }
    }

    fn needs(seq: i64, node: &str, req: &str) -> JournalEvent {
        let mut e = ev(seq, JournalKind::NeedsYou, node);
        e.role = Role::Coder;
        e.reason = Some("permission".into());
        e.detail = Some("npm test".into());
        e.request_id = Some(req.into());
        e
    }

    fn closed(seq: i64, req: &str) -> JournalEvent {
        let mut e = ev(seq, JournalKind::PermissionClosed, "x");
        e.reason = Some("allowed".into());
        e.request_id = Some(req.into());
        e
    }

    fn ms(n: u64) -> Duration {
        Duration::from_millis(n)
    }

    fn announcer() -> Announcer {
        Announcer::new(QueueConfig::announcing(), Templates::italian())
    }

    /// Speaks everything due up to `until`, each announcement lasting `len`.
    fn drain(a: &mut Announcer, t0: Instant, until: Duration, len: Duration) -> Vec<(Duration, Announcement)> {
        let mut out = Vec::new();
        let mut t = t0;
        while t <= t0 + until {
            if let Some(x) = a.next(t) {
                out.push((t - t0, x));
                t += len;
                a.finished(t);
            } else {
                t += ms(10);
            }
        }
        out
    }

    #[test]
    fn automatic_announcements_are_off_by_default() {
        let mut a = Announcer::new(QueueConfig::default(), Templates::italian());
        let t0 = Instant::now();
        assert!(!a.config().auto_announce);
        for (i, e) in [needs(1, "a", "pr_1"), ev(2, JournalKind::TaskDone, "m"), ev(3, JournalKind::SubagentDone, "b")]
            .into_iter()
            .enumerate()
        {
            assert_eq!(a.on_journal(e, t0), Fed::Skipped(Skip::AutoOff), "{i}");
        }
        assert!(a.next(t0 + Duration::from_secs(2)).is_none());
        // Closing still works (so a later readback never speaks of a closed request)…
        assert_eq!(a.on_journal(closed(4, "pr_1"), t0), Fed::Closed { request_id: "pr_1".into(), dropped: 0 });
        // …and what the user asks for is still said.
        a.reply("Approvato.", None, t0);
        assert_eq!(a.next(t0).unwrap().text, "Approvato.");
    }

    #[test]
    fn priority_order() {
        let mut a = announcer();
        let t0 = Instant::now();
        let mut done = ev(1, JournalKind::SubagentDone, "a");
        done.role = Role::Reviewer;
        a.on_journal(done, t0);
        a.on_journal(ev(2, JournalKind::TaskDone, "main"), t0);
        a.on_journal(needs(3, "c", "pr_1"), t0);
        let said = drain(&mut a, t0, Duration::from_secs(5), ms(500));
        let prios: Vec<Priority> = said.iter().map(|(_, x)| x.priority).collect();
        assert_eq!(prios, vec![Priority::NeedsYou, Priority::TaskDone, Priority::SubagentDone]);
        assert_eq!(said[0].1.request_id.as_deref(), Some("pr_1"));
        assert!(said[0].1.text.contains("chiede il permesso"), "{}", said[0].1.text);
    }

    #[test]
    fn never_overlaps_and_keeps_the_gap() {
        let mut a = announcer();
        let t0 = Instant::now();
        // Ten events in two seconds (the acceptance criterion of Phase 4).
        for i in 0..10u64 {
            let t = t0 + ms(i * 200);
            let e = match i % 3 {
                0 => needs(i as i64, &format!("n{i}"), &format!("pr_{i}")),
                1 => ev(i as i64, JournalKind::SubagentDone, &format!("n{i}")),
                _ => ev(i as i64, JournalKind::TaskDone, &format!("n{i}")),
            };
            a.on_journal(e, t);
        }
        let mut t = t0;
        let mut spans = Vec::new();
        while t < t0 + Duration::from_secs(60) {
            assert!(a.next(t).is_none() || a.speaking().is_some());
            if a.speaking().is_some() {
                let start = t;
                t += ms(900);
                assert!(a.next(t).is_none(), "nothing while speaking");
                a.finished(t);
                spans.push((start, t));
            }
            t += ms(10);
        }
        for w in spans.windows(2) {
            assert!(w[1].0 >= w[0].1 + ms(300), "gap respected");
        }
        // 4 needs_you + 3 task_done + subagent_done merged into one.
        assert_eq!(spans.len(), 8);
    }

    #[test]
    fn bursts_merge() {
        let mut a = announcer();
        let t0 = Instant::now();
        a.on_journal(ev(1, JournalKind::SubagentDone, "a"), t0);
        a.on_journal(ev(2, JournalKind::SubagentDone, "b"), t0 + ms(200));
        a.on_journal(ev(3, JournalKind::SubagentDone, "c"), t0 + ms(400));
        assert!(a.next(t0 + ms(100)).is_none(), "waits for the merge window");
        let x = a.next(t0 + ms(700)).unwrap();
        assert_eq!(x.text, "Tre subagenti di checkout api hanno finito.");
        assert_eq!(x.node_ids.len(), 3);
        assert_eq!(x.seqs, vec![1, 2, 3]);
        a.finished(t0 + ms(1500));
        assert!(a.next(t0 + ms(5000)).is_none());
    }

    #[test]
    fn events_arriving_while_speaking_merge_too() {
        let mut a = announcer();
        let t0 = Instant::now();
        a.on_journal(needs(1, "n", "pr_1"), t0);
        assert!(a.next(t0).is_some());
        a.on_journal(ev(2, JournalKind::SubagentDone, "a"), t0 + ms(100));
        a.on_journal(ev(3, JournalKind::SubagentDone, "b"), t0 + ms(1900));
        a.finished(t0 + ms(2000));
        let x = a.next(t0 + ms(2700)).unwrap();
        assert_eq!(x.text, "Due subagenti di checkout api hanno finito.");
    }

    #[test]
    fn attention_cleared_drops_that_nodes_question_only() {
        let mut a = announcer();
        let t0 = Instant::now();
        let question = |seq, node: &str| {
            let mut e = ev(seq, JournalKind::NeedsYou, node);
            e.reason = Some("question".into());
            e
        };
        a.on_journal(needs(1, "a", "pr_1"), t0); // spoken first: a permission with a request id
        a.on_journal(question(2, "a"), t0);
        a.on_journal(question(3, "b"), t0);
        assert_eq!(a.next(t0).unwrap().request_id.as_deref(), Some("pr_1"));
        // A permission reason does not clear a question.
        let mut other = ev(4, JournalKind::AttentionCleared, "a");
        other.reason = Some("permission".into());
        assert_eq!(a.on_journal(other, t0), Fed::Cleared { node_id: "claude:s1/a".into(), dropped: 0 });
        let mut cleared = ev(5, JournalKind::AttentionCleared, "a");
        cleared.reason = Some("question".into());
        assert_eq!(a.on_journal(cleared, t0), Fed::Cleared { node_id: "claude:s1/a".into(), dropped: 1 });
        a.finished(t0 + ms(500));
        let next = a.next(t0 + ms(2000)).unwrap();
        assert_eq!(next.node_ids, vec!["claude:s1/b".to_string()], "b's question stays");
        assert!(a.next(t0 + ms(9000)).is_none());
    }

    #[test]
    fn permission_closed_drops_pending_and_flags_current() {
        let mut a = announcer();
        let t0 = Instant::now();
        a.on_journal(needs(1, "a", "pr_1"), t0);
        a.on_journal(needs(2, "b", "pr_2"), t0);
        let first = a.next(t0).unwrap();
        assert_eq!(first.request_id.as_deref(), Some("pr_1"));
        assert_eq!(a.on_journal(closed(3, "pr_2"), t0), Fed::Closed { request_id: "pr_2".into(), dropped: 1 });
        assert_eq!(a.on_journal(closed(4, "pr_1"), t0), Fed::Closed { request_id: "pr_1".into(), dropped: 0 });
        a.finished(t0 + ms(500));
        assert!(a.next(t0 + ms(2000)).is_none(), "pr_2 was dropped");
        // A late needs_you for a closed request is not announced.
        assert_eq!(a.on_journal(needs(5, "b", "pr_2"), t0), Fed::Skipped(Skip::AlreadyClosed));
    }

    #[test]
    fn permission_stream_gives_the_tool_and_closes() {
        let mut a = announcer();
        let t0 = Instant::now();
        let mut p = PermissionRequest {
            id: "pr_9".into(),
            node_id: "claude:s1/a".into(),
            session_key: "claude:s1".into(),
            harness: Harness::Claude,
            tool: "Edit".into(),
            title: "modificare?".into(),
            detail: "src/auth/session.ts".into(),
            context: "".into(),
            created_at: "".into(),
            expires_at: "".into(),
            state: PermissionState::Open,
            decided_by: None,
        };
        a.on_permission(&p);
        let mut e = needs(1, "a", "pr_9");
        e.detail = Some("src/auth/session.ts".into());
        a.on_journal(e.clone(), t0);
        let x = a.next(t0).unwrap();
        assert!(x.text.ends_with("modificare session punto ti esse."), "{}", x.text);
        a.finished(t0);

        p.id = "pr_10".into();
        a.on_permission(&p);
        e.seq = 2;
        e.request_id = Some("pr_10".into());
        a.on_journal(e, t0);
        p.state = PermissionState::Expired;
        assert_eq!(a.on_permission(&p), Fed::Closed { request_id: "pr_10".into(), dropped: 1 });
    }

    #[test]
    fn duplicates_from_a_replay_are_ignored() {
        let mut a = announcer();
        let t0 = Instant::now();
        assert_eq!(a.on_journal(needs(1, "a", "pr_1"), t0), Fed::Queued);
        assert_eq!(a.on_journal(needs(1, "a", "pr_1"), t0), Fed::Skipped(Skip::Duplicate));
        assert_eq!(a.on_journal(ev(2, JournalKind::TaskDone, "m"), t0), Fed::Queued);
        assert_eq!(a.on_journal(ev(2, JournalKind::TaskDone, "m"), t0), Fed::Skipped(Skip::Duplicate));
    }

    #[test]
    fn rate_limit_spares_needs_you_and_expires_old_items() {
        let cfg = QueueConfig { max_per_minute: 2, min_gap_ms: 0, merge_window_ms: 0, ..QueueConfig::announcing() };
        let mut a = Announcer::new(cfg, Templates::italian());
        let t0 = Instant::now();
        for i in 0..4 {
            a.on_journal(ev(i, JournalKind::TaskDone, &format!("m{i}")), t0);
        }
        a.on_journal(needs(10, "n", "pr_1"), t0);
        let said = drain(&mut a, t0, Duration::from_secs(10), ms(100));
        // needs_you first, then two task_done, then the limit holds the rest.
        assert_eq!(said.len(), 3);
        assert_eq!(said[0].1.priority, Priority::NeedsYou);
        assert!(a.next_wakeup(t0 + Duration::from_secs(10)).unwrap() >= t0 + Duration::from_secs(60));
        // task_done expires after 60 s, so the held ones are gone when the window frees.
        assert!(a.next(t0 + Duration::from_secs(61)).is_none());
    }

    #[test]
    fn subagent_started_off_by_default_and_configurable() {
        let mut a = announcer();
        let t0 = Instant::now();
        assert_eq!(a.on_journal(ev(1, JournalKind::SubagentStarted, "a"), t0), Fed::Skipped(Skip::KindOff));
        let mut cfg = QueueConfig::announcing();
        cfg.announce.push(JournalKind::SubagentStarted);
        cfg.needs_you_reasons = vec!["permission".into()];
        a.set_config(cfg);
        assert_eq!(a.on_journal(ev(2, JournalKind::SubagentStarted, "a"), t0), Fed::Queued);
        assert_eq!(a.next(t0).unwrap().text, "L'esploratore è partito: compito a.");
        let mut q = needs(3, "a", "pr_1");
        q.reason = Some("question".into());
        assert_eq!(a.on_journal(q, t0), Fed::Skipped(Skip::ReasonOff));
    }

    #[test]
    fn silent_and_temporary_mute() {
        let mut a = announcer();
        let t0 = Instant::now();
        a.on_journal(ev(1, JournalKind::TaskDone, "m"), t0);
        a.mute(Some(Duration::from_secs(30)), t0);
        assert!(a.next(t0).is_none(), "mute drops what was pending");
        assert_eq!(a.on_journal(ev(2, JournalKind::TaskDone, "m"), t0 + ms(10)), Fed::Skipped(Skip::Muted));
        // Replies still get through a mute (the user asked something).
        a.reply("Va bene.", None, t0 + ms(20));
        assert_eq!(a.next(t0 + ms(20)).unwrap().text, "Va bene.");
        a.finished(t0 + ms(30));
        assert_eq!(a.on_journal(ev(3, JournalKind::TaskDone, "m"), t0 + Duration::from_secs(31)), Fed::Queued);

        a.set_silent(true);
        assert_eq!(a.on_journal(ev(4, JournalKind::TaskDone, "m"), t0), Fed::Skipped(Skip::Silent));
        a.reply("x", None, t0);
        assert_eq!(a.pending_len(), 0);
        a.set_silent(false);
        a.mute(None, t0);
        assert!(a.is_muted(t0 + Duration::from_secs(3600)));
        a.unmute();
        assert!(!a.is_muted(t0));
    }

    #[test]
    fn task_done_cost_is_optional() {
        let cfg = QueueConfig { announce_cost: false, ..QueueConfig::announcing() };
        let mut a = Announcer::new(cfg, Templates::italian());
        let t0 = Instant::now();
        a.on_journal(ev(1, JournalKind::TaskDone, "m"), t0);
        assert_eq!(a.next(t0).unwrap().text, "Il task principale di checkout api è finito, in cinque secondi.");
    }

    #[test]
    fn repeat_says_the_last_announcement_again() {
        let mut a = announcer();
        let t0 = Instant::now();
        assert!(!a.repeat(t0));
        a.on_journal(ev(1, JournalKind::TaskDone, "m"), t0);
        let first = a.next(t0).unwrap();
        a.finished(t0 + ms(100));
        assert!(a.repeat(t0 + ms(200)));
        let again = a.next(t0 + ms(500)).unwrap();
        assert_eq!(again.text, first.text);
        assert_eq!(again.priority, Priority::Reply);
        a.finished(t0 + ms(600));
        // Repeating a repeat still says the original.
        assert!(a.repeat(t0 + ms(700)));
        assert_eq!(a.next(t0 + ms(1000)).unwrap().text, first.text);
        a.finished(t0 + ms(1100));
        // While something is being said, "ripeti" means that.
        a.on_journal(ev(2, JournalKind::SubagentDone, "z"), t0 + ms(1200));
        let now_saying = a.next(t0 + ms(2000)).unwrap();
        assert!(a.repeat(t0 + ms(2100)));
        a.finished(t0 + ms(2500));
        assert_eq!(a.next(t0 + ms(3000)).unwrap().text, now_saying.text);
    }

    #[test]
    fn config_loads_from_toml() {
        let cfg: QueueConfig = toml::from_str(
            "announce = [\"needs_you\", \"subagent_started\"]\nmax_per_minute = 5\n[max_age_ms]\nneeds_you = 1000\n",
        )
        .unwrap();
        assert_eq!(cfg.announce, vec![JournalKind::NeedsYou, JournalKind::SubagentStarted]);
        assert_eq!(cfg.max_per_minute, 5);
        assert_eq!(cfg.max_age_ms.needs_you, 1000);
        assert_eq!(cfg.max_age_ms.task_done, 60_000);
        assert!(toml::from_str::<QueueConfig>("bogus = 1").is_err());
    }
}
