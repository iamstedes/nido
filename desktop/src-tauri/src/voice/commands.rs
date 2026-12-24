//! The `voice_*` commands (docs/desk-voice-app.md). Errors are `{ status,
//! message }`, like the other commands.

use std::sync::Arc;

use serde_json::Value;
use tauri::{AppHandle, State};

use super::{shortcut, Voice, VoiceSettings};
use crate::commands::{CmdError, Result};
use crate::AppState;

type V<'a> = State<'a, Arc<Voice>>;

/// What arrived before the listeners: `{ status, draft, ptt }`.
#[tauri::command]
pub fn voice_snapshot(voice: V<'_>) -> Value {
    voice.snapshot()
}

/// Saves and applies announcements, voice approvals and the shortcut.
#[tauri::command]
pub fn voice_settings(
    app: AppHandle,
    state: State<'_, AppState>,
    voice: V<'_>,
    settings: VoiceSettings,
) -> Result<()> {
    if !settings.ptt.trim().is_empty() {
        shortcut::parse(&settings.ptt).map_err(CmdError::local)?;
    }
    let registered = shortcut::register(&app, &settings.ptt);
    voice.apply_settings(&settings);
    {
        let mut s = state.settings.lock().unwrap();
        s.announcements = settings.announcements;
        s.voice_approvals = settings.voice_approvals;
        s.ptt = settings.ptt.trim().to_string();
        if let Err(e) = s.save(&state.settings_path) {
            log::warn!("settings: {e}");
        }
    }
    voice.emit_status();
    registered.map_err(CmdError::local)
}

/// The person asked for the transcription model: the only way to download it.
/// How it goes arrives with `voice://status`.
#[tauri::command]
pub fn voice_download_model(app: AppHandle, state: State<'_, AppState>) {
    let settings = state.settings.lock().unwrap().clone();
    crate::voice_engines(&app, &settings, true);
}

/// The node selected on the deck: dictation, "a che punto siamo" and
/// "leggi" are about it.
#[tauri::command]
pub fn voice_select(voice: V<'_>, node_id: Option<String>) {
    voice.select(node_id);
}

/// Push-to-talk from a button, like the shortcut.
#[tauri::command]
pub fn voice_ptt(voice: V<'_>, down: bool) {
    voice.ptt_event(down);
}

#[tauri::command]
pub fn voice_edit_draft(voice: V<'_>, text: String, node_id: Option<String>) -> Result<()> {
    voice.edit_draft(text, node_id)
}

#[tauri::command]
pub fn voice_retarget_draft(voice: V<'_>, node_id: Option<String>) {
    voice.retarget_draft(node_id);
}

/// The explicit send: the TextResult (`sent`, or `fallback: clipboard`).
#[tauri::command]
pub async fn voice_send_draft(voice: V<'_>) -> Result<Value> {
    let v = voice.inner().clone();
    v.send_draft().await
}

#[tauri::command]
pub fn voice_discard_draft(voice: V<'_>) {
    voice.discard_draft();
}

/// Reads the node's last answer: `{ preview }`.
#[tauri::command]
pub async fn voice_read_answer(voice: V<'_>, node_id: String) -> Result<Value> {
    let v = voice.inner().clone();
    v.read_answer(&node_id).await
}

/// Reads a text the person asked to hear (the summary). Never automatic.
#[tauri::command]
pub fn voice_read_text(voice: V<'_>, text: String) -> Result<()> {
    voice.read_text(&text)
}

#[tauri::command]
pub fn voice_stop(voice: V<'_>) {
    voice.stop();
}

/// Says the status of the node (or of the project); returns what it says.
#[tauri::command]
pub async fn voice_status(voice: V<'_>, node_id: Option<String>) -> Result<String> {
    let v = voice.inner().clone();
    v.status_of(node_id).await
}
