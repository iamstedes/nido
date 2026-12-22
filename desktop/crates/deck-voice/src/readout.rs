//! What the voice says when asked, as two separate things
//! (docs/VOICE-PILOT.md): the **status** of a session ("a che punto siamo?")
//! and a **readback** of an agent's last answer ("leggi l'ultima risposta").
//!
//! Both work on `NodeView`s taken from the `tree` event. The daemon's
//! `lastMessage` is a preview cut at 1000 characters, not the full answer:
//! a readback of it says so. The full answer comes from
//! `GET /desk/v1/nodes/{id}/answer` (contract 1.1), fetched on request by the
//! app and read with `ReadSource::Final` (`readback_for`).

use crate::italian;
use crate::templates::{short, Templates, Vars};
use crate::types::{Answer, Harness, Role};
use serde::{Deserialize, Serialize};

/// `Node.state`, plus what the voice says when it is missing.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum NodeState {
    Working,
    NeedsAttention,
    Completed,
    Idle,
    #[serde(other)]
    Unknown,
}

impl NodeState {
    fn key(self) -> &'static str {
        match self {
            NodeState::Working => "stato.working",
            NodeState::NeedsAttention => "stato.needs_attention",
            NodeState::Completed => "stato.completed",
            NodeState::Idle => "stato.idle",
            NodeState::Unknown => "stato.unknown",
        }
    }
}

/// The parts of a tree node the voice needs.
#[derive(Debug, Clone, PartialEq)]
pub struct NodeView {
    pub node_id: String,
    pub session_key: String,
    pub harness: Option<Harness>,
    pub folder: String,
    /// The session title, if any ("" otherwise).
    pub session_title: String,
    pub title: String,
    pub role: Role,
    pub agent_type: String,
    pub depth: u32,
    pub state: NodeState,
    /// `Node.lastMessage`: a bounded preview.
    pub last_message: Option<String>,
}

/// Nodes of a `Tree` (as JSON), in the tree's order. Tolerant: a node with
/// missing fields is kept with what it has, so the voice can say "non
/// disponibile" instead of failing.
pub fn nodes_from_tree(tree: &serde_json::Value) -> Vec<NodeView> {
    let s = |v: &serde_json::Value, k: &str| v.get(k).and_then(|x| x.as_str()).unwrap_or("").to_string();
    let mut out = Vec::new();
    for session in tree.get("sessions").and_then(|x| x.as_array()).into_iter().flatten() {
        let harness = session.get("harness").and_then(|h| serde_json::from_value(h.clone()).ok());
        for n in session.get("nodes").and_then(|x| x.as_array()).into_iter().flatten() {
            out.push(NodeView {
                node_id: s(n, "id"),
                session_key: s(session, "key"),
                harness,
                folder: s(session, "folder"),
                session_title: s(session, "title"),
                title: s(n, "title"),
                role: n.get("role").and_then(|r| serde_json::from_value(r.clone()).ok()).unwrap_or(Role::Generic),
                agent_type: s(n, "agentType"),
                depth: n.get("depth").and_then(|d| d.as_u64()).unwrap_or(0) as u32,
                state: n
                    .get("state")
                    .and_then(|r| serde_json::from_value(r.clone()).ok())
                    .unwrap_or(NodeState::Unknown),
                last_message: n
                    .get("lastMessage")
                    .and_then(|m| m.as_str())
                    .filter(|m| !m.trim().is_empty())
                    .map(String::from),
            });
        }
    }
    out
}

/// Where text for `node_id` goes: the main agent of its session. A subagent
/// cannot take a prompt (the daemon answers `fallback` for it), so a draft
/// dictated while one is selected is for its session's root. A node not in
/// `nodes`, or whose root is missing, stays as it is.
pub fn recipient_of<'a>(nodes: &'a [NodeView], node_id: &'a str) -> &'a str {
    let Some(n) = nodes.iter().find(|n| n.node_id == node_id) else { return node_id };
    if n.depth == 0 {
        return node_id;
    }
    nodes.iter().find(|r| r.depth == 0 && r.session_key == n.session_key).map(|r| r.node_id.as_str()).unwrap_or(node_id)
}

/// Who a status request is about.
#[derive(Debug, Clone, PartialEq)]
pub enum Matches<'a> {
    One(&'a NodeView),
    /// More than one session fits: ask which (parents only).
    Several(Vec<&'a NodeView>),
    /// Nothing fits the query.
    None,
    /// No sessions at all.
    Empty,
}

fn fold(s: &str) -> String {
    s.to_lowercase().replace(['-', '_', '/', '.'], " ")
}

/// The node a status request means: the selected node when there is no
/// query; otherwise the sessions (their parent node) whose folder or title
/// contains every word of the query. Several sessions of the same project
/// stay separate, so the user is asked which one.
pub fn find<'a>(nodes: &'a [NodeView], selected: Option<&str>, query: Option<&str>) -> Matches<'a> {
    let parents: Vec<&NodeView> = nodes.iter().filter(|n| n.depth == 0).collect();
    if parents.is_empty() {
        return Matches::Empty;
    }
    let Some(q) = query.map(fold).filter(|q| !q.trim().is_empty()) else {
        if let Some(n) = selected.and_then(|id| nodes.iter().find(|n| n.node_id == id)) {
            return Matches::One(n);
        }
        return match parents.as_slice() {
            [one] => Matches::One(one),
            _ => Matches::Several(parents),
        };
    };
    let words: Vec<&str> = q.split_whitespace().collect();
    let hits: Vec<&NodeView> = parents
        .into_iter()
        .filter(|n| {
            let hay = fold(&format!("{} {} {}", n.folder, n.session_title, n.title));
            words.iter().all(|w| hay.split_whitespace().any(|h| h.starts_with(w)))
        })
        .collect();
    match hits.as_slice() {
        [] => Matches::None,
        [one] => Matches::One(one),
        _ => Matches::Several(hits),
    }
}

/// Where a readback's text comes from.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ReadSource {
    /// `Node.lastMessage`: bounded preview, said as such.
    Preview,
    /// A verified final answer fetched on request
    /// (`GET /desk/v1/nodes/{id}/answer`, contract 1.1).
    Final,
}

/// What to read for a node: the daemon's `Answer` when it could be fetched,
/// else the tree's `lastMessage` preview. Returns the sentence and whether it
/// is only a preview (said as such, and flagged to the app).
pub fn readback_for(t: &Templates, n: &NodeView, answer: Option<&Answer>) -> (String, bool) {
    match answer {
        Some(a) if a.is_final() => (t.readback(n, Some(&a.plain), ReadSource::Final), false),
        Some(a) if !a.plain.trim().is_empty() => (t.readback(n, Some(&a.plain), ReadSource::Preview), true),
        // The daemon knows of no answer: do not fall back to an older preview.
        Some(_) => (t.readback(&NodeView { last_message: None, ..n.clone() }, None, ReadSource::Preview), false),
        None => (t.readback(n, None, ReadSource::Preview), n.last_message.is_some()),
    }
}

impl Templates {
    fn node_vars(&self, n: &NodeView) -> Vars {
        let mut v = Vars::new();
        v.insert("agente", self.agent_name(n.role, &n.agent_type, &n.folder));
        v.insert("progetto", self.speakable(&n.folder));
        let title = if n.title.trim().is_empty() { &n.session_title } else { &n.title };
        v.insert("titolo_breve", self.speakable(&short(title, 8)));
        v.insert("titolo", self.speakable(title));
        v
    }

    /// The status of one node.
    pub fn status(&self, n: &NodeView) -> String {
        self.reply(n.state.key(), &self.node_vars(n))
    }

    /// The answer to a status request.
    pub fn status_for(&self, m: &Matches, query: Option<&str>) -> String {
        match m {
            Matches::One(n) => self.status(n),
            Matches::Several(list) => {
                let names: Vec<String> = list
                    .iter()
                    .map(|n| {
                        let t = if n.session_title.trim().is_empty() { &n.title } else { &n.session_title };
                        format!("{}, {}", self.speakable(&n.folder), self.speakable(&short(t, 5)))
                    })
                    .collect();
                let mut v = Vars::new();
                v.insert("numero", italian::number(list.len() as u64));
                v.insert("elenco", names.join("; "));
                self.reply("stato.ambiguo", &v)
            }
            Matches::None => {
                let mut v = Vars::new();
                v.insert("cerca", self.speakable(query.unwrap_or("")));
                self.reply("stato.nessuna", &v)
            }
            Matches::Empty => self.reply("stato.nessuna_sessione", &Vars::new()),
        }
    }

    /// A readback of `text` (or of the node's preview when `text` is None).
    /// Code blocks are not read; Markdown marks are dropped.
    pub fn readback(&self, n: &NodeView, text: Option<&str>, source: ReadSource) -> String {
        let mut v = self.node_vars(n);
        let body = text.or(n.last_message.as_deref()).map(str::trim).filter(|t| !t.is_empty());
        let Some(body) = body else { return self.reply("lettura.vuota", &v) };
        let code = self.reply("lettura.codice", &Vars::new());
        v.insert("testo", self.speakable(&plain_text(body, &code)));
        let key = if source == ReadSource::Final && text.is_some() { "lettura.completa" } else { "lettura.anteprima" };
        self.reply(key, &v)
    }
}

/// Markdown to something worth reading aloud: fenced code becomes `code`,
/// headings, emphasis, bullets and link targets go away.
pub fn plain_text(md: &str, code: &str) -> String {
    let mut out: Vec<String> = Vec::new();
    let mut in_code = false;
    for line in md.lines() {
        let t = line.trim();
        if t.starts_with("```") || t.starts_with("~~~") {
            if !in_code {
                out.push(code.to_string());
            }
            in_code = !in_code;
            continue;
        }
        if in_code || t.is_empty() {
            continue;
        }
        let t = t.trim_start_matches(['#', '>', ' ']);
        let t = t.strip_prefix("- ").or_else(|| t.strip_prefix("* ")).unwrap_or(t);
        let mut s = String::with_capacity(t.len());
        let mut rest = t;
        // [text](url) → text
        while let Some(i) = rest.find('[') {
            match (rest[i..].find("]("), rest[i..].find(')')) {
                (Some(j), Some(k)) if j < k => {
                    s.push_str(&rest[..i]);
                    s.push_str(&rest[i + 1..i + j]);
                    rest = &rest[i + k + 1..];
                }
                _ => break,
            }
        }
        s.push_str(rest);
        let s = s.replace(['*', '`', '|'], "").replace("__", "");
        let s = s.trim();
        if s.is_empty() {
            continue;
        }
        // Lines read as sentences.
        if s.ends_with(['.', '!', '?', ':', ';']) {
            out.push(s.to_string());
        } else {
            out.push(format!("{s}."));
        }
    }
    out.join(" ")
}

#[cfg(test)]
mod tests {
    use super::*;

    fn tree() -> serde_json::Value {
        serde_json::json!({
            "sessions": [
                { "key": "claude:a", "harness": "claude", "folder": "checkout-api", "title": "Fix refresh token race",
                  "nodes": [
                    { "id": "claude:a", "depth": 0, "role": "main", "agentType": "main", "state": "working",
                      "title": "correggi la race del refresh token" },
                    { "id": "claude:a/x", "depth": 1, "role": "coder", "agentType": "general-purpose",
                      "state": "needs_attention", "title": "scrivi il test" } ] },
                { "key": "claude:b", "harness": "claude", "folder": "checkout-api", "title": "Aggiorna le dipendenze",
                  "nodes": [ { "id": "claude:b", "depth": 0, "role": "main", "agentType": "main", "state": "completed",
                               "title": "aggiorna le dipendenze", "lastMessage": "Dipendenze aggiornate, i test passano." } ] },
                { "key": "codex:c", "harness": "codex", "folder": "shop-web", "title": "",
                  "nodes": [ { "id": "codex:c", "depth": 0, "role": "main", "agentType": "main", "state": "strange",
                               "title": "rivedi il carrello" } ] }
            ]
        })
    }

    #[test]
    fn nodes_from_the_tree() {
        let n = nodes_from_tree(&tree());
        assert_eq!(n.len(), 4);
        assert_eq!(n[1].role, Role::Coder);
        assert_eq!(n[1].depth, 1);
        assert_eq!(n[2].last_message.as_deref(), Some("Dipendenze aggiornate, i test passano."));
        assert_eq!(n[3].state, NodeState::Unknown);
        assert_eq!(n[3].harness, Some(Harness::Codex));
        assert!(nodes_from_tree(&serde_json::json!({})).is_empty());
    }

    #[test]
    fn status_by_selection_and_query() {
        let t = Templates::italian();
        let n = nodes_from_tree(&tree());
        let m = find(&n, Some("claude:a/x"), None);
        assert_eq!(t.status_for(&m, None), "Il programmatore di checkout api aspetta te: scrivi il test.");
        // Two sessions of the same project: ask which.
        let m = find(&n, None, Some("checkout"));
        assert!(matches!(&m, Matches::Several(v) if v.len() == 2));
        assert_eq!(
            t.status_for(&m, Some("checkout")),
            "Ci sono due sessioni: checkout api, Fix refresh token race; checkout api, Aggiorna le dipendenze. Quale intendi?"
        );
        let m = find(&n, None, Some("checkout dipendenze"));
        assert_eq!(t.status_for(&m, None), "L'agente principale di checkout api ha finito: aggiorna le dipendenze.");
        let m = find(&n, None, Some("shop"));
        assert_eq!(t.status_for(&m, None), "Lo stato dell'agente principale di shop web non è disponibile.");
        assert_eq!(
            t.status_for(&find(&n, None, Some("pagamenti")), Some("pagamenti")),
            "Non trovo sessioni per pagamenti."
        );
        assert_eq!(t.status_for(&find(&[], None, None), None), "Non c'è nessuna sessione aperta.");
        // No selection, no query, several sessions: ask.
        assert!(matches!(find(&n, None, None), Matches::Several(v) if v.len() == 3));
    }

    #[test]
    fn readback_says_it_is_a_preview() {
        let t = Templates::italian();
        let n = nodes_from_tree(&tree());
        assert_eq!(
            t.readback(&n[2], None, ReadSource::Preview),
            "Ho solo un'anteprima dell'ultima risposta dell'agente principale di checkout api. Dipendenze aggiornate, i test passano."
        );
        // A final answer is labelled as such only when one is given.
        assert!(t
            .readback(&n[2], Some("Fatto."), ReadSource::Final)
            .starts_with("Ultima risposta dell'agente principale"));
        assert!(t.readback(&n[2], None, ReadSource::Final).starts_with("Ho solo un'anteprima"));
        assert_eq!(
            t.readback(&n[0], None, ReadSource::Preview),
            "L'agente principale di checkout api non ha ancora una risposta da leggere."
        );
    }

    #[test]
    fn markdown_is_made_readable() {
        let md = "## Fatto\n\nHo corretto **la race** in `session.ts`:\n\n```ts\nconst x = 1;\n```\n- test aggiunto\n- vedi [la PR](https://example.com/pr/1)\n";
        assert_eq!(
            plain_text(md, "(codice)"),
            "Fatto. Ho corretto la race in session.ts: (codice) test aggiunto. vedi la PR."
        );
    }
}
