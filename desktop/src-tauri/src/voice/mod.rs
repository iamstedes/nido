//! The voice in the app (docs/desk-voice-app.md): `deck-voice`'s
//! `VoiceService` fed with the daemon's stream, push-to-talk, and the
//! `voice://…` events and `voice_*` commands shared with the UI.
//!
//! Rules from docs/VOICE-PILOT.md that this module keeps:
//! - automatic announcements and voice approvals are off unless the user
//!   turns them on (`voice_settings`);
//! - dictation becomes a draft with its recipient; it is sent only on an
//!   explicit action, once, with `POST …/text`, and never typed or pasted
//!   into the foreground window. A send that does not deliver (`fallback`,
//!   an error, a recipient gone) keeps the draft;
//! - status and readback are separate; a readback says when it is only a
//!   preview (`GET …/answer`, contract 1.1).

pub mod commands;
pub mod engines;
pub mod shortcut;

use std::collections::HashMap;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};
use std::time::Instant;

use deck_voice::audio::Pcm;
use deck_voice::commands::{self as vcmd, Command};
use deck_voice::queue::{Announcer, QueueConfig};
use deck_voice::readout::{self, NodeView};
use deck_voice::router::{Action, Context, Draft, Router, RouterConfig};
use deck_voice::service::{Input, VoiceEvent, VoiceService};
use deck_voice::stt::SttEngine;
use deck_voice::templates::{Templates, Vars};
use deck_voice::types::{Answer, Harness, JournalEvent, PermissionRequest};
use deck_voice::vad::Vad;
use desk_client::{DeskClient, FocusTarget};
use serde::{Deserialize, Serialize};
use serde_json::{json, Value};

use crate::commands::{CmdError, Result};
use engines::{EngineState, Engines, Recorder};

/// Event names (core → UI).
pub mod ev {
    pub const SPEAKING: &str = "voice://speaking";
    pub const DRAFT: &str = "voice://draft";
    pub const LISTENING: &str = "voice://listening";
    pub const READBACK: &str = "voice://readback";
    pub const STATUS: &str = "voice://status";
    pub const CHOOSE: &str = "voice://choose";
    pub const SENT: &str = "voice://sent";
}

/// The default push-to-talk shortcut.
pub const DEFAULT_PTT: &str = "CommandOrControl+Shift+Space";

pub type Emitter = Arc<dyn Fn(&'static str, Value) + Send + Sync>;
/// Copies text to the system clipboard (the app's clipboard plugin).
pub type CopyFn = Arc<dyn Fn(&str) -> std::result::Result<(), String> + Send + Sync>;
pub type FocusFn = Arc<dyn Fn(&str, &FocusTarget) -> std::result::Result<(), String> + Send + Sync>;

/// Payload of `voice://draft` (or `null`).
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct DraftView {
    pub text: String,
    pub node_id: Option<String>,
    /// The recipient as shown, when it is in the tree; `null` otherwise.
    pub target: Option<String>,
    /// No recipient, or it is no longer in the tree: ask the user to pick one.
    pub needs_target: bool,
}

/// What `voice_settings` takes (and the app saves in settings.rs).
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct VoiceSettings {
    pub announcements: bool,
    /// Post-pilot: off by default.
    pub voice_approvals: bool,
    /// The global push-to-talk shortcut ("" for none).
    pub ptt: String,
}

impl Default for VoiceSettings {
    fn default() -> Self {
        VoiceSettings {
            announcements: false,
            voice_approvals: false,
            ptt: DEFAULT_PTT.into(),
        }
    }
}

/// Payload of `voice://status`.
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct VoiceStatus {
    pub tts: EngineState,
    pub stt: EngineState,
    pub announcements: bool,
    pub voice_approvals: bool,
    /// The shortcut registered now; "" when none.
    pub ptt: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub ptt_error: Option<String>,
    /// Why `stt` is not `ready` (no model, hash not pinned, no microphone…),
    /// or what it is doing (downloading the model).
    #[serde(skip_serializing_if = "Option::is_none")]
    pub stt_error: Option<String>,
    /// The model is missing and `voice_download_model` would fetch it.
    #[serde(skip_serializing_if = "std::ops::Not::not")]
    pub stt_download: bool,
}

#[derive(Default)]
struct View {
    nodes: Vec<NodeView>,
    permissions: Vec<PermissionRequest>,
    selected: Option<String>,
    /// Whether the draft's recipient was in the last tree (to say once that it is gone).
    draft_present: bool,
}

pub struct Voice {
    emit: Emitter,
    templates: Templates,
    service: Mutex<VoiceService>,
    router: Mutex<Router>,
    view: Mutex<View>,
    client: Mutex<Option<DeskClient>>,
    focus: Mutex<Option<FocusFn>>,
    copy: Mutex<Option<CopyFn>>,
    /// What the core itself said (`say`), for the tests.
    #[cfg(test)]
    said: Mutex<Vec<String>>,
    recorder: Arc<Mutex<Option<Box<dyn Recorder>>>>,
    stt: Arc<Mutex<Option<Box<dyn SttEngine>>>>,
    status: Mutex<VoiceStatus>,
    listening: AtomicBool,
    /// Held while a recording is transcribed and acted on (FIFO).
    transcribing: tokio::sync::Mutex<()>,
    /// Readbacks queued or speaking: node → preview.
    previews: Arc<Mutex<HashMap<String, bool>>>,
    ptt_queue: Mutex<Option<tokio::sync::mpsc::UnboundedSender<bool>>>,
}

fn emit_speaking(emit: &Emitter, node_ids: &[String], state: &str) {
    if node_ids.is_empty() {
        emit(ev::SPEAKING, json!({ "nodeId": null, "state": state }));
    }
    for n in node_ids {
        emit(ev::SPEAKING, json!({ "nodeId": n, "state": state }));
    }
}

/// The service's events → `voice://speaking` and `voice://readback`.
///
/// With a voice that cannot be heard (`tts` not `ready`: the silent engine)
/// nothing is reported: no "Sto parlando" for a sentence nobody hears.
fn listener(
    emit: Emitter,
    previews: Arc<Mutex<HashMap<String, bool>>>,
    audible: bool,
) -> impl Fn(VoiceEvent) + Send + 'static {
    move |e| match e {
        VoiceEvent::Said(_) if !audible => {}
        VoiceEvent::Done {
            announcement: a, ..
        } if !audible => {
            if let (true, Some(n)) = (a.readback, a.node_ids.first()) {
                previews.lock().unwrap().remove(n);
            }
        }
        VoiceEvent::Said(a) => {
            emit_speaking(&emit, &a.node_ids, "start");
            if let (true, Some(n)) = (a.readback, a.node_ids.first()) {
                let preview = previews.lock().unwrap().get(n).copied().unwrap_or(false);
                emit(
                    ev::READBACK,
                    json!({ "nodeId": n, "state": "start", "preview": preview }),
                );
            }
        }
        VoiceEvent::Done {
            announcement: a,
            interrupted,
        } => {
            emit_speaking(&emit, &a.node_ids, "end");
            if let (true, Some(n)) = (a.readback, a.node_ids.first()) {
                let preview = previews.lock().unwrap().remove(n).unwrap_or(false);
                let state = if interrupted { "stopped" } else { "end" };
                emit(
                    ev::READBACK,
                    json!({ "nodeId": n, "state": state, "preview": preview }),
                );
            }
        }
        VoiceEvent::Error(m) => log::warn!("voice: {m}"),
        VoiceEvent::Speaking(_) => {}
    }
}

fn label(n: &NodeView) -> String {
    let title = if n.title.trim().is_empty() {
        &n.agent_type
    } else {
        &n.title
    };
    let who = match n.harness {
        Some(Harness::Claude) => " (Claude)",
        Some(Harness::Codex) => " (Codex)",
        None => "",
    };
    format!("{} · {title}{who}", n.folder)
}

impl Voice {
    pub fn new(emit: Emitter, engines: Engines, settings: &VoiceSettings) -> Arc<Voice> {
        let templates = Templates::italian();
        let previews: Arc<Mutex<HashMap<String, bool>>> = Arc::default();
        let cfg = QueueConfig {
            auto_announce: settings.announcements,
            ..QueueConfig::default()
        };
        let service = VoiceService::start(
            Announcer::new(cfg, templates.clone()),
            engines.tts,
            engines.sink,
            listener(
                emit.clone(),
                previews.clone(),
                engines.tts_state == EngineState::Ready,
            ),
        );
        let router = Router::with_config(
            templates.clone(),
            RouterConfig {
                voice_approvals: settings.voice_approvals,
            },
        );
        Arc::new(Voice {
            emit,
            templates,
            service: Mutex::new(service),
            router: Mutex::new(router),
            view: Mutex::default(),
            client: Mutex::new(None),
            focus: Mutex::new(None),
            copy: Mutex::new(None),
            #[cfg(test)]
            said: Mutex::default(),
            recorder: Arc::new(Mutex::new(engines.recorder)),
            stt: Arc::new(Mutex::new(engines.stt)),
            status: Mutex::new(VoiceStatus {
                tts: engines.tts_state,
                stt: engines.stt_state,
                announcements: settings.announcements,
                voice_approvals: settings.voice_approvals,
                ptt: String::new(),
                ptt_error: None,
                stt_error: None,
                stt_download: engines.stt_download,
            }),
            listening: AtomicBool::new(false),
            transcribing: tokio::sync::Mutex::new(()),
            previews,
            ptt_queue: Mutex::new(None),
        })
    }

    /// Replaces the engines (new model paths in the settings): restarts the
    /// voice thread, keeping the draft, the tree and the settings.
    pub fn set_engines(&self, engines: Engines) {
        let announcements = self.status.lock().unwrap().announcements;
        let cfg = QueueConfig {
            auto_announce: announcements,
            ..QueueConfig::default()
        };
        let service = VoiceService::start(
            Announcer::new(cfg, self.templates.clone()),
            engines.tts,
            engines.sink,
            listener(
                self.emit.clone(),
                self.previews.clone(),
                engines.tts_state == EngineState::Ready,
            ),
        );
        let old = std::mem::replace(&mut *self.service.lock().unwrap(), service);
        old.shutdown();
        *self.recorder.lock().unwrap() = engines.recorder;
        *self.stt.lock().unwrap() = engines.stt;
        {
            let mut s = self.status.lock().unwrap();
            s.tts = engines.tts_state;
            s.stt = engines.stt_state;
            s.stt_error = engines.stt_error.clone();
            s.stt_download = engines.stt_download;
        }
        self.emit_status();
    }

    fn send(&self, input: Input) {
        let h = self.service.lock().unwrap().handle();
        if !h.send(input) {
            log::warn!("voice: the voice thread stopped");
        }
    }

    /// Starts the worker that runs push-to-talk presses and releases in order
    /// (the shortcut handler and the UI button only queue them).
    pub fn start_ptt_worker(self: &Arc<Self>) {
        let (tx, mut rx) = tokio::sync::mpsc::unbounded_channel::<bool>();
        *self.ptt_queue.lock().unwrap() = Some(tx);
        let me = self.clone();
        tauri::async_runtime::spawn(async move {
            while let Some(down) = rx.recv().await {
                // Do not wait for the transcription: the next press must reach the microphone now.
                let _ = me.ptt(down).await;
            }
        });
    }

    /// Queues a press (`true`) or release (`false`).
    pub fn ptt_event(&self, down: bool) {
        if let Some(tx) = self.ptt_queue.lock().unwrap().as_ref() {
            let _ = tx.send(down);
        }
    }

    pub fn set_client(&self, client: Option<DeskClient>) {
        *self.client.lock().unwrap() = client;
    }

    /// With a copy function the core copies a `fallback: clipboard` itself,
    /// and says "copiato" only when the copy worked.
    pub fn set_copy(&self, f: CopyFn) {
        *self.copy.lock().unwrap() = Some(f);
    }

    pub fn set_focus(&self, f: FocusFn) {
        *self.focus.lock().unwrap() = Some(f);
    }

    fn client(&self) -> Result<DeskClient> {
        self.client
            .lock()
            .unwrap()
            .clone()
            .ok_or_else(|| CmdError::local("not connected"))
    }

    // ---- settings and status ----

    pub fn status(&self) -> VoiceStatus {
        self.status.lock().unwrap().clone()
    }

    pub fn emit_status(&self) {
        let s = self.status();
        (self.emit)(ev::STATUS, serde_json::to_value(s).unwrap_or(Value::Null));
    }

    /// Applies announcements and voice approvals (the shortcut is shortcut.rs's).
    pub fn apply_settings(&self, s: &VoiceSettings) {
        self.send(Input::SetConfig(QueueConfig {
            auto_announce: s.announcements,
            ..QueueConfig::default()
        }));
        self.router.lock().unwrap().set_config(RouterConfig {
            voice_approvals: s.voice_approvals,
        });
        let mut st = self.status.lock().unwrap();
        st.announcements = s.announcements;
        st.voice_approvals = s.voice_approvals;
    }

    /// What the speech recognition is doing while it is not ready yet.
    pub fn set_stt_note(&self, note: &str) {
        {
            let mut s = self.status.lock().unwrap();
            s.stt_error = Some(note.to_string());
            s.stt_download = false;
        }
        self.emit_status();
    }

    /// Records which shortcut is registered (or why none is).
    pub fn set_ptt_state(&self, ptt: String, error: Option<String>) {
        let mut st = self.status.lock().unwrap();
        st.ptt = ptt;
        st.ptt_error = error;
    }

    pub fn snapshot(&self) -> Value {
        let status = self.status();
        json!({ "status": status, "draft": self.draft_view(), "ptt": status.ptt })
    }

    // ---- the daemon's stream ----

    pub fn on_tree(&self, tree: &Value) {
        let nodes = readout::nodes_from_tree(tree);
        // One by one: a request the voice cannot read is skipped, not the list.
        let permissions = tree["permissions"]
            .as_array()
            .map(|ps| {
                ps.iter()
                    .filter_map(|p| serde_json::from_value(p.clone()).ok())
                    .collect()
            })
            .unwrap_or_default();
        let gone = {
            let mut v = self.view.lock().unwrap();
            v.nodes = nodes;
            v.permissions = permissions;
            let target = self
                .router
                .lock()
                .unwrap()
                .draft()
                .and_then(|d| d.node_id.clone());
            let present = target
                .as_ref()
                .is_some_and(|t| v.nodes.iter().any(|n| &n.node_id == t));
            let gone = target.is_some() && v.draft_present && !present;
            v.draft_present = present;
            gone
        };
        if gone {
            self.emit_draft();
        }
    }

    pub fn on_journal(&self, j: &Value) {
        match serde_json::from_value::<JournalEvent>(j.clone()) {
            Ok(e) => self.send(Input::Journal(e)),
            Err(e) => log::debug!("voice: journal event skipped: {e}"),
        }
    }

    pub fn on_permission(&self, p: &Value) {
        match serde_json::from_value::<PermissionRequest>(p.clone()) {
            Ok(p) => self.send(Input::Permission(p)),
            Err(e) => log::debug!("voice: permission event skipped: {e}"),
        }
    }

    // ---- the draft ----

    pub fn draft_view(&self) -> Option<DraftView> {
        let d = self.router.lock().unwrap().draft().cloned()?;
        let v = self.view.lock().unwrap();
        let node = d
            .node_id
            .as_ref()
            .and_then(|id| v.nodes.iter().find(|n| &n.node_id == id));
        Some(DraftView {
            text: d.text,
            node_id: d.node_id.clone(),
            target: node.map(label),
            needs_target: node.is_none(),
        })
    }

    fn emit_draft(&self) {
        let d = self.draft_view();
        if let Some(d) = &d {
            let mut v = self.view.lock().unwrap();
            v.draft_present = !d.needs_target;
        }
        (self.emit)(ev::DRAFT, serde_json::to_value(d).unwrap_or(Value::Null));
    }

    /// `voice_edit_draft`: the user typed. Starts a draft for `node_id` when
    /// there is none; a different recipient is refused (retarget first).
    pub fn edit_draft(&self, text: String, node_id: Option<String>) -> Result<()> {
        let asked = node_id.clone();
        let node_id = self.recipient(node_id);
        let mut r = self.router.lock().unwrap();
        if text.is_empty() {
            r.discard_draft();
            return Ok(());
        }
        match r.draft() {
            Some(d) if node_id.is_some() && d.node_id.is_some() && d.node_id != node_id => {
                return Err(CmdError::new(
                    409,
                    "the draft is for another recipient: choose it explicitly first",
                ))
            }
            Some(_) => {
                r.edit_draft(text);
                drop(r);
            }
            None => {
                r.set_draft(Draft {
                    text,
                    node_id: node_id.clone(),
                });
                drop(r);
                let mut v = self.view.lock().unwrap();
                v.draft_present = node_id
                    .as_ref()
                    .is_some_and(|id| v.nodes.iter().any(|n| &n.node_id == id));
            }
        }
        self.echo_if_moved(&asked, &node_id);
        Ok(())
    }

    /// `voice_retarget_draft`: the user picked a recipient.
    pub fn retarget_draft(&self, node_id: Option<String>) {
        let asked = node_id.clone();
        let node_id = self.recipient(node_id);
        self.router.lock().unwrap().retarget_draft(node_id.clone());
        {
            let mut v = self.view.lock().unwrap();
            v.draft_present = node_id
                .as_ref()
                .is_some_and(|id| v.nodes.iter().any(|n| &n.node_id == id));
        }
        self.echo_if_moved(&asked, &node_id);
    }

    /// Changes from the UI are not echoed, except when the core moved the
    /// recipient (a subagent became its main agent): then the UI gets the
    /// draft as it really is, with the root's label, and does not keep
    /// showing the subagent.
    fn echo_if_moved(&self, asked: &Option<String>, used: &Option<String>) {
        if asked != used {
            self.emit_draft();
        }
    }

    /// Text goes to a session's main agent: a subagent cannot take a prompt
    /// (the daemon answers `fallback`), so a subagent becomes its root.
    fn recipient(&self, node_id: Option<String>) -> Option<String> {
        let v = self.view.lock().unwrap();
        node_id.map(|id| readout::recipient_of(&v.nodes, &id).to_string())
    }

    pub fn discard_draft(&self) {
        self.router.lock().unwrap().discard_draft();
    }

    pub fn select(&self, node_id: Option<String>) {
        self.view.lock().unwrap().selected = node_id;
    }

    /// `voice_send_draft`: the explicit send. `POST …/text` once, to the
    /// draft's recipient; the TextResult comes back. Only `sent` clears the
    /// draft.
    pub async fn send_draft(&self) -> Result<Value> {
        let actions = {
            let v = self.view.lock().unwrap();
            let mut r = self.router.lock().unwrap();
            match r.draft() {
                None => return Err(CmdError::new(409, "no draft to send")),
                Some(d) if d.text.trim().is_empty() => {
                    return Err(CmdError::new(409, "the draft is empty"))
                }
                Some(d)
                    if !d
                        .node_id
                        .as_ref()
                        .is_some_and(|id| v.nodes.iter().any(|n| &n.node_id == id)) =>
                {
                    return Err(CmdError::new(409, "the draft has no recipient: choose one"))
                }
                Some(_) => {}
            }
            let ctx = Context {
                selected_node: v.selected.as_deref(),
                nodes: &v.nodes,
                permissions: &v.permissions,
            };
            r.send_draft(&ctx)
        };
        for a in actions {
            if let Action::SendText { node_id, text } = a {
                return self.deliver(node_id, text).await;
            }
        }
        Err(CmdError::new(409, "the draft has no recipient: choose one"))
    }

    /// The one place that sends text to a session. Never retried: a timeout
    /// may still have delivered it.
    async fn deliver(&self, node_id: String, text: String) -> Result<Value> {
        // While the request was out the draft was out of the router: the
        // user may have started a newer one (`voice_edit_draft`). Only put
        // the sent text back, or clear the UI, when nothing newer is there.
        let keep = |node: Option<String>| -> bool {
            let mut r = self.router.lock().unwrap();
            if r.draft().is_some() {
                return false;
            }
            r.set_draft(Draft {
                text: text.clone(),
                node_id: node,
            });
            true
        };
        let newer = || self.router.lock().unwrap().draft().is_some();
        let client = match self.client() {
            Ok(c) => c,
            Err(e) => {
                keep(Some(node_id));
                self.say("invio_fallito");
                return Err(e);
            }
        };
        match client
            .send_text(&node_id, &json!({ "text": text, "submit": true }))
            .await
        {
            Ok(res) if res["status"] == "sent" => {
                log::info!("voice: text sent to {node_id}");
                if !newer() {
                    (self.emit)(ev::DRAFT, Value::Null);
                }
                self.say("testo_inviato");
                Ok(res)
            }
            Ok(mut res) => {
                // fallback: clipboard. Not delivered: the draft stays. "Copiato"
                // is said only after a copy that worked (B2); without a copy
                // in the core the UI copies and says how it went.
                keep(Some(node_id));
                if res["fallback"] == "check" {
                    // It may have arrived: a copy would invite a second one.
                    self.say("invio_da_controllare");
                    return Ok(res);
                }
                let copy = self.copy.lock().unwrap().clone();
                match copy.map(|c| c(&text)) {
                    None => self.say("testo_non_inviato"),
                    Some(Ok(())) => {
                        res["copied"] = json!(true);
                        self.say("testo_copiato");
                    }
                    Some(Err(e)) => {
                        log::warn!("voice: copy: {e}");
                        res["copied"] = json!(false);
                        res["copyError"] = json!(e);
                        self.say("copia_fallita");
                    }
                }
                Ok(res)
            }
            Err(e) if e.status() == 404 => {
                if keep(None) {
                    self.emit_draft();
                }
                self.say("destinatario_sparito");
                Err(e.into())
            }
            Err(e) => {
                log::warn!("voice: text to {node_id}: {e}");
                keep(Some(node_id));
                self.say("invio_fallito");
                Err(e.into())
            }
        }
    }

    // ---- speaking ----

    fn say(&self, key: &str) {
        let text = self.templates.reply(key, &Vars::new());
        #[cfg(test)]
        self.said.lock().unwrap().push(text.clone());
        self.send(Input::Reply {
            text,
            node_id: None,
        });
    }

    /// `voice_stop`: stops what is being said.
    pub fn stop(&self) {
        self.send(Input::Skip);
    }

    /// `voice_status`: says the status of a session (or of the project when
    /// `node_id` is None). Returns what is said.
    pub async fn status_of(&self, node_id: Option<String>) -> Result<String> {
        let actions = {
            let v = self.view.lock().unwrap();
            let ctx = Context {
                selected_node: node_id.as_deref(),
                nodes: &v.nodes,
                permissions: &v.permissions,
            };
            self.router
                .lock()
                .unwrap()
                .route(Command::Status { query: None }, &ctx, Instant::now())
        };
        let text = actions
            .iter()
            .find_map(|a| {
                if let Action::Status { text, .. } = a {
                    Some(text.clone())
                } else {
                    None
                }
            })
            .unwrap_or_default();
        self.dispatch(actions).await;
        Ok(text)
    }

    /// `voice_read_answer`: fetches the node's answer and reads it.
    pub async fn read_answer(&self, node_id: &str) -> Result<Value> {
        let answer = match self.client() {
            Ok(c) => match c.answer(node_id).await {
                Ok(v) => match serde_json::from_value::<Answer>(v) {
                    Ok(a) => Some(a),
                    Err(e) => {
                        log::warn!("voice: answer of {node_id}: {e}");
                        None
                    }
                },
                // A 1.0 daemon has no …/answer: the tree's preview, said as such.
                Err(e) => {
                    log::info!("voice: answer of {node_id}: {e}; reading the preview");
                    None
                }
            },
            Err(_) => None,
        };
        let action = {
            let v = self.view.lock().unwrap();
            let ctx = Context {
                selected_node: Some(node_id),
                nodes: &v.nodes,
                permissions: &v.permissions,
            };
            self.router
                .lock()
                .unwrap()
                .readback(&ctx, node_id, answer.as_ref())
        };
        let preview = matches!(action, Action::Readback { preview: true, .. });
        let known = matches!(action, Action::Readback { .. });
        self.dispatch(vec![action]).await;
        if !known {
            return Err(CmdError::new(404, "unknown node"));
        }
        Ok(json!({ "preview": preview }))
    }

    /// `voice_read_text`: reads a text the person asked to hear, such as the
    /// «Cosa è successo mentre ero via?» summary. Only on request: nothing
    /// calls it by itself, and it is not an announcement of a state or the
    /// answer of an agent. Like a spoken reply, it is dropped in silent mode.
    pub fn read_text(&self, text: &str) -> Result<()> {
        let text = text.trim();
        if text.is_empty() {
            return Err(CmdError::new(400, "no text to read"));
        }
        if text.chars().count() > READ_TEXT_MAX {
            return Err(CmdError::new(400, "text too long to read"));
        }
        #[cfg(test)]
        self.said.lock().unwrap().push(text.to_string());
        self.send(Input::Reply {
            text: text.to_string(),
            node_id: None,
        });
        Ok(())
    }

    // ---- push-to-talk ----

    /// Key down: start recording. Key up: stop, transcribe, act.
    ///
    /// The microphone follows the key at once; transcription runs apart
    /// (one at a time, in order), so a press during a transcription is not
    /// queued behind it. Returns the transcription task, if one started.
    pub async fn ptt(self: &Arc<Self>, down: bool) -> Option<tokio::task::JoinHandle<()>> {
        if down {
            if self.listening.load(Ordering::SeqCst) {
                return None; // key repeat
            }
            let started = match self.recorder.lock().unwrap().as_mut() {
                None => Err(match self.status() {
                    st if st.stt == EngineState::Off => {
                        crate::i18n::t("core.noCapture", &[])
                    }
                    st => st
                        .stt_error
                        .unwrap_or_else(|| crate::i18n::t("core.noMic", &[])),
                }),
                Some(r) => r.start(),
            };
            match started {
                Ok(()) => {
                    // Load the speech model while the person speaks. Busy
                    // means a transcription holds it: it is loaded already.
                    if let Ok(stt) = self.stt.try_lock() {
                        if let Some(e) = stt.as_ref() {
                            e.warm();
                        }
                    }
                    self.listening.store(true, Ordering::SeqCst);
                    self.send(Input::Skip); // talking over the voice stops it
                    (self.emit)(ev::LISTENING, json!({ "state": "start" }));
                }
                Err(m) => (self.emit)(ev::LISTENING, json!({ "state": "error", "message": m })),
            }
            return None;
        }
        if !self.listening.swap(false, Ordering::SeqCst) {
            return None;
        }
        let recorder = self.recorder.clone();
        let pcm = tokio::task::spawn_blocking(move || -> std::result::Result<Pcm, String> {
            recorder
                .lock()
                .unwrap()
                .as_mut()
                .ok_or_else(|| crate::i18n::t("core.noMic", &[]))?
                .stop()
        })
        .await
        .unwrap_or_else(|e| Err(e.to_string()));
        let pcm = match pcm {
            Ok(p) => p,
            Err(m) => {
                (self.emit)(ev::LISTENING, json!({ "state": "error", "message": m }));
                return None;
            }
        };
        (self.emit)(ev::LISTENING, json!({ "state": "end" }));
        let me = self.clone();
        Some(tokio::spawn(async move { me.transcribe(pcm).await }))
    }

    /// Speech to text to action, one recording at a time and in order.
    async fn transcribe(&self, pcm: Pcm) {
        let _turn = self.transcribing.lock().await;
        let stt = self.stt.clone();
        let res =
            tokio::task::spawn_blocking(move || -> std::result::Result<Option<String>, String> {
                let vad = Vad::default();
                if !vad.has_speech(&pcm) {
                    return Ok(None);
                }
                let pcm = vad.trim(&pcm);
                let guard = stt.lock().unwrap();
                let engine = guard
                    .as_ref()
                    .ok_or_else(|| crate::i18n::t("core.noStt", &[]))?;
                engine.transcribe(&pcm).map(Some).map_err(|e| e.to_string())
            })
            .await
            .unwrap_or_else(|e| Err(e.to_string()));
        match res {
            Ok(Some(text)) => self.transcript(&text).await,
            Ok(None) => {}
            Err(m) => (self.emit)(ev::LISTENING, json!({ "state": "error", "message": m })),
        }
    }

    /// A transcription: parse, route, act. Nothing happens for silence or noise.
    pub async fn transcript(&self, text: &str) {
        log::info!("voice: heard {text:?}");
        let Some(cmd) = vcmd::parse(text) else { return };
        let actions = {
            let v = self.view.lock().unwrap();
            let ctx = Context {
                selected_node: v.selected.as_deref(),
                nodes: &v.nodes,
                permissions: &v.permissions,
            };
            self.router.lock().unwrap().route(cmd, &ctx, Instant::now())
        };
        self.dispatch(actions).await;
    }

    async fn dispatch(&self, actions: Vec<Action>) {
        for a in actions {
            match a {
                Action::Draft(_) => self.emit_draft(),
                Action::DraftDiscarded => (self.emit)(ev::DRAFT, Value::Null),
                Action::SendText { node_id, text } => {
                    // Said "invia": no command returns the result, so an event does.
                    let res = self.deliver(node_id.clone(), text).await;
                    let payload = match res {
                        Ok(r) => json!({ "nodeId": node_id, "result": r, "error": null }),
                        Err(e) => {
                            json!({ "nodeId": node_id, "result": null, "error": serde_json::to_value(&e).unwrap_or_default() })
                        }
                    };
                    (self.emit)(ev::SENT, payload);
                }
                Action::Status { text, node_ids } => {
                    self.send(Input::Reply {
                        text,
                        node_id: node_ids.into_iter().next(),
                    });
                }
                Action::ChooseSession { node_ids } => {
                    (self.emit)(ev::CHOOSE, json!({ "nodeIds": node_ids }))
                }
                Action::ReadAnswer { node_id } => {
                    let _ = Box::pin(self.read_answer(&node_id)).await;
                }
                Action::Readback {
                    node_id,
                    text,
                    preview,
                } => {
                    self.previews
                        .lock()
                        .unwrap()
                        .insert(node_id.clone(), preview);
                    self.send(Input::Readback { text, node_id });
                }
                Action::StopSpeaking => self.send(Input::Skip),
                Action::Decide {
                    request_id,
                    decision,
                    ..
                } => {
                    if !self.status().voice_approvals {
                        continue; // the router already refuses; belt and braces
                    }
                    let body = serde_json::to_value(&decision).unwrap_or_default();
                    if let Err(e) = async {
                        self.client()?
                            .decide(&request_id, &body)
                            .await
                            .map_err(CmdError::from)
                    }
                    .await
                    {
                        log::warn!("voice: decision on {request_id}: {}", e.status());
                    }
                }
                Action::Focus { node_id } => {
                    let r: Result<()> = async {
                        let target = self.client()?.focus_target(&node_id).await?;
                        let f = self.focus.lock().unwrap().clone();
                        if let Some(f) = f {
                            f(&node_id, &target).map_err(CmdError::local)?;
                        }
                        Ok(())
                    }
                    .await;
                    if let Err(e) = r {
                        log::warn!("voice: focus {node_id}: {}", e.status());
                    }
                }
                Action::Mute(d) => self.send(Input::Mute(d)),
                Action::Unmute => self.send(Input::Unmute),
                Action::Repeat => self.send(Input::Repeat),
                Action::Say(text) => self.send(Input::Reply {
                    text,
                    node_id: None,
                }),
            }
        }
    }
}

/// The longest text `read_text` takes (characters): a summary is a few lines.
const READ_TEXT_MAX: usize = 4000;

#[cfg(test)]
mod tests;
