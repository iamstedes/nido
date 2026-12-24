//! Nidō: the Tauri core. It runs the daemon as a sidecar
//! (sidecar.rs), holds the connection to it on its unix socket
//! (connection.rs, over the desk-client crate), forwards its events to the
//! webview (events.rs), and owns the overlay window and the tray.

mod commands;
mod connection;
mod events;
pub mod focus;
mod folder;
mod i18n;
pub mod settings;
mod sidecar;
mod touch_bar;
mod tray;
pub mod voice;
mod window;

use std::path::PathBuf;
use std::sync::{Arc, Mutex};

use desk_client::{DeskClient, Endpoint};
use tauri::{AppHandle, Emitter, Manager, RunEvent};
use tauri_plugin_window_state::StateFlags;

use connection::Connection;
use settings::Settings;
use sidecar::Sidecar;

pub struct AppState {
    pub settings: Mutex<Settings>,
    pub settings_path: PathBuf,
    pub conn: Connection,
    pub sidecar: Sidecar,
    pub focuser: Box<dyn focus::Focuser>,
}

/// (Re)starts the sidecar and the connection from the current settings.
pub(crate) fn restart(app: &AppHandle) {
    let state = app.state::<AppState>();
    let s = state.settings.lock().unwrap().clone();
    let endpoint = s.endpoint().unwrap_or_else(|e| {
        log::warn!("settings: {e}; using the mock's socket");
        Endpoint::Unix(settings::mock_socket())
    });
    log::info!("daemon: {:?} at {endpoint}", s.daemon_mode);
    state
        .sidecar
        .start(app, s.sidecar_args(), DeskClient::new(endpoint.clone()));
    state.conn.start(app, endpoint);
    if let Some(v) = app.try_state::<Arc<voice::Voice>>() {
        v.set_client(state.conn.client());
    }
}

/// (Re)builds the voice engines from the settings (model and program paths).
/// `download`: the person asked for the transcription model (`voice_download_model`).
pub(crate) fn voice_engines(app: &AppHandle, s: &Settings, download: bool) {
    let mut cfg = s.engine_config();
    // Downloaded models live in the app's data folder.
    cfg.models_dir = app.path().app_data_dir().ok().map(|d| d.join("models"));
    let app = app.clone();
    app.state::<Arc<voice::Voice>>()
        .set_stt_note(&i18n::t(if download { "core.sttDownloading" } else { "core.sttPreparing" }, &[]));
    // Opening the microphone and checking the files can take a moment.
    std::thread::spawn(move || {
        let engines = voice::engines::Engines::build(&cfg, download);
        app.state::<Arc<voice::Voice>>().set_engines(engines);
    });
}

/// Starts the voice: the service with silent engines at once (the real ones
/// follow), the push-to-talk worker and shortcut, focus through the app.
fn start_voice(app: &AppHandle, s: &Settings) {
    let handle = app.clone();
    let emit: voice::Emitter = Arc::new(move |name, payload| {
        if let Err(e) = handle.emit(name, payload) {
            log::warn!("emit {name}: {e}");
        }
    });
    let v = voice::Voice::new(
        emit,
        voice::engines::Engines::silent(voice::engines::EngineState::Missing),
        &s.voice(),
    );
    // The copy of a `fallback: clipboard` is done here, natively: its result
    // is known before the voice speaks (B2), and it needs no user gesture in
    // the webview (B3).
    let clip_app = app.clone();
    v.set_copy(Arc::new(move |text| {
        use tauri_plugin_clipboard_manager::ClipboardExt;
        clip_app.clipboard().write_text(text.to_string()).map_err(|e| e.to_string())
    }));
    let focus_app = app.clone();
    v.set_focus(Arc::new(move |node_id, t| {
        let state = focus_app.state::<AppState>();
        let hints = focus::Hints::of(t, state.conn.snapshot().0.as_ref(), node_id);
        match state.focuser.focus(t, &hints)? {
            focus::FocusOutcome::Ambiguous { name } => Err(format!("{name}: more than one window")),
            _ => Ok(()),
        }
    }));
    v.start_ptt_worker();
    app.manage(v);
    if let Err(e) = voice::shortcut::register(app, &s.ptt) {
        log::warn!("ptt shortcut: {e}");
    }
    voice_engines(app, s, false);
}

/// Asks the bundled agentctl where `serve` listens (`agentctl desk-socket`),
/// once at start: it knows the data folder and $AGENTSTERM_HOME.
fn ask_serve_socket(app: &AppHandle) {
    use tauri_plugin_shell::ShellExt;
    let cmd = match app.shell().sidecar("agentctl") {
        Ok(c) => c.args(["desk-socket"]),
        Err(e) => return log::warn!("desk-socket: {e}"),
    };
    match tauri::async_runtime::block_on(cmd.output()) {
        Ok(out) if out.status.success() => {
            let p = String::from_utf8_lossy(&out.stdout).trim().to_string();
            if !p.is_empty() {
                log::info!("daemon socket: {p}");
                settings::set_serve_socket(p.into());
            }
        }
        Ok(out) => log::warn!(
            "desk-socket: {}",
            String::from_utf8_lossy(&out.stderr).trim()
        ),
        Err(e) => log::warn!("desk-socket: {e}"),
    }
}

pub fn run() {
    tauri::Builder::default()
        // One Nidō per user: starting it again shows the running one and the
        // new process exits. Registered first, so the second copy stops before
        // it touches the tray, the shortcut or the daemon.
        .plugin(tauri_plugin_single_instance::init(|app, _args, _cwd| {
            log::info!("second launch: showing the window");
            window::show(app);
        }))
        .plugin(
            tauri_plugin_log::Builder::new()
                .level(log::LevelFilter::Info)
                .build(),
        )
        .plugin(tauri_plugin_shell::init())
        // Copying a draft when it can't be sent, without a fresh user gesture
        // in the webview (B3 in README.md): the voice core copies from Rust
        // (set_copy above), the UI's own copy (old send_text path) through
        // writeText. Registered once: twice breaks the start.
        .plugin(tauri_plugin_clipboard_manager::init())
        // The folder window of the + button, opened only by the core (folder.rs).
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_global_shortcut::Builder::new().build())
        // System notifications for needs_you and task_done (off by default,
        // Settings.notifications); the UI sends them.
        .plugin(tauri_plugin_notification::init())
        .plugin(
            tauri_plugin_window_state::Builder::default()
                .with_state_flags(StateFlags::POSITION | StateFlags::SIZE)
                .build(),
        )
        .setup(|app| {
            let settings_path = app.path().app_config_dir()?.join("settings.json");
            let mut settings = Settings::load(&settings_path);
            // Older profiles may still name the expanded window.
            settings.view = settings::ViewMode::Pill;
            i18n::init(&settings.language);
            let view = settings.view;
            let initial = settings.clone();
            app.manage(AppState {
                settings: Mutex::new(settings),
                settings_path,
                conn: Connection::default(),
                sidecar: Sidecar::default(),
                focuser: focus::platform(),
            });
            tray::build(app.handle())?;
            window::never_paint_frame(app.handle());
            window::apply_view(app.handle(), view);
            window::float_over_fullscreen(app.handle());
            window::click_through_under_pill(app.handle());
            window::keep_cropped(app.handle());
            start_voice(app.handle(), &initial);
            ask_serve_socket(app.handle());
            restart(app.handle());
            Ok(())
        })
        .invoke_handler(tauri::generate_handler![
            commands::desk_snapshot,
            commands::desk_tree,
            commands::decide_permission,
            commands::focus_node,
            commands::send_text,
            commands::install_hooks,
            commands::desk_diagnosis,
            commands::local_diagnosis,
            commands::desk_history,
            commands::desk_answer,
            commands::choose_option,
            commands::mark_seen,
            commands::open_session,
            folder::choose_folder,
            commands::set_view_mode,
            commands::fit_window,
            commands::get_settings,
            commands::save_settings,
            commands::hide_window,
            commands::show_touch_bar,
            commands::system_language,
            commands::set_language,
            voice::commands::voice_snapshot,
            voice::commands::voice_settings,
            voice::commands::voice_download_model,
            voice::commands::voice_select,
            voice::commands::voice_ptt,
            voice::commands::voice_edit_draft,
            voice::commands::voice_retarget_draft,
            voice::commands::voice_send_draft,
            voice::commands::voice_discard_draft,
            voice::commands::voice_read_answer,
            voice::commands::voice_read_text,
            voice::commands::voice_stop,
            voice::commands::voice_status,
        ])
        .build(tauri::generate_context!())
        .expect("error while building the app")
        .run(|app, e| {
            if let RunEvent::Exit = e {
                app.state::<AppState>().sidecar.stop();
            }
            // macOS does not start a second copy of an app opened again from
            // Finder or the Dock: it asks the running one to reopen.
            #[cfg(target_os = "macos")]
            if let RunEvent::Reopen { .. } = e {
                log::info!("reopened: showing the window");
                window::show(app);
            }
        });
}
