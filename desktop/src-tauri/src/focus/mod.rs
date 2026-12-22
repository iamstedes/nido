//! Bringing an agent's window to the front. The daemon only says where to
//! look (`FocusTarget`, docs/desk-protocol.md §5); the app focuses, because
//! right after a click on the deck it is the foreground process, the one
//! Windows lets hand the foreground over.
//!
//! - Windows (`win32.rs`): the first process of the chain, from the tool
//!   up, that owns a visible top-level window; `ShowWindow(SW_RESTORE)` and
//!   `SetForegroundWindow`, with `AttachThreadInput` as the fallback. When
//!   that process has several windows, `pick.rs` chooses by their titles; in
//!   doubt none is brought forward (the desktop apps: the topmost, since the
//!   promise there is the app, not the conversation).
//! - macOS (`macos.rs`): the first process of the chain that is an app
//!   (`NSRunningApplication`), activated. For the Claude or Codex desktop
//!   app this brings the app forward, not the conversation.
//! - Codex app: its deep link (`codex://threads/<id>`) is opened first.
//!
//! The focus never types or pastes anything into the window it brings
//! forward. On other platforms (Linux) nothing is done and the UI says so.

use desk_client::FocusTarget;
use serde::Serialize;

#[cfg(target_os = "macos")]
mod macos;
pub mod pick;
#[cfg(windows)]
mod win32;

pub use pick::Hints;

/// What happened, for the UI (`focus_node`'s `outcome`).
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(tag = "outcome", rename_all = "camelCase")]
pub enum FocusOutcome {
    /// A window of `name` (pid `pid`) was brought forward.
    Focused { pid: u32, name: String },
    /// The deep link was opened (the Codex app): the OS brings the app forward.
    DeepLink,
    /// None of the target's processes has a window this app can bring forward.
    NoWindow,
    /// `name` has several windows and none is surely the session's: nothing
    /// was brought forward (Windows).
    Ambiguous { name: String },
    /// Nothing was done: no native focus on this platform.
    NotImplemented,
}

/// What a platform implementation does with a target.
pub trait Focuser: Send + Sync {
    /// Brings the target's window forward. Called right after the user's click.
    fn focus(&self, target: &FocusTarget, hints: &Hints) -> Result<FocusOutcome, String>;
    /// Whether this platform has a native focus (the UI says "no" otherwise).
    fn native(&self) -> bool;
}

/// The processes to try, in order: the target's own pid first for a
/// desktop app, then the chain from the tool up to the first process with a
/// window. No duplicates, no pid 0.
pub fn candidates(target: &FocusTarget) -> Vec<(u32, String)> {
    let chain = target.process_chain.as_deref().unwrap_or(&[]);
    let named = |pid: i64| {
        chain
            .iter()
            .find(|p| p.pid == pid)
            .map(|p| p.name.clone())
            .unwrap_or_default()
    };
    let desktop = target.kind.ends_with("-desktop");
    let mut all: Vec<(i64, String)> = Vec::new();
    if let (true, Some(pid)) = (desktop, target.pid) {
        all.push((pid, named(pid)));
    }
    all.extend(chain.iter().map(|p| (p.pid, p.name.clone())));
    if let (false, Some(pid)) = (desktop, target.pid) {
        all.push((pid, named(pid)));
    }
    let mut seen = std::collections::HashSet::new();
    all.into_iter()
        .filter_map(|(pid, name)| u32::try_from(pid).ok().filter(|p| *p != 0).map(|p| (p, name)))
        .filter(|(pid, _)| seen.insert(*pid))
        .collect()
}

/// The deep link to open, if any: only for the Codex app, and only a
/// `codex://` link made of plain characters (it goes to the OS opener).
/// A Codex CLI session's link would open the app, not its terminal: not used.
pub fn deep_link(target: &FocusTarget) -> Option<&str> {
    let link = target.deep_link.as_deref()?;
    let rest = link.strip_prefix("codex://")?;
    let plain = !rest.is_empty()
        && rest
            .chars()
            .all(|c| c.is_ascii_alphanumeric() || matches!(c, '/' | '-' | '_' | '.'));
    (target.kind == "codex-desktop" && plain).then_some(link)
}

/// Opens a deep link with the OS opener. Never through a shell.
#[cfg(any(windows, target_os = "macos"))]
fn open_link(link: &str) -> Result<(), String> {
    #[cfg(windows)]
    let mut cmd = {
        let mut c = std::process::Command::new("rundll32.exe");
        c.args(["url.dll,FileProtocolHandler", link]);
        c
    };
    #[cfg(target_os = "macos")]
    let mut cmd = {
        let mut c = std::process::Command::new("open");
        c.arg(link);
        c
    };
    let status = cmd.status().map_err(|e| e.to_string())?;
    if status.success() {
        Ok(())
    } else {
        Err(format!("opening {link}: {status}"))
    }
}

/// The native focuser: deep link first, then the platform's window focus.
pub struct NativeFocuser;

impl Focuser for NativeFocuser {
    #[cfg_attr(not(windows), allow(unused_variables))]
    fn focus(&self, target: &FocusTarget, hints: &Hints) -> Result<FocusOutcome, String> {
        log_target(target);
        #[cfg(any(windows, target_os = "macos"))]
        {
            if let Some(link) = deep_link(target) {
                match open_link(link) {
                    Ok(()) => return Ok(FocusOutcome::DeepLink),
                    Err(e) => log::warn!("focus: deep link: {e}"),
                }
            }
            let tried = candidates(target);
            #[cfg(windows)]
            let r = win32::focus(&tried, hints, target.kind.ends_with("-desktop"));
            #[cfg(target_os = "macos")]
            let r = macos::focus(&tried);
            log::info!("focus: {r:?}");
            r
        }
        #[cfg(not(any(windows, target_os = "macos")))]
        {
            Ok(FocusOutcome::NotImplemented)
        }
    }

    fn native(&self) -> bool {
        cfg!(any(windows, target_os = "macos"))
    }
}

fn log_target(target: &FocusTarget) {
    let chain: Vec<String> = target
        .process_chain
        .iter()
        .flatten()
        .map(|p| format!("{}({})", p.name, p.pid))
        .collect();
    log::info!(
        "focus: kind={} pid={:?} chain=[{}] deepLink={:?}",
        target.kind,
        target.pid,
        chain.join(" → "),
        target.deep_link
    );
}

/// The focuser for this platform.
pub fn platform() -> Box<dyn Focuser> {
    Box::new(NativeFocuser)
}

#[cfg(test)]
mod tests {
    use super::*;
    use desk_client::Process;

    fn target(kind: &str, pid: Option<i64>, chain: &[(i64, &str)], link: Option<&str>) -> FocusTarget {
        FocusTarget {
            kind: kind.into(),
            pid,
            process_chain: Some(
                chain
                    .iter()
                    .map(|(pid, name)| Process {
                        pid: *pid,
                        name: (*name).into(),
                    })
                    .collect(),
            ),
            cwd: String::new(),
            deep_link: link.map(Into::into),
        }
    }

    #[test]
    fn a_terminal_is_tried_from_the_tool_up() {
        let t = target(
            "terminal",
            Some(4242),
            &[(4242, "node"), (4100, "pwsh.exe"), (3900, "WindowsTerminal.exe")],
            None,
        );
        let names: Vec<_> = candidates(&t).into_iter().map(|(_, n)| n).collect();
        assert_eq!(names, ["node", "pwsh.exe", "WindowsTerminal.exe"]);
    }

    #[test]
    fn a_desktop_app_is_tried_by_its_own_pid_first() {
        let t = target("claude-desktop", Some(5120), &[(5200, "helper"), (5120, "Claude.exe")], None);
        assert_eq!(
            candidates(&t),
            vec![(5120, "Claude.exe".to_string()), (5200, "helper".to_string())]
        );
    }

    #[test]
    fn no_chain_still_tries_the_pid_and_skips_zero() {
        let mut t = target("unknown", Some(77), &[(0, "idle"), (-1, "bad")], None);
        assert_eq!(candidates(&t), vec![(77, String::new())]);
        t.pid = None;
        t.process_chain = None;
        assert!(candidates(&t).is_empty());
    }

    #[test]
    fn deep_links_only_for_the_codex_app_and_plain() {
        let app = target("codex-desktop", Some(1), &[], Some("codex://threads/019a-7f3e_x"));
        assert_eq!(deep_link(&app), Some("codex://threads/019a-7f3e_x"));
        // A Codex CLI session: the link would open the app, not its terminal.
        let cli = target("terminal", Some(1), &[], Some("codex://threads/abc"));
        assert_eq!(deep_link(&cli), None);
        for bad in ["https://example.com", "codex://", "codex://a b", "codex://x&calc", "codex://x\"y"] {
            let t = target("codex-desktop", Some(1), &[], Some(bad));
            assert_eq!(deep_link(&t), None, "{bad}");
        }
    }

    #[test]
    fn outcomes_serialize_for_the_ui() {
        let v = serde_json::to_value(FocusOutcome::Focused {
            pid: 3900,
            name: "WindowsTerminal.exe".into(),
        })
        .unwrap();
        assert_eq!(v, serde_json::json!({"outcome": "focused", "pid": 3900, "name": "WindowsTerminal.exe"}));
        assert_eq!(
            serde_json::to_value(FocusOutcome::NoWindow).unwrap(),
            serde_json::json!({"outcome": "noWindow"})
        );
        assert_eq!(
            serde_json::to_value(FocusOutcome::Ambiguous { name: "Code.exe".into() }).unwrap(),
            serde_json::json!({"outcome": "ambiguous", "name": "Code.exe"})
        );
    }

    #[cfg(not(any(windows, target_os = "macos")))]
    #[test]
    fn elsewhere_nothing_is_done() {
        let t = target("terminal", Some(4242), &[(4242, "node")], None);
        assert!(!platform().native());
        assert_eq!(platform().focus(&t, &Hints::default()), Ok(FocusOutcome::NotImplemented));
    }
}
