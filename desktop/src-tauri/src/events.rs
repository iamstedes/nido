//! Names of the Tauri events the core emits to the webview
//! (src/lib/desk/tauri-transport.ts listens to them).

/// The daemon's Tree, as it arrived ("tree" SSE event).
pub const TREE: &str = "desk://tree";
/// A JournalEvent ("journal" SSE event).
pub const JOURNAL: &str = "desk://journal";
/// A PermissionRequest that opened or closed ("permission" SSE event).
pub const PERMISSION: &str = "desk://permission";
/// The connection to the daemon (ConnectionStatus).
pub const CONNECTION: &str = "desk://connection";
/// The sidecar daemon (SidecarStatus).
pub const SIDECAR: &str = "desk://sidecar";
/// The view chosen from the tray: "expanded" | "pill".
pub const VIEW: &str = "app://view";
/// The tray's icon was clicked: open the pill's panel, or close it if it is
/// open. The payload is true when the window was hidden: then it only opens.
pub const PANEL: &str = "app://panel";
/// Approve or Deny touched on the Touch Bar: { id, decision }, the request the button was drawn for.
#[cfg(target_os = "macos")]
pub const TOUCH_BAR: &str = "desk://touch-bar";
/// Open the settings (from the tray).
pub const SETTINGS: &str = "app://settings";
// The voice's events (voice://…) are in voice/mod.rs (`voice::ev`), with
// their payloads; docs/desk-voice-app.md lists them.
