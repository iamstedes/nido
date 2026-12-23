//! The UI strings, from the same files the webview uses (src/lib/i18n), for
//! what the core shows itself: the tray and the notes of the voice. The webview
//! says which language it is in (`set_language`); until then the system does.

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::OnceLock;

use serde_json::Value;

static ITALIAN: AtomicBool = AtomicBool::new(false);
static STRINGS: OnceLock<[Value; 2]> = OnceLock::new();

fn strings(lang: &str) -> &'static Value {
    let all = STRINGS.get_or_init(|| {
        [include_str!("../../src/lib/i18n/en.json"), include_str!("../../src/lib/i18n/it.json")]
            .map(|s| serde_json::from_str(s).unwrap_or(Value::Null))
    });
    &all[usize::from(lang == "it")]
}

/// "it" or "en": Italian for an Italian tag ("it", "it-IT", "it_IT.UTF-8"), else English.
pub fn of(tag: &str) -> &'static str {
    match tag.split(['-', '_', '.']).next() {
        Some(l) if l.eq_ignore_ascii_case("it") => "it",
        _ => "en",
    }
}

/// The system's language: the first preferred one on macOS and Windows, the
/// locale variables on Linux. The webview asks for it too (`system_language`),
/// because on macOS `navigator.language` can follow the languages the app's
/// bundle declares instead of the system's.
pub fn system() -> &'static str {
    of(&sys_locale::get_locale().unwrap_or_default())
}

/// The language from the settings, else the system's: the daemon starts before
/// the webview has said which language it is in.
pub fn init(saved: &str) {
    set(resolve(saved, system));
}

fn resolve(saved: &str, system: impl FnOnce() -> &'static str) -> &'static str {
    if saved.is_empty() {
        system()
    } else {
        of(saved)
    }
}

pub fn set(lang: &str) {
    ITALIAN.store(of(lang) == "it", Ordering::Relaxed);
}

pub fn current() -> &'static str {
    if ITALIAN.load(Ordering::Relaxed) {
        "it"
    } else {
        "en"
    }
}

/// t("tray.quit") → "Quit"; {name} placeholders from params. An unknown key comes back as is.
pub fn t(key: &str, params: &[(&str, String)]) -> String {
    lookup(current(), key, params)
}

fn lookup(lang: &str, key: &str, params: &[(&str, String)]) -> String {
    let mut v = strings(lang);
    for part in key.split('.') {
        v = &v[part];
    }
    let Some(s) = v.as_str() else {
        return key.to_string();
    };
    let mut out = s.to_string();
    for (k, val) in params {
        out = out.replace(&format!("{{{k}}}"), val);
    }
    out
}

#[cfg(test)]
mod tests {
    use super::{lookup, of, resolve};

    #[test]
    fn reads_the_shared_strings() {
        assert_eq!(lookup("it", "tray.quit", &[]), "Esci");
        assert_eq!(lookup("en", "tray.quit", &[]), "Quit");
        assert_eq!(
            lookup("it", "tray.tooltipWaitingPlural", &[("n", "3".into())]),
            "Nidō · 3 ti aspettano"
        );
        assert_eq!(lookup("en", "tray.nope", &[]), "tray.nope");
    }

    #[test]
    fn italian_or_else_english() {
        assert_eq!([of("it_IT.UTF-8"), of("IT"), of("en-US"), of("C"), of("")], ["it", "it", "en", "en", "en"]);
    }

    #[test]
    fn settings_then_system() {
        assert_eq!(resolve("", || "it"), "it");
        assert_eq!(resolve("en", || "it"), "en");
        assert_eq!(resolve("it", || "en"), "it");
    }
}
