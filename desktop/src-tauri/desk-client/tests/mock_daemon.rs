//! Against the real fake daemon (`agentctl desk-mock`), over its unix
//! socket and its loopback listener. Runs when AGENTCTL names the binary:
//!   cd backend && go build -o agentctl ./cmd/nido/agentctl
//!   AGENTCTL=$PWD/agentctl cargo test --test mock_daemon

use std::process::{Child, Command, Stdio};
use std::time::Duration;

use desk_client::events::{self, Update};
use desk_client::{DeskClient, Endpoint, TreeSummary};
use serde_json::{json, Value};

struct Mock(Child, std::path::PathBuf);
impl Drop for Mock {
    fn drop(&mut self) {
        let _ = self.0.kill();
        let _ = self.0.wait();
        let _ = std::fs::remove_file(&self.1);
    }
}

fn start(sock: &std::path::Path, addr: &str) -> Option<Mock> {
    start_with(sock, addr, &[])
}

fn start_with(sock: &std::path::Path, addr: &str, extra: &[&str]) -> Option<Mock> {
    let bin = std::env::var("AGENTCTL").ok()?;
    let _ = std::fs::remove_file(sock);
    let child = Command::new(bin)
        .args(["desk-mock", "--speed", "8", "--socket"])
        .arg(sock)
        .args(["--addr", addr])
        .args(extra)
        .stdout(Stdio::null())
        .spawn()
        .expect("start agentctl desk-mock");
    Some(Mock(child, sock.to_path_buf()))
}

async fn wait_tree(c: &DeskClient) -> Value {
    for _ in 0..50 {
        if let Ok(t) = c.tree().await {
            return t;
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    panic!("the mock did not come up at {}", c.endpoint);
}

#[tokio::test]
async fn talks_to_desk_mock() {
    let sock = std::env::temp_dir().join(format!("desk-mock-test-{}.sock", std::process::id()));
    let Some(_mock) = start(&sock, "127.0.0.1:17351") else {
        eprintln!("AGENTCTL not set: skipped");
        return;
    };
    for ep in [
        Endpoint::Unix(sock.clone()),
        Endpoint::parse("http://127.0.0.1:17351").unwrap(),
    ] {
        let c = DeskClient::new(ep);
        let tree = wait_tree(&c).await;
        assert_eq!(tree["server"]["apiVersion"], "1.16");
        let root = tree["sessions"][0]["nodes"][0]["id"]
            .as_str()
            .unwrap()
            .to_string();
        let ft = c.focus_target(&root).await.unwrap();
        assert!(
            ["claude-desktop", "codex-desktop", "terminal", "unknown"].contains(&ft.kind.as_str())
        );
        let r = c
            .send_text(&root, &json!({"text": "ciao", "submit": true}))
            .await
            .unwrap();
        assert!(r["status"] == "sent" || r["status"] == "fallback");
        let e = c.send_text(&root, &json!({"text": ""})).await.unwrap_err();
        assert_eq!(e.status(), 400);
        let e = c
            .decide("pr_nope", &json!({"decision": "allow", "by": "deck"}))
            .await
            .unwrap_err();
        assert_eq!(e.status(), 404);
        let e = c.focus_target("claude:nope/x").await.unwrap_err();
        assert_eq!(e.status(), 404);
        c.seen(&root).await.unwrap();
        assert_eq!(c.seen("claude:nope/x").await.unwrap_err().status(), 404);
        let a = c.answer(&root).await.unwrap();
        assert_eq!(a["nodeId"], root.as_str());
        assert!(["hook", "transcript", "preview", "none"].contains(&a["source"].as_str().unwrap()));
        assert!(a["plain"].is_string() && a["complete"].is_boolean());
        let e = c.answer("claude:nope/x").await.unwrap_err();
        assert_eq!(e.status(), 404);
    }

    // Through the event stream: wait for the permission request (11 s of
    // scenario, under 2 s at speed 8), approve it, and a second decision is 409.
    let c = DeskClient::new(Endpoint::Unix(sock.clone()));
    let (tx, mut rx) = tokio::sync::mpsc::unbounded_channel();
    let task = tokio::spawn(events::run(
        c.clone(),
        events::Config::default(),
        None,
        move |u| {
            let _ = tx.send(u);
        },
    ));
    let deadline = tokio::time::Instant::now() + Duration::from_secs(20);
    let mut id = None;
    while id.is_none() {
        let u = tokio::time::timeout_at(deadline, rx.recv())
            .await
            .expect("no permission request")
            .unwrap();
        if let Update::Tree(t) = u {
            if TreeSummary::of(&t).open_permissions > 0 {
                id = t["permissions"][0]["id"].as_str().map(str::to_string);
            }
        }
    }
    let id = id.unwrap();
    c.decide(&id, &json!({"decision": "allow", "by": "deck"}))
        .await
        .unwrap();
    let e = c
        .decide(&id, &json!({"decision": "deny", "by": "deck"}))
        .await
        .unwrap_err();
    assert_eq!(e.status(), 409);
    // The close shows up as a permission event.
    let closed = loop {
        let u = tokio::time::timeout_at(deadline, rx.recv())
            .await
            .expect("no permission event")
            .unwrap();
        if let Update::Permission(p) = u {
            if p["id"] == id.as_str() && p["state"] != "open" {
                break p;
            }
        }
    };
    assert_eq!(closed["state"], "allowed");
    task.abort();
}

/// `install_hooks`: a dry run shows the change and writes nothing; without
/// `dry_run` the mock flips the state (it writes no file).
#[tokio::test]
async fn installs_hooks_through_desk_mock() {
    let sock = std::env::temp_dir().join(format!("desk-mock-hooks-{}.sock", std::process::id()));
    let Some(_mock) = start_with(&sock, "127.0.0.1:17352", &["--no-hooks"]) else {
        eprintln!("AGENTCTL not set: skipped");
        return;
    };
    let c = DeskClient::new(Endpoint::Unix(sock.clone()));
    assert_eq!(wait_tree(&c).await["server"]["hooksClaude"], "missing");
    let sick = c.diagnosis().await.unwrap();
    assert_eq!(sick["hooks"][0]["status"], "missing");
    assert_eq!(sick["hooks"][0]["repairable"], true);
    let dry = c.install_hooks("claude", true).await.unwrap();
    assert_eq!(dry["changed"], true);
    assert!(dry["written"].is_null());
    assert_eq!(c.tree().await.unwrap()["server"]["hooksClaude"], "missing");
    let done = c.install_hooks("claude", false).await.unwrap();
    assert_eq!(done["written"], true);
    assert_eq!(c.tree().await.unwrap()["server"]["hooksClaude"], "installed");
    assert_eq!(c.diagnosis().await.unwrap()["hooks"][0]["status"], "installed");
    let e = c.install_hooks("nope", false).await.unwrap_err();
    assert_eq!(e.status(), 400);
}
