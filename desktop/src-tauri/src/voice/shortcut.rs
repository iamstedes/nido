//! The global push-to-talk shortcut (tauri-plugin-global-shortcut): press
//! starts recording, release stops it. Only the core registers it; the
//! webview has no shortcut permission.

use std::sync::Arc;

use tauri::{AppHandle, Manager, Runtime};
use tauri_plugin_global_shortcut::{GlobalShortcutExt, Shortcut, ShortcutState};

use super::Voice;

/// Checks a shortcut ("CommandOrControl+Shift+Space") without registering it.
pub fn parse(accel: &str) -> Result<Shortcut, String> {
    accel
        .trim()
        .parse::<Shortcut>()
        .map_err(|e| format!("{accel}: {e}"))
}

/// Replaces the registered shortcut with `accel` ("" for none) and records
/// the outcome in `voice://status` (`ptt`, `pttError`).
pub fn register<R: Runtime>(app: &AppHandle<R>, accel: &str) -> Result<(), String> {
    let voice = app.state::<Arc<Voice>>().inner().clone();
    let gs = app.global_shortcut();
    if let Err(e) = gs.unregister_all() {
        log::warn!("ptt: {e}");
    }
    let accel = accel.trim();
    if accel.is_empty() {
        voice.set_ptt_state(String::new(), None);
        return Ok(());
    }
    let res = parse(accel).and_then(|sc| {
        gs.on_shortcut(sc, |app, _sc, e| {
            let down = e.state() == ShortcutState::Pressed;
            app.state::<Arc<Voice>>().ptt_event(down);
        })
        .map_err(|e| format!("{accel}: {e}"))
    });
    match &res {
        Ok(()) => voice.set_ptt_state(accel.to_string(), None),
        Err(e) => {
            log::warn!("ptt: {e}");
            voice.set_ptt_state(String::new(), Some(e.clone()));
        }
    }
    res
}

#[cfg(test)]
mod tests {
    #[test]
    fn parses_the_default_and_refuses_nonsense() {
        assert!(super::parse(super::super::DEFAULT_PTT).is_ok());
        assert!(super::parse("Alt+F9").is_ok());
        assert!(super::parse("Banana+Q").is_err());
    }
}
