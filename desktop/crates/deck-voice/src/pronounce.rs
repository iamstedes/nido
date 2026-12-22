//! Rewrites technical text so an Italian voice reads it well: `npm` becomes
//! "enne pi emme", a path becomes its file name, `session.test.ts` becomes
//! "session punto test punto ti esse", digits become words, flags are dropped.

use crate::italian;
use std::collections::HashMap;

/// Word → how to say it. Keys written in lower case match in any case;
/// keys with an upper-case letter match only exactly (so `API` is spelled
/// but the Italian word "api" is left alone).
#[derive(Debug, Clone, Default)]
pub struct Lexicon {
    exact: HashMap<String, String>,
    folded: HashMap<String, String>,
}

impl Lexicon {
    pub fn new<I, K, V>(entries: I) -> Self
    where
        I: IntoIterator<Item = (K, V)>,
        K: Into<String>,
        V: Into<String>,
    {
        let mut lex = Lexicon::default();
        for (k, v) in entries {
            lex.insert(k.into(), v.into());
        }
        lex
    }

    pub fn insert(&mut self, key: String, value: String) {
        if key.chars().any(char::is_uppercase) {
            self.exact.insert(key, value);
        } else {
            self.folded.insert(key, value);
        }
    }

    fn get(&self, word: &str) -> Option<&str> {
        self.exact.get(word).or_else(|| self.folded.get(&word.to_lowercase())).map(String::as_str)
    }
}

/// Normalizes free text (titles, details, commands) for speech.
pub fn normalize(text: &str, lex: &Lexicon) -> String {
    let mut out: Vec<String> = Vec::new();
    for raw in text.split_whitespace() {
        // Keep sentence punctuation for prosody, but only after real words.
        let trailing: String = match raw.chars().last() {
            Some(c @ (',' | ';' | ':' | '.' | '!' | '?')) if raw.chars().count() > 1 => c.to_string(),
            _ => String::new(),
        };
        let core = raw.trim_end_matches([',', ';', ':', '.', '!', '?']);
        let spoken = token(core, lex);
        if spoken.is_empty() {
            continue;
        }
        out.push(spoken + &trailing);
    }
    out.join(" ")
}

/// One whitespace-separated token.
fn token(tok: &str, lex: &Lexicon) -> String {
    let tok = tok.trim_matches(|c: char| matches!(c, '"' | '\'' | '`' | '(' | ')' | '[' | ']' | '{' | '}' | '<' | '>'));
    if tok.is_empty() {
        return String::new();
    }
    if let Some(s) = lex.get(tok) {
        return s.to_string();
    }
    if tok.starts_with('-') {
        return String::new(); // a command-line flag
    }
    if let Some(host) = url_host(tok) {
        return dotted(host.trim_start_matches("www."), lex);
    }
    if tok.contains('/') || tok.contains('\\') {
        let base = tok.trim_end_matches(['/', '\\']).rsplit(['/', '\\']).next().unwrap_or("");
        let base = base.trim_start_matches('~');
        return if base.is_empty() { String::new() } else { token(base, lex) };
    }
    if tok.contains('.') && tok.chars().any(char::is_alphabetic) {
        return dotted(tok, lex);
    }
    if tok.contains(['_', '-', '=', '+', '@', ':', '&', '|', '*', '#']) {
        let parts: Vec<String> = tok
            .split(['_', '-', '=', '+', '@', ':', '&', '|', '*', '#'])
            .filter(|p| !p.is_empty())
            .map(|p| token(p, lex))
            .filter(|p| !p.is_empty())
            .collect();
        return parts.join(" ");
    }
    word(tok, lex)
}

/// `a.b.c` → "a punto b punto c" (file names, hosts, versions).
fn dotted(tok: &str, lex: &Lexicon) -> String {
    let parts: Vec<String> =
        tok.split('.').filter(|p| !p.is_empty()).map(|p| token(p, lex)).filter(|p| !p.is_empty()).collect();
    parts.join(" punto ")
}

fn url_host(tok: &str) -> Option<&str> {
    let rest = tok.strip_prefix("https://").or_else(|| tok.strip_prefix("http://"))?;
    Some(rest.split(['/', '?', '#', ':']).next().unwrap_or(rest))
}

/// A token without separators: camelCase and letter/digit boundaries are split.
fn word(tok: &str, lex: &Lexicon) -> String {
    if let Some(s) = lex.get(tok) {
        return s.to_string();
    }
    let pieces = split_word(tok);
    if pieces.len() > 1 {
        let parts: Vec<String> = pieces.iter().map(|p| word(p, lex)).filter(|p| !p.is_empty()).collect();
        return parts.join(" ");
    }
    if tok.chars().all(|c| c.is_ascii_digit()) {
        return match tok.parse::<u64>() {
            Ok(n) => italian::number(n),
            Err(_) => {
                tok.chars().map(|c| italian::number(c.to_digit(10).unwrap_or(0) as u64)).collect::<Vec<_>>().join(" ")
            }
        };
    }
    tok.chars().filter(|c| c.is_alphanumeric() || *c == '\'').collect()
}

/// Splits "refreshToken" → ["refresh", "Token"], "HTTPServer" → ["HTTP", "Server"],
/// "v2" → ["v", "2"]. Anything else stays whole.
fn split_word(tok: &str) -> Vec<String> {
    let chars: Vec<char> = tok.chars().collect();
    let mut parts = Vec::new();
    let mut cur = String::new();
    for i in 0..chars.len() {
        let c = chars[i];
        if i > 0 {
            let p = chars[i - 1];
            let next_lower = chars.get(i + 1).is_some_and(|n| n.is_lowercase());
            let boundary = (p.is_lowercase() && c.is_uppercase())
                || (p.is_uppercase() && c.is_uppercase() && next_lower)
                || (p.is_ascii_digit() != c.is_ascii_digit() && (p.is_alphanumeric() && c.is_alphanumeric()));
            if boundary && !cur.is_empty() {
                parts.push(std::mem::take(&mut cur));
            }
        }
        cur.push(c);
    }
    if !cur.is_empty() {
        parts.push(cur);
    }
    parts
}

/// File name of a path, for "modificare {file}".
pub fn file_name(path: &str) -> &str {
    path.trim().trim_end_matches(['/', '\\']).rsplit(['/', '\\']).next().unwrap_or(path)
}

/// The head of a shell command worth saying: up to `max` words, flags and
/// everything after `&&`, `|`, `;` or `--` dropped.
pub fn command_head(cmd: &str, max: usize) -> String {
    let mut words = Vec::new();
    for w in cmd.split_whitespace() {
        if matches!(w, "&&" | "||" | "|" | ";" | "--") {
            break;
        }
        if w.starts_with('-') || w.contains('=') && words.is_empty() {
            continue; // flags and leading VAR=value
        }
        words.push(w);
        if words.len() == max {
            break;
        }
    }
    words.join(" ")
}

#[cfg(test)]
mod tests {
    use super::*;

    fn lex() -> Lexicon {
        Lexicon::new([
            ("npm", "enne pi emme"),
            ("git", "ghit"),
            ("ts", "ti esse"),
            ("API", "a pi i"),
            ("json", "gei son"),
        ])
    }

    #[test]
    fn tools_and_acronyms() {
        let l = lex();
        assert_eq!(normalize("npm test", &l), "enne pi emme test");
        assert_eq!(normalize("NPM install", &l), "enne pi emme install");
        assert_eq!(normalize("git push", &l), "ghit push");
        assert_eq!(normalize("le API del server", &l), "le a pi i del server");
        assert_eq!(normalize("le api volano", &l), "le api volano");
    }

    #[test]
    fn paths_become_file_names() {
        let l = lex();
        assert_eq!(
            normalize("npm test -- src/auth/session.test.ts", &l),
            "enne pi emme test session punto test punto ti esse"
        );
        assert_eq!(normalize("apri ~/dev/progetto/", &l), "apri progetto");
        assert_eq!(normalize(r"C:\Users\x\package.json", &l), "package punto gei son");
    }

    #[test]
    fn identifiers() {
        let l = lex();
        assert_eq!(normalize("WebFetch", &l), "Web Fetch");
        assert_eq!(normalize("refreshToken", &l), "refresh Token");
        assert_eq!(normalize("HTTPServer", &l), "HTTP Server");
        assert_eq!(normalize("refresh_token", &l), "refresh token");
        assert_eq!(normalize("checkout-api", &l), "checkout api");
        assert_eq!(normalize("v2", &l), "v due");
    }

    #[test]
    fn numbers_urls_and_punctuation() {
        let l = lex();
        assert_eq!(normalize("ho trovato 23 file.", &l), "ho trovato ventitré file.");
        assert_eq!(normalize("apri https://www.example.com/docs?x=1", &l), "apri example punto com");
        assert_eq!(
            normalize("correggi la race in session.ts, poi", &l),
            "correggi la race in session punto ti esse, poi"
        );
        assert_eq!(normalize("\"`npm`\"", &l), "enne pi emme");
        assert_eq!(normalize("  ", &l), "");
    }

    #[test]
    fn command_heads() {
        assert_eq!(command_head("npm test -- src/auth/session.test.ts", 3), "npm test");
        assert_eq!(command_head("CI=1 cargo test --release", 3), "cargo test");
        assert_eq!(command_head("git status && git push", 3), "git status");
        assert_eq!(command_head("rm -rf build dist out", 3), "rm build dist");
        assert_eq!(file_name("src/auth/session.ts"), "session.ts");
        assert_eq!(file_name(r"C:\a\b.rs"), "b.rs");
    }
}
