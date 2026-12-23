//! The Mac's Touch Bar (docs/touch-bar.md): one agent's state and, when it asks
//! for a permission, Approve and Deny. The webview decides what is on it
//! (src/lib/desk/touch-bar.ts) and gets the touches back: a decision leaves by
//! the pill's own way (`decide_permission`), never from here.
//!
//! Everywhere else, Macs without one included, `present` is false, the webview
//! never calls `show` and nothing is built.

#[cfg(target_os = "macos")]
mod macos;

use serde::Deserialize;
use tauri::AppHandle;

/// What to draw (`TouchBarView` in touch-bar.ts).
#[derive(Debug, Clone, PartialEq, Deserialize)]
#[serde(rename_all = "camelCase")]
#[cfg_attr(not(target_os = "macos"), allow(dead_code))]
pub struct View {
    /// A PNG in base64, 80 × 60 pixels: 40 × 30 points.
    pub bird: String,
    pub name: String,
    pub line: String,
    pub line_color: String,
    pub ask: Option<Ask>,
    pub count: String,
}

/// The two answers of an open request.
#[derive(Debug, Clone, PartialEq, Deserialize)]
#[cfg_attr(not(target_os = "macos"), allow(dead_code))]
pub struct Ask {
    pub id: String,
    pub approve: String,
    pub deny: String,
    pub fill: String,
    pub ink: String,
    pub enabled: bool,
}

/// Whether this computer has a Touch Bar. AppKit has no question for it: the
/// models are a closed list, Apple makes no new ones.
pub fn present() -> bool {
    #[cfg(target_os = "macos")]
    {
        static PRESENT: std::sync::OnceLock<bool> = std::sync::OnceLock::new();
        *PRESENT.get_or_init(|| {
            std::process::Command::new("/usr/sbin/sysctl")
                .args(["-n", "hw.model"])
                .output()
                .is_ok_and(|o| has_one(String::from_utf8_lossy(&o.stdout).trim()))
        })
    }
    #[cfg(not(target_os = "macos"))]
    false
}

/// The MacBook Pros with a Touch Bar, from late 2016 to the 13-inch M2 of 2022.
#[cfg(any(target_os = "macos", test))]
fn has_one(model: &str) -> bool {
    matches!(
        model,
        "MacBookPro13,2" | "MacBookPro13,3" // 2016
            | "MacBookPro14,2" | "MacBookPro14,3" // 2017
            | "MacBookPro15,1" | "MacBookPro15,2" | "MacBookPro15,3" | "MacBookPro15,4" // 2018, 2019
            | "MacBookPro16,1" | "MacBookPro16,2" | "MacBookPro16,3" | "MacBookPro16,4" // 16-inch 2019, 2020
            | "MacBookPro17,1" // 13-inch M1
            | "Mac14,7" // 13-inch M2
    )
}

pub fn show(app: &AppHandle, view: Option<View>) {
    #[cfg(target_os = "macos")]
    if present() {
        macos::show(app, view);
    }
    #[cfg(not(target_os = "macos"))]
    let _ = (app, view);
}

/// "#rrggbb" as three parts from 0 to 1; white for anything else.
#[cfg(any(target_os = "macos", test))]
fn rgb(hex: &str) -> [f64; 3] {
    let n = hex
        .strip_prefix('#')
        .filter(|h| h.len() == 6)
        .and_then(|h| u32::from_str_radix(h, 16).ok())
        .unwrap_or(0xff_ffff);
    [n >> 16, n >> 8, n].map(|v| f64::from(v & 0xff) / 255.0)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn only_the_macs_that_have_one() {
        for yes in ["MacBookPro13,2", "MacBookPro16,1", "MacBookPro17,1", "Mac14,7"] {
            assert!(has_one(yes), "{yes}");
        }
        // The 13-inch without it, the notched ones, an Air, a desktop, nothing.
        for no in ["MacBookPro13,1", "MacBookPro14,1", "MacBookPro18,1", "MacBookAir10,1", "Macmini9,1", ""] {
            assert!(!has_one(no), "{no}");
        }
    }

    #[test]
    fn reads_what_the_webview_sends() {
        let v: View = serde_json::from_value(serde_json::json!({
            "bird": "", "name": "shop-web", "line": "at work", "lineColor": "#ffffff", "ask": null, "count": "1 open session"
        }))
        .unwrap();
        assert_eq!((v.line_color.as_str(), v.ask), ("#ffffff", None));
        assert_eq!(rgb("#ff0033"), [1.0, 0.0, 0.2]);
        assert_eq!(rgb("nope"), [1.0; 3]);
    }
}
