//! Italian voice commands: a transcript in, a `Command` out.
//!
//! A short grammar comes before free text: "a che punto siamo (con …)",
//! "leggi l'ultima risposta", "stop", "invia", "conferma"/"annulla",
//! "porta in primo piano", "silenzio (per N minuti)", "riattiva la voce",
//! "ripeti", and the post-pilot approvals "approva", "nega (perché …)",
//! "approva tutto" (which the router ignores unless they are turned on).
//! Anything else is dictated text for the selected agent: it becomes a draft,
//! never a sent message. Commands must be the whole utterance (polite words
//! aside): "approva e poi lancia i test" is dictated text, not an approval.
//!
//! The parser tolerates transcription noise: case, accents, punctuation,
//! fillers ("ehm", "allora", "per favore"), one or two wrong letters in
//! longer command words ("aprova"), and the phrases whisper invents on
//! silence ("Sottotitoli creati dalla comunità Amara.org").

use std::time::Duration;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Command {
    /// Approve the open permission of the selected agent.
    Approve,
    /// Deny it, with the spoken reason if any.
    Deny {
        message: Option<String>,
    },
    /// Approve every open permission: needs `Confirm`.
    ApproveAll,
    Confirm,
    Cancel,
    /// Bring the selected agent's window to the front.
    Focus,
    /// Stop announcing (`None`: until `Unmute`).
    Silence {
        duration: Option<Duration>,
    },
    Unmute,
    Repeat,
    /// Stop what is being said (a readback, an announcement).
    Stop,
    /// Status of the selected session, or of the sessions matching `query`
    /// ("a che punto siamo con il checkout?" → `Some("checkout")`).
    Status {
        query: Option<String>,
    },
    /// Read the selected agent's last answer.
    ReadLast,
    /// Send the pending draft (the explicit confirmation of dictated text).
    Send,
    /// Dictated text for the selected agent: becomes a draft.
    Text(String),
}

/// Phrases whisper produces on silence or noise (normalized).
const HALLUCINATIONS: &[&str] = &[
    "sottotitoli creati dalla comunita amara org",
    "sottotitoli a cura di qtss",
    "sottotitoli e revisione a cura di qtss",
    "grazie per la visione",
    "grazie per l attenzione",
    "grazie a tutti",
    "iscriviti al canale",
    "musica",
    "applausi",
    "silenzio stampa",
    "thank you for watching",
    "thanks for watching",
    "subtitles by the amara org community",
];

const LEADING_FILLERS: &[&str] = &[
    "ehm", "eh", "uhm", "um", "mmm", "mm", "allora", "ok", "okay", "dai", "ecco", "senti", "ascolta", "ehi", "hey",
    "deck", "allora", "beh", "be", "va", "bene", "per", "favore",
];

const TRAILING_FILLERS: &[&str] =
    &["grazie", "pure", "dai", "subito", "adesso", "ok", "okay", "allora", "ecco", "per", "favore", "prego"];

const APPROVE: &[&str] = &[
    "approva",
    "approvo",
    "approvato",
    "approvata",
    "approvalo",
    "approvala",
    "approvi",
    "consenti",
    "consentito",
    "consentilo",
    "autorizza",
    "autorizzo",
    "autorizzato",
    "autorizzalo",
    "accetta",
    "accetto",
    "accettato",
    "permetti",
    "permesso",
    "procedi",
    "prosegui",
    "esegui",
    "eseguilo",
    "fallo",
    "allow",
];
const APPROVE_ALL: &[&str] = &["approvali", "approvale", "accettali", "consentili", "autorizzali"];
const APPROVE_TAIL: &[&str] = &[
    "il",
    "la",
    "lo",
    "comando",
    "richiesta",
    "permesso",
    "questo",
    "questa",
    "si",
    "certo",
    "avanti",
    "vai",
    "pure",
    "grazie",
    "ora",
];
const ALL_WORDS: &[&str] =
    &["tutto", "tutti", "tutte", "quanti", "quante", "i", "le", "permessi", "richieste", "comandi", "quanto"];
const DENY: &[&str] = &[
    "nega",
    "neghi",
    "negato",
    "negata",
    "negalo",
    "rifiuta",
    "rifiutato",
    "rifiutalo",
    "rifiuto",
    "respingi",
    "respinto",
    "blocca",
    "bloccalo",
    "deny",
];
const DENY_TAIL: &[&str] = &["il", "la", "lo", "comando", "richiesta", "permesso", "questo", "questa"];
const REASON_LINKS: &[&str] = &["perche", "che", "e", "digli", "dicendo", "scrivi", "motivo", "con"];
const CONFIRM: &[&str] =
    &["conferma", "confermo", "confermato", "confermi", "si", "esatto", "certo", "affermativo", "sicuro"];
const CANCEL: &[&str] =
    &["annulla", "annullato", "annullare", "no", "niente", "lascia", "stare", "perdere", "negativo", "fermo"];
const SILENCE: &[&str] = &["silenzio", "zitto", "zitta", "taci", "muto", "muta", "shh", "sst", "ssh", "zitti"];
const SEND: &[&str] =
    &["invia", "invialo", "inviala", "manda", "mandalo", "mandala", "spedisci", "spediscilo", "inoltra"];
const SEND_TAIL: &[&str] = &["il", "la", "lo", "messaggio", "bozza", "testo", "pure", "ora", "adesso"];
const STOP: &[&str] = &["stop", "fermati", "smetti", "smettila", "interrompi", "basta cosi"];
const READ: &[&str] = &["leggi", "leggimi", "rileggi", "rileggimi", "leggila", "leggimela"];
const READ_TAIL: &[&str] = &[
    "l",
    "ultima",
    "ultimo",
    "la",
    "il",
    "sua",
    "suo",
    "risposta",
    "messaggio",
    "cosa",
    "che",
    "ha",
    "detto",
    "risposto",
    "scritto",
    "finale",
];
/// Words dropped from a status query ("a che punto siamo con il checkout").
const STATUS_NOISE: &[&str] = &[
    "a",
    "che",
    "punto",
    "siamo",
    "sono",
    "e",
    "sta",
    "stanno",
    "con",
    "il",
    "la",
    "lo",
    "l",
    "i",
    "gli",
    "le",
    "di",
    "del",
    "della",
    "dello",
    "dei",
    "degli",
    "delle",
    "sul",
    "sulla",
    "sui",
    "su",
    "per",
    "qual",
    "quale",
    "stato",
    "come",
    "va",
    "vanno",
    "procede",
    "procedono",
    "situazione",
    "com",
    "progetto",
    "sessione",
    "sessioni",
    "lavoro",
];
const TEXT_PREFIX: &[&str] = &[
    "scrivi",
    "scrivigli",
    "di",
    "digli",
    "rispondi",
    "rispondigli",
    "invia",
    "manda",
    "mandagli",
    "chiedi",
    "chiedigli",
    "testo",
];
const FOCUS_OBJECTS: &[&str] =
    &["la", "il", "lo", "finestra", "terminale", "sessione", "agente", "app", "applicazione", "me", "mi", "qui"];

/// A word of the transcript: normalized, and the original for free text.
#[derive(Debug, Clone)]
struct Word<'a> {
    norm: String,
    orig: &'a str,
}

/// Lower case, no accents, only letters and digits.
fn norm_word(w: &str) -> String {
    let mut s = String::new();
    for c in w.chars().flat_map(char::to_lowercase) {
        let c = match c {
            'à' | 'á' | 'â' | 'ä' => 'a',
            'è' | 'é' | 'ê' | 'ë' => 'e',
            'ì' | 'í' | 'î' | 'ï' => 'i',
            'ò' | 'ó' | 'ô' | 'ö' => 'o',
            'ù' | 'ú' | 'û' | 'ü' => 'u',
            c => c,
        };
        if c.is_alphanumeric() {
            s.push(c);
        } else if matches!(c, '\'' | '’' | '.' | '-' | '/') {
            s.push(' ');
        }
    }
    s
}

/// Removes `[...]`, `(...)`, `*...*` and music notes (whisper's sound tags).
fn strip_tags(s: &str) -> String {
    let mut out = String::with_capacity(s.len());
    let mut depth = 0i32;
    let mut star = false;
    for c in s.chars() {
        match c {
            '[' | '(' => depth += 1,
            ']' | ')' => depth = (depth - 1).max(0),
            '*' => star = !star,
            '♪' | '♫' => {}
            _ if depth == 0 && !star => out.push(c),
            _ => {}
        }
    }
    out
}

fn words(s: &str) -> Vec<Word<'_>> {
    let mut out = Vec::new();
    for orig in s.split_whitespace() {
        // "l'agente" → "l agente": split, but keep the original on the first part.
        let n = norm_word(orig);
        for (i, part) in n.split_whitespace().enumerate() {
            out.push(Word { norm: part.to_string(), orig: if i == 0 { orig } else { "" } });
        }
    }
    out
}

fn levenshtein(a: &str, b: &str) -> usize {
    let b: Vec<char> = b.chars().collect();
    let mut prev: Vec<usize> = (0..=b.len()).collect();
    for (i, ca) in a.chars().enumerate() {
        let mut cur = vec![i + 1; b.len() + 1];
        for (j, cb) in b.iter().enumerate() {
            cur[j + 1] = (prev[j] + usize::from(ca != *cb)).min(prev[j + 1] + 1).min(cur[j] + 1);
        }
        prev = cur;
    }
    prev[b.len()]
}

/// Exact match, or a near miss for longer words (whisper misspells).
fn like(word: &str, list: &[&str]) -> bool {
    if list.contains(&word) {
        return true;
    }
    let n = word.chars().count();
    let max = match n {
        0..=4 => 0,
        5..=7 => 1,
        _ => 2,
    };
    max > 0 && list.iter().any(|c| c.chars().count() >= 5 && levenshtein(word, c) <= max)
}

fn all_in(ws: &[Word], list: &[&str]) -> bool {
    ws.iter().all(|w| list.contains(&w.norm.as_str()))
}

fn joined(ws: &[Word]) -> String {
    ws.iter().map(|w| w.norm.as_str()).collect::<Vec<_>>().join(" ")
}

/// The original words, for free text and deny reasons.
fn original(ws: &[Word]) -> String {
    let s = ws.iter().map(|w| w.orig).filter(|o| !o.is_empty()).collect::<Vec<_>>().join(" ");
    let s = s.trim_matches(|c: char| c.is_whitespace() || matches!(c, ',' | ':' | ';' | '-' | '—'));
    let mut chars = s.chars();
    match chars.next() {
        Some(c) => c.to_uppercase().collect::<String>() + chars.as_str(),
        None => String::new(),
    }
}

/// Parses a transcript. `None`: nothing usable (silence, noise, fillers only).
pub fn parse(transcript: &str) -> Option<Command> {
    let cleaned = strip_tags(transcript);
    let all = words(&cleaned);
    let whole = joined(&all);
    if whole.is_empty() || HALLUCINATIONS.iter().any(|h| whole == *h || whole.starts_with(&format!("{h} "))) {
        return None;
    }
    // Fillers around the command.
    let mut start = 0;
    while start < all.len() && LEADING_FILLERS.contains(&all[start].norm.as_str()) {
        // "va bene" alone is an approval-like filler; "per favore" anywhere is polite noise.
        start += 1;
    }
    let mut end = all.len();
    while end > start && TRAILING_FILLERS.contains(&all[end - 1].norm.as_str()) {
        end -= 1;
    }
    let ws = &all[start..end];
    if ws.is_empty() {
        return None;
    }
    // "no, nega" / "sì, approva": the interjection only echoes the command.
    if ws.len() >= 2
        && matches!(ws[0].norm.as_str(), "no" | "si")
        && (like(&ws[1].norm, DENY) || like(&ws[1].norm, APPROVE))
    {
        start += 1;
    }
    let ws = &all[start..end];
    // With the trailing words: reasons and free text keep everything said.
    let full = &all[start..];
    let first = ws[0].norm.as_str();
    let rest = &ws[1..];
    let text = joined(ws);

    // Stop reading.
    if STOP.contains(&text.as_str()) || (ws.len() <= 2 && like(first, &["fermati", "interrompi", "smettila"])) {
        return Some(Command::Stop);
    }

    // Send the draft: "invia", "mandalo", "invia il messaggio".
    if like(first, SEND) && all_in(rest, SEND_TAIL) {
        return Some(Command::Send);
    }

    // Read the last answer: "leggi l'ultima risposta", "cosa ha risposto?".
    if (like(first, READ) && all_in(rest, READ_TAIL))
        || matches!(
            text.as_str(),
            "cosa ha risposto" | "che cosa ha risposto" | "che ha risposto" | "cosa ha scritto" | "ultima risposta"
        )
    {
        return Some(Command::ReadLast);
    }

    // Status: "a che punto siamo (con il checkout)?", "stato", "come va il checkout?".
    let status = text.starts_with("a che punto")
        || first == "stato"
        || text.starts_with("qual e lo stato")
        || text.starts_with("com e la situazione")
        || ((text.starts_with("come va") || text.starts_with("come vanno") || text.starts_with("come procede"))
            && ws.len() <= 6);
    if status {
        let q: Vec<&str> = ws.iter().map(|w| w.norm.as_str()).filter(|w| !STATUS_NOISE.contains(w)).collect();
        return Some(Command::Status { query: (!q.is_empty()).then(|| q.join(" ")) });
    }

    // Explicit free text: "scrivi …", "digli …".
    if TEXT_PREFIX.contains(&first) && !rest.is_empty() {
        let skip = 1 + usize::from(rest[0].norm == "che");
        let t = original(&full[skip.min(full.len())..]);
        return (!t.is_empty()).then_some(Command::Text(t));
    }

    // Repeat.
    if (like(first, &["ripeti", "ripetilo", "ripetere", "ripetimi"]) && rest.len() <= 2)
        || matches!(
            text.as_str(),
            "come"
                | "cosa"
                | "come hai detto"
                | "cosa hai detto"
                | "che hai detto"
                | "puoi ripetere"
                | "non ho capito"
                | "di nuovo"
                | "ancora"
        )
    {
        return Some(Command::Repeat);
    }

    // Unmute.
    if like(first, &["riattiva", "riattivati"])
        || matches!(
            text.as_str(),
            "puoi parlare" | "parla" | "torna a parlare" | "voce on" | "attiva la voce" | "riaccendi la voce"
        )
    {
        return Some(Command::Unmute);
    }

    // Silence (with an optional duration).
    let silence_head = if like(first, SILENCE) {
        Some(1)
    } else if ws.len() >= 2 && matches!(first, "stai" | "fai" | "state") && like(&ws[1].norm, SILENCE) {
        Some(2)
    } else if text.starts_with("basta parlare") || text.starts_with("smetti di parlare") || text == "basta" {
        Some(ws.len().min(3))
    } else {
        None
    };
    if let Some(k) = silence_head {
        let tail = &ws[k.min(ws.len())..];
        if tail.is_empty() {
            return Some(Command::Silence { duration: None });
        }
        if let Some(d) = parse_duration(tail) {
            return Some(Command::Silence { duration: Some(d) });
        }
    }

    // Focus.
    if text.contains("primo piano")
        || matches!(
            text.as_str(),
            "focus"
                | "fammi vedere"
                | "fammelo vedere"
                | "mostra"
                | "mostrami"
                | "mostralo"
                | "apri"
                | "aprilo"
                | "aprila"
        )
        || (matches!(first, "mostra" | "mostrami" | "apri" | "focus" | "portami") && all_in(rest, FOCUS_OBJECTS))
        || (first == "vai"
            && rest.len() >= 2
            && matches!(rest[0].norm.as_str(), "alla" | "al" | "sulla" | "sul")
            && all_in(&rest[1..], FOCUS_OBJECTS))
    {
        return Some(Command::Focus);
    }

    // Confirm / cancel (meaningful after "approva tutto").
    if all_in(ws, CONFIRM) || (ws.len() <= 2 && like(first, &["conferma", "confermo", "confermato"])) {
        return Some(Command::Confirm);
    }
    if all_in(ws, CANCEL) || (ws.len() <= 2 && like(first, &["annulla", "annullato"])) {
        return Some(Command::Cancel);
    }

    // Approve all: "approva tutto", "approvali tutti", "approva tutte le richieste".
    let has_all = rest.iter().any(|w| matches!(w.norm.as_str(), "tutto" | "tutti" | "tutte"));
    if (like(first, APPROVE) || like(first, APPROVE_ALL)) && has_all && all_in(rest, ALL_WORDS) {
        return Some(Command::ApproveAll);
    }

    // "non approvare", "non eseguire …": a denial; the rest is the reason.
    if first == "non"
        && rest.first().is_some_and(|w| {
            like(
                &w.norm,
                &[
                    "approvare",
                    "approvarlo",
                    "consentire",
                    "eseguire",
                    "eseguirlo",
                    "procedere",
                    "farlo",
                    "autorizzare",
                    "accettare",
                ],
            )
        })
    {
        let tail = &rest[1..];
        let message = if all_in(tail, DENY_TAIL) { None } else { Some(original(full)) };
        return Some(Command::Deny { message });
    }

    // Deny, with an optional reason: "nega perché i test sono lenti".
    if like(first, DENY) {
        let mut k = 0;
        while k < rest.len() && DENY_TAIL.contains(&rest[k].norm.as_str()) {
            k += 1;
        }
        while k < rest.len() && REASON_LINKS.contains(&rest[k].norm.as_str()) {
            k += 1;
        }
        let message = original(&full[1 + k..]);
        return Some(Command::Deny { message: (!message.is_empty()).then_some(message) });
    }

    // Approve: the verb plus only polite or pointing words.
    if (like(first, APPROVE) && all_in(rest, APPROVE_TAIL))
        || matches!(
            text.as_str(),
            "vai"
                | "vai avanti"
                | "va bene vai"
                | "puoi procedere"
                | "procedi pure"
                | "via libera"
                | "si vai"
                | "si procedi"
                | "si approva"
        )
    {
        return Some(Command::Approve);
    }

    // Free text: anything else with some substance.
    let t = original(full);
    if t.chars().filter(|c| c.is_alphanumeric()).count() < 3 {
        return None;
    }
    Some(Command::Text(t))
}

/// "per cinque minuti", "per 10 minuti", "un'ora", "mezz'ora", "30 secondi".
fn parse_duration(ws: &[Word]) -> Option<Duration> {
    let ws: Vec<&str> =
        ws.iter().map(|w| w.norm.as_str()).filter(|w| !matches!(*w, "per" | "fino" | "a" | "di")).collect();
    match ws.as_slice() {
        ["mezz", "ora"] | ["mezzora"] | ["mezza", "ora"] => return Some(Duration::from_secs(1800)),
        ["un", "ora"] | ["una", "ora"] | ["ora"] => return Some(Duration::from_secs(3600)),
        ["un", "minuto"] | ["minuto"] => return Some(Duration::from_secs(60)),
        ["un", "attimo"] | ["un", "po"] => return Some(Duration::from_secs(300)),
        _ => {}
    }
    let unit = *ws.last()?;
    let secs_per = match unit {
        "secondi" | "secondo" => 1,
        "minuti" | "minuto" | "min" => 60,
        "ore" | "ora" => 3600,
        _ => return None,
    };
    let n = number_words(&ws[..ws.len() - 1])?;
    (n > 0).then(|| Duration::from_secs(n * secs_per))
}

/// "5", "cinque", "venti", "quarantacinque", "un", "due".
fn number_words(ws: &[&str]) -> Option<u64> {
    let s: String = ws.concat();
    if s.is_empty() {
        return None;
    }
    if let Ok(n) = s.parse() {
        return Some(n);
    }
    (0..=120u64).find(|n| crate::italian::number(*n).replace('é', "e") == s).or(match s.as_str() {
        "un" | "una" => Some(1),
        _ => None,
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use Command::*;

    fn deny(m: &str) -> Command {
        Deny { message: Some(m.into()) }
    }

    #[test]
    fn approve_variants() {
        for t in [
            "approva",
            "Approva.",
            "APPROVA!",
            "approva!!",
            "Approvo",
            "approvato",
            "aprova",
            "approvva",
            "Approva pure.",
            "approva, grazie",
            "ok approva",
            "Ehm, approva.",
            "allora approva il comando",
            "approva per favore",
            "consenti",
            "autorizza",
            "procedi",
            "vai avanti",
            "Sì, vai.",
            "va bene vai",
            "approva la richiesta",
            " approva   ",
            "[musica] approva",
            "approva (rumore)",
            "Approva questo",
            "Accetta.",
        ] {
            assert_eq!(parse(t), Some(Approve), "{t:?}");
        }
    }

    #[test]
    fn deny_variants() {
        for t in [
            "nega",
            "Nega.",
            "negato",
            "rifiuta",
            "Rifiuta il comando.",
            "blocca",
            "no, nega",
            "non approvare",
            "Non approvarlo",
            "nega la richiesta",
        ] {
            assert_eq!(parse(t), Some(Deny { message: None }), "{t:?}");
        }
        assert_eq!(parse("Nega, non eseguire i test adesso"), Some(deny("Non eseguire i test adesso")));
        assert_eq!(parse("nega perché i test sono lenti"), Some(deny("I test sono lenti")));
        assert_eq!(parse("Rifiuta: usa vitest invece di jest."), Some(deny("Usa vitest invece di jest.")));
        assert_eq!(parse("nega e digli di usare pnpm"), Some(deny("Di usare pnpm")));
        assert_eq!(parse("non eseguire i test adesso"), Some(deny("Non eseguire i test adesso")));
    }

    #[test]
    fn approve_all_needs_its_own_words() {
        for t in [
            "approva tutto",
            "Approva tutti.",
            "approvali tutti",
            "approva tutte le richieste",
            "approva tutti i permessi",
            "aprova tutto",
        ] {
            assert_eq!(parse(t), Some(ApproveAll), "{t:?}");
        }
        assert_eq!(
            parse("approva tutto il refactoring e poi fai i test"),
            Some(Text("Approva tutto il refactoring e poi fai i test".into()))
        );
    }

    #[test]
    fn confirm_and_cancel() {
        for t in ["conferma", "Confermo.", "sì", "Si", "sì, conferma", "certo", "conferma pure"] {
            assert_eq!(parse(t), Some(Confirm), "{t:?}");
        }
        for t in ["annulla", "No.", "no no", "lascia stare", "lascia perdere", "annulla grazie"] {
            assert_eq!(parse(t), Some(Cancel), "{t:?}");
        }
    }

    #[test]
    fn focus() {
        for t in [
            "porta in primo piano",
            "Portalo in primo piano.",
            "primo piano",
            "mostrami la finestra",
            "apri il terminale",
            "focus",
            "fammi vedere",
            "vai alla finestra",
            "mostra",
        ] {
            assert_eq!(parse(t), Some(Focus), "{t:?}");
        }
    }

    #[test]
    fn silence_and_unmute() {
        for t in ["silenzio", "Silenzio!", "zitto", "taci", "stai zitta", "fai silenzio", "basta parlare", "muto"] {
            assert_eq!(parse(t), Some(Silence { duration: None }), "{t:?}");
        }
        let min = |n: u64| Some(Silence { duration: Some(Duration::from_secs(n * 60)) });
        assert_eq!(parse("silenzio per cinque minuti"), min(5));
        assert_eq!(parse("Silenzio per 10 minuti."), min(10));
        assert_eq!(parse("silenzio per un minuto"), min(1));
        assert_eq!(parse("silenzio per mezz'ora"), min(30));
        assert_eq!(parse("silenzio per un'ora"), min(60));
        assert_eq!(parse("zitto per venti minuti"), min(20));
        assert_eq!(parse("silenzio per quarantacinque minuti"), min(45));
        assert_eq!(parse("silenzio per trenta secondi"), Some(Silence { duration: Some(Duration::from_secs(30)) }));
        for t in ["riattiva la voce", "Riattiva.", "puoi parlare", "torna a parlare"] {
            assert_eq!(parse(t), Some(Unmute), "{t:?}");
        }
    }

    #[test]
    fn repeat() {
        for t in
            ["ripeti", "Ripeti, per favore.", "ripetilo", "puoi ripetere?", "come?", "cosa hai detto?", "ripeti grazie"]
        {
            assert_eq!(parse(t), Some(Repeat), "{t:?}");
        }
    }

    #[test]
    fn status_read_send_stop() {
        let st = |q: Option<&str>| Some(Status { query: q.map(String::from) });
        assert_eq!(parse("A che punto siamo?"), st(None));
        assert_eq!(parse("a che punto siamo con il checkout?"), st(Some("checkout")));
        assert_eq!(parse("a che punto è checkout api"), st(Some("checkout api")));
        assert_eq!(parse("Come va il refactoring del login?"), st(Some("refactoring login")));
        assert_eq!(parse("stato"), st(None));
        assert_eq!(parse("qual è lo stato di shop web"), st(Some("shop web")));
        for t in [
            "leggi l'ultima risposta",
            "Leggimi la risposta.",
            "cosa ha risposto?",
            "leggi",
            "rileggi l'ultimo messaggio",
        ] {
            assert_eq!(parse(t), Some(ReadLast), "{t:?}");
        }
        for t in ["invia", "Invialo.", "manda il messaggio", "invia la bozza", "ok invia"] {
            assert_eq!(parse(t), Some(Send), "{t:?}");
        }
        for t in ["stop", "Stop!", "fermati", "basta così"] {
            assert_eq!(parse(t), Some(Stop), "{t:?}");
        }
        // "invia" followed by content is dictation, not a send.
        assert_eq!(parse("invia la PR quando i test passano"), Some(Text("La PR quando i test passano".into())));
        assert_eq!(
            parse("leggi il file di configurazione e correggilo"),
            Some(Text("Leggi il file di configurazione e correggilo".into()))
        );
    }

    #[test]
    fn free_text() {
        assert_eq!(
            parse("aggiungi anche il test per il logout"),
            Some(Text("Aggiungi anche il test per il logout".into()))
        );
        assert_eq!(
            parse("scrivi: aggiungi anche il test per il logout"),
            Some(Text("Aggiungi anche il test per il logout".into()))
        );
        assert_eq!(parse("digli che va bene ma usa vitest"), Some(Text("Va bene ma usa vitest".into())));
        assert_eq!(parse("scrivi che puoi farlo adesso"), Some(Text("Puoi farlo adesso".into())));
        // A command word inside a longer sentence is not a command.
        assert_eq!(parse("approva e poi lancia i test"), Some(Text("Approva e poi lancia i test".into())));
        assert_eq!(
            parse("ripeti i test di integrazione con il flag verbose"),
            Some(Text("Ripeti i test di integrazione con il flag verbose".into()))
        );
        assert_eq!(
            parse("silenzio radio sul branch principale"),
            Some(Text("Silenzio radio sul branch principale".into()))
        );
    }

    #[test]
    fn noise_is_nothing() {
        for t in [
            "",
            "   ",
            "...",
            "[MUSICA]",
            "(rumore di fondo)",
            "♪ ♪",
            "ehm",
            "Ehm... ok.",
            "Sottotitoli creati dalla comunità Amara.org",
            "Sottotitoli a cura di QTSS",
            "Grazie per la visione!",
            "eh",
            "*tossisce*",
            "grazie",
        ] {
            assert_eq!(parse(t), None, "{t:?}");
        }
    }

    #[test]
    fn near_misses_do_not_cross_commands() {
        // Short words need an exact match: "lega" is not "nega", "prova" is not "approva".
        assert_eq!(parse("lega"), Some(Text("Lega".into())));
        assert_eq!(parse("prova"), Some(Text("Prova".into())));
        assert!(!like("approva", DENY));
        assert!(!like("nega", APPROVE));
        assert_eq!(levenshtein("aprova", "approva"), 1);
    }
}
