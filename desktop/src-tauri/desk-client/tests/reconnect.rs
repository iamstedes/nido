//! The event stream against a scripted server on a unix socket: tree and
//! journal delivery, Last-Event-ID on reconnection, backoff and watchdog.
#![cfg(unix)]

use std::sync::{Arc, Mutex};
use std::time::Duration;

use desk_client::backoff::Backoff;
use desk_client::events::{self, ConnState, Update};
use desk_client::{DeskClient, Endpoint};
use tokio::io::{AsyncReadExt, AsyncWriteExt};
use tokio::net::UnixListener;

async fn read_head(s: &mut tokio::net::UnixStream) -> String {
    let mut buf = Vec::new();
    let mut b = [0u8; 1024];
    while !buf.windows(4).any(|w| w == b"\r\n\r\n") {
        let n = s.read(&mut b).await.unwrap();
        if n == 0 {
            break;
        }
        buf.extend_from_slice(&b[..n]);
    }
    String::from_utf8_lossy(&buf).into_owned()
}

const SSE_HEAD: &str =
    "HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\nTransfer-Encoding: chunked\r\n\r\n";

fn chunk(s: &str) -> String {
    format!("{:x}\r\n{}\r\n", s.len(), s)
}

#[tokio::test]
async fn delivers_events_resumes_with_last_event_id_and_drops_silent_streams() {
    let dir = std::env::temp_dir().join(format!("desk-client-test-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let sock = dir.join("d.sock");
    let _ = std::fs::remove_file(&sock);
    let listener = UnixListener::bind(&sock).unwrap();
    let heads = Arc::new(Mutex::new(Vec::<String>::new()));

    let h = heads.clone();
    tokio::spawn(async move {
        // 1st connection: a tree and a journal event (seq 5), then the daemon goes away.
        let (mut s, _) = listener.accept().await.unwrap();
        let head = read_head(&mut s).await;
        h.lock().unwrap().push(head);
        s.write_all(SSE_HEAD.as_bytes()).await.unwrap();
        let body = "event: tree\ndata: {\"journalSeq\":5}\n\n: ping\n\nid: 5\nevent: journal\ndata: {\"seq\":5,\"kind\":\"needs_you\"}\n\nevent: permission\ndata: {\"id\":\"pr_1\",\"state\":\"open\"}\n\n";
        s.write_all(chunk(body).as_bytes()).await.unwrap();
        s.write_all(b"0\r\n\r\n").await.unwrap();
        drop(s);
        // 2nd connection: a tree, then silence: the watchdog must drop it.
        let (mut s, _) = listener.accept().await.unwrap();
        let head = read_head(&mut s).await;
        h.lock().unwrap().push(head);
        s.write_all(SSE_HEAD.as_bytes()).await.unwrap();
        s.write_all(chunk("event: tree\ndata: {\"journalSeq\":6}\n\n").as_bytes())
            .await
            .unwrap();
        tokio::time::sleep(Duration::from_secs(5)).await;
    });

    let updates = Arc::new(Mutex::new(Vec::<Update>::new()));
    let u = updates.clone();
    let cfg = events::Config {
        watchdog: Duration::from_millis(400),
        backoff: Backoff::new(Duration::from_millis(50), Duration::from_millis(200)),
    };
    let task = tokio::spawn(events::run(
        DeskClient::new(Endpoint::Unix(sock.clone())),
        cfg,
        None,
        move |up| u.lock().unwrap().push(up),
    ));
    tokio::time::sleep(Duration::from_millis(1200)).await;
    task.abort();

    let heads = heads.lock().unwrap().clone();
    assert!(heads.len() >= 2, "expected a reconnection, got {heads:?}");
    assert!(heads[0].starts_with("GET /desk/v1/events HTTP/1.1"));
    assert!(!heads[0].to_ascii_lowercase().contains("last-event-id"));
    assert!(
        heads[1].to_ascii_lowercase().contains("last-event-id: 5"),
        "{}",
        heads[1]
    );

    let ups = updates.lock().unwrap().clone();
    let trees: Vec<_> = ups
        .iter()
        .filter_map(|u| {
            if let Update::Tree(t) = u {
                Some(t["journalSeq"].as_i64().unwrap())
            } else {
                None
            }
        })
        .collect();
    assert_eq!(trees, vec![5, 6]);
    assert!(ups
        .iter()
        .any(|u| matches!(u, Update::Journal(j) if j["kind"] == "needs_you")));
    assert!(ups
        .iter()
        .any(|u| matches!(u, Update::Permission(p) if p["id"] == "pr_1")));
    let states: Vec<_> = ups
        .iter()
        .filter_map(|u| {
            if let Update::Status(s) = u {
                Some(s.state)
            } else {
                None
            }
        })
        .collect();
    assert_eq!(
        &states[..4],
        &[
            ConnState::Connecting,
            ConnState::Connected,
            ConnState::Disconnected,
            ConnState::Connecting
        ]
    );
    let watchdog = ups.iter().any(|u| matches!(u, Update::Status(s) if s.error.as_deref().unwrap_or("").contains("considered dead")));
    assert!(watchdog, "the silent stream was not dropped: {ups:?}");
    let _ = std::fs::remove_dir_all(&dir);
}

#[tokio::test]
async fn backs_off_while_the_daemon_is_down() {
    let sock = std::env::temp_dir().join(format!("desk-client-none-{}.sock", std::process::id()));
    let _ = std::fs::remove_file(&sock);
    let updates = Arc::new(Mutex::new(Vec::<Update>::new()));
    let u = updates.clone();
    let cfg = events::Config {
        watchdog: Duration::from_secs(1),
        backoff: Backoff::new(Duration::from_millis(20), Duration::from_millis(80)),
    };
    let task = tokio::spawn(events::run(
        DeskClient::new(Endpoint::Unix(sock)),
        cfg,
        None,
        move |up| u.lock().unwrap().push(up),
    ));
    tokio::time::sleep(Duration::from_millis(400)).await;
    task.abort();
    let retries: Vec<u64> = updates
        .lock()
        .unwrap()
        .iter()
        .filter_map(|u| {
            if let Update::Status(s) = u {
                s.retry_in_ms
            } else {
                None
            }
        })
        .collect();
    assert!(retries.len() >= 4, "{retries:?}");
    assert_eq!(&retries[..4], &[20, 40, 80, 80]);
}
