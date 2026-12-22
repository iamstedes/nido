//! Win32 focus: find a visible top-level window owned by one of the
//! candidate processes, restore it if minimized, and make it the
//! foreground window. The deck has just received the user's click, so
//! Windows lets it hand the foreground over; if it still refuses,
//! `AttachThreadInput` to the foreground thread is the documented fallback.
//! With several windows of one process the title decides (`pick.rs`).

use windows::core::BOOL;
use windows::Win32::Foundation::{HWND, LPARAM};
use windows::Win32::System::Threading::{AttachThreadInput, GetCurrentThreadId};
use windows::Win32::UI::WindowsAndMessaging::{
    BringWindowToTop, EnumWindows, GetForegroundWindow, GetWindow, GetWindowTextLengthW,
    GetWindowTextW,
    GetWindowThreadProcessId, IsIconic, IsWindowVisible, SetForegroundWindow, ShowWindow,
    GW_OWNER, SW_RESTORE,
};

use super::pick::{pick, Hints};
use super::FocusOutcome;

/// Visible, unowned top-level windows with a title, and their process ids,
/// in z-order (the topmost first).
fn windows_with_pids() -> Vec<(HWND, u32)> {
    unsafe extern "system" fn collect(hwnd: HWND, lp: LPARAM) -> BOOL {
        // SAFETY: lp is the &mut Vec passed by windows_with_pids, alive for the call.
        let out = unsafe { &mut *(lp.0 as *mut Vec<(HWND, u32)>) };
        // SAFETY: plain queries on a window handle EnumWindows gave us.
        unsafe {
            let owned = GetWindow(hwnd, GW_OWNER).is_ok_and(|o| !o.is_invalid());
            if IsWindowVisible(hwnd).as_bool() && !owned && GetWindowTextLengthW(hwnd) > 0 {
                let mut pid = 0u32;
                GetWindowThreadProcessId(hwnd, Some(&mut pid));
                out.push((hwnd, pid));
            }
        }
        BOOL(1)
    }
    let mut out: Vec<(HWND, u32)> = Vec::new();
    // SAFETY: the callback only writes into `out` during the call.
    let _ = unsafe { EnumWindows(Some(collect), LPARAM(&mut out as *mut _ as isize)) };
    out
}

fn title_of(hwnd: HWND) -> String {
    let mut buf = [0u16; 512];
    // SAFETY: a plain query; the buffer's length goes with it.
    let n = unsafe { GetWindowTextW(hwnd, &mut buf) };
    String::from_utf16_lossy(&buf[..usize::try_from(n).unwrap_or(0).min(buf.len())])
}

fn bring_forward(hwnd: HWND) -> bool {
    // SAFETY: Win32 calls on a live top-level window handle.
    unsafe {
        if IsIconic(hwnd).as_bool() {
            let _ = ShowWindow(hwnd, SW_RESTORE);
        }
        if SetForegroundWindow(hwnd).as_bool() && GetForegroundWindow() == hwnd {
            return true;
        }
        // Fallback: share the input state of the foreground thread for a moment.
        let fg = GetWindowThreadProcessId(GetForegroundWindow(), None);
        let me = GetCurrentThreadId();
        let attached = fg != 0 && fg != me && AttachThreadInput(me, fg, true).as_bool();
        let _ = BringWindowToTop(hwnd);
        let _ = SetForegroundWindow(hwnd);
        if attached {
            let _ = AttachThreadInput(me, fg, false);
        }
        GetForegroundWindow() == hwnd
    }
}

pub fn focus(
    candidates: &[(u32, String)],
    hints: &Hints,
    app_only: bool,
) -> Result<FocusOutcome, String> {
    let wins = windows_with_pids();
    for (pid, name) in candidates {
        let own: Vec<HWND> = wins.iter().filter(|(_, p)| p == pid).map(|(h, _)| *h).collect();
        if own.is_empty() {
            continue;
        }
        let titles: Vec<String> = own.iter().map(|h| title_of(*h)).collect();
        let titles: Vec<&str> = titles.iter().map(String::as_str).collect();
        // A desktop app has no window per conversation: its topmost one.
        let Some(i) = pick(&titles, hints).or(app_only.then_some(0)) else {
            return Ok(FocusOutcome::Ambiguous { name: name.clone() });
        };
        return if bring_forward(own[i]) {
            Ok(FocusOutcome::Focused {
                pid: *pid,
                name: name.clone(),
            })
        } else {
            Err(format!("Windows did not let {name} ({pid}) come forward"))
        };
    }
    Ok(FocusOutcome::NoWindow)
}
