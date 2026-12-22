//! `GET /desk/v1/events`, kept open: reconnects with backoff (1→10 s),
//! drops a connection silent for longer than the watchdog (40 s: the daemon
//! pings every 15 s), and resumes the journal with `Last-Event-ID`.

use std::time::Duration;

use http_body_util::BodyExt;
use hyper::Method;
use serde::Serialize;
use serde_json::Value;

use crate::backoff::Backoff;
use crate::client::{DeskClient, Error};
use crate::sse;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum ConnState {
    Connecting,
    Connected,
    Disconnected,
}

/// The connection as the UI shows it (`ConnectionStatus` in transport.ts).
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct Status {
    pub state: ConnState,
    pub endpoint: String,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub retry_in_ms: Option<u64>,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub error: Option<String>,
}

/// What the stream delivers, in order.
#[derive(Debug, Clone, PartialEq)]
pub enum Update {
    Tree(Value),
    /// A journal event and its SSE id (its seq).
    Journal(Value),
    Permission(Value),
    Status(Status),
}

#[derive(Debug, Clone)]
pub struct Config {
    pub watchdog: Duration,
    pub backoff: Backoff,
}

impl Default for Config {
    fn default() -> Self {
        Config {
            watchdog: Duration::from_secs(40),
            backoff: Backoff::events(),
        }
    }
}

#[derive(Debug, thiserror::Error)]
enum StreamError {
    #[error(transparent)]
    Client(#[from] Error),
    #[error("no data for {0:?}: connection considered dead")]
    Watchdog(Duration),
    #[error("the daemon closed the stream")]
    Ended,
    #[error("{0}")]
    Http(#[from] hyper::Error),
}

/// Runs until the task is aborted. `sink` gets every update; `last_id`
/// starts the journal after that seq (None: only the tree and what follows).
pub async fn run(
    client: DeskClient,
    mut cfg: Config,
    mut last_id: Option<String>,
    mut sink: impl FnMut(Update) + Send,
) {
    let endpoint = client.endpoint.to_string();
    loop {
        sink(Update::Status(Status {
            state: ConnState::Connecting,
            endpoint: endpoint.clone(),
            retry_in_ms: None,
            error: None,
        }));
        let mut delivered = false;
        let err = stream_once(&client, &cfg, &mut last_id, &mut delivered, &mut sink).await;
        if delivered {
            cfg.backoff.reset();
        }
        let delay = cfg.backoff.next_delay();
        log::info!("desk events: {err}; retrying in {delay:?}");
        sink(Update::Status(Status {
            state: ConnState::Disconnected,
            endpoint: endpoint.clone(),
            retry_in_ms: Some(delay.as_millis() as u64),
            error: Some(err.to_string()),
        }));
        tokio::time::sleep(delay).await;
    }
}

async fn stream_once(
    client: &DeskClient,
    cfg: &Config,
    last_id: &mut Option<String>,
    delivered: &mut bool,
    sink: &mut (impl FnMut(Update) + Send),
) -> StreamError {
    let mut headers = vec![
        ("Accept", "text/event-stream".to_string()),
        ("Cache-Control", "no-cache".to_string()),
    ];
    if let Some(id) = last_id.as_ref() {
        headers.push(("Last-Event-ID", id.clone()));
    }
    let res = match tokio::time::timeout(
        cfg.watchdog,
        client.open(Method::GET, "/desk/v1/events", &headers, None),
    )
    .await
    {
        Err(_) => return StreamError::Watchdog(cfg.watchdog),
        Ok(Err(e)) => return e.into(),
        Ok(Ok(r)) => r,
    };
    if !res.status().is_success() {
        return Error::Status {
            status: res.status().as_u16(),
            message: "events".into(),
        }
        .into();
    }
    sink(Update::Status(Status {
        state: ConnState::Connected,
        endpoint: client.endpoint.to_string(),
        retry_in_ms: None,
        error: None,
    }));
    let mut body = res.into_body();
    let mut parser = sse::Parser::new();
    loop {
        let frame = match tokio::time::timeout(cfg.watchdog, body.frame()).await {
            Err(_) => return StreamError::Watchdog(cfg.watchdog),
            Ok(None) => return StreamError::Ended,
            Ok(Some(Err(e))) => return e.into(),
            Ok(Some(Ok(f))) => f,
        };
        let Ok(data) = frame.into_data() else {
            continue;
        };
        for ev in parser.feed(&data) {
            let Ok(v) = serde_json::from_str::<Value>(&ev.data) else {
                log::warn!("desk events: {} with bad json", ev.event);
                continue;
            };
            match ev.event.as_str() {
                "tree" => {
                    *delivered = true;
                    sink(Update::Tree(v))
                }
                "journal" => {
                    if let Some(id) = ev.id {
                        *last_id = Some(id);
                    }
                    sink(Update::Journal(v))
                }
                "permission" => sink(Update::Permission(v)),
                other => log::debug!("desk events: ignoring {other}"),
            }
        }
    }
}
