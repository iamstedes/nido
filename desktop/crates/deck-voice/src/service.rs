//! Runs the queue on its own thread: synthesizes, plays, and reports
//! `speaking` start/end per node. The app forwards those as the Tauri event
//! `voice://speaking` `{nodeId, state: "start" | "end"}`.

use crate::audio::{AudioSink, Playback};
use crate::queue::{Announcement, Announcer, Fed, Priority, QueueConfig};
use crate::tts::TtsEngine;
use crate::types::{JournalEvent, PermissionRequest};
use serde::Serialize;
use std::sync::mpsc::{self, RecvTimeoutError, Sender};
use std::thread::JoinHandle;
use std::time::{Duration, Instant};

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum SpeakingState {
    Start,
    End,
}

/// Payload of `voice://speaking`.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct SpeakingEvent {
    pub node_id: String,
    pub state: SpeakingState,
}

/// What the service reports.
#[derive(Debug, Clone, PartialEq)]
pub enum VoiceEvent {
    /// One per node of the announcement, before the audio starts and after it ends.
    Speaking(SpeakingEvent),
    /// An announcement starts (also when it has no node).
    Said(Announcement),
    /// It ended; `interrupted` if it was cut short (its request closed, mute…).
    Done { announcement: Announcement, interrupted: bool },
    /// Synthesis or playback failed; the announcement was skipped.
    Error(String),
}

/// Inputs to the service.
#[derive(Debug, Clone)]
pub enum Input {
    Journal(JournalEvent),
    Permission(PermissionRequest),
    /// Speak a reply to a voice command.
    Reply {
        text: String,
        node_id: Option<String>,
    },
    /// Read an agent's answer aloud (asked by the user; stoppable with `Skip`).
    Readback {
        text: String,
        node_id: String,
    },
    Repeat,
    /// `None`: until `Unmute`.
    Mute(Option<Duration>),
    Unmute,
    SetSilent(bool),
    SetVolume(f32),
    SetConfig(QueueConfig),
    /// Stop what is being said now.
    Skip,
    Shutdown,
}

/// A cheap, cloneable handle to send inputs.
#[derive(Debug, Clone)]
pub struct VoiceHandle(Sender<Input>);

impl VoiceHandle {
    /// Returns false once the service has stopped.
    pub fn send(&self, input: Input) -> bool {
        self.0.send(input).is_ok()
    }
    pub fn journal(&self, ev: JournalEvent) -> bool {
        self.send(Input::Journal(ev))
    }
    pub fn permission(&self, p: PermissionRequest) -> bool {
        self.send(Input::Permission(p))
    }
    pub fn reply(&self, text: impl Into<String>) -> bool {
        self.send(Input::Reply { text: text.into(), node_id: None })
    }
}

/// The running voice.
pub struct VoiceService {
    handle: VoiceHandle,
    thread: Option<JoinHandle<()>>,
}

impl VoiceService {
    /// Starts the thread. `listener` is called from it: keep it quick.
    pub fn start(
        announcer: Announcer,
        tts: Box<dyn TtsEngine>,
        sink: Box<dyn AudioSink>,
        listener: impl Fn(VoiceEvent) + Send + 'static,
    ) -> Self {
        let (tx, rx) = mpsc::channel();
        let thread = std::thread::Builder::new()
            .name("deck-voice".into())
            .spawn(move || {
                Runner { announcer, tts, sink, listener: Box::new(listener), current: None, volume: 1.0 }.run(rx)
            })
            .expect("spawn voice thread");
        VoiceService { handle: VoiceHandle(tx), thread: Some(thread) }
    }

    pub fn handle(&self) -> VoiceHandle {
        self.handle.clone()
    }

    /// Stops what is playing and ends the thread.
    pub fn shutdown(mut self) {
        self.stop();
    }

    fn stop(&mut self) {
        self.handle.send(Input::Shutdown);
        if let Some(t) = self.thread.take() {
            let _ = t.join();
        }
    }
}

impl Drop for VoiceService {
    fn drop(&mut self) {
        self.stop();
    }
}

struct Current {
    announcement: Announcement,
    playback: Box<dyn Playback>,
}

struct Runner {
    announcer: Announcer,
    tts: Box<dyn TtsEngine>,
    sink: Box<dyn AudioSink>,
    listener: Box<dyn Fn(VoiceEvent) + Send>,
    current: Option<Current>,
    volume: f32,
}

const POLL_WHILE_PLAYING: Duration = Duration::from_millis(15);
const IDLE: Duration = Duration::from_secs(1);

impl Runner {
    fn run(mut self, rx: mpsc::Receiver<Input>) {
        loop {
            let now = Instant::now();
            let timeout = if self.current.is_some() {
                POLL_WHILE_PLAYING
            } else {
                self.announcer.next_wakeup(now).map_or(IDLE, |t| t.saturating_duration_since(now)).min(IDLE)
            };
            match rx.recv_timeout(timeout) {
                Ok(Input::Shutdown) | Err(RecvTimeoutError::Disconnected) => {
                    self.end_current(true);
                    return;
                }
                Ok(input) => {
                    self.handle(input);
                    // Take everything already queued before speaking.
                    while let Ok(more) = rx.try_recv() {
                        if matches!(more, Input::Shutdown) {
                            self.end_current(true);
                            return;
                        }
                        self.handle(more);
                    }
                }
                Err(RecvTimeoutError::Timeout) => {}
            }
            if self.current.as_ref().is_some_and(|c| c.playback.is_done()) {
                self.end_current(false);
            }
            if self.current.is_none() {
                self.speak_next();
            }
        }
    }

    fn handle(&mut self, input: Input) {
        let now = Instant::now();
        match input {
            Input::Journal(ev) => match self.announcer.on_journal(ev, now) {
                Fed::Closed { request_id, .. } => self.interrupt_if_about(&request_id),
                Fed::Cleared { node_id, .. } => self.interrupt_if_cleared(&node_id),
                _ => {}
            },
            Input::Permission(p) => {
                if let Fed::Closed { request_id, .. } = self.announcer.on_permission(&p) {
                    self.interrupt_if_about(&request_id);
                }
            }
            Input::Reply { text, node_id } => self.announcer.reply(text, node_id, now),
            Input::Readback { text, node_id } => self.announcer.readback(text, node_id, now),
            Input::Repeat => {
                if !self.announcer.repeat(now) {
                    let t = self.announcer.templates().reply("niente_da_ripetere", &Default::default());
                    self.announcer.reply(t, None, now);
                }
            }
            Input::Mute(d) => {
                self.announcer.mute(d, now);
                self.end_current(true);
            }
            Input::Unmute => self.announcer.unmute(),
            Input::SetSilent(s) => {
                self.announcer.set_silent(s);
                if s {
                    self.end_current(true);
                }
            }
            Input::SetVolume(v) => {
                self.volume = v.clamp(0.0, 1.0);
                self.sink.set_volume(self.volume);
            }
            Input::SetConfig(c) => self.announcer.set_config(c),
            Input::Skip => self.end_current(true),
            Input::Shutdown => {}
        }
    }

    fn interrupt_if_about(&mut self, request_id: &str) {
        if self.current.as_ref().is_some_and(|c| c.announcement.request_id.as_deref() == Some(request_id)) {
            self.end_current(true);
        }
    }

    /// Stops a `needs_you` without a request id being spoken for `node_id`.
    fn interrupt_if_cleared(&mut self, node_id: &str) {
        if self.current.as_ref().is_some_and(|c| {
            let a = &c.announcement;
            a.priority == Priority::NeedsYou && a.request_id.is_none() && a.node_ids.iter().any(|n| n == node_id)
        }) {
            self.end_current(true);
        }
    }

    fn speak_next(&mut self) {
        let Some(a) = self.announcer.next(Instant::now()) else { return };
        let pcm = match self.tts.synth(&a.text) {
            Ok(p) => p,
            Err(e) => {
                (self.listener)(VoiceEvent::Error(format!("{}: {e}", self.tts.name())));
                self.announcer.finished(Instant::now());
                return;
            }
        };
        // The request may have closed while synthesizing.
        if a.request_id.as_deref().is_some_and(|r| self.announcer.is_closed(r)) {
            self.announcer.finished(Instant::now());
            return;
        }
        for n in &a.node_ids {
            (self.listener)(VoiceEvent::Speaking(SpeakingEvent { node_id: n.clone(), state: SpeakingState::Start }));
        }
        (self.listener)(VoiceEvent::Said(a.clone()));
        match self.sink.play(pcm) {
            Ok(playback) => self.current = Some(Current { announcement: a, playback }),
            Err(e) => {
                (self.listener)(VoiceEvent::Error(e.to_string()));
                self.finish(a, true);
            }
        }
    }

    fn end_current(&mut self, interrupted: bool) {
        if let Some(mut c) = self.current.take() {
            if interrupted {
                c.playback.stop();
            }
            self.finish(c.announcement, interrupted);
        }
    }

    fn finish(&mut self, a: Announcement, interrupted: bool) {
        self.announcer.finished(Instant::now());
        for n in &a.node_ids {
            (self.listener)(VoiceEvent::Speaking(SpeakingEvent { node_id: n.clone(), state: SpeakingState::End }));
        }
        (self.listener)(VoiceEvent::Done { announcement: a, interrupted });
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::audio::TimedSink;
    use crate::queue::QueueConfig;
    use crate::templates::Templates;
    use crate::tts::SilentTts;
    use crate::types::{Harness, JournalKind, Role};
    use std::sync::{Arc, Mutex};

    fn ev(seq: i64, kind: JournalKind, node: &str, req: Option<&str>) -> JournalEvent {
        JournalEvent {
            seq,
            at: "2026-12-10T14:34:38Z".into(),
            kind,
            node_id: format!("claude:s1/{node}"),
            session_key: "claude:s1".into(),
            harness: Harness::Claude,
            folder: "checkout-api".into(),
            agent_type: "general-purpose".into(),
            role: Role::Coder,
            title: format!("compito {node}"),
            reason: Some(if kind == JournalKind::PermissionClosed { "allowed" } else { "permission" }.into()),
            detail: Some("npm test".into()),
            request_id: req.map(String::from),
            duration_ms: Some(3000),
            cost_usd: None,
            tool: None,
            cost_exact: None,
        }
    }

    type Log = Arc<Mutex<Vec<(Instant, VoiceEvent)>>>;

    fn start(chars_per_second: f32) -> (VoiceService, Log) {
        let log: Log = Arc::default();
        let l = log.clone();
        let cfg = QueueConfig { merge_window_ms: 100, min_gap_ms: 20, ..QueueConfig::announcing() };
        let svc = VoiceService::start(
            Announcer::new(cfg, Templates::italian()),
            Box::new(SilentTts { chars_per_second, sample_rate: 8000 }),
            Box::new(TimedSink::default()),
            move |e| l.lock().unwrap().push((Instant::now(), e)),
        );
        (svc, log)
    }

    fn wait_for(log: &Log, timeout: Duration, f: impl Fn(&[(Instant, VoiceEvent)]) -> bool) -> bool {
        let end = Instant::now() + timeout;
        while Instant::now() < end {
            if f(&log.lock().unwrap()) {
                return true;
            }
            std::thread::sleep(Duration::from_millis(5));
        }
        false
    }

    fn dones(l: &[(Instant, VoiceEvent)]) -> usize {
        l.iter().filter(|(_, e)| matches!(e, VoiceEvent::Done { .. })).count()
    }

    #[test]
    fn ten_events_in_two_seconds_never_overlap() {
        let (svc, log) = start(2000.0); // ~40 ms per sentence
        let h = svc.handle();
        for i in 0..10 {
            let e = match i % 3 {
                0 => ev(i, JournalKind::NeedsYou, &format!("n{i}"), Some(&format!("pr_{i}"))),
                1 => ev(i, JournalKind::SubagentDone, &format!("n{i}"), None),
                _ => ev(i, JournalKind::TaskDone, "main", None),
            };
            h.journal(e);
            std::thread::sleep(Duration::from_millis(20));
        }
        // Every event is said once (subagent_done possibly merged).
        let covered = |l: &[(Instant, VoiceEvent)]| -> usize {
            l.iter()
                .map(|(_, e)| if let VoiceEvent::Done { announcement, .. } = e { announcement.seqs.len() } else { 0 })
                .sum()
        };
        assert!(wait_for(&log, Duration::from_secs(5), |l| covered(l) == 10), "{:#?}", log.lock().unwrap());
        let l = log.lock().unwrap();
        // Said and Done strictly alternate: never two at once.
        let mut open = false;
        for (_, e) in l.iter() {
            match e {
                VoiceEvent::Said(_) => {
                    assert!(!open, "overlap");
                    open = true;
                }
                VoiceEvent::Done { interrupted, .. } => {
                    assert!(open);
                    assert!(!interrupted);
                    open = false;
                }
                VoiceEvent::Error(e) => panic!("{e}"),
                _ => {}
            }
        }
        // Every node that starts speaking also ends.
        let starts =
            l.iter().filter(|(_, e)| matches!(e, VoiceEvent::Speaking(s) if s.state == SpeakingState::Start)).count();
        let ends =
            l.iter().filter(|(_, e)| matches!(e, VoiceEvent::Speaking(s) if s.state == SpeakingState::End)).count();
        assert_eq!(starts, ends);
        drop(l);
        svc.shutdown();
    }

    #[test]
    fn closing_the_request_stops_its_announcement() {
        let (svc, log) = start(5.0); // several seconds per sentence
        let h = svc.handle();
        h.journal(ev(1, JournalKind::NeedsYou, "a", Some("pr_1")));
        assert!(wait_for(&log, Duration::from_secs(2), |l| l.iter().any(|(_, e)| matches!(e, VoiceEvent::Said(_)))));
        let t = Instant::now();
        h.journal(ev(2, JournalKind::PermissionClosed, "a", Some("pr_1")));
        assert!(wait_for(&log, Duration::from_secs(1), |l| dones(l) == 1));
        assert!(t.elapsed() < Duration::from_millis(300));
        let l = log.lock().unwrap();
        assert!(l.iter().any(|(_, e)| matches!(e, VoiceEvent::Done { interrupted: true, .. })));
        assert!(l.iter().any(|(_, e)| *e
            == VoiceEvent::Speaking(SpeakingEvent { node_id: "claude:s1/a".into(), state: SpeakingState::End })));
        drop(l);
        svc.shutdown();
    }

    #[test]
    fn speaking_event_serializes_for_tauri() {
        let e = SpeakingEvent { node_id: "claude:s/a".into(), state: SpeakingState::Start };
        assert_eq!(serde_json::to_string(&e).unwrap(), r#"{"nodeId":"claude:s/a","state":"start"}"#);
    }

    #[test]
    fn repeat_and_replies() {
        let (svc, log) = start(2000.0);
        let h = svc.handle();
        h.send(Input::Repeat);
        assert!(wait_for(&log, Duration::from_secs(2), |l| l
            .iter()
            .any(|(_, e)| matches!(e, VoiceEvent::Said(a) if a.text == "Non ho niente da ripetere."))));
        h.journal(ev(1, JournalKind::TaskDone, "main", None));
        assert!(wait_for(&log, Duration::from_secs(2), |l| dones(l) == 2));
        h.send(Input::Repeat);
        assert!(wait_for(&log, Duration::from_secs(2), |l| dones(l) == 3));
        let l = log.lock().unwrap();
        let said: Vec<&str> = l
            .iter()
            .filter_map(|(_, e)| if let VoiceEvent::Said(a) = e { Some(a.text.as_str()) } else { None })
            .collect();
        assert_eq!(said[1], said[2]);
        drop(l);
        svc.shutdown();
    }

    #[test]
    fn mute_cuts_the_current_announcement() {
        let (svc, log) = start(5.0);
        let h = svc.handle();
        h.journal(ev(1, JournalKind::TaskDone, "main", None));
        assert!(wait_for(&log, Duration::from_secs(2), |l| l.iter().any(|(_, e)| matches!(e, VoiceEvent::Said(_)))));
        h.send(Input::Mute(Some(Duration::from_secs(60))));
        assert!(wait_for(&log, Duration::from_secs(1), |l| dones(l) == 1));
        h.journal(ev(2, JournalKind::TaskDone, "main", None));
        std::thread::sleep(Duration::from_millis(200));
        assert_eq!(log.lock().unwrap().iter().filter(|(_, e)| matches!(e, VoiceEvent::Said(_))).count(), 1);
        svc.shutdown();
    }
}
