//! The overlay window ("deck" in tauri.conf.json): undecorated, transparent,
//! always on top, dragged by its header (data-tauri-drag-region). Its
//! position is remembered by tauri-plugin-window-state; its size follows
//! the view.

use tauri::{AppHandle, LogicalSize, Manager, PhysicalSize, WebviewWindow};

use crate::settings::ViewMode;

pub const LABEL: &str = "deck";
pub const WIDTH: f64 = 400.0;
pub const EXPANDED_HEIGHT: f64 = 600.0;
/// The compact view's height until the UI measures itself (fit_window).
pub const COMPACT_HEIGHT: f64 = 120.0;

pub fn deck(app: &AppHandle) -> Option<WebviewWindow> {
    app.get_webview_window(LABEL)
}

fn width(w: &WebviewWindow) -> f64 {
    match (w.inner_size(), w.scale_factor()) {
        (Ok(s), Ok(f)) if f > 0.0 => (s.width as f64 / f).max(280.0),
        _ => WIDTH,
    }
}

pub fn apply_view(app: &AppHandle, mode: ViewMode) {
    let Some(w) = deck(app) else { return };
    let _ = w.set_min_size(Some(LogicalSize::new(
        if mode == ViewMode::Pill { 108.0 } else { 280.0 },
        if mode == ViewMode::Pill { 52.0 } else { 80.0 },
    )));
    let h = match mode {
        ViewMode::Compact => COMPACT_HEIGHT,
        ViewMode::Pill => return, // Keep the restored center until the strip measures itself.
        ViewMode::Expanded => EXPANDED_HEIGHT,
    };
    let _ = w.set_size(LogicalSize::new(width(&w), h));
}

pub fn switch_view(app: &AppHandle, previous: ViewMode, mode: ViewMode) {
    if previous == ViewMode::Pill {
        let height = if mode == ViewMode::Compact {
            COMPACT_HEIGHT
        } else {
            EXPANDED_HEIGHT
        };
        fit(app, WIDTH, height, false, false);
        if let Some(w) = deck(app) {
            let _ = w.set_min_size(Some(LogicalSize::new(280.0, 80.0)));
        }
        return;
    }
    apply_view(app, mode);
    if mode == ViewMode::Pill {
        fit_pill(app, 120.0, 52.0, true);
    }
}

/// The pill at rest, and the room for a bird's name under it.
const PILL_HEIGHT: f64 = 52.0;
const NAMED_HEIGHT: f64 = 82.0;

// macOS keeps the name's room all the time: resizing under a still pointer
// makes WebKit read it off to the side, and the wrong bird lights up.
const MIN_HEIGHT: f64 = if cfg!(target_os = "macos") { NAMED_HEIGHT } else { PILL_HEIGHT };

/// Whether the window lets the pointer through, given where it is from the
/// window's top left corner: only in the empty room under the resting pill,
/// and not when the pointer came down from the pill (`engaged`).
#[cfg(any(target_os = "macos", test))]
fn passes_through(x: f64, y: f64, width: f64, height: f64, engaged: &mut bool) -> bool {
    let inside = x >= 0.0 && y >= 0.0 && x < width && y < height;
    if !inside || height > NAMED_HEIGHT {
        *engaged = inside;
        return false;
    }
    if y < PILL_HEIGHT {
        *engaged = true;
    }
    !*engaged
}

/// macOS: clicks in that room belong to the app underneath. Linux shapes the
/// window for this; here the pointer is followed and the window told.
#[cfg(target_os = "macos")]
pub fn click_through_under_pill(app: &AppHandle) {
    let app = app.clone();
    std::thread::spawn(move || {
        let (mut engaged, mut ignoring) = (false, false);
        loop {
            std::thread::sleep(std::time::Duration::from_millis(50));
            let Some(w) = deck(&app) else { continue };
            // The pointer comes scaled for the primary monitor, the window for its own.
            let (Ok(Some(primary)), Ok(cursor), Ok(pos), Ok(size), Ok(scale)) = (
                w.primary_monitor(),
                w.cursor_position(),
                w.outer_position(),
                w.outer_size(),
                w.scale_factor(),
            ) else {
                continue;
            };
            let ignore = passes_through(
                cursor.x / primary.scale_factor() - f64::from(pos.x) / scale,
                cursor.y / primary.scale_factor() - f64::from(pos.y) / scale,
                f64::from(size.width) / scale,
                f64::from(size.height) / scale,
                &mut engaged,
            );
            if ignore != ignoring && w.set_ignore_cursor_events(ignore).is_ok() {
                ignoring = ignore;
            }
        }
    });
}

#[cfg(not(target_os = "macos"))]
pub fn click_through_under_pill(_app: &AppHandle) {}

/// Where a `shown` wide strip sits in a window `width` wide: centred, in
/// physical pixels from the window's left edge.
#[cfg(any(windows, test))]
fn centred_cut(width: u32, shown: f64, scale: f64) -> (u32, u32) {
    let shown = ((shown * scale).round() as u32).min(width);
    let left = (width - shown) / 2;
    (left, left + shown)
}

/// Windows: the logical width of the pill's window that is on screen. The
/// window itself stays as wide as the open pill; None shows all of it.
#[cfg(windows)]
static SHOWN: std::sync::Mutex<Option<f64>> = std::sync::Mutex::new(None);

#[cfg(windows)]
fn show_width(w: &WebviewWindow, width: Option<f64>) {
    *SHOWN.lock().unwrap() = width;
    crop(w);
}

/// Cuts the window down to the shown width. What is cut off is neither drawn
/// nor clickable.
#[cfg(windows)]
fn crop(w: &WebviewWindow) {
    use windows::Win32::Graphics::Gdi::{CreateRectRgn, DeleteObject, SetWindowRgn};
    let (Ok(hwnd), Ok(size), Ok(scale)) = (w.hwnd(), w.outer_size(), w.scale_factor()) else {
        return;
    };
    // Not held across SetWindowRgn, which calls back into the window.
    let shown = *SHOWN.lock().unwrap();
    // SAFETY: hwnd is the deck's live window. Windows owns the region once
    // SetWindowRgn takes it; it is freed here only if it was refused.
    unsafe {
        let region = shown.map(|shown| {
            let (left, right) = centred_cut(size.width, shown, scale);
            CreateRectRgn(left as i32, 0, right as i32, size.height as i32)
        });
        if SetWindowRgn(hwnd, region, true) == 0 {
            log::warn!("window: cannot crop the pill");
            if let Some(region) = region {
                let _ = DeleteObject(region.into());
            }
        }
    }
}

/// What the deck answers to a message that would paint the title bar.
#[cfg(any(windows, test))]
#[derive(Debug, PartialEq)]
enum FrameAnswer {
    /// Handled: nothing is painted.
    Nothing,
    /// Passed on with this lparam.
    PassWith(isize),
}

/// `decorations: false` hides the title bar but leaves it in the window's
/// style (tao answers WM_NCCALCSIZE), so Windows still paints it, over the
/// webview's transparent surface, when the window gains or loses focus.
/// Nothing repaints the surface after that: the title bar and its border stay
/// as a white rectangle behind the pill. The style loses its title bar
/// (without_caption), but keeps WS_THICKFRAME, which resizing needs: this
/// stops the border of the cropped window. None: not ours.
#[cfg(any(windows, test))]
fn frame_answer(msg: u32) -> Option<FrameAnswer> {
    const WM_NCPAINT: u32 = 0x0085;
    const WM_NCACTIVATE: u32 = 0x0086;
    // Not in the Windows headers; Chromium stops them too. The theme sends
    // them to paint the title bar and the frame.
    const WM_NCUAHDRAWCAPTION: u32 = 0x00AE;
    const WM_NCUAHDRAWFRAME: u32 = 0x00AF;
    match msg {
        WM_NCPAINT | WM_NCUAHDRAWCAPTION | WM_NCUAHDRAWFRAME => Some(FrameAnswer::Nothing),
        // tao must still see it (it tracks focus with it). With -1
        // DefWindowProc accepts the change and doesn't paint.
        WM_NCACTIVATE => Some(FrameAnswer::PassWith(-1)),
        _ => None,
    }
}

/// A window style without its title bar (WS_CAPTION). The theme paints one on
/// the window that is not cropped whatever WM_NCACTIVATE says.
#[cfg(any(windows, test))]
fn without_caption(style: u32) -> u32 {
    const WS_CAPTION: u32 = 0x00C0_0000;
    style & !WS_CAPTION
}

/// Windows: no title bar is ever painted on the deck (frame_answer,
/// without_caption). Called from setup, on the window's thread, as SetWindowSubclass requires.
#[cfg(windows)]
pub fn never_paint_frame(app: &AppHandle) {
    use windows::Win32::Foundation::{HWND, LPARAM, LRESULT, WPARAM};
    use windows::Win32::UI::Shell::{DefSubclassProc, SetWindowSubclass};
    use windows::Win32::UI::WindowsAndMessaging::{
        GetWindowLongW, SetWindowLongW, GWL_STYLE, STYLESTRUCT, WM_STYLECHANGING,
    };

    unsafe extern "system" fn proc(
        hwnd: HWND,
        msg: u32,
        wparam: WPARAM,
        lparam: LPARAM,
        _id: usize,
        _data: usize,
    ) -> LRESULT {
        // tao writes the whole style again at every change (always on top,
        // minimised…): the title bar must not come back.
        if msg == WM_STYLECHANGING && wparam.0 as i32 == GWL_STYLE.0 {
            // SAFETY: with this message lparam is a STYLESTRUCT to change.
            let style = unsafe { &mut *(lparam.0 as *mut STYLESTRUCT) };
            style.styleNew = without_caption(style.styleNew);
        }
        let lparam = match frame_answer(msg) {
            Some(FrameAnswer::Nothing) => return LRESULT(0),
            Some(FrameAnswer::PassWith(l)) => LPARAM(l),
            None => lparam,
        };
        // SAFETY: the arguments Windows gave this procedure.
        unsafe { DefSubclassProc(hwnd, msg, wparam, lparam) }
    }

    let Some(w) = deck(app) else { return };
    let hwnd = match w.hwnd() {
        Ok(hwnd) => hwnd,
        Err(e) => return log::warn!("window: the title bar stays: {e}"),
    };
    // SAFETY: hwnd is the deck's live window, on its own thread; the
    // procedure is a static function and keeps no data.
    unsafe {
        if !SetWindowSubclass(hwnd, Some(proc), 1, 0).as_bool() {
            log::warn!("window: the title bar may be painted behind the pill");
        }
        let style = GetWindowLongW(hwnd, GWL_STYLE) as u32;
        SetWindowLongW(hwnd, GWL_STYLE, without_caption(style) as i32);
    }
}

#[cfg(not(windows))]
pub fn never_paint_frame(_app: &AppHandle) {}

/// Windows: the cut is in physical pixels, so it follows a change of size or
/// display scale that the UI did not ask for.
#[cfg(windows)]
pub fn keep_cropped(app: &AppHandle) {
    let Some(w) = deck(app) else { return };
    let win = w.clone();
    w.on_window_event(move |e| {
        use tauri::WindowEvent::{Resized, ScaleFactorChanged};
        if matches!(e, Resized(_) | ScaleFactorChanged { .. }) && SHOWN.lock().unwrap().is_some() {
            crop(&win);
        }
    });
}

#[cfg(not(windows))]
pub fn keep_cropped(_app: &AppHandle) {}

/// macOS: how wide the page is in a window `width` wide. The pill keeps the
/// open panel's width and is cropped; the plain window shows all of its page.
#[cfg(any(target_os = "macos", test))]
fn viewport_width(width: f64, strip: bool) -> f64 {
    if strip {
        width.max(420.0)
    } else {
        width
    }
}

// One native geometry change per endpoint. Svelte animates inside it.
// Keep physical coordinates for monitors to the left of the primary display.
pub fn fit_pill(app: &AppHandle, width: f64, height: f64, top: bool) {
    fit(app, width, height, top, true);
}

/// `strip` is false when the pill is turning into the plain window.
fn fit(app: &AppHandle, width: f64, height: f64, top: bool, strip: bool) {
    let Some(w) = deck(app) else { return };
    let (Ok(Some(monitor)), Ok(pos), Ok(size)) =
        (w.current_monitor(), w.outer_position(), w.outer_size())
    else {
        return;
    };
    let area = monitor.work_area();
    let scale = monitor.scale_factor();
    let target = PhysicalSize::new(
        ((width.clamp(108.0, 720.0) * scale).round() as u32).min(area.size.width),
        ((height.clamp(MIN_HEIGHT, 600.0) * scale).round() as u32).min(area.size.height),
    );
    // A move and a resize are separate X11 requests, and WebView2 paints the
    // old layout for a moment after the window changes. Keep the webview
    // centred in the expanded width, even while the strip is at rest.
    #[cfg(any(target_os = "linux", windows))]
    let (target, visible_width) = {
        let expanded = ((420.0 * scale).round() as u32).min(area.size.width);
        // On Windows the plain window is not cropped: it keeps its own width.
        let native = if strip || cfg!(target_os = "linux") {
            target.width.max(expanded)
        } else {
            target.width
        };
        (PhysicalSize::new(native, target.height), target.width)
    };
    // Windows cuts the extra width off, so it may hang over the screen's edge.
    #[cfg(windows)]
    let margin = ((target.width - visible_width) / 2) as i32;
    #[cfg(not(windows))]
    let margin = 0;
    let left = area.position.x - margin;
    let upper = area.position.y;
    let right = area.position.x + (area.size.width - target.width) as i32 + margin;
    let bottom = upper + (area.size.height - target.height) as i32;
    let (x, y) = if top {
        (left + (right - left) / 2, upper)
    } else {
        let center = pos.x + (size.width / 2) as i32;
        (
            (center - (target.width / 2) as i32).clamp(left, right),
            pos.y.clamp(upper, bottom),
        )
    };
    #[cfg(target_os = "macos")]
    {
        use objc2_app_kit::{NSAutoresizingMaskOptions, NSView};
        let result = w.with_webview(move |webview| {
            // SAFETY: with_webview supplies a live WKWebView (an NSView)
            // on the main thread. The reference stays inside the callback.
            let view = unsafe { &*webview.inner().cast::<NSView>() };
            let Some(ns) = view.window() else { return };
            // WebKit can paint the old, wide layout for one frame after
            // AppKit has moved the window. Keep its layout width stable and
            // crop equal margins in the native window instead. Only the
            // visible window participates in hit testing.
            let width = f64::from(target.width) / scale;
            let mut viewport = view.frame();
            viewport.size.width = viewport_width(width, strip);
            viewport.origin.x = (width - viewport.size.width) / 2.0;
            // Not the width: the page already has its final one, and the
            // window's change below would be added to it.
            view.setAutoresizingMask(NSAutoresizingMaskOptions::ViewHeightSizable);
            view.setFrame(viewport);
            if size != target || pos.x != x || pos.y != y {
                // AppKit measures y from the bottom. Use deltas for displays
                // with negative origins.
                let mut frame = ns.frame();
                let height = f64::from(target.height) / scale;
                frame.origin.x += f64::from(x - pos.x) / scale;
                frame.origin.y += frame.size.height - height - f64::from(y - pos.y) / scale;
                frame.size.width = width;
                frame.size.height = height;
                ns.setFrame_display(frame, true);
            }
            if !strip {
                // From here on the plain window can be resized by hand: its page follows.
                view.setAutoresizingMask(
                    NSAutoresizingMaskOptions::ViewHeightSizable
                        | NSAutoresizingMaskOptions::ViewWidthSizable,
                );
            }
        });
        if let Err(e) = result {
            log::warn!("window: cannot fit pill: {e}");
        }
    }
    #[cfg(windows)]
    {
        use windows::Win32::UI::WindowsAndMessaging::{SetWindowPos, SWP_NOACTIVATE, SWP_NOZORDER};
        // Position and size in one call: resizing keeps the left edge, so a
        // move that follows shows the window off centre in between.
        if size != target || pos.x != x || pos.y != y {
            if let Ok(hwnd) = w.hwnd() {
                let (width, height) = (target.width as i32, target.height as i32);
                // SAFETY: hwnd is the deck's live window.
                let moved = unsafe {
                    SetWindowPos(hwnd, None, x, y, width, height, SWP_NOZORDER | SWP_NOACTIVATE)
                };
                if let Err(e) = moved {
                    log::warn!("window: cannot fit pill: {e}");
                }
            }
        }
        show_width(&w, strip.then(|| f64::from(visible_width) / scale));
    }
    #[cfg(not(any(target_os = "macos", windows)))]
    {
        #[cfg(target_os = "linux")]
        {
            // Shape the native window as well as its input region so the
            // transparent margins never cover other apps or intercept clicks.
            let win = w.clone();
            let _ = w.run_on_main_thread(move || {
                use gtk::{cairo, prelude::*};
                let Ok(window) = win.gtk_window() else { return };
                let logical = |n: u32| (f64::from(n) / scale).round() as i32;
                let width = logical(visible_width);
                let rect = cairo::RectangleInt::new(
                    (logical(target.width) - width) / 2, 0, width, logical(target.height),
                );
                let region = cairo::Region::create_rectangle(&rect);
                window.shape_combine_region(Some(&region));
                window.input_shape_combine_region(Some(&region));
            });
        }
        if size != target {
            let _ = w.set_size(target);
        }
        if pos.x != x || pos.y != y {
            let _ = w.set_position(tauri::PhysicalPosition::new(x, y));
        }
    }
}

/// The compact view reports its height so no transparent margin is left
/// to catch clicks under it.
pub fn fit_height(app: &AppHandle, height: f64) {
    let Some(w) = deck(app) else { return };
    let h = height.clamp(60.0, 900.0).ceil();
    let _ = w.set_size(LogicalSize::new(width(&w), h));
}

/// macOS: keep the overlay visible over full-screen apps too (B1 in
/// README.md). `visibleOnAllWorkspaces` gives `CanJoinAllSpaces` only; a
/// full-screen app has its own space, where a window shows only with
/// `FullScreenAuxiliary`, and above the app's window only at a level higher
/// than the floating one that `alwaysOnTop` sets. `Stationary` keeps it out
/// of Exposé and Mission Control animations. Not verified on a Mac yet.
#[cfg(target_os = "macos")]
pub fn float_over_fullscreen(app: &AppHandle) {
    use objc2_app_kit::{NSStatusWindowLevel, NSWindow, NSWindowCollectionBehavior};
    let Some(w) = deck(app) else { return };
    let win = w.clone();
    // AppKit wants its windows touched on the main thread.
    let r = w.run_on_main_thread(move || {
        let Ok(ptr) = win.ns_window() else {
            log::warn!("window: no NSWindow for the deck");
            return;
        };
        // SAFETY: Tauri gives the deck's live NSWindow, and this runs on the main thread.
        let ns: &NSWindow = unsafe { &*(ptr as *const NSWindow) };
        ns.setCollectionBehavior(
            NSWindowCollectionBehavior::CanJoinAllSpaces
                | NSWindowCollectionBehavior::FullScreenAuxiliary
                | NSWindowCollectionBehavior::Stationary,
        );
        ns.setLevel(NSStatusWindowLevel);
        log::info!(
            "window: collection behavior {:#x}, level {}",
            ns.collectionBehavior().0,
            ns.level()
        );
    });
    if let Err(e) = r {
        log::warn!("window: {e}");
    }
}

#[cfg(not(target_os = "macos"))]
pub fn float_over_fullscreen(_app: &AppHandle) {}

pub fn show(app: &AppHandle) {
    if let Some(w) = deck(app) {
        let _ = w.show();
        let _ = w.unminimize();
    }
}

/// Shows the deck and gives it the keyboard, because the person asked for it:
/// Esc and a click elsewhere then close the panel. Says whether it was hidden.
pub fn show_focused(app: &AppHandle) -> bool {
    let Some(w) = deck(app) else { return false };
    let was_hidden = !w.is_visible().unwrap_or(true);
    show(app);
    let _ = w.set_focus();
    was_hidden
}

pub fn toggle(app: &AppHandle) {
    let Some(w) = deck(app) else { return };
    if w.is_visible().unwrap_or(false) {
        let _ = w.hide();
    } else {
        show(app);
    }
}

#[cfg(test)]
mod tests {
    use super::{
        centred_cut, frame_answer, passes_through, viewport_width, without_caption, FrameAnswer, WIDTH,
    };

    #[test]
    fn the_plain_window_is_never_narrower_than_its_page() {
        assert_eq!(viewport_width(WIDTH, false), WIDTH);
        assert_eq!(viewport_width(120.0, true), 420.0);
        assert_eq!(viewport_width(600.0, true), 600.0);
    }

    #[test]
    fn the_shown_width_is_centred_and_never_wider_than_the_window() {
        assert_eq!(centred_cut(525, 201.0, 1.25), (137, 388));
        assert_eq!(centred_cut(420, 420.0, 1.0), (0, 420));
        assert_eq!(centred_cut(420, 720.0, 1.0), (0, 420));
    }

    #[test]
    fn the_title_bar_is_never_painted_and_focus_changes_still_go_through() {
        // Painting the frame, and the theme's caption and frame.
        for msg in [0x0085, 0x00AE, 0x00AF] {
            assert_eq!(frame_answer(msg), Some(FrameAnswer::Nothing));
        }
        // WM_NCACTIVATE: passed on, asking not to repaint.
        assert_eq!(frame_answer(0x0086), Some(FrameAnswer::PassWith(-1)));
        // WM_NCCALCSIZE, WM_NCHITTEST, WM_PAINT, WM_ERASEBKGND: untouched.
        for msg in [0x0083, 0x0084, 0x000F, 0x0014] {
            assert_eq!(frame_answer(msg), None);
        }
        // The style tao 0.38 gives the deck: only the title bar goes, the
        // border that resizing needs stays.
        assert_eq!(without_caption(0x14CF_0000), 0x140F_0000);
    }

    #[test]
    fn only_the_empty_room_under_the_resting_pill_passes_clicks_through() {
        let at = |x, y, height, engaged: &mut bool| passes_through(x, y, 270.0, height, engaged);
        let mut engaged = false;
        // Coming from below: the app underneath gets the click.
        assert!(at(100.0, 70.0, 82.0, &mut engaged));
        // On the pill, then down on the name: the window keeps the pointer.
        assert!(!at(100.0, 20.0, 82.0, &mut engaged));
        assert!(!at(100.0, 70.0, 82.0, &mut engaged));
        // Once out, the room lets clicks through again.
        assert!(!at(100.0, 200.0, 82.0, &mut engaged));
        assert!(at(100.0, 70.0, 82.0, &mut engaged));
        // Open, the whole window takes the pointer.
        assert!(!at(100.0, 300.0, 540.0, &mut engaged));
    }
}
