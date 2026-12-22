//! The UI strings, from the same file the webview uses
//! (src/lib/i18n/it.json), for what the core shows itself: the tray.

use std::sync::OnceLock;

use serde_json::Value;

static STRINGS: OnceLock<Value> = OnceLock::new();

fn strings() -> &'static Value {
    STRINGS.get_or_init(|| {
        serde_json::from_str(include_str!("../../src/lib/i18n/it.json")).unwrap_or(Value::Null)
    })
}

/// t("tray.quit") → "Esci"; {name} placeholders from params. An unknown key comes back as is.
pub fn t(key: &str, params: &[(&str, String)]) -> String {
    let mut v = strings();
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
    use super::t;

    #[test]
    fn reads_the_shared_strings() {
        assert_eq!(t("tray.quit", &[]), "Esci");
        assert_eq!(
            t("tray.tooltipWaitingPlural", &[("n", "3".into())]),
            "Nidō · 3 ti aspettano"
        );
        assert_eq!(t("tray.nope", &[]), "tray.nope");
    }
}
