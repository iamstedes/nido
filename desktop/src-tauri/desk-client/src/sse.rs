//! A `text/event-stream` parser (the parts of the HTML spec the daemon
//! uses): `event`, `data` (several lines joined by "\n"), `id`, comments.
//! Lines end with "\n" or "\r\n"; `retry` is ignored (the client has its
//! own backoff).

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Event {
    pub event: String, // "message" when the stream gives none
    pub data: String,
    pub id: Option<String>, // the id field of this event, if it had one
}

#[derive(Debug, Default)]
pub struct Parser {
    buf: Vec<u8>,
    event: String,
    data: String,
    has_data: bool,
    id: Option<String>,
    /// The last id seen: what to send back as Last-Event-ID.
    pub last_id: Option<String>,
}

/// Guard against a stream that never ends a line.
const MAX_LINE: usize = 8 << 20;

impl Parser {
    pub fn new() -> Self {
        Self::default()
    }

    /// Feeds bytes as they arrive; returns the events they complete.
    pub fn feed(&mut self, chunk: &[u8]) -> Vec<Event> {
        self.buf.extend_from_slice(chunk);
        let mut out = Vec::new();
        let mut start = 0;
        while let Some(i) = self.buf[start..].iter().position(|&b| b == b'\n') {
            let end = start + i;
            let mut line = &self.buf[start..end];
            if line.last() == Some(&b'\r') {
                line = &line[..line.len() - 1];
            }
            let line = String::from_utf8_lossy(line).into_owned();
            if let Some(ev) = self.line(&line) {
                out.push(ev);
            }
            start = end + 1;
        }
        self.buf.drain(..start);
        if self.buf.len() > MAX_LINE {
            self.buf.clear();
        }
        out
    }

    fn line(&mut self, line: &str) -> Option<Event> {
        if line.is_empty() {
            return self.dispatch();
        }
        if line.starts_with(':') {
            return None; // a comment: ": ping"
        }
        let (field, value) = match line.find(':') {
            Some(i) => {
                let v = &line[i + 1..];
                (&line[..i], v.strip_prefix(' ').unwrap_or(v))
            }
            None => (line, ""),
        };
        match field {
            "event" => self.event = value.to_string(),
            "data" => {
                if self.has_data {
                    self.data.push('\n');
                }
                self.data.push_str(value);
                self.has_data = true;
            }
            "id" if !value.contains('\0') => {
                self.id = Some(value.to_string());
                self.last_id = Some(value.to_string());
            }
            _ => {}
        }
        None
    }

    fn dispatch(&mut self) -> Option<Event> {
        let event = std::mem::take(&mut self.event);
        let data = std::mem::take(&mut self.data);
        let id = self.id.take();
        let had = std::mem::replace(&mut self.has_data, false);
        if !had {
            return None;
        }
        Some(Event {
            event: if event.is_empty() {
                "message".into()
            } else {
                event
            },
            data,
            id,
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parses_the_daemon_stream() {
        let mut p = Parser::new();
        let evs = p.feed(b"event: tree\ndata: {\"a\":1}\n\nid: 7\nevent: journal\ndata: {\"seq\":7}\n\n: ping\n\n");
        assert_eq!(
            evs,
            vec![
                Event {
                    event: "tree".into(),
                    data: "{\"a\":1}".into(),
                    id: None
                },
                Event {
                    event: "journal".into(),
                    data: "{\"seq\":7}".into(),
                    id: Some("7".into())
                },
            ]
        );
        assert_eq!(p.last_id.as_deref(), Some("7"));
    }

    #[test]
    fn handles_events_split_across_chunks_and_crlf() {
        let mut p = Parser::new();
        let stream = b"event: permission\r\ndata: {\"id\":\r\ndata: \"x\"}\r\n\r\n";
        let mut evs = Vec::new();
        for b in stream.chunks(3) {
            evs.extend(p.feed(b));
        }
        assert_eq!(evs.len(), 1);
        assert_eq!(evs[0].event, "permission");
        assert_eq!(evs[0].data, "{\"id\":\n\"x\"}");
    }

    #[test]
    fn ignores_comments_and_empty_events() {
        let mut p = Parser::new();
        assert!(p.feed(b": ping\n\n\n\nevent: tree\n\n").is_empty());
        // the event name of an event without data does not leak into the next one
        let evs = p.feed(b"data: x\n\n");
        assert_eq!(evs[0].event, "message");
    }

    #[test]
    fn keeps_the_last_id_across_events() {
        let mut p = Parser::new();
        p.feed(b"id: 3\nevent: journal\ndata: {}\n\nevent: tree\ndata: {}\n\n");
        assert_eq!(p.last_id.as_deref(), Some("3"));
    }
}
