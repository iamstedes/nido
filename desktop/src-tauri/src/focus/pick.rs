//! Which of several windows of one process is the session's. Windows Terminal
//! and the editors keep more than one window per process, so the process id
//! alone does not say it: the window's title has to. Pure, so it is tested on
//! every system. When the title does not say it for sure, nothing is picked.

use desk_client::FocusTarget;
use serde_json::Value;

/// What may tell a session's window from the others of the same program.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Hints {
    /// The session's title (a terminal shows it); empty when the session has
    /// none, or another open session has the same.
    pub title: String,
    /// The last element of the session's folder (an editor shows it).
    pub folder: String,
}

impl Hints {
    /// From the target and, for the title, the daemon's last tree.
    pub fn of(target: &FocusTarget, tree: Option<&Value>, node_id: &str) -> Hints {
        let folder = target
            .cwd
            .trim_end_matches(['/', '\\'])
            .rsplit(['/', '\\'])
            .next()
            .unwrap_or_default()
            .to_string();
        Hints {
            title: tree.and_then(|t| session_title(t, node_id)).unwrap_or_default(),
            folder,
        }
    }
}

/// The title of the session that has `node_id`, if no other open one has it.
fn session_title(tree: &Value, node_id: &str) -> Option<String> {
    let sessions = tree["sessions"].as_array()?;
    let title = |s: &Value| s["title"].as_str().unwrap_or_default().trim().to_lowercase();
    let mine = sessions.iter().find(|s| {
        s["nodes"].as_array().into_iter().flatten().any(|n| n["id"] == node_id)
    })?;
    let own = title(mine);
    let twins = sessions
        .iter()
        .filter(|s| s["ended"] != true && title(s) == own)
        .count();
    (!own.is_empty() && twins <= 1).then_some(own)
}

/// A title without the symbol a terminal puts before it, which changes while
/// Claude works ("✳ fix the tests").
fn without_symbol(title: &str) -> &str {
    match title.split_once(' ') {
        Some((first, rest)) if !first.chars().any(char::is_alphanumeric) => rest.trim_start(),
        _ => title,
    }
}

/// The whole title and its parts: editors write "file — folder" or
/// "file - folder - Editor". Given in lowercase.
fn parts(window: &str) -> Vec<&str> {
    let whole = without_symbol(window.trim());
    let mut out = vec![whole];
    for piece in whole.split(" — ").flat_map(|p| p.split(" - ")) {
        let piece = piece.trim();
        out.push(piece.strip_suffix(" (workspace)").unwrap_or(piece));
    }
    out
}

fn shows_title(window: &str, title: &str) -> bool {
    let title = title.trim().to_lowercase();
    if title.is_empty() {
        return false;
    }
    // The daemon cuts a long title and marks it with "…".
    let cut = title.strip_suffix('…');
    parts(&window.to_lowercase()).iter().any(|p| match cut {
        Some(head) => p.starts_with(head),
        None => *p == title,
    })
}

fn shows_folder(window: &str, folder: &str) -> bool {
    let folder = folder.to_lowercase();
    !folder.is_empty() && parts(&window.to_lowercase()).iter().any(|p| *p == folder)
}

/// The index of the session's window among `windows` (their titles): the only
/// one, else the only one showing its title, else the only one showing its
/// folder. None: not sure which.
pub fn pick(windows: &[&str], hints: &Hints) -> Option<usize> {
    if windows.len() <= 1 {
        return (!windows.is_empty()).then_some(0);
    }
    let all: Vec<usize> = (0..windows.len()).collect();
    let titled: Vec<usize> = all
        .iter()
        .copied()
        .filter(|&i| shows_title(windows[i], &hints.title))
        .collect();
    if let [one] = titled[..] {
        return Some(one);
    }
    let pool = if titled.is_empty() { all } else { titled };
    let foldered: Vec<usize> = pool
        .into_iter()
        .filter(|&i| shows_folder(windows[i], &hints.folder))
        .collect();
    match foldered[..] {
        [one] => Some(one),
        _ => None,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn hints(title: &str, folder: &str) -> Hints {
        Hints {
            title: title.into(),
            folder: folder.into(),
        }
    }

    #[test]
    fn one_window_is_the_one_and_none_is_none() {
        assert_eq!(pick(&["anything"], &hints("", "")), Some(0));
        assert_eq!(pick(&[], &hints("a", "b")), None);
    }

    #[test]
    fn an_editor_window_is_found_by_its_folder() {
        let w = ["Welcome — beta", "negato.txt — alfa"];
        assert_eq!(pick(&w, &hints("", "alfa")), Some(1));
        assert_eq!(pick(&w, &hints("", "Beta")), Some(0));
        let w = ["● a.ts - alfa - Visual Studio Code", "beta (Workspace) - Visual Studio Code"];
        assert_eq!(pick(&w, &hints("", "beta")), Some(1));
        assert_eq!(pick(&w, &hints("", "alfa")), Some(0));
    }

    #[test]
    fn a_terminal_window_is_found_by_the_session_title() {
        let w = ["✳ PROVA-9 elenco file", "⠂ altra cosa"];
        assert_eq!(pick(&w, &hints("prova-9 elenco file", "alfa")), Some(0));
        assert_eq!(pick(&w, &hints("altra cosa", "alfa")), Some(1));
        assert_eq!(pick(&w, &hints("un titolo molto lun…", "alfa")), None);
        assert_eq!(pick(&["x", "✳ un titolo molto lungo"], &hints("un titolo molto lun…", "")), Some(1));
    }

    #[test]
    fn in_doubt_nothing_is_picked() {
        // Neither hint is shown.
        assert_eq!(pick(&["Windows PowerShell", "✳ altro"], &hints("mio", "alfa")), None);
        // The folder is shown twice, or only as part of a word.
        assert_eq!(pick(&["a — alfa", "b — alfa"], &hints("", "alfa")), None);
        assert_eq!(pick(&["a — alfa-2", "b — gamma"], &hints("", "alfa")), None);
        // Two windows with the title, and the folder does not tell them apart.
        assert_eq!(pick(&["✳ mio", "⠂ mio"], &hints("mio", "alfa")), None);
        assert_eq!(pick(&["a", "b"], &hints("", "")), None);
    }

    #[test]
    fn a_title_two_sessions_share_is_no_hint() {
        let target = FocusTarget {
            kind: "terminal".into(),
            pid: None,
            process_chain: None,
            cwd: r"C:\nido-prova\alfa\".into(),
            deep_link: None,
        };
        let mut tree = json!({"sessions": [
            {"title": "Uguale", "nodes": [{"id": "a"}]},
            {"title": "uguale", "nodes": [{"id": "b"}]},
            {"title": "Mio", "nodes": [{"id": "c"}, {"id": "c/sub"}]}
        ]});
        assert_eq!(Hints::of(&target, Some(&tree), "a"), hints("", "alfa"));
        assert_eq!(Hints::of(&target, Some(&tree), "c/sub"), hints("mio", "alfa"));
        assert_eq!(Hints::of(&target, None, "c"), hints("", "alfa"));
        tree["sessions"][1]["ended"] = json!(true);
        assert_eq!(Hints::of(&target, Some(&tree), "a"), hints("uguale", "alfa"));
    }
}
