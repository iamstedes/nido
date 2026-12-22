//! The tray: a click on the icon opens the panel with every agent, or closes
//! it. The menu has the panel too (on Linux a click only opens the menu),
//! show/hide, collapse, settings, quit. The icon turns orange with a "!" when
//! an agent is waiting for you.
//!
//! On macOS the resting icon is a one-colour template (tray-template.png), so
//! the system draws it like the other menu bar icons in light and dark mode.
//! The waiting icon is not a template: its colour is the signal. Windows and
//! Linux keep the colour owl (tray.png): a one-colour icon can vanish on a
//! dark panel.

use tauri::image::Image;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::{AppHandle, Emitter, Manager};

use crate::i18n::t;
use crate::settings::ViewMode;
use crate::{events as ev, window, AppState};

const TRAY_ID: &str = "deck";
#[cfg(target_os = "macos")]
const ICON: &[u8] = include_bytes!("../icons/tray-template.png");
#[cfg(not(target_os = "macos"))]
const ICON: &[u8] = include_bytes!("../icons/tray.png");
const ICON_WAITING: &[u8] = include_bytes!("../icons/tray-waiting.png");

fn menu(app: &AppHandle) -> tauri::Result<Menu<tauri::Wry>> {
    let panel = MenuItem::with_id(app, "panel", t("tray.panel", &[]), true, None::<&str>)?;
    let toggle = MenuItem::with_id(
        app,
        "toggle",
        t("tray.show", &[]) + " / " + &t("tray.hide", &[]),
        true,
        None::<&str>,
    )?;
    let view = MenuItem::with_id(app, "view", t("tray.toggleView", &[]), true, None::<&str>)?;
    let settings = MenuItem::with_id(app, "settings", t("tray.settings", &[]), true, None::<&str>)?;
    let quit = MenuItem::with_id(app, "quit", t("tray.quit", &[]), true, None::<&str>)?;
    Menu::with_items(
        app,
        &[
            &panel,
            &toggle,
            &view,
            &settings,
            &PredefinedMenuItem::separator(app)?,
            &quit,
        ],
    )
}

/// The menu and the tooltip again, in the current language.
pub fn relabel(app: &AppHandle, waiting: usize) {
    let Some(tray) = app.tray_by_id(TRAY_ID) else {
        return;
    };
    if let Err(e) = menu(app).and_then(|m| tray.set_menu(Some(m))) {
        log::warn!("tray: cannot change the menu: {e}");
    }
    set_waiting(app, waiting);
}

pub fn build(app: &AppHandle) -> tauri::Result<()> {
    let menu = menu(app)?;
    TrayIconBuilder::with_id(TRAY_ID)
        // A template on macOS, the same as `icon` elsewhere.
        .icon_templated(Image::from_bytes(ICON)?)
        .tooltip(t("tray.tooltip", &[]))
        .menu(&menu)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, e| match e.id().as_ref() {
            "panel" => panel_clicked(app, true),
            "toggle" => window::toggle(app),
            "view" => {
                let _ = app.emit(ev::VIEW, ViewMode::Pill);
            }
            "settings" => {
                window::show(app);
                let _ = app.emit(ev::SETTINGS, ());
            }
            "quit" => {
                app.state::<AppState>().sidecar.stop();
                app.exit(0);
            }
            _ => {}
        })
        .on_tray_icon_event(|tray, e| {
            if let TrayIconEvent::Click {
                button: MouseButton::Left,
                button_state: MouseButtonState::Up,
                ..
            } = e
            {
                panel_clicked(tray.app_handle(), false);
            }
        })
        .build(app)?;
    Ok(())
}

/// Shows the window and asks the UI to open the panel. From the icon the same
/// click closes an open one; `open_only` and a hidden window only open it.
fn panel_clicked(app: &AppHandle, open_only: bool) {
    let was_hidden = window::show_focused(app);
    let _ = app.emit(ev::PANEL, open_only || was_hidden);
}

/// Shows whether someone is waiting: the icon and the tooltip.
pub fn set_waiting(app: &AppHandle, n: usize) {
    let Some(tray) = app.tray_by_id(TRAY_ID) else {
        return;
    };
    // The waiting icon is never a template (its colour is the signal); the
    // resting one is, on macOS. Icon and flag change in one call.
    let result = Image::from_bytes(if n > 0 { ICON_WAITING } else { ICON }).and_then(|img| {
        if n > 0 {
            tray.set_icon(Some(img))
        } else {
            tray.set_icon_templated(Some(img))
        }
    });
    if let Err(e) = result {
        log::warn!("tray: cannot change the icon: {e}");
    }
    let tip = match n {
        0 => t("tray.tooltip", &[]),
        1 => t("tray.tooltipWaiting", &[("n", "1".into())]),
        n => t("tray.tooltipWaitingPlural", &[("n", n.to_string())]),
    };
    let _ = tray.set_tooltip(Some(tip));
}
