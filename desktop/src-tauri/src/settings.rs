//! The app's settings, saved as JSON in the app's config folder. The UI
//! edits them (SettingsPanel.svelte; `Settings` in transport.ts).

use std::path::{Path, PathBuf};
use std::sync::OnceLock;

use desk_client::Endpoint;

use crate::voice::engines::EngineConfig;
use crate::voice::VoiceSettings;
use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum DaemonMode {
    /// `agentctl desk-mock` as the sidecar: the fake daemon, for development.
    Mock,
    /// `agentctl serve` as the sidecar (decision D4): the real daemon.
    Serve,
    /// Started by someone else (a terminal, the login service): only connect.
    External,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Transport {
    Socket,
    Http,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum ViewMode {
    Expanded,
    /// Older profiles may name the compact view, which is gone.
    #[serde(alias = "compact")]
    Pill,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", default)]
pub struct Settings {
    pub daemon_mode: DaemonMode,
    pub transport: Transport,
    /// "" for the default socket of the daemon mode.
    pub socket_path: String,
    pub http_url: String,
    /// Arguments of the real daemon's sidecar, after the binary name.
    pub serve_args: Vec<String>,
    pub view: ViewMode,
    /// Automatic spoken announcements (docs/VOICE-PILOT.md: off at first).
    /// Set with `voice_settings` only; `save_settings` keeps the current one.
    pub announcements: bool,
    /// Post-pilot: approvals by voice. Off. Set with `voice_settings` only.
    pub voice_approvals: bool,
    /// The global push-to-talk shortcut ("" for none). Set with `voice_settings` only.
    pub ptt: String,
    /// Piper voice (`.onnx`); "" for none: the voice is silent.
    pub piper_model: String,
    /// The piper program; "" looks for `piper` next to the app and in PATH.
    pub piper_program: String,
    /// whisper.cpp model (`ggml-small.bin`…); "" for none: no dictation.
    pub whisper_model: String,
    /// The whisper-cli program; "" looks for `whisper-cli`.
    pub whisper_program: String,
    /// Model size downloaded on first use when `whisper_model` is "":
    /// "base", "small", "medium"; "" picks one for this machine.
    pub whisper_size: String,
    /// SHA-256 the downloaded model must have (64 hex digits), when the app
    /// has none built in for that size.
    pub whisper_sha256: String,
    /// System notifications for "ti aspetta" and "finito" (off at first,
    /// like the announcements). The UI sends them.
    pub notifications: bool,
    /// Which events notify, when `notifications` is on. All of them unless the
    /// person said no: settings saved before this choice keep every notification,
    /// and a value that can't be read doesn't cost the other settings.
    #[serde(deserialize_with = "on_unless_false")]
    pub notify_permissions: bool,
    #[serde(deserialize_with = "on_unless_false")]
    pub notify_errors: bool,
    #[serde(deserialize_with = "on_unless_false")]
    pub notify_completions: bool,
    /// The Mac's Touch Bar (touch_bar/), where there is one. On unless the person said no.
    #[serde(deserialize_with = "on_unless_false")]
    pub touch_bar: bool,
    /// "it" or "en": the language the UI is in, so the core starts in it.
    /// Set with `set_language` only; `save_settings` keeps the current one.
    pub language: String,
}

fn on_unless_false<'de, D: serde::Deserializer<'de>>(d: D) -> Result<bool, D::Error> {
    Ok(serde_json::Value::deserialize(d)?.as_bool().unwrap_or(true))
}

pub const MOCK_HTTP: &str = "http://127.0.0.1:7351";

impl Default for Settings {
    fn default() -> Self {
        Settings {
            daemon_mode: DaemonMode::Mock,
            transport: Transport::Socket,
            socket_path: String::new(),
            http_url: MOCK_HTTP.into(),
            serve_args: vec!["serve".into()],
            view: ViewMode::Pill,
            announcements: false,
            voice_approvals: false,
            ptt: crate::voice::DEFAULT_PTT.into(),
            piper_model: String::new(),
            piper_program: String::new(),
            whisper_model: String::new(),
            whisper_program: String::new(),
            whisper_size: String::new(),
            whisper_sha256: String::new(),
            notifications: false,
            notify_permissions: true,
            notify_errors: true,
            notify_completions: true,
            touch_bar: true,
            language: String::new(),
        }
    }
}

/// `agentctl desk-mock`'s default socket (backend/internal/desk/cli/mock.go).
/// Go's os.TempDir and Rust's temp_dir agree on every OS ($TMPDIR, %TEMP%).
pub fn mock_socket() -> PathBuf {
    std::env::temp_dir().join("nido-mock.sock")
}

/// The real daemon's socket, as `agentctl desk-socket` printed it at start
/// (docs/desk-protocol.md §1): serve picks it from its data folder, so the
/// app asks instead of guessing.
static SERVE_SOCKET: OnceLock<PathBuf> = OnceLock::new();

/// Records what `agentctl desk-socket` printed (once, at start).
pub fn set_serve_socket(p: PathBuf) {
    let _ = SERVE_SOCKET.set(p);
}

/// The real daemon's socket: what `agentctl desk-socket` said, or, when it
/// could not be asked, a guess in the temp folder (the settings can name it).
pub fn serve_socket() -> PathBuf {
    SERVE_SOCKET
        .get()
        .cloned()
        .unwrap_or_else(|| std::env::temp_dir().join("nido.sock"))
}

impl Settings {
    /// What `voice_settings` owns.
    pub fn voice(&self) -> VoiceSettings {
        VoiceSettings {
            announcements: self.announcements,
            voice_approvals: self.voice_approvals,
            ptt: self.ptt.clone(),
        }
    }

    /// `save_settings` from the UI: everything but the voice settings, which
    /// only `voice_settings` changes (so an older form cannot reset them).
    pub fn merged_keeping_voice(mut self, current: &Settings) -> Settings {
        let v = current.voice();
        self.announcements = v.announcements;
        self.voice_approvals = v.voice_approvals;
        self.ptt = v.ptt;
        self.language = current.language.clone();
        self
    }

    /// Whether saving these over `current` restarts the sidecar and the
    /// connection. Not for the notifications, the Touch Bar or the engine files alone; a save
    /// that changes nothing does: «Salva e ricollega» pressed to try again.
    pub fn reconnects_after(&self, current: &Settings) -> bool {
        let link = |s: &Settings| {
            (
                s.daemon_mode,
                s.transport,
                s.socket_path.clone(),
                s.http_url.clone(),
                s.serve_args.clone(),
            )
        };
        let notices = |s: &Settings| {
            (
                s.notifications,
                s.notify_permissions,
                s.notify_errors,
                s.notify_completions,
                s.touch_bar,
            )
        };
        let elsewhere =
            notices(self) != notices(current) || self.engine_config() != current.engine_config();
        link(self) != link(current) || !elsewhere
    }

    pub fn engine_config(&self) -> EngineConfig {
        EngineConfig {
            piper_model: self.piper_model.clone(),
            piper_program: self.piper_program.clone(),
            whisper_model: self.whisper_model.clone(),
            whisper_program: self.whisper_program.clone(),
            whisper_size: self.whisper_size.clone(),
            whisper_sha256: self.whisper_sha256.clone(),
            models_dir: None,
        }
    }

    pub fn load(path: &Path) -> Settings {
        match std::fs::read(path) {
            Ok(b) => serde_json::from_slice(&b).unwrap_or_else(|e| {
                log::warn!("settings {}: {e}; using the defaults", path.display());
                Settings::default()
            }),
            Err(_) => Settings::default(),
        }
    }

    pub fn save(&self, path: &Path) -> std::io::Result<()> {
        if let Some(dir) = path.parent() {
            std::fs::create_dir_all(dir)?;
        }
        let tmp = path.with_extension("json.tmp");
        std::fs::write(&tmp, serde_json::to_vec_pretty(self)?)?;
        std::fs::rename(tmp, path)
    }

    pub fn socket(&self) -> PathBuf {
        if !self.socket_path.trim().is_empty() {
            return PathBuf::from(self.socket_path.trim());
        }
        match self.daemon_mode {
            // An external daemon is a real one: where `serve` listens (a daemon
            // somewhere else needs socket_path).
            DaemonMode::Serve | DaemonMode::External => serve_socket(),
            DaemonMode::Mock => mock_socket(),
        }
    }

    /// Where to connect.
    pub fn endpoint(&self) -> Result<Endpoint, String> {
        match self.transport {
            Transport::Socket => Ok(Endpoint::Unix(self.socket())),
            Transport::Http => Endpoint::parse(self.http_url.trim()),
        }
    }

    /// The sidecar's arguments; None when the app does not start a daemon.
    pub fn sidecar_args(&self) -> Option<Vec<String>> {
        match self.daemon_mode {
            DaemonMode::External => None,
            DaemonMode::Serve => Some(local_serve_args(&self.serve_args)),
            DaemonMode::Mock => {
                // The mock serves both: the socket, and loopback HTTP on the
                // configured port (or its default) for the browser UI.
                let addr = match Endpoint::parse(self.http_url.trim()) {
                    Ok(Endpoint::Http { host, port }) if host != "localhost" => {
                        if host.contains(':') {
                            format!("[{host}]:{port}")
                        } else {
                            format!("{host}:{port}")
                        }
                    }
                    _ => "127.0.0.1:7351".into(),
                };
                Some(vec![
                    "desk-mock".into(),
                    STOP_WITH_STDIN.into(),
                    "--socket".into(),
                    self.socket().to_string_lossy().into_owned(),
                    "--addr".into(),
                    addr,
                ])
            }
        }
    }
}

/// The daemon ends with the app that started it, however the app ends (sidecar.rs).
const STOP_WITH_STDIN: &str = "--stop-with-stdin";

/// The app talks to its daemon on this computer only: `serve` is told to open no network
/// port unless config.json or an already paired device asks for one. It is also told to end
/// with the app. Added here, not to the default `serve_args`, so settings saved earlier get
/// both too.
fn local_serve_args(args: &[String]) -> Vec<String> {
    let mut args = args.to_vec();
    if args.first().map(String::as_str) == Some("serve") {
        for flag in [STOP_WITH_STDIN, "--network-opt-in"] {
            if !args.iter().any(|a| a == flag) {
                args.insert(1, flag.into());
            }
        }
    }
    args
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn defaults_to_the_mock_on_its_socket() {
        let s = Settings::default();
        assert_eq!(s.endpoint().unwrap(), Endpoint::Unix(mock_socket()));
        let args = s.sidecar_args().unwrap();
        assert_eq!(args[0], "desk-mock");
        assert_eq!(args[1], "--stop-with-stdin");
        assert_eq!(args[3], mock_socket().to_string_lossy());
        assert_eq!(args[5], "127.0.0.1:7351");
    }

    #[test]
    fn switches_to_serve_and_http() {
        let s = Settings {
            daemon_mode: DaemonMode::Serve,
            transport: Transport::Http,
            http_url: "http://127.0.0.1:7350".into(),
            serve_args: vec!["serve".into(), "--foreground".into()],
            ..Settings::default()
        };
        assert_eq!(
            s.sidecar_args().unwrap(),
            vec!["serve", "--network-opt-in", "--stop-with-stdin", "--foreground"]
        );
        assert_eq!(s.endpoint().unwrap().to_string(), "http://127.0.0.1:7350");
        assert_eq!(s.socket(), serve_socket());
        let ext = Settings {
            daemon_mode: DaemonMode::External,
            ..s
        };
        assert!(ext.sidecar_args().is_none());
    }

    /// An external daemon is a real one (one you run yourself): without a socket
    /// path the app must look where `serve` listens, not at the mock's socket
    /// (it would show invented sessions without saying so).
    #[test]
    fn external_daemon_without_a_path_is_the_real_daemons_socket() {
        let ext = Settings {
            daemon_mode: DaemonMode::External,
            ..Settings::default()
        };
        assert_eq!(ext.socket(), serve_socket());
        assert_ne!(ext.socket(), mock_socket());
        // An explicit path always wins, and the mock keeps its own socket.
        let with_path = Settings {
            socket_path: "/run/user/1000/custom.sock".into(),
            ..ext
        };
        assert_eq!(with_path.socket(), PathBuf::from("/run/user/1000/custom.sock"));
        assert_eq!(Settings::default().socket(), mock_socket());
    }

    #[test]
    fn voice_settings_survive_save_settings() {
        let current = Settings {
            voice_approvals: true,
            ptt: "Alt+F9".into(),
            ..Settings::default()
        };
        let from_ui = Settings {
            view: ViewMode::Expanded,
            announcements: true,
            ptt: String::new(),
            ..Settings::default()
        };
        let m = from_ui.merged_keeping_voice(&current);
        assert_eq!(m.view, ViewMode::Expanded);
        assert!(!m.announcements);
        assert!(m.voice_approvals);
        assert_eq!(m.ptt, "Alt+F9");
        assert!(!Settings::default().voice().announcements);
        assert!(!Settings::default().voice().voice_approvals);
    }

    #[test]
    fn notifications_and_engine_files_alone_do_not_reconnect() {
        let current = Settings::default();
        let notifications = Settings {
            notifications: true,
            ..current.clone()
        };
        let files = Settings {
            whisper_model: "/models/a.bin".into(),
            ..current.clone()
        };
        let one_kind = Settings {
            notify_errors: false,
            ..current.clone()
        };
        let touch_bar = Settings {
            touch_bar: false,
            ..current.clone()
        };
        assert!(!touch_bar.reconnects_after(&current));
        assert!(!notifications.reconnects_after(&current));
        assert!(!one_kind.reconnects_after(&current));
        assert!(!files.reconnects_after(&current));
        // The link changed, alone or with the rest; or nothing did: try again.
        let link = Settings {
            daemon_mode: DaemonMode::Serve,
            ..current.clone()
        };
        let both = Settings {
            notifications: true,
            ..link.clone()
        };
        assert!(link.reconnects_after(&current));
        assert!(both.reconnects_after(&current));
        assert!(current.reconnects_after(&current));
    }

    #[test]
    fn refuses_non_loopback_http() {
        let s = Settings {
            transport: Transport::Http,
            http_url: "http://192.0.2.7:7351".into(),
            ..Settings::default()
        };
        assert!(s.endpoint().is_err());
    }

    #[test]
    fn saves_and_loads_with_missing_fields_defaulted() {
        let dir = tempfile::tempdir().unwrap();
        let p = dir.path().join("settings.json");
        assert_eq!(Settings::load(&p), Settings::default());
        let s = Settings {
            view: ViewMode::Expanded,
            socket_path: "/tmp/x.sock".into(),
            ..Settings::default()
        };
        s.save(&p).unwrap();
        assert_eq!(Settings::load(&p), s);
        std::fs::write(&p, r#"{"view":"compact","daemonMode":"serve"}"#).unwrap();
        let old = Settings::load(&p);
        assert_eq!((old.view, old.daemon_mode), (ViewMode::Pill, DaemonMode::Serve));
        std::fs::write(&p, r#"{"daemonMode":"external"}"#).unwrap();
        let l = Settings::load(&p);
        assert_eq!(l.daemon_mode, DaemonMode::External);
        assert_eq!(l.http_url, MOCK_HTTP);
        assert!(!l.announcements);
        assert!(!l.notifications, "system notifications are off by default");
        assert!(!l.voice_approvals);
        assert_eq!(l.ptt, crate::voice::DEFAULT_PTT);
        std::fs::write(&p, "not json").unwrap();
        assert_eq!(Settings::load(&p), Settings::default());
    }

    #[test]
    fn the_choice_of_what_notifies_survives_a_restart_and_bad_values() {
        let dir = tempfile::tempdir().unwrap();
        let p = dir.path().join("settings.json");
        let kinds = |s: &Settings| (s.notify_permissions, s.notify_errors, s.notify_completions);

        let d = Settings::default();
        assert_eq!((d.notifications, kinds(&d)), (false, (true, true, true)));

        let s = Settings {
            notifications: true,
            notify_errors: false,
            notify_completions: false,
            ..Settings::default()
        };
        s.save(&p).unwrap();
        assert_eq!(Settings::load(&p), s);

        // Saved before the choice existed, with the notifications on: all of them, as before.
        std::fs::write(&p, r#"{"daemonMode":"serve","notifications":true}"#).unwrap();
        let old = Settings::load(&p);
        assert_eq!((old.notifications, kinds(&old)), (true, (true, true, true)));

        // Unreadable values: the default for them, and everything else stays.
        std::fs::write(
            &p,
            r#"{"daemonMode":"serve","notifications":true,"notifyPermissions":"no","notifyErrors":null,"notifyCompletions":false}"#,
        )
        .unwrap();
        let bad = Settings::load(&p);
        assert_eq!(
            (bad.notifications, kinds(&bad)),
            (true, (true, true, false))
        );
        assert_eq!(bad.daemon_mode, DaemonMode::Serve);
    }
}
