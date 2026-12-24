//! One-shot requests to `/desk/v1`: a fresh HTTP/1.1 connection each (the
//! daemon is local; there is nothing to gain from pooling).

use std::time::Duration;

use bytes::Bytes;
use http_body_util::{BodyExt, Full};
use hyper::body::Incoming;
use hyper::{Method, Request, StatusCode};
use hyper_util::rt::TokioIo;
use serde_json::Value;

use crate::endpoint::Endpoint;
use crate::types::FocusTarget;

#[derive(Debug, thiserror::Error)]
pub enum Error {
    #[error("daemon not reachable at {endpoint}: {source}")]
    Connect {
        endpoint: String,
        source: std::io::Error,
    },
    #[error("http: {0}")]
    Http(#[from] hyper::Error),
    #[error("timed out")]
    Timeout,
    /// The daemon answered with an error status (`{"error": "..."}`).
    #[error("{status}: {message}")]
    Status { status: u16, message: String },
    #[error("bad response: {0}")]
    Decode(String),
}

impl Error {
    /// The HTTP status, 0 when the daemon could not be reached.
    pub fn status(&self) -> u16 {
        match self {
            Error::Status { status, .. } => *status,
            _ => 0,
        }
    }
}

#[derive(Debug)]
pub struct Response {
    pub status: StatusCode,
    pub body: Bytes,
}

#[derive(Debug, Clone)]
pub struct DeskClient {
    pub endpoint: Endpoint,
    pub timeout: Duration,
}

/// Node ids hold "/" (session/agent) and go into the path as they are, each
/// segment percent-escaped; the action is the last segment.
pub(crate) fn node_path(node_id: &str, action: &str) -> String {
    let segs: Vec<String> = node_id.split('/').map(escape).collect();
    format!("/desk/v1/nodes/{}/{}", segs.join("/"), action)
}

/// `/desk/v1/history` with its non-empty parameters, each value escaped.
fn history_path(params: &[(&str, &str)]) -> String {
    let query: Vec<String> = params
        .iter()
        .filter(|(_, v)| !v.is_empty())
        .map(|(k, v)| format!("{k}={}", escape(v)))
        .collect();
    if query.is_empty() {
        "/desk/v1/history".into()
    } else {
        format!("/desk/v1/history?{}", query.join("&"))
    }
}

fn escape(s: &str) -> String {
    let mut out = String::with_capacity(s.len());
    for b in s.bytes() {
        match b {
            b'A'..=b'Z' | b'a'..=b'z' | b'0'..=b'9' | b'-' | b'.' | b'_' | b'~' | b':' => {
                out.push(b as char)
            }
            _ => out.push_str(&format!("%{b:02X}")),
        }
    }
    out
}

impl DeskClient {
    pub fn new(endpoint: Endpoint) -> Self {
        DeskClient {
            endpoint,
            timeout: Duration::from_secs(10),
        }
    }

    /// Opens a connection and sends one request; the response head comes
    /// back with its body still streaming (used for SSE).
    pub(crate) async fn open(
        &self,
        method: Method,
        path: &str,
        headers: &[(&str, String)],
        body: Option<Vec<u8>>,
    ) -> Result<hyper::Response<Incoming>, Error> {
        let io = self
            .endpoint
            .connect()
            .await
            .map_err(|source| Error::Connect {
                endpoint: self.endpoint.to_string(),
                source,
            })?;
        let (mut sender, conn) = hyper::client::conn::http1::handshake(TokioIo::new(io)).await?;
        tokio::spawn(async move {
            if let Err(e) = conn.await {
                log::debug!("desk connection closed: {e}");
            }
        });
        let mut req = Request::builder()
            .method(method)
            .uri(path)
            .header("Host", self.endpoint.authority());
        for (k, v) in headers {
            req = req.header(*k, v);
        }
        let req = match body {
            Some(b) => req
                .header("Content-Type", "application/json")
                .body(Full::new(Bytes::from(b))),
            None => req.body(Full::new(Bytes::new())),
        }
        .map_err(|e| Error::Decode(e.to_string()))?;
        Ok(sender.send_request(req).await?)
    }

    /// A whole request: status and body. Error statuses become Error::Status.
    pub async fn request(
        &self,
        method: Method,
        path: &str,
        body: Option<&Value>,
    ) -> Result<Response, Error> {
        let body = body.map(|v| serde_json::to_vec(v).unwrap_or_default());
        let fut = async {
            let res = self.open(method, path, &[], body).await?;
            let status = res.status();
            let body = res.into_body().collect().await?.to_bytes();
            Ok::<_, Error>(Response { status, body })
        };
        let r = tokio::time::timeout(self.timeout, fut)
            .await
            .map_err(|_| Error::Timeout)??;
        if !r.status.is_success() {
            let message = serde_json::from_slice::<Value>(&r.body)
                .ok()
                .and_then(|v| v["error"].as_str().map(str::to_string))
                .unwrap_or_else(|| r.status.canonical_reason().unwrap_or("error").to_string());
            return Err(Error::Status {
                status: r.status.as_u16(),
                message,
            });
        }
        Ok(r)
    }

    async fn json(&self, method: Method, path: &str, body: Option<&Value>) -> Result<Value, Error> {
        let r = self.request(method, path, body).await?;
        serde_json::from_slice(&r.body).map_err(|e| Error::Decode(e.to_string()))
    }

    /// GET /desk/v1/tree
    pub async fn tree(&self) -> Result<Value, Error> {
        self.json(Method::GET, "/desk/v1/tree", None).await
    }

    /// POST /desk/v1/permissions/{id}: 204 → Ok; 409 when no longer open.
    pub async fn decide(&self, id: &str, decision: &Value) -> Result<(), Error> {
        self.request(
            Method::POST,
            &format!("/desk/v1/permissions/{}", escape(id)),
            Some(decision),
        )
        .await?;
        Ok(())
    }

    /// POST /desk/v1/nodes/{nodeId}/focus-target
    pub async fn focus_target(&self, node_id: &str) -> Result<FocusTarget, Error> {
        let v = self
            .json(Method::POST, &node_path(node_id, "focus-target"), None)
            .await?;
        serde_json::from_value(v).map_err(|e| Error::Decode(e.to_string()))
    }

    /// POST /desk/v1/nodes/{nodeId}/seen (contract 1.16): the person read its error. 404 from an
    /// older daemon, and for a session of another computer.
    pub async fn seen(&self, node_id: &str) -> Result<(), Error> {
        self.request(Method::POST, &node_path(node_id, "seen"), None)
            .await?;
        Ok(())
    }

    /// GET /desk/v1/nodes/{nodeId}/answer (contract 1.1): the node's last
    /// final answer (`Answer`: `plain` to read, `complete`, `source`). 404
    /// for an unknown node; a 1.0 daemon answers 404 or 405 too.
    pub async fn answer(&self, node_id: &str) -> Result<Value, Error> {
        self.json(Method::GET, &node_path(node_id, "answer"), None)
            .await
    }

    /// POST /hooks/v1/install with `{"tool", "dryRun"}`: what `agentctl install-hooks`
    /// does. Returns the daemon's Change (file, diff, backup…). The app calls it
    /// without `dry_run` only after the person confirmed (docs/desk-protocol.md).
    pub async fn install_hooks(&self, tool: &str, dry_run: bool) -> Result<Value, Error> {
        let body = serde_json::json!({ "tool": tool, "dryRun": dry_run });
        self.json(Method::POST, "/hooks/v1/install", Some(&body))
            .await
    }

    /// GET /desk/v1/diagnosis (contract 1.15): what is wrong with the tools and the hooks. The
    /// daemon asks `claude --version`, so it can take a few seconds; 404 from an older one.
    pub async fn diagnosis(&self) -> Result<Value, Error> {
        self.json(Method::GET, "/desk/v1/diagnosis", None).await
    }

    /// GET /desk/v1/history (contract 1.5): the events the daemon still holds in memory,
    /// filtered. `params` are the query's name/value pairs (since, until, kind, session,
    /// node, q, limit); the daemon checks them and answers 400 for a bad one.
    pub async fn history(&self, params: &[(&str, &str)]) -> Result<Value, Error> {
        self.json(Method::GET, &history_path(params), None).await
    }

    /// POST /desk/v1/nodes/{nodeId}/choice (contract 1.6) with a ChoiceRequest: presses an option of
    /// the question the node asks. Returns the ChoiceResult (`sent` or `not_sent` with a reason);
    /// 400 for an option outside 1 to 9, 404 for an unknown node, 404/405 from a daemon older than 1.6.
    pub async fn choose(&self, node_id: &str, req: &Value) -> Result<Value, Error> {
        self.json(Method::POST, &node_path(node_id, "choice"), Some(req))
            .await
    }

    /// POST /desk/v1/nodes/{nodeId}/text with a TextRequest; returns the TextResult.
    pub async fn send_text(&self, node_id: &str, req: &Value) -> Result<Value, Error> {
        self.json(Method::POST, &node_path(node_id, "text"), Some(req))
            .await
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn history_path_keeps_only_what_was_asked() {
        assert_eq!(history_path(&[("kind", ""), ("q", "")]), "/desk/v1/history");
        assert_eq!(
            history_path(&[("kind", "needs_you"), ("q", "rm -rf & più"), ("limit", "")]),
            "/desk/v1/history?kind=needs_you&q=rm%20-rf%20%26%20pi%C3%B9"
        );
    }

    #[test]
    fn escapes_node_paths() {
        assert_eq!(
            node_path("claude:3f1c/b72d", "focus-target"),
            "/desk/v1/nodes/claude:3f1c/b72d/focus-target"
        );
        assert_eq!(
            node_path("codex:a b?", "text"),
            "/desk/v1/nodes/codex:a%20b%3F/text"
        );
    }
}
