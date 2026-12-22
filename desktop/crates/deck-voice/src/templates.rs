//! Italian phrases for announcements and replies, loaded from `voice/it.toml`
//! (embedded) and optionally overridden by a user file.

use crate::italian;
use crate::pronounce::{self, Lexicon};
use crate::types::{JournalEvent, JournalKind};
use serde::Deserialize;
use std::collections::{BTreeSet, HashMap};
use std::fmt;

/// The default Italian file, embedded in the binary.
pub const ITALIAN: &str = include_str!("../voice/it.toml");

/// Placeholders a phrase may use.
const PLACEHOLDERS: &[&str] = &[
    "ruolo",
    "agente",
    "titolo_breve",
    "titolo",
    "progetto",
    "tipo",
    "durata",
    "costo",
    "azione",
    "dettaglio",
    "numero",
    "numero_progetti",
    "comando",
    "file",
    "sito",
    "strumento",
    "cerca",
    "elenco",
    "testo",
];

#[derive(Debug, Default, Deserialize)]
#[serde(deny_unknown_fields)]
struct File {
    #[serde(default)]
    opzioni: Options,
    #[serde(default)]
    ruoli: HashMap<String, String>,
    #[serde(default)]
    frasi: HashMap<String, String>,
    #[serde(default)]
    azioni: HashMap<String, String>,
    #[serde(default)]
    risposte: HashMap<String, String>,
    #[serde(default)]
    stato: HashMap<String, String>,
    #[serde(default)]
    lettura: HashMap<String, String>,
    #[serde(default)]
    pronuncia: HashMap<String, String>,
}

#[derive(Debug, Default, Clone, Copy, Deserialize)]
#[serde(deny_unknown_fields)]
struct Options {
    parole_titolo: Option<usize>,
    parole_dettaglio: Option<usize>,
    parole_comando: Option<usize>,
}

/// A problem in a templates file.
#[derive(Debug, Clone, PartialEq)]
pub struct TemplateError(pub String);

impl fmt::Display for TemplateError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "voice templates: {}", self.0)
    }
}

impl std::error::Error for TemplateError {}

/// Phrases, role names, action phrases and the pronunciation lexicon.
#[derive(Debug, Clone)]
pub struct Templates {
    roles: HashMap<String, String>,
    phrases: HashMap<String, String>,
    actions: HashMap<String, String>,
    replies: HashMap<String, String>,
    lexicon: Lexicon,
    title_words: usize,
    detail_words: usize,
    command_words: usize,
}

/// Values for one phrase.
pub type Vars = HashMap<&'static str, String>;

impl Templates {
    /// The built-in Italian phrases.
    pub fn italian() -> Self {
        Self::from_toml(ITALIAN).expect("built-in it.toml is valid")
    }

    /// Parses a complete templates file.
    pub fn from_toml(src: &str) -> Result<Self, TemplateError> {
        let mut t = Templates {
            roles: HashMap::new(),
            phrases: HashMap::new(),
            actions: HashMap::new(),
            replies: HashMap::new(),
            lexicon: Lexicon::default(),
            title_words: 8,
            detail_words: 6,
            command_words: 3,
        };
        t.apply(src)?;
        Ok(t)
    }

    /// The built-in phrases with `src` laid over them: keys in `src` win.
    pub fn italian_with_overrides(src: &str) -> Result<Self, TemplateError> {
        let mut t = Self::italian();
        t.apply(src)?;
        Ok(t)
    }

    fn apply(&mut self, src: &str) -> Result<(), TemplateError> {
        let file: File = toml::from_str(src).map_err(|e| TemplateError(e.to_string()))?;
        for (table, map) in [
            ("frasi", &file.frasi),
            ("azioni", &file.azioni),
            ("risposte", &file.risposte),
            ("stato", &file.stato),
            ("lettura", &file.lettura),
        ] {
            for (k, v) in map {
                check_placeholders(v)
                    .map_err(|p| TemplateError(format!("[{table}].{k}: unknown placeholder {{{p}}}")))?;
            }
        }
        self.roles.extend(file.ruoli);
        self.phrases.extend(file.frasi);
        self.actions.extend(file.azioni);
        self.replies.extend(file.risposte);
        // `reply("stato.working")`, `reply("lettura.anteprima")`.
        self.replies.extend(file.stato.into_iter().map(|(k, v)| (format!("stato.{k}"), v)));
        self.replies.extend(file.lettura.into_iter().map(|(k, v)| (format!("lettura.{k}"), v)));
        for (k, v) in file.pronuncia {
            self.lexicon.insert(k, v);
        }
        if let Some(n) = file.opzioni.parole_titolo {
            self.title_words = n.max(1);
        }
        if let Some(n) = file.opzioni.parole_dettaglio {
            self.detail_words = n.max(1);
        }
        if let Some(n) = file.opzioni.parole_comando {
            self.command_words = n.max(1);
        }
        Ok(())
    }

    pub fn lexicon(&self) -> &Lexicon {
        &self.lexicon
    }

    /// Normalizes text for speech with this lexicon.
    pub fn speakable(&self, text: &str) -> String {
        pronounce::normalize(text, &self.lexicon)
    }

    fn role(&self, ev: &JournalEvent) -> String {
        self.roles.get(ev.role.key()).cloned().unwrap_or_else(|| self.speakable(&ev.agent_type))
    }

    /// The name of an agent as it is said ("il programmatore di checkout api").
    pub fn agent_name(&self, role: crate::types::Role, agent_type: &str, folder: &str) -> String {
        let mut v = Vars::new();
        v.insert("ruolo", self.roles.get(role.key()).cloned().unwrap_or_else(|| self.speakable(agent_type)));
        v.insert("progetto", self.speakable(folder));
        self.fill(self.phrases.get("agente").map_or("{ruolo}", String::as_str), &v)
    }

    /// The common values of an event.
    pub fn vars(&self, ev: &JournalEvent) -> Vars {
        let mut v = Vars::new();
        v.insert("ruolo", self.role(ev));
        v.insert("progetto", self.speakable(&ev.folder));
        v.insert("tipo", self.speakable(&ev.agent_type));
        v.insert("titolo", self.speakable(&ev.title));
        v.insert("titolo_breve", self.speakable(&short(&ev.title, self.title_words)));
        if let Some(d) = &ev.detail {
            v.insert("dettaglio", self.speakable(&short(d, self.detail_words)));
        }
        if let Some(ms) = ev.duration_ms {
            v.insert("durata", italian::duration(ms));
        }
        if let Some(c) = ev.cost_usd {
            // A model without a known price: the cost is a lower bound.
            let at_least = if ev.cost_exact == Some(false) { "almeno " } else { "" };
            v.insert("costo", format!("{at_least}{}", italian::cost_usd(c)));
        }
        let agent = self.fill(self.phrases.get("agente").map_or("{ruolo}", String::as_str), &v);
        v.insert("agente", agent);
        v
    }

    /// What a permission asks to do, from the tool name and the request detail.
    pub fn action(&self, tool: Option<&str>, detail: Option<&str>) -> String {
        let detail = detail.unwrap_or("").trim();
        let mut v = Vars::new();
        v.insert("comando", self.speakable(&pronounce::command_head(detail, self.command_words)));
        v.insert("file", self.speakable(pronounce::file_name(detail)));
        v.insert("sito", self.speakable(&host_of(detail)));
        let key = match tool.filter(|t| !t.is_empty()) {
            Some(t) => {
                v.insert("strumento", self.speakable(t));
                if self.actions.contains_key(t) {
                    t.to_string()
                } else if t.starts_with("mcp__") {
                    let name = t.rsplit("__").next().unwrap_or(t);
                    v.insert("strumento", self.speakable(name));
                    "default".to_string()
                } else {
                    "default".to_string()
                }
            }
            None if detail.is_empty() => "generica".to_string(),
            None if detail.starts_with("http://") || detail.starts_with("https://") => "WebFetch".to_string(),
            None => "senza_strumento".to_string(),
        };
        // An empty value would leave a dangling verb: fall back to the generic phrase.
        let tpl = self.actions.get(&key).map(String::as_str).unwrap_or("continuare");
        let needs_empty =
            PLACEHOLDERS.iter().any(|p| tpl.contains(&format!("{{{p}}}")) && v.get(p).is_none_or(|s| s.is_empty()));
        if needs_empty {
            return self.actions.get("generica").cloned().unwrap_or_else(|| "continuare".into());
        }
        self.fill(tpl, &v)
    }

    /// The sentence for one event, or `None` if there is no phrase for it.
    /// `tool` is the permission's tool when known (from the `permission` stream).
    pub fn event(&self, ev: &JournalEvent, tool: Option<&str>) -> Option<String> {
        let mut v = self.vars(ev);
        let untitled = ev.title.trim().is_empty();
        let key: String = match ev.kind {
            JournalKind::SubagentStarted if untitled => "subagent_started_senza_titolo".into(),
            JournalKind::SubagentStarted => "subagent_started".into(),
            JournalKind::SubagentDone if untitled => "subagent_done_senza_titolo".into(),
            JournalKind::SubagentDone => "subagent_done".into(),
            JournalKind::NeedsYou => {
                let reason = ev.reason.as_deref().unwrap_or("");
                if reason == "permission" {
                    v.insert("azione", self.action(tool, ev.detail.as_deref()));
                }
                let k = format!("needs_you_{reason}");
                if self.phrases.contains_key(&k) {
                    k
                } else {
                    "needs_you".into()
                }
            }
            JournalKind::TaskDone if ev.cost_usd.is_some() && self.phrases.contains_key("task_done_costo") => {
                "task_done_costo".into()
            }
            JournalKind::TaskDone => "task_done".into(),
            JournalKind::SessionEnded => "session_ended".into(),
            JournalKind::PermissionClosed | JournalKind::AttentionCleared => return None,
        };
        if ev.kind == JournalKind::TaskDone && !v.contains_key("durata") {
            v.insert("durata", "un tempo sconosciuto".into());
        }
        self.phrase(&key, &v)
    }

    /// Several `subagent_done` merged into one sentence.
    pub fn burst(&self, events: &[JournalEvent]) -> Option<String> {
        match events {
            [] => None,
            [one] => self.event(one, None),
            _ => {
                let projects: BTreeSet<&str> = events.iter().map(|e| e.folder.as_str()).collect();
                let mut v = self.vars(&events[0]);
                v.insert("numero", italian::number(events.len() as u64));
                v.insert("numero_progetti", italian::number(projects.len() as u64));
                let key = if projects.len() == 1 { "subagent_done_raffica" } else { "subagent_done_raffica_progetti" };
                self.phrase(key, &v)
            }
        }
    }

    /// A phrase from `[frasi]`, filled and capitalized.
    pub fn phrase(&self, key: &str, vars: &Vars) -> Option<String> {
        self.phrases.get(key).map(|t| italian::capitalize(&self.fill(t, vars)))
    }

    /// A reply from `[risposte]`, filled and capitalized.
    pub fn reply(&self, key: &str, vars: &Vars) -> String {
        let t = self.replies.get(key).map(String::as_str).unwrap_or(key);
        italian::capitalize(&self.fill(t, vars))
    }

    /// Replaces `{name}` with its value; unknown values become empty, then
    /// spaces before punctuation are tidied up.
    pub fn fill(&self, tpl: &str, vars: &Vars) -> String {
        let mut out = String::with_capacity(tpl.len() + 32);
        let mut rest = tpl;
        while let Some(i) = rest.find('{') {
            out.push_str(&rest[..i]);
            let after = &rest[i + 1..];
            match after.find('}') {
                Some(j) => {
                    let name = &after[..j];
                    if let Some(val) = vars.get(name) {
                        out.push_str(val);
                    }
                    rest = &after[j + 1..];
                }
                None => {
                    out.push_str(&rest[i..]);
                    rest = "";
                }
            }
        }
        out.push_str(rest);
        tidy(&out)
    }
}

fn check_placeholders(tpl: &str) -> Result<(), String> {
    let mut rest = tpl;
    while let Some(i) = rest.find('{') {
        let after = &rest[i + 1..];
        let Some(j) = after.find('}') else { return Ok(()) };
        let name = &after[..j];
        if !PLACEHOLDERS.contains(&name) {
            return Err(name.to_string());
        }
        rest = &after[j + 1..];
    }
    Ok(())
}

/// Collapses spaces and removes those before punctuation ("finito ." → "finito.").
fn tidy(s: &str) -> String {
    let joined = contract(&s.split_whitespace().collect::<Vec<_>>());
    let mut out = String::with_capacity(joined.len());
    for c in joined.chars() {
        if matches!(c, '.' | ',' | ':' | ';' | '?' | '!') && out.ends_with(' ') {
            out.pop();
        }
        // "finito:." after an empty value, or a title ending in "." before the phrase's own.
        if matches!(c, '.' | ',' | ':' | ';') && out.ends_with(['.', ',', ':', ';']) {
            out.pop();
        }
        out.push(c);
    }
    out
}

/// Joins words, contracting "di" and "a" with a following article, as
/// happens when a phrase puts "di {agente}" before "l'esploratore":
/// "di l'esploratore" → "dell'esploratore", "a il" → "al".
fn contract(words: &[&str]) -> String {
    fn merged(prep: &str, art: &str) -> Option<String> {
        let stem = match prep {
            "di" => "de",
            "a" => "a",
            _ => return None,
        };
        let art_l = art.to_lowercase();
        let (head, tail) = match art_l.split_once('\'') {
            Some(("l", rest)) if !rest.is_empty() => ("l'", &art[2..]),
            _ => (art_l.as_str(), ""),
        };
        let joined = match (prep, head) {
            (_, "l'") => format!("{stem}ll'{tail}"),
            ("di", "il") => "del".to_string(),
            ("a", "il") => "al".to_string(),
            (_, "lo") => format!("{stem}llo"),
            (_, "la") => format!("{stem}lla"),
            ("di", "i") => "dei".to_string(),
            ("a", "i") => "ai".to_string(),
            (_, "gli") => format!("{stem}gli"),
            (_, "le") => format!("{stem}lle"),
            _ => return None,
        };
        Some(joined)
    }
    let mut out: Vec<String> = Vec::with_capacity(words.len());
    let mut i = 0;
    while i < words.len() {
        let w = words[i];
        if let Some(next) = words.get(i + 1) {
            let lw = w.to_lowercase();
            if let Some(m) = merged(&lw, next) {
                let m = if w.starts_with(char::is_uppercase) { crate::italian::capitalize(&m) } else { m };
                out.push(m);
                i += 2;
                continue;
            }
        }
        out.push(w.to_string());
        i += 1;
    }
    out.join(" ")
}

/// The first `max` words, without trailing punctuation.
pub fn short(text: &str, max: usize) -> String {
    let words: Vec<&str> = text.split_whitespace().take(max).collect();
    words.join(" ").trim_end_matches([',', ';', ':', '.', '-']).to_string()
}

fn host_of(detail: &str) -> String {
    let first = detail.split_whitespace().next().unwrap_or("");
    let rest = first.strip_prefix("https://").or_else(|| first.strip_prefix("http://")).unwrap_or(first);
    rest.split(['/', '?', '#', ':']).next().unwrap_or("").trim_start_matches("www.").to_string()
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::types::{Harness, Role};

    pub(crate) fn ev(kind: JournalKind, role: Role, title: &str) -> JournalEvent {
        JournalEvent {
            seq: 1,
            at: "2026-12-10T14:34:38Z".into(),
            kind,
            node_id: "claude:s1/a1".into(),
            session_key: "claude:s1".into(),
            harness: Harness::Claude,
            folder: "checkout-api".into(),
            agent_type: "Explore".into(),
            role,
            title: title.into(),
            reason: None,
            detail: None,
            request_id: None,
            duration_ms: None,
            cost_usd: None,
            tool: None,
            cost_exact: None,
        }
    }

    #[test]
    fn prepositions_contract_with_articles() {
        let t = Templates::italian();
        let v = Vars::new();
        assert_eq!(t.fill("lo stato di l'esploratore", &v), "lo stato dell'esploratore");
        assert_eq!(t.fill("Di il programmatore e a la revisora", &v), "Del programmatore e alla revisora");
        assert_eq!(t.fill("di un subagente, a i test, di gli altri", &v), "di un subagente, ai test, degli altri");
        assert_eq!(t.fill("Di' conferma", &v), "Di' conferma");
    }

    #[test]
    fn subagent_done() {
        let t = Templates::italian();
        let mut e = ev(JournalKind::SubagentDone, Role::Explore, "mappa i percorsi di retry dei pagamenti");
        e.duration_ms = Some(11000);
        assert_eq!(t.event(&e, None).unwrap(), "L'esploratore ha finito: mappa i percorsi di retry dei pagamenti.");
        e.title = "  ".into();
        assert_eq!(t.event(&e, None).unwrap(), "L'esploratore ha finito.");
        e.title = "una frase molto lunga che va tagliata perché supera le otto parole previste.".into();
        assert_eq!(
            t.event(&e, None).unwrap(),
            "L'esploratore ha finito: una frase molto lunga che va tagliata perché."
        );
    }

    #[test]
    fn permission_with_and_without_tool() {
        let t = Templates::italian();
        let mut e = ev(JournalKind::NeedsYou, Role::Coder, "scrivi il test");
        e.reason = Some("permission".into());
        e.detail = Some("npm test -- src/auth/session.test.ts".into());
        e.request_id = Some("pr_1".into());
        assert_eq!(
            t.event(&e, None).unwrap(),
            "Il programmatore di checkout api chiede il permesso di eseguire enne pi emme test."
        );
        assert_eq!(
            t.event(&e, Some("Bash")).unwrap(),
            "Il programmatore di checkout api chiede il permesso di eseguire enne pi emme test."
        );
        e.detail = Some("src/auth/session.ts".into());
        assert_eq!(
            t.event(&e, Some("Edit")).unwrap(),
            "Il programmatore di checkout api chiede il permesso di modificare session punto ti esse."
        );
        e.detail = Some("https://docs.example.com/x".into());
        assert_eq!(
            t.event(&e, Some("WebFetch")).unwrap(),
            "Il programmatore di checkout api chiede il permesso di aprire docs punto example punto com."
        );
        e.detail = Some("".into());
        assert_eq!(t.event(&e, None).unwrap(), "Il programmatore di checkout api chiede il permesso di continuare.");
        assert_eq!(
            t.event(&e, Some("mcp__github__create_issue")).unwrap(),
            "Il programmatore di checkout api chiede il permesso di usare create issue."
        );
    }

    #[test]
    fn other_reasons() {
        let t = Templates::italian();
        let mut e = ev(JournalKind::NeedsYou, Role::Main, "x");
        for (reason, want) in [
            ("question", "L'agente principale di checkout api ti fa una domanda."),
            ("input", "L'agente principale di checkout api aspetta una tua risposta."),
            ("error", "L'agente principale di checkout api si è fermato per un errore."),
            ("boh", "L'agente principale di checkout api ha bisogno di te."),
        ] {
            e.reason = Some(reason.into());
            assert_eq!(t.event(&e, None).unwrap(), want);
        }
    }

    #[test]
    fn task_done_with_duration_and_cost() {
        let t = Templates::italian();
        let mut e = ev(JournalKind::TaskDone, Role::Main, "x");
        e.duration_ms = Some(65_000);
        assert_eq!(
            t.event(&e, None).unwrap(),
            "Il task principale di checkout api è finito, in un minuto e cinque secondi."
        );
        e.cost_usd = Some(0.149);
        assert_eq!(
            t.event(&e, None).unwrap(),
            "Il task principale di checkout api è finito, in un minuto e cinque secondi. Costo: quindici centesimi."
        );
        e.cost_exact = Some(false);
        assert_eq!(
            t.event(&e, None).unwrap(),
            "Il task principale di checkout api è finito, in un minuto e cinque secondi. Costo: almeno quindici centesimi."
        );
        e.cost_exact = None;
        e.duration_ms = None;
        e.cost_usd = None;
        assert_eq!(t.event(&e, None).unwrap(), "Il task principale di checkout api è finito, in un tempo sconosciuto.");
    }

    #[test]
    fn bursts() {
        let t = Templates::italian();
        let a = ev(JournalKind::SubagentDone, Role::Explore, "uno");
        let b = ev(JournalKind::SubagentDone, Role::Coder, "due");
        let mut c = ev(JournalKind::SubagentDone, Role::Reviewer, "tre");
        assert_eq!(t.burst(&[a.clone(), b.clone(), c.clone()]).unwrap(), "Tre subagenti di checkout api hanno finito.");
        c.folder = "shop-web".into();
        assert_eq!(t.burst(&[a.clone(), b, c]).unwrap(), "Tre subagenti hanno finito, in due progetti.");
        assert_eq!(t.burst(&[a]).unwrap(), "L'esploratore ha finito: uno.");
        assert!(t.burst(&[]).is_none());
    }

    #[test]
    fn overrides_and_validation() {
        let t = Templates::italian_with_overrides(
            "[ruoli]\nexplore = \"la scout\"\n[frasi]\nsubagent_done = \"{ruolo} ha chiuso {titolo_breve}\"\n[pronuncia]\nretry = \"ritrai\"\n",
        )
        .unwrap();
        let e = ev(JournalKind::SubagentDone, Role::Explore, "rivedi il retry");
        assert_eq!(t.event(&e, None).unwrap(), "La scout ha chiuso rivedi il ritrai");
        // Untouched keys keep the defaults.
        let mut d = ev(JournalKind::TaskDone, Role::Main, "x");
        d.duration_ms = Some(2000);
        assert!(t.event(&d, None).unwrap().starts_with("Il task principale"));

        let err = Templates::italian_with_overrides("[frasi]\nsubagent_done = \"{chi} ha finito\"\n").unwrap_err();
        assert!(err.0.contains("{chi}"), "{err}");
        assert!(Templates::italian_with_overrides("[sconosciuta]\nx = 1\n").is_err());
    }

    #[test]
    fn every_builtin_phrase_renders_without_braces() {
        let t = Templates::italian();
        for kind in JournalKind::ALL {
            for reason in ["permission", "question", "input", "error"] {
                let mut e = ev(kind, Role::Planner, "pianifica la migrazione del database");
                e.reason = Some(reason.into());
                e.detail = Some("cargo test --workspace".into());
                e.duration_ms = Some(42_000);
                e.cost_usd = Some(1.5);
                if let Some(s) = t.event(&e, Some("Bash")) {
                    assert!(!s.contains(['{', '}']), "{s}");
                    assert!(!s.contains("  "), "{s}");
                }
            }
        }
        let mut v = Vars::new();
        v.insert("numero", "tre".into());
        v.insert("durata", "cinque minuti".into());
        for k in t.replies.keys() {
            assert!(!t.reply(k, &v).contains(['{', '}']), "{k}");
        }
    }
}
