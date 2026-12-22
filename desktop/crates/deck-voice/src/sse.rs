//! A transport-free parser for `GET /desk/v1/events` (text/event-stream):
//! feed it bytes, get `DeskEvent`s. The app's SSE client can use it, and so
//! does the demo.

use crate::types::{JournalEvent, PermissionRequest};

/// One SSE message.
#[derive(Debug, Clone, PartialEq, Eq, Default)]
pub struct Message {
    pub event: String,
    pub id: Option<String>,
    pub data: String,
}

/// Splits a byte stream into messages. Comments (`: ping`) are dropped.
#[derive(Debug, Default)]
pub struct Parser {
    line: Vec<u8>,
    cur: Message,
    has_data: bool,
    /// The last `id:` seen, for `Last-Event-ID` on reconnection.
    pub last_id: Option<String>,
}

impl Parser {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn push(&mut self, bytes: &[u8]) -> Vec<Message> {
        let mut out = Vec::new();
        for &b in bytes {
            if b == b'\n' {
                let mut line = std::mem::take(&mut self.line);
                if line.last() == Some(&b'\r') {
                    line.pop();
                }
                self.line_done(&String::from_utf8_lossy(&line), &mut out);
            } else {
                self.line.push(b);
            }
        }
        out
    }

    fn line_done(&mut self, line: &str, out: &mut Vec<Message>) {
        if line.is_empty() {
            if self.has_data {
                let mut m = std::mem::take(&mut self.cur);
                if m.data.ends_with('\n') {
                    m.data.pop();
                }
                if m.event.is_empty() {
                    m.event = "message".into();
                }
                out.push(m);
            }
            self.cur = Message::default();
            self.has_data = false;
            return;
        }
        if line.starts_with(':') {
            return;
        }
        let (field, value) = match line.find(':') {
            Some(i) => (&line[..i], line[i + 1..].strip_prefix(' ').unwrap_or(&line[i + 1..])),
            None => (line, ""),
        };
        match field {
            "event" => self.cur.event = value.to_string(),
            "data" => {
                self.cur.data.push_str(value);
                self.cur.data.push('\n');
                self.has_data = true;
            }
            "id" => {
                self.cur.id = Some(value.to_string());
                self.last_id = Some(value.to_string());
            }
            _ => {}
        }
    }
}

/// The events the voice cares about.
#[derive(Debug, Clone, PartialEq)]
pub enum DeskEvent {
    /// `tree`: the open permissions and, for status and readback, the nodes.
    Tree {
        permissions: Vec<PermissionRequest>,
        nodes: Vec<crate::readout::NodeView>,
    },
    Journal(JournalEvent),
    Permission(PermissionRequest),
    Other(String),
}

/// Decodes a message. Errors mean the daemon and this crate disagree on the contract.
pub fn decode(m: &Message) -> Result<DeskEvent, serde_json::Error> {
    Ok(match m.event.as_str() {
        "journal" => DeskEvent::Journal(serde_json::from_str(&m.data)?),
        "permission" => DeskEvent::Permission(serde_json::from_str(&m.data)?),
        "tree" => {
            let v: serde_json::Value = serde_json::from_str(&m.data)?;
            let permissions = match v.get("permissions") {
                Some(p) if !p.is_null() => serde_json::from_value(p.clone())?,
                _ => Vec::new(),
            };
            DeskEvent::Tree { permissions, nodes: crate::readout::nodes_from_tree(&v) }
        }
        other => DeskEvent::Other(other.to_string()),
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn splits_messages_across_chunks() {
        let mut p = Parser::new();
        let mut got = p.push(b"event: tree\ndata: {\"permissions\": []}\n\n: ping\n\nid: 7\r\nevent: jour");
        got.extend(p.push(b"nal\r\ndata: {\"a\":\r\ndata: 1}\r\n\r\n"));
        assert_eq!(got.len(), 2);
        assert_eq!(got[0].event, "tree");
        assert_eq!(got[1], Message { event: "journal".into(), id: Some("7".into()), data: "{\"a\":\n1}".into() });
        assert_eq!(p.last_id.as_deref(), Some("7"));
        assert!(p.push(b": ping\n\n").is_empty());
    }

    #[test]
    fn decodes_journal_and_tree() {
        let j = r#"{"seq":5,"at":"2026-12-10T14:34:38Z","kind":"task_done","nodeId":"claude:s","sessionKey":"claude:s","harness":"claude","folder":"x","agentType":"main","role":"main","title":"t","durationMs":1000,"costUsd":0.1}"#;
        let m = Message { event: "journal".into(), id: Some("5".into()), data: j.into() };
        assert!(matches!(decode(&m).unwrap(), DeskEvent::Journal(e) if e.seq == 5));
        let t = Message {
            event: "tree".into(),
            id: None,
            data: r#"{"server":{},"sessions":[],"permissions":[],"journalSeq":0}"#.into(),
        };
        assert_eq!(decode(&t).unwrap(), DeskEvent::Tree { permissions: vec![], nodes: vec![] });
        let bad = Message { event: "journal".into(), id: None, data: r#"{"seq":1}"#.into() };
        assert!(decode(&bad).is_err());
    }
}
