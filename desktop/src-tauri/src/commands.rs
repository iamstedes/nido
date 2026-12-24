//! Commands the webview calls (src/lib/desk/tauri-transport.ts).

use desk_client::{Error as ClientError, FocusTarget};
use serde::{Deserialize, Serialize};
use serde_json::Value;
use tauri::{AppHandle, State};
use tauri_plugin_shell::ShellExt;

use crate::connection::Connection;
use crate::focus::{FocusOutcome, Hints};
use crate::settings::{DaemonMode, Settings, ViewMode};
use crate::sidecar::SidecarStatus;
use crate::{restart, touch_bar, window, AppState};
use desk_client::events::Status;

/// What a failed command returns: `{ status, message }` (DeskError in the UI).
/// status is the daemon's HTTP status, 0 when it could not be reached.
#[derive(Debug, Serialize)]
pub struct CmdError {
    status: u16,
    message: String,
}

impl From<ClientError> for CmdError {
    fn from(e: ClientError) -> Self {
        CmdError {
            status: e.status(),
            message: match e {
                ClientError::Status { message, .. } => message,
                other => other.to_string(),
            },
        }
    }
}

impl CmdError {
    pub(crate) fn new(status: u16, message: impl Into<String>) -> Self {
        CmdError {
            status,
            message: message.into(),
        }
    }

    pub(crate) fn local(message: impl Into<String>) -> Self {
        CmdError {
            status: 0,
            message: message.into(),
        }
    }

    pub(crate) fn status(&self) -> u16 {
        self.status
    }
}

pub(crate) type Result<T> = std::result::Result<T, CmdError>;

fn client(conn: &Connection) -> Result<desk_client::DeskClient> {
    conn.client()
        .ok_or_else(|| CmdError::local("not connected"))
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Snapshot {
    tree: Option<Value>,
    connection: Status,
    sidecar: SidecarStatus,
    /// Whether this platform brings windows forward itself (focus/).
    native_focus: bool,
    /// Whether this Mac has a Touch Bar (touch_bar/).
    touch_bar: bool,
}

/// The last tree and the connection, for a webview that just loaded.
#[tauri::command]
pub fn desk_snapshot(state: State<'_, AppState>) -> Snapshot {
    let (tree, connection) = state.conn.snapshot();
    Snapshot {
        tree,
        connection,
        sidecar: state.sidecar.status(),
        native_focus: state.focuser.native(),
        touch_bar: touch_bar::present(),
    }
}

/// GET /desk/v1/tree: the daemon's tree now. `desk_snapshot` has the last one the events brought,
/// which is not enough right before sending a message that waited for the end of a turn.
#[tauri::command]
pub async fn desk_tree(state: State<'_, AppState>) -> Result<Value> {
    Ok(client(&state.conn)?.tree().await?)
}

/// POST /desk/v1/permissions/{id} with a Decision.
#[tauri::command]
pub async fn decide_permission(
    state: State<'_, AppState>,
    id: String,
    decision: Value,
) -> Result<()> {
    let d = decision.get("decision").and_then(Value::as_str);
    if !matches!(d, Some("allow" | "deny")) {
        return Err(CmdError {
            status: 400,
            message: "decision must be allow or deny".into(),
        });
    }
    client(&state.conn)?.decide(&id, &decision).await?;
    Ok(())
}

/// What `focus_node` did: where the daemon said to look, and the outcome.
#[derive(Serialize)]
pub struct FocusResult {
    target: FocusTarget,
    #[serde(flatten)]
    outcome: FocusOutcome,
}

/// Asks the daemon where the node lives, then brings it forward (focus/).
/// An error is a focus that failed: the UI says it could not.
#[tauri::command]
pub async fn focus_node(state: State<'_, AppState>, node_id: String) -> Result<FocusResult> {
    let target = client(&state.conn)?.focus_target(&node_id).await?;
    let hints = Hints::of(&target, state.conn.snapshot().0.as_ref(), &node_id);
    let outcome = state.focuser.focus(&target, &hints).map_err(CmdError::local)?;
    Ok(FocusResult { target, outcome })
}

/// POST /desk/v1/nodes/{nodeId}/seen: the person read the error of that session.
#[tauri::command]
pub async fn mark_seen(state: State<'_, AppState>, node_id: String) -> Result<()> {
    client(&state.conn)?.seen(&node_id).await?;
    Ok(())
}

/// POST /desk/v1/nodes/{nodeId}/text with a TextRequest.
#[tauri::command]
pub async fn send_text(
    state: State<'_, AppState>,
    node_id: String,
    request: Value,
) -> Result<Value> {
    Ok(client(&state.conn)?.send_text(&node_id, &request).await?)
}

/// POST /desk/v1/nodes/{nodeId}/choice: the person confirmed this option of the question. The daemon
/// refuses (`not_sent`) whatever is in doubt; only `sent` means the key reached the session.
#[tauri::command]
pub async fn choose_option(
    state: State<'_, AppState>,
    node_id: String,
    request: Value,
) -> Result<Value> {
    Ok(client(&state.conn)?.choose(&node_id, &request).await?)
}

/// What the history panel asks for (docs/desk-protocol.md, GET /desk/v1/history). Empty
/// or missing means "no filter"; the daemon checks the values.
#[derive(Deserialize, Default)]
#[serde(rename_all = "camelCase", default)]
pub struct HistoryFilter {
    since: String,
    kind: String,
    session: String,
    q: String,
    limit: Option<u32>,
}

/// GET /desk/v1/history: the daemon's events since it started (memory only: no file).
#[tauri::command]
pub async fn desk_history(state: State<'_, AppState>, filter: HistoryFilter) -> Result<Value> {
    let limit = filter.limit.map(|n| n.to_string()).unwrap_or_default();
    let params = [
        ("since", filter.since.as_str()),
        ("kind", filter.kind.as_str()),
        ("session", filter.session.as_str()),
        ("q", filter.q.as_str()),
        ("limit", limit.as_str()),
    ];
    Ok(client(&state.conn)?.history(&params).await?)
}

/// GET /desk/v1/nodes/{id}/answer (contract 1.1): the node's last final answer, whole, for
/// the inspector to show. The voice layer reads it through its own client.
#[tauri::command]
pub async fn desk_answer(state: State<'_, AppState>, node_id: String) -> Result<Value> {
    Ok(client(&state.conn)?.answer(&node_id).await?)
}

/// POST /hooks/v1/install: `dry_run` shows what would change, without it the
/// daemon writes the hooks. The UI asks the person first.
#[tauri::command]
pub async fn install_hooks(
    state: State<'_, AppState>,
    tool: String,
    dry_run: bool,
) -> Result<Value> {
    if !matches!(tool.as_str(), "claude" | "codex") {
        return Err(CmdError {
            status: 400,
            message: "tool must be claude or codex".into(),
        });
    }
    Ok(client(&state.conn)?.install_hooks(&tool, dry_run).await?)
}

/// GET /desk/v1/diagnosis: the tools and the hooks, as the daemon finds them. Changes nothing.
#[tauri::command]
pub async fn desk_diagnosis(state: State<'_, AppState>) -> Result<Value> {
    Ok(client(&state.conn)?.diagnosis().await?)
}

/// The same checks when no daemon can make them: the app's own agentctl reads the files.
#[tauri::command]
pub async fn local_diagnosis(app: AppHandle) -> Result<Value> {
    let out = app
        .shell()
        .sidecar("agentctl")
        .map_err(|e| CmdError::local(format!("cannot start agentctl: {e}")))?
        .env("NIDO_LANG", crate::i18n::current())
        .args(["desk-diagnose", "--checks"])
        .output()
        .await
        .map_err(|e| CmdError::local(format!("cannot start agentctl: {e}")))?;
    serde_json::from_slice(&out.stdout)
        .map_err(|_| CmdError::local("agentctl desk-diagnose failed"))
}

/// Opens a new terminal window in `cwd` running `agentctl run <program>`: `agentctl
/// open-terminal` (docs/desk-protocol.md). Success means the system was asked for the
/// window, not that the tool started: the session shows up when its first hook arrives.
/// Not in the demo (the fake daemon has no real sessions), never through a shell:
/// the folder and the program are arguments, and the program is one of two names.
#[tauri::command]
pub async fn open_session(
    app: AppHandle,
    state: State<'_, AppState>,
    program: String,
    cwd: String,
) -> Result<()> {
    if !matches!(program.as_str(), "claude" | "codex") {
        return Err(CmdError {
            status: 400,
            message: "program must be claude or codex".into(),
        });
    }
    if matches!(state.settings.lock().unwrap().daemon_mode, DaemonMode::Mock) {
        return Err(CmdError {
            status: 409,
            message: "the demo has no real sessions: use your own agents first".into(),
        });
    }
    let dir = std::path::Path::new(&cwd);
    if !dir.is_absolute() || !dir.is_dir() {
        return Err(CmdError {
            status: 400,
            message: format!("{cwd} is not a folder on this computer"),
        });
    }
    let out = app
        .shell()
        .sidecar("agentctl")
        .map_err(|e| CmdError::local(format!("cannot start agentctl: {e}")))?
        .env("NIDO_LANG", crate::i18n::current())
        .args(["open-terminal", "--cwd", cwd.as_str(), "--", program.as_str()])
        .output()
        .await
        .map_err(|e| CmdError::local(format!("cannot start agentctl: {e}")))?;
    if !out.status.success() {
        let why = String::from_utf8_lossy(&out.stderr).trim().to_string();
        return Err(CmdError::local(if why.is_empty() {
            "agentctl open-terminal failed".into()
        } else {
            why
        }));
    }
    Ok(())
}

#[tauri::command]
pub fn set_view_mode(app: AppHandle, state: State<'_, AppState>, mode: ViewMode) -> Result<()> {
    let previous = state.settings.lock().unwrap().view;
    if previous != mode {
        window::switch_view(&app, previous, mode);
    }
    let mut s = state.settings.lock().unwrap();
    if s.view != mode {
        s.view = mode;
        if let Err(e) = s.save(&state.settings_path) {
            log::warn!("settings: {e}");
        }
    }
    Ok(())
}

#[tauri::command]
pub fn fit_window(
    app: AppHandle,
    state: State<'_, AppState>,
    height: f64,
    width: Option<f64>,
    centered: Option<bool>,
) {
    let mode = state.settings.lock().unwrap().view;
    // Anything else is a late measurement from the previous view.
    if let (ViewMode::Pill, Some(width)) = (mode, width) {
        window::fit_pill(&app, width, height, centered.unwrap_or(true));
    }
}

#[tauri::command]
pub fn get_settings(state: State<'_, AppState>) -> Settings {
    state.settings.lock().unwrap().clone()
}

/// Saves the settings, then restarts the sidecar and reconnects with them,
/// unless only the notifications or the engine files changed.
/// The voice settings (announcements, approvals, shortcut) are kept as they
/// are: only `voice_settings` changes them. New engine files restart the voice.
#[tauri::command]
pub fn save_settings(app: AppHandle, state: State<'_, AppState>, settings: Settings) -> Result<()> {
    settings.endpoint().map_err(CmdError::local)?;
    let current = state.settings.lock().unwrap().clone();
    let settings = settings.merged_keeping_voice(&current);
    settings
        .save(&state.settings_path)
        .map_err(|e| CmdError::local(e.to_string()))?;
    let reconnects = settings.reconnects_after(&current);
    let engines_changed = settings.engine_config() != current.engine_config();
    *state.settings.lock().unwrap() = settings.clone();
    if engines_changed {
        crate::voice_engines(&app, &settings, false);
    }
    if reconnects {
        restart(&app);
    }
    Ok(())
}

/// "it" or "en", from the system's preferred language.
#[tauri::command]
pub fn system_language() -> &'static str {
    crate::i18n::system()
}

/// The UI's language: the tray, dictation and the daemon the app starts follow it.
#[tauri::command]
pub fn set_language(app: AppHandle, state: State<'_, AppState>, lang: String) -> Result<()> {
    let lang = crate::i18n::of(&lang);
    let changed = lang != crate::i18n::current();
    let settings = {
        let mut s = state.settings.lock().unwrap();
        if s.language != lang {
            s.language = lang.into();
            s.save(&state.settings_path)
                .map_err(|e| CmdError::local(e.to_string()))?;
        }
        s.clone()
    };
    if !changed {
        return Ok(());
    }
    crate::i18n::set(lang);
    crate::tray::relabel(&app, state.conn.waiting());
    crate::voice_engines(&app, &settings, false);
    // Only the demo restarts: its sessions are made up. A real daemon keeps
    // its history and takes the language at its next start.
    if settings.daemon_mode == DaemonMode::Mock {
        restart(&app);
    }
    Ok(())
}

/// Draws the view on the Touch Bar, or takes Nidō's away (None). Does nothing without one.
#[tauri::command]
pub fn show_touch_bar(app: AppHandle, view: Option<touch_bar::View>) {
    touch_bar::show(&app, view);
}

#[tauri::command]
pub fn hide_window(app: AppHandle) {
    if let Some(w) = window::deck(&app) {
        let _ = w.hide();
    }
}
