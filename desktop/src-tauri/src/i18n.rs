//! The UI strings, from the same files the webview uses (src/lib/i18n), for
//! what the core shows itself: the tray and the notes of the voice. The webview
//! says which language it is in (`set_language`); until then the system's
//! locale does.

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

/// The language from the settings, else from the environment, else the system's.
/// Windows and apps opened from the Finder have no locale variables, and the
/// daemon starts before the webview has said which language it is in.
pub fn init(saved: &str) {
    let env = ["LC_ALL", "LC_MESSAGES", "LANG"]
        .iter()
        .find_map(|k| std::env::var(k).ok().filter(|v| !v.is_empty()));
    set(resolve(saved, env, sys_locale::get_locale));
}

/// The first of the three that says something (none: English).
fn resolve(saved: &str, env: Option<String>, system: impl FnOnce() -> Option<String>) -> &'static str {
    if !saved.is_empty() {
        return of(saved);
    }
    of(&env.or_else(system).unwrap_or_default())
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
    fn settings_then_environment_then_system() {
        let it = || Some("it-IT".to_string());
        // Windows and Finder: no variables, the system's locale decides.
        assert_eq!(resolve("", None, it), "it");
        assert_eq!(resolve("", Some("en_US.UTF-8".into()), it), "en");
        assert_eq!(resolve("en", None, it), "en");
        assert_eq!(resolve("", None, || None), "en");
    }
}
