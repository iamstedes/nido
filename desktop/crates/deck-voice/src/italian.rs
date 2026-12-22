//! Numbers, durations and costs spelled out in Italian, so the TTS never has
//! to guess how to read digits or currency.

const UNITS: [&str; 20] = [
    "zero",
    "uno",
    "due",
    "tre",
    "quattro",
    "cinque",
    "sei",
    "sette",
    "otto",
    "nove",
    "dieci",
    "undici",
    "dodici",
    "tredici",
    "quattordici",
    "quindici",
    "sedici",
    "diciassette",
    "diciotto",
    "diciannove",
];
const TENS: [&str; 10] =
    ["", "", "venti", "trenta", "quaranta", "cinquanta", "sessanta", "settanta", "ottanta", "novanta"];

/// Joins two number parts, dropping the vowel of the first before a part
/// starting with a vowel sound ("venti" + "otto" = "ventotto").
fn join(head: &str, tail: &str) -> String {
    if tail.starts_with("uno") || tail.starts_with("otto") || tail.starts_with("ottanta") {
        let mut h = head.to_string();
        h.pop();
        h + tail
    } else {
        format!("{head}{tail}")
    }
}

fn below_100(n: u64) -> String {
    if n < 20 {
        return UNITS[n as usize].to_string();
    }
    let (t, u) = (n / 10, n % 10);
    match u {
        0 => TENS[t as usize].to_string(),
        3 => format!("{}tré", TENS[t as usize]),
        _ => join(TENS[t as usize], UNITS[u as usize]),
    }
}

fn below_1000(n: u64) -> String {
    let (h, rest) = (n / 100, n % 100);
    let head = match h {
        0 => return below_100(rest),
        1 => "cento".to_string(),
        _ => format!("{}cento", UNITS[h as usize]),
    };
    if rest == 0 {
        head
    } else if rest == 8 || (80..90).contains(&rest) {
        // "centotto", "centottanta": the only elisions in common use.
        join(&head, &below_100(rest))
    } else {
        format!("{head}{}", below_100(rest))
    }
}

/// `n` in Italian words ("ventitré", "duemilacinquecento", "un milione").
pub fn number(n: u64) -> String {
    if n < 1000 {
        return below_1000(n);
    }
    if n < 1_000_000 {
        let (k, rest) = (n / 1000, n % 1000);
        let head = if k == 1 { "mille".to_string() } else { format!("{}mila", number(k)) };
        return if rest == 0 { head } else { format!("{head}{}", below_1000(rest)) };
    }
    if n < 1_000_000_000 {
        let (m, rest) = (n / 1_000_000, n % 1_000_000);
        let head = if m == 1 { "un milione".to_string() } else { format!("{} milioni", number(m)) };
        return if rest == 0 { head } else { format!("{head} {}", number(rest)) };
    }
    let (b, rest) = (n / 1_000_000_000, n % 1_000_000_000);
    let head = if b == 1 { "un miliardo".to_string() } else { format!("{} miliardi", number(b)) };
    if rest == 0 {
        head
    } else {
        format!("{head} {}", number(rest))
    }
}

/// "un minuto" / "tre minuti": `one` is the singular with its article.
fn count(n: u64, one: &str, many: &str) -> String {
    if n == 1 {
        one.to_string()
    } else {
        format!("{} {many}", number(n))
    }
}

/// A duration read aloud: "undici secondi", "un minuto e cinque secondi",
/// "venti minuti", "un'ora e tre minuti". Seconds are dropped from ten minutes up.
pub fn duration(ms: i64) -> String {
    if ms < 1000 {
        return "meno di un secondo".to_string();
    }
    let secs = ((ms + 500) / 1000) as u64;
    if secs < 60 {
        return count(secs, "un secondo", "secondi");
    }
    if secs < 3600 {
        let (m, s) = (secs / 60, secs % 60);
        if m >= 10 {
            let m = (secs + 30) / 60;
            return if m >= 60 { "un'ora".to_string() } else { count(m, "un minuto", "minuti") };
        }
        let head = count(m, "un minuto", "minuti");
        return if s == 0 { head } else { format!("{head} e {}", count(s, "un secondo", "secondi")) };
    }
    let mins = (secs + 30) / 60;
    let (h, m) = (mins / 60, mins % 60);
    let head = count(h, "un'ora", "ore");
    if m == 0 {
        head
    } else {
        format!("{head} e {}", count(m, "un minuto", "minuti"))
    }
}

/// A cost in US dollars: "meno di un centesimo", "otto centesimi",
/// "un dollaro e quarantanove", "dodici dollari".
pub fn cost_usd(usd: f64) -> String {
    if !usd.is_finite() || usd < 0.005 {
        return "meno di un centesimo".to_string();
    }
    let cents = (usd * 100.0).round() as u64;
    let (d, c) = (cents / 100, cents % 100);
    if d == 0 {
        return count(c, "un centesimo", "centesimi");
    }
    let head = count(d, "un dollaro", "dollari");
    if c == 0 {
        head
    } else {
        format!("{head} e {}", number(c))
    }
}

/// Upper-cases the first letter (templates may start with a lower-case role).
pub fn capitalize(s: &str) -> String {
    let mut chars = s.chars();
    match chars.next() {
        Some(c) => c.to_uppercase().collect::<String>() + chars.as_str(),
        None => String::new(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn numbers() {
        let cases = [
            (0, "zero"),
            (1, "uno"),
            (11, "undici"),
            (17, "diciassette"),
            (20, "venti"),
            (21, "ventuno"),
            (23, "ventitré"),
            (28, "ventotto"),
            (40, "quaranta"),
            (99, "novantanove"),
            (100, "cento"),
            (101, "centouno"),
            (108, "centotto"),
            (180, "centottanta"),
            (200, "duecento"),
            (333, "trecentotrentatré"),
            (1000, "mille"),
            (1001, "milleuno"),
            (2000, "duemila"),
            (2500, "duemilacinquecento"),
            (21000, "ventunomila"),
            (1_000_000, "un milione"),
            (3_200_000, "tre milioni duecentomila"),
            (1_000_000_000, "un miliardo"),
        ];
        for (n, want) in cases {
            assert_eq!(number(n), want, "{n}");
        }
    }

    #[test]
    fn durations() {
        let cases = [
            (0, "meno di un secondo"),
            (999, "meno di un secondo"),
            (1000, "un secondo"),
            (11_000, "undici secondi"),
            (59_400, "cinquantanove secondi"),
            (60_000, "un minuto"),
            (65_000, "un minuto e cinque secondi"),
            (61_000, "un minuto e un secondo"),
            (150_000, "due minuti e trenta secondi"),
            (599_000, "nove minuti e cinquantanove secondi"),
            (600_000, "dieci minuti"),
            (21 * 60_000 + 40_000, "ventidue minuti"),
            (3_599_000, "un'ora"),
            (3_600_000, "un'ora"),
            (3_780_000, "un'ora e tre minuti"),
            (2 * 3_600_000 + 60_000, "due ore e un minuto"),
        ];
        for (ms, want) in cases {
            assert_eq!(duration(ms), want, "{ms}");
        }
    }

    #[test]
    fn costs() {
        let cases = [
            (0.0, "meno di un centesimo"),
            (0.004, "meno di un centesimo"),
            (0.01, "un centesimo"),
            (0.077, "otto centesimi"),
            (0.149276, "quindici centesimi"),
            (1.0, "un dollaro"),
            (1.49, "un dollaro e quarantanove"),
            (12.0, "dodici dollari"),
            (21.01, "ventuno dollari e uno"),
            (f64::NAN, "meno di un centesimo"),
        ];
        for (usd, want) in cases {
            assert_eq!(cost_usd(usd), want, "{usd}");
        }
    }

    #[test]
    fn capitalizes() {
        assert_eq!(capitalize("l'esploratore"), "L'esploratore");
        assert_eq!(capitalize("è finito"), "È finito");
        assert_eq!(capitalize(""), "");
    }
}
