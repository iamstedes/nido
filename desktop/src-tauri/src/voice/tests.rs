//! The voice core without audio: fake engines, a fake daemon that counts
//! what it receives, and (with AGENTCTL set) the real `agentctl desk-mock`.

use super::engines::{EngineState, Engines, Recorder};
use super::*;
use deck_voice::audio::{Pcm, TimedSink};
use deck_voice::stt::FixedStt;
use deck_voice::tts::SilentTts;
use desk_client::Endpoint;
use std::time::Duration;

type Log = Arc<Mutex<Vec<(String, Value)>>>;

struct FakeMic;
impl Recorder for FakeMic {
    fn start(&mut self) -> std::result::Result<(), String> {
        Ok(())
    }
    fn stop(&mut self) -> std::result::Result<Pcm, String> {
        // One second of a loud tone: the VAD hears speech.
        let samples = (0..16_000)
            .map(|i| ((i as f32 * 0.07).sin() * 12_000.0) as i16)
            .collect();
        Ok(Pcm::new(16_000, 1, samples))
    }
}

/// Releases the key and waits for the transcription it started.
async fn release(v: &Arc<Voice>) {
    if let Some(h) = v.ptt(false).await {
        h.await.unwrap();
    }
}

/// A whisper that takes its time.
struct SlowStt(String, Duration);
impl deck_voice::stt::SttEngine for SlowStt {
    fn transcribe(&self, _: &Pcm) -> deck_voice::Result<String> {
        std::thread::sleep(self.1);
        Ok(self.0.clone())
    }
    fn name(&self) -> String {
        "slow".into()
    }
}

fn engines(heard: &str) -> Engines {
    Engines {
        tts: Box::new(SilentTts {
            chars_per_second: 3000.0,
            sample_rate: 8000,
        }),
        sink: Box::new(TimedSink::default()),
        tts_state: EngineState::Ready,
        stt: Some(Box::new(FixedStt(heard.into()))),
        recorder: Some(Box::new(FakeMic)),
        stt_state: EngineState::Ready,
        stt_error: None,
        stt_download: false,
    }
}

fn voice_with(e: Engines, settings: &VoiceSettings) -> (Arc<Voice>, Log) {
    let log: Log = Arc::default();
    let l = log.clone();
    let emit: Emitter = Arc::new(move |name, v| l.lock().unwrap().push((name.to_string(), v)));
    (Voice::new(emit, e, settings), log)
}

fn events(log: &Log, name: &str) -> Vec<Value> {
    log.lock()
        .unwrap()
        .iter()
        .filter(|(n, _)| n == name)
        .map(|(_, v)| v.clone())
        .collect()
}

async fn wait_for(log: &Log, what: impl Fn(&[(String, Value)]) -> bool) -> bool {
    for _ in 0..300 {
        if what(&log.lock().unwrap()) {
            return true;
        }
        tokio::time::sleep(Duration::from_millis(10)).await;
    }
    false
}

/// Two sessions of the same project, each with a parent; one Claude (app,
/// copy only) and one Codex (started by the deck, direct send).
fn tree() -> Value {
    json!({
        "server": {"version": "0", "apiVersion": "1.2"},
        "sessions": [
            {"key": "claude:s1", "harness": "claude", "surface": "desktop", "folder": "shop-web", "title": "Login",
             "nodes": [{"id": "claude:s1", "depth": 0, "role": "main", "agentType": "main", "title": "sistema il login",
                        "state": "completed", "lastMessage": "Fatto il login."}]},
            {"key": "codex:s2", "harness": "codex", "surface": "cli", "folder": "shop-web", "title": "Checkout",
             "nodes": [{"id": "codex:s2", "depth": 0, "role": "main", "agentType": "main", "title": "checkout",
                        "state": "idle"}]}
        ],
        "permissions": [],
        "journalSeq": 0
    })
}

#[test]
fn defaults_are_quiet() {
    let s = VoiceSettings::default();
    assert!(!s.announcements);
    assert!(!s.voice_approvals);
    assert_eq!(s.ptt, DEFAULT_PTT);
    let (v, _) = voice_with(Engines::silent(EngineState::Off), &s);
    let st = serde_json::to_value(v.status()).unwrap();
    assert_eq!(
        st,
        json!({"tts": "off", "stt": "off", "announcements": false, "voiceApprovals": false, "ptt": ""})
    );
}

#[tokio::test]
async fn journal_is_not_announced_unless_turned_on() {
    let ev = json!({"seq": 1, "at": "2026-12-10T14:34:38Z", "kind": "task_done", "nodeId": "claude:s1",
                    "sessionKey": "claude:s1", "harness": "claude", "folder": "shop-web", "agentType": "main",
                    "role": "main", "title": "login", "durationMs": 1000});
    let (v, log) = voice_with(engines(""), &VoiceSettings::default());
    v.on_journal(&ev);
    tokio::time::sleep(Duration::from_millis(300)).await;
    assert!(events(&log, ev::SPEAKING).is_empty());
    v.apply_settings(&VoiceSettings {
        announcements: true,
        ..VoiceSettings::default()
    });
    let mut ev2 = ev.clone();
    ev2["seq"] = json!(2);
    v.on_journal(&ev2);
    assert!(
        wait_for(&log, |l| l.iter().any(|(n, v)| n == ev::SPEAKING
            && v["state"] == "end"
            && v["nodeId"] == "claude:s1"))
        .await
    );
}

#[tokio::test]
async fn ptt_without_microphone_says_why() {
    let (v, log) = voice_with(Engines::silent(EngineState::Off), &VoiceSettings::default());
    v.ptt(true).await;
    let l = events(&log, ev::LISTENING);
    assert_eq!(l[0]["state"], "error");
    assert!(l[0]["message"].as_str().unwrap().contains("voice-capture"));
    release(&v).await; // nothing was recording: nothing happens
    assert_eq!(events(&log, ev::LISTENING).len(), 1);
}

/// A whisper that counts how often it was asked to get ready.
struct WarmStt(Arc<std::sync::atomic::AtomicUsize>);
impl deck_voice::stt::SttEngine for WarmStt {
    fn transcribe(&self, _: &Pcm) -> deck_voice::Result<String> {
        Ok("aggiungi il test".into())
    }
    fn name(&self) -> String {
        "warm".into()
    }
    fn warm(&self) {
        self.0.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
    }
}

#[tokio::test]
async fn key_down_gets_the_speech_model_ready() {
    let warmed = Arc::new(std::sync::atomic::AtomicUsize::new(0));
    let mut e = engines("");
    e.stt = Some(Box::new(WarmStt(warmed.clone())));
    let (v, _log) = voice_with(e, &VoiceSettings::default());
    v.ptt(true).await;
    v.ptt(true).await; // key repeat: no second warm-up
    assert_eq!(warmed.load(std::sync::atomic::Ordering::SeqCst), 1);
    release(&v).await;
}

#[tokio::test]
async fn dictation_becomes_a_draft_for_the_selected_node() {
    let (v, log) = voice_with(
        engines("aggiungi il test del logout"),
        &VoiceSettings::default(),
    );
    v.on_tree(&tree());
    v.select(Some("codex:s2".into()));
    v.ptt(true).await;
    v.ptt(true).await; // key repeat
    release(&v).await;
    let l = events(&log, ev::LISTENING);
    assert_eq!(l, vec![json!({"state": "start"}), json!({"state": "end"})]);
    let d = events(&log, ev::DRAFT);
    assert_eq!(
        d,
        vec![
            json!({"text": "Aggiungi il test del logout", "nodeId": "codex:s2",
                    "target": "shop-web · checkout (Codex)", "needsTarget": false})
        ]
    );
    // "Bozza per …" is said, as a reply with no node.
    assert!(
        wait_for(&log, |l| l
            .iter()
            .any(|(n, v)| n == ev::SPEAKING && v["nodeId"].is_null()))
        .await
    );

    // The recipient disappears from the tree: said once, the draft stays.
    let mut t = tree();
    t["sessions"].as_array_mut().unwrap().remove(1);
    v.on_tree(&t);
    v.on_tree(&t);
    let d = events(&log, ev::DRAFT);
    assert_eq!(d.len(), 2);
    assert_eq!(d[1]["needsTarget"], true);
    assert_eq!(d[1]["text"], "Aggiungi il test del logout");
    assert!(d[1]["target"].is_null());
    // Sending now is refused without a request.
    assert_eq!(v.send_draft().await.unwrap_err().status(), 409);
}

#[tokio::test(flavor = "multi_thread", worker_threads = 2)]
async fn a_press_during_a_transcription_reaches_the_microphone_at_once() {
    let e = Engines {
        stt: Some(Box::new(SlowStt(
            "scrivi: prima".into(),
            Duration::from_millis(400),
        ))),
        ..engines("")
    };
    let (v, log) = voice_with(e, &VoiceSettings::default());
    v.on_tree(&tree());
    v.select(Some("codex:s2".into()));
    // Through the worker, as the shortcut and the button do.
    v.start_ptt_worker();
    v.ptt_event(true);
    v.ptt_event(false);
    tokio::time::sleep(Duration::from_millis(50)).await;
    // Pressed again while the first is still being transcribed (400 ms).
    v.ptt_event(true);
    tokio::time::sleep(Duration::from_millis(100)).await;
    assert_eq!(
        events(&log, ev::LISTENING),
        vec![
            json!({"state": "start"}),
            json!({"state": "end"}),
            json!({"state": "start"})
        ]
    );
    assert!(
        events(&log, ev::DRAFT).is_empty(),
        "the first is still being transcribed"
    );
    v.ptt_event(false);
    assert!(
        wait_for(&log, |l| l.iter().filter(|(n, _)| n == ev::DRAFT).count()
            == 2)
        .await
    );
    // Both utterances became drafts, in order.
    assert_eq!(events(&log, ev::DRAFT).len(), 2);
}

#[tokio::test]
async fn dictation_without_a_selection_asks_for_a_recipient() {
    let (v, log) = voice_with(
        engines("scrivi: controlla i log"),
        &VoiceSettings::default(),
    );
    v.on_tree(&tree());
    v.ptt(true).await;
    release(&v).await;
    let d = events(&log, ev::DRAFT);
    assert_eq!(d[0]["needsTarget"], true);
    assert!(d[0]["nodeId"].is_null());
    assert_eq!(v.send_draft().await.unwrap_err().status(), 409);
}

#[tokio::test]
async fn edits_from_the_ui_are_not_echoed() {
    let (v, log) = voice_with(engines(""), &VoiceSettings::default());
    v.on_tree(&tree());
    v.edit_draft("ciao".into(), Some("claude:s1".into()))
        .unwrap();
    v.edit_draft("ciao!".into(), Some("claude:s1".into()))
        .unwrap();
    assert_eq!(
        v.edit_draft("x".into(), Some("codex:s2".into()))
            .unwrap_err()
            .status(),
        409
    );
    v.retarget_draft(Some("codex:s2".into()));
    v.edit_draft("ciao di nuovo".into(), Some("codex:s2".into()))
        .unwrap();
    assert!(events(&log, ev::DRAFT).is_empty());
    let d = v.draft_view().unwrap();
    assert_eq!(
        (d.text.as_str(), d.node_id.as_deref()),
        ("ciao di nuovo", Some("codex:s2"))
    );
    v.discard_draft();
    assert!(v.draft_view().is_none());
}

#[tokio::test]
async fn several_sessions_match_a_status_query() {
    let (v, log) = voice_with(engines(""), &VoiceSettings::default());
    v.on_tree(&tree());
    v.transcript("a che punto siamo con shop web?").await;
    assert_eq!(
        events(&log, ev::CHOOSE),
        vec![json!({"nodeIds": ["claude:s1", "codex:s2"]})]
    );
    let said = v.status_of(Some("codex:s2".into())).await.unwrap();
    assert!(!said.is_empty());
}

#[tokio::test]
async fn approvals_by_voice_are_off() {
    let (v, log) = voice_with(engines(""), &VoiceSettings::default());
    let mut t = tree();
    t["permissions"] = json!([{"id": "pr_1", "nodeId": "claude:s1", "sessionKey": "claude:s1", "harness": "claude",
        "tool": "Bash", "title": "eseguire?", "detail": "npm test", "context": "", "createdAt": "2026-12-10T14:34:35Z",
        "expiresAt": "2026-12-10T14:35:20Z", "state": "open"}]);
    v.on_tree(&t);
    v.select(Some("claude:s1".into()));
    v.transcript("approva").await;
    // No client is even set: a Decide would have logged a failure; only a reply is spoken.
    assert!(wait_for(&log, |l| l.iter().any(|(n, _)| n == ev::SPEAKING)).await);
    assert!(events(&log, ev::SENT).is_empty());
}

// ---- against a daemon ----

/// A fake daemon on a unix socket that records every request.
#[cfg(unix)]
mod fake {
    use super::*;
    use tokio::io::{AsyncReadExt, AsyncWriteExt};

    pub type Seen = Arc<Mutex<Vec<(String, String, String)>>>;

    pub async fn start(sock: &std::path::Path) -> Seen {
        let _ = std::fs::remove_file(sock);
        let l = tokio::net::UnixListener::bind(sock).unwrap();
        let seen: Seen = Arc::default();
        let s = seen.clone();
        tokio::spawn(async move {
            while let Ok((mut c, _)) = l.accept().await {
                let s = s.clone();
                tokio::spawn(async move {
                    let mut buf = Vec::new();
                    let mut chunk = [0u8; 4096];
                    let (head, body) = loop {
                        let n = c.read(&mut chunk).await.unwrap_or(0);
                        if n == 0 {
                            return;
                        }
                        buf.extend_from_slice(&chunk[..n]);
                        if let Some(i) = buf.windows(4).position(|w| w == b"\r\n\r\n") {
                            let head = String::from_utf8_lossy(&buf[..i]).to_string();
                            let len = head
                                .lines()
                                .find_map(|l| {
                                    l.to_ascii_lowercase()
                                        .strip_prefix("content-length:")
                                        .map(|v| v.trim().parse::<usize>().unwrap_or(0))
                                })
                                .unwrap_or(0);
                            while buf.len() < i + 4 + len {
                                let n = c.read(&mut chunk).await.unwrap_or(0);
                                if n == 0 {
                                    break;
                                }
                                buf.extend_from_slice(&chunk[..n]);
                            }
                            break (head, String::from_utf8_lossy(&buf[i + 4..]).to_string());
                        }
                    };
                    let mut first = head.lines().next().unwrap_or("").split(' ');
                    let (method, path) = (
                        first.next().unwrap_or("").to_string(),
                        first.next().unwrap_or("").to_string(),
                    );
                    if body.contains("[slow]") {
                        tokio::time::sleep(Duration::from_millis(300)).await;
                    }
                    let check = body.contains("[check]");
                    s.lock().unwrap().push((method.clone(), path.clone(), body));
                    let (code, out) = match (method.as_str(), path.as_str()) {
                        ("POST", "/desk/v1/nodes/codex:s2/text") => {
                            (200, json!({"status": "sent"}))
                        }
                        ("POST", "/desk/v1/nodes/claude:s1/text") if check => (
                            200,
                            json!({"status": "fallback", "fallback": "check", "reason": "not confirmed"}),
                        ),
                        ("POST", "/desk/v1/nodes/claude:s1/text") => (
                            200,
                            json!({"status": "fallback", "fallback": "clipboard", "reason": "copy"}),
                        ),
                        ("GET", "/desk/v1/nodes/claude:s1/answer") => (
                            200,
                            json!({"nodeId": "claude:s1",
                            "text": "## Fatto\n\nIl login ora funziona.", "plain": "Fatto\nIl login ora funziona.",
                            "complete": true, "source": "hook", "at": "2026-12-10T14:35:40Z"}),
                        ),
                        _ => (404, json!({"error": "unknown node"})),
                    };
                    let body = out.to_string();
                    let resp = format!(
                        "HTTP/1.1 {code} X\r\nContent-Type: application/json\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
                        body.len()
                    );
                    let _ = c.write_all(resp.as_bytes()).await;
                });
            }
        });
        seen
    }
}

#[cfg(unix)]
#[tokio::test]
async fn a_confirmed_draft_reaches_its_recipient_once() {
    let sock = std::env::temp_dir().join(format!("voice-fake-{}.sock", std::process::id()));
    let seen = fake::start(&sock).await;
    let (v, log) = voice_with(
        engines("aggiungi il test del logout"),
        &VoiceSettings::default(),
    );
    v.set_client(Some(DeskClient::new(Endpoint::Unix(sock.clone()))));
    v.on_tree(&tree());

    // Dictated for the Codex session; then the user selects the other one.
    v.select(Some("codex:s2".into()));
    v.ptt(true).await;
    release(&v).await;
    v.select(Some("claude:s1".into()));
    let r = v.send_draft().await.unwrap();
    assert_eq!(r["status"], "sent");
    let posts: Vec<_> = seen
        .lock()
        .unwrap()
        .iter()
        .filter(|(m, _, _)| m == "POST")
        .cloned()
        .collect();
    assert_eq!(posts.len(), 1, "{posts:?}");
    assert_eq!(posts[0].1, "/desk/v1/nodes/codex:s2/text");
    let body: Value = serde_json::from_str(&posts[0].2).unwrap();
    assert_eq!(
        body,
        json!({"text": "Aggiungi il test del logout", "submit": true})
    );
    assert_eq!(events(&log, ev::DRAFT).last().unwrap(), &Value::Null);
    assert!(v.draft_view().is_none());
    // Nothing left to send: no second request.
    assert_eq!(v.send_draft().await.unwrap_err().status(), 409);
    assert_eq!(
        seen.lock()
            .unwrap()
            .iter()
            .filter(|(m, _, _)| m == "POST")
            .count(),
        1
    );

    // To the Claude app session the daemon can only offer a copy: the draft stays.
    v.edit_draft("ricontrolla".into(), Some("claude:s1".into()))
        .unwrap();
    let r = v.send_draft().await.unwrap();
    assert_eq!(r["fallback"], "clipboard");
    assert_eq!(v.draft_view().unwrap().text, "ricontrolla");

    // Said "invia": the result comes as voice://sent.
    v.transcript("invia").await;
    let sent = events(&log, ev::SENT);
    assert_eq!(sent[0]["nodeId"], "claude:s1");
    assert_eq!(sent[0]["result"]["status"], "fallback");
    assert!(v.draft_view().is_some());

    // The daemon no longer knows the node: 404, the draft stays without a recipient.
    let mut t = tree();
    t["sessions"][0]["nodes"][0]["id"] = json!("claude:gone");
    v.on_tree(&t);
    v.retarget_draft(Some("claude:gone".into()));
    let e = v.send_draft().await.unwrap_err();
    assert_eq!(e.status(), 404);
    let d = v.draft_view().unwrap();
    assert!(d.needs_target && d.node_id.is_none());
    assert_eq!(events(&log, ev::DRAFT).last().unwrap()["needsTarget"], true);
    let _ = std::fs::remove_file(&sock);
}

#[cfg(unix)]
#[tokio::test(flavor = "multi_thread", worker_threads = 2)]
async fn a_newer_draft_survives_a_send_in_flight() {
    let sock = std::env::temp_dir().join(format!("voice-fake-fl-{}.sock", std::process::id()));
    let _seen = fake::start(&sock).await;
    let (v, log) = voice_with(engines(""), &VoiceSettings::default());
    v.set_client(Some(DeskClient::new(Endpoint::Unix(sock.clone()))));
    v.on_tree(&tree());
    for (node, expect) in [("codex:s2", "sent"), ("claude:s1", "fallback")] {
        v.discard_draft();
        v.edit_draft("[slow] vecchio".into(), Some(node.into()))
            .unwrap();
        let v2 = v.clone();
        let send = tokio::spawn(async move { v2.send_draft().await });
        tokio::time::sleep(Duration::from_millis(100)).await;
        // The user starts a new draft while the first is out.
        v.edit_draft("nuovo".into(), Some(node.into())).unwrap();
        let r = send.await.unwrap().unwrap();
        assert_eq!(r["status"], expect);
        let d = v.draft_view().expect("the newer draft stays");
        assert_eq!(d.text, "nuovo");
        // Nothing told the UI to clear it.
        assert!(
            events(&log, ev::DRAFT).iter().all(|d| !d.is_null()),
            "{node}"
        );
    }
    let _ = std::fs::remove_file(&sock);
}

#[cfg(unix)]
#[tokio::test]
async fn readback_uses_the_final_answer_and_can_be_stopped() {
    let sock = std::env::temp_dir().join(format!("voice-fake-rb-{}.sock", std::process::id()));
    let _seen = fake::start(&sock).await;
    let (v, log) = voice_with(engines(""), &VoiceSettings::default());
    v.set_client(Some(DeskClient::new(Endpoint::Unix(sock.clone()))));
    v.on_tree(&tree());
    assert_eq!(
        v.read_answer("claude:s1").await.unwrap(),
        json!({"preview": false})
    );
    assert!(
        wait_for(&log, |l| l
            .iter()
            .any(|(n, v)| n == ev::READBACK && v["state"] == "end"))
        .await
    );
    assert_eq!(
        events(&log, ev::READBACK),
        vec![
            json!({"nodeId": "claude:s1", "state": "start", "preview": false}),
            json!({"nodeId": "claude:s1", "state": "end", "preview": false})
        ]
    );
    // codex:s2 has no answer endpoint here (404): no answer to read, no preview.
    assert_eq!(
        v.read_answer("codex:s2").await.unwrap(),
        json!({"preview": false})
    );
    assert_eq!(v.read_answer("nope").await.unwrap_err().status(), 404);

    // A long one, stopped.
    let (v, log) = voice_with(
        Engines {
            tts: Box::new(SilentTts {
                chars_per_second: 5.0,
                sample_rate: 8000,
            }),
            ..engines("")
        },
        &VoiceSettings::default(),
    );
    v.set_client(Some(DeskClient::new(Endpoint::Unix(sock.clone()))));
    v.on_tree(&tree());
    v.select(Some("claude:s1".into()));
    v.transcript("leggi l'ultima risposta").await;
    assert!(
        wait_for(&log, |l| l
            .iter()
            .any(|(n, v)| n == ev::READBACK && v["state"] == "start"))
        .await
    );
    v.transcript("stop").await;
    assert!(
        wait_for(&log, |l| l
            .iter()
            .any(|(n, v)| n == ev::READBACK && v["state"] == "stopped"))
        .await
    );
    let _ = std::fs::remove_file(&sock);
}

/// The running `desk-mock`, killed on drop: a failed assert must not leave
/// it holding the port.
struct Mock(std::process::Child, std::path::PathBuf);
impl Drop for Mock {
    fn drop(&mut self) {
        let _ = self.0.kill();
        let _ = self.0.wait();
        let _ = std::fs::remove_file(&self.1);
    }
}

/// Against `agentctl desk-mock` when AGENTCTL names the binary
/// (`npm run sidecar`, or `go build -o agentctl ./cmd/nido/agentctl`).
#[tokio::test]
async fn against_desk_mock() {
    let Ok(bin) = std::env::var("AGENTCTL") else {
        eprintln!("AGENTCTL not set: skipped");
        return;
    };
    let sock = std::env::temp_dir().join(format!("voice-mock-{}.sock", std::process::id()));
    let _ = std::fs::remove_file(&sock);
    let child = std::process::Command::new(bin)
        .args(["desk-mock", "--speed", "8", "--socket"])
        .arg(&sock)
        .args(["--addr", "127.0.0.1:17361"])
        .stdout(std::process::Stdio::null())
        .spawn()
        .expect("start desk-mock");
    let _mock = Mock(child, sock.clone());
    let client = DeskClient::new(Endpoint::Unix(sock.clone()));
    let mut tree = None;
    for _ in 0..50 {
        if let Ok(t) = client.tree().await {
            tree = Some(t);
            break;
        }
        tokio::time::sleep(Duration::from_millis(100)).await;
    }
    let tree = tree.expect("mock up");
    let (v, log) = voice_with(engines("scrivi: ciao dal test"), &VoiceSettings::default());
    v.set_client(Some(client));
    v.on_tree(&tree);
    let find = |harness: &str| {
        tree["sessions"]
            .as_array()
            .unwrap()
            .iter()
            .find(|s| s["harness"] == harness)
            .map(|s| s["nodes"][0]["id"].as_str().unwrap().to_string())
            .unwrap()
    };
    let (codex, claude) = (find("codex"), find("claude"));

    // The mock's Codex session is "started by the deck": direct send.
    v.select(Some(codex.clone()));
    v.ptt(true).await;
    release(&v).await;
    v.select(Some(claude.clone()));
    assert_eq!(v.send_draft().await.unwrap()["status"], "sent");
    assert_eq!(events(&log, ev::DRAFT).last().unwrap(), &Value::Null);
    // The Claude app session takes text through its inbox (1.8)…
    v.ptt(true).await;
    release(&v).await;
    assert_eq!(v.send_draft().await.unwrap()["status"], "sent");
    // …but not a slash command: that one can only be copied.
    v.edit_draft("/compact".into(), Some(claude.clone()))
        .unwrap();
    let r = v.send_draft().await.unwrap();
    assert_eq!(
        (r["status"].as_str(), r["fallback"].as_str()),
        (Some("fallback"), Some("clipboard"))
    );
    assert!(v.draft_view().is_some());
    // The answer endpoint (1.1).
    v.read_answer(&claude).await.unwrap();
    assert!(
        wait_for(&log, |l| l
            .iter()
            .any(|(n, v)| n == ev::READBACK && v["state"] == "end"))
        .await
    );
}

/// B2: "testo copiato" only when the copy really happened.
#[cfg(unix)]
#[tokio::test]
async fn copied_is_said_only_after_a_copy_that_worked() {
    let sock = std::env::temp_dir().join(format!("voice-fake-cp-{}.sock", std::process::id()));
    let _seen = fake::start(&sock).await;
    let copied_phrase = Templates::italian().reply("testo_copiato", &Vars::new());
    let said = |v: &Voice| v.said.lock().unwrap().clone();

    // No copy in the core: the UI copies; the voice says nothing about a copy.
    let (v, _log) = voice_with(engines(""), &VoiceSettings::default());
    v.set_client(Some(DeskClient::new(Endpoint::Unix(sock.clone()))));
    v.on_tree(&tree());
    v.edit_draft("ricontrolla".into(), Some("claude:s1".into()))
        .unwrap();
    let r = v.send_draft().await.unwrap();
    assert_eq!(r["fallback"], "clipboard");
    assert!(!said(&v).contains(&copied_phrase), "{:?}", said(&v));
    assert!(r.get("copied").is_none());

    // The core copies and the copy fails: no "copiato", the failure is said, the draft stays.
    let (v, _log) = voice_with(engines(""), &VoiceSettings::default());
    v.set_client(Some(DeskClient::new(Endpoint::Unix(sock.clone()))));
    v.set_copy(Arc::new(|_| Err("clipboard refused".into())));
    v.on_tree(&tree());
    v.edit_draft("ricontrolla".into(), Some("claude:s1".into()))
        .unwrap();
    let r = v.send_draft().await.unwrap();
    assert_eq!(
        (r["copied"].as_bool(), r["copyError"].as_str()),
        (Some(false), Some("clipboard refused"))
    );
    assert!(!said(&v).contains(&copied_phrase));
    assert!(said(&v).contains(&Templates::italian().reply("copia_fallita", &Vars::new())));
    assert_eq!(v.draft_view().unwrap().text, "ricontrolla");

    // Written but not confirmed: nothing is copied, the draft stays.
    let (v, _log) = voice_with(engines(""), &VoiceSettings::default());
    v.set_client(Some(DeskClient::new(Endpoint::Unix(sock.clone()))));
    v.set_copy(Arc::new(|_| panic!("must not copy")));
    v.on_tree(&tree());
    v.edit_draft("[check] ricontrolla".into(), Some("claude:s1".into()))
        .unwrap();
    let r = v.send_draft().await.unwrap();
    assert_eq!(r["fallback"], "check");
    assert!(said(&v).contains(&Templates::italian().reply("invio_da_controllare", &Vars::new())));
    assert_eq!(v.draft_view().unwrap().text, "[check] ricontrolla");

    // The core copies and it works: the exact text is copied, then "copiato" is said.
    let (v, log) = voice_with(engines(""), &VoiceSettings::default());
    v.set_client(Some(DeskClient::new(Endpoint::Unix(sock.clone()))));
    let got: Arc<Mutex<Vec<String>>> = Arc::default();
    let g = got.clone();
    v.set_copy(Arc::new(move |t| {
        g.lock().unwrap().push(t.to_string());
        Ok(())
    }));
    v.on_tree(&tree());
    v.select(Some("claude:s1".into()));
    v.edit_draft("ricontrolla".into(), Some("claude:s1".into()))
        .unwrap();
    v.transcript("invia").await; // by voice: the result comes as voice://sent
    let sent = events(&log, ev::SENT);
    assert_eq!(sent[0]["result"]["copied"], true);
    assert_eq!(*got.lock().unwrap(), vec!["ricontrolla".to_string()]);
    assert!(said(&v).contains(&copied_phrase));
    assert!(v.draft_view().is_some());
    let _ = std::fs::remove_file(&sock);
}

/// No "speaking" (nor "Sto parlando / Zitto" in the UI) when nothing can be heard.
#[tokio::test]
async fn nothing_is_said_to_speak_without_a_ready_voice() {
    for state in [EngineState::Missing, EngineState::Off] {
        let (v, log) = voice_with(Engines::silent(state), &VoiceSettings::default());
        v.on_tree(&tree());
        let said = v.status_of(Some("codex:s2".into())).await.unwrap();
        assert!(!said.is_empty(), "the status text still comes back");
        v.select(Some("claude:s1".into()));
        v.transcript("leggi l'ultima risposta").await;
        tokio::time::sleep(Duration::from_millis(600)).await;
        assert!(
            events(&log, ev::SPEAKING).is_empty(),
            "{state:?}: {:?}",
            events(&log, ev::SPEAKING)
        );
        assert!(events(&log, ev::READBACK).is_empty(), "{state:?}");
    }
    // A ready voice still says it.
    let (v, log) = voice_with(engines(""), &VoiceSettings::default());
    v.on_tree(&tree());
    v.status_of(Some("codex:s2".into())).await.unwrap();
    assert!(wait_for(&log, |l| l.iter().any(|(n, _)| n == ev::SPEAKING)).await);
}

/// The summary is read only when asked: the text goes out as a project
/// sentence, with the voice off nothing is said, and a bad text is refused.
#[tokio::test]
async fn a_text_is_read_only_on_request() {
    let (v, log) = voice_with(engines(""), &VoiceSettings::default());
    assert!(events(&log, ev::SPEAKING).is_empty(), "nothing before the request");
    assert_eq!(v.read_text("   ").unwrap_err().status(), 400);
    assert_eq!(v.read_text(&"a".repeat(4001)).unwrap_err().status(), 400);
    v.read_text("Lavori finiti: shop-web. Permessi chiesti: 2.").unwrap();
    assert!(
        wait_for(&log, |l| l
            .iter()
            .any(|(n, v)| n == ev::SPEAKING && v["nodeId"].is_null() && v["state"] == "start"))
        .await
    );
    // Not a readback of an agent's answer.
    assert!(events(&log, ev::READBACK).is_empty());
    assert_eq!(
        v.said.lock().unwrap().last().map(String::as_str),
        Some("Lavori finiti: shop-web. Permessi chiesti: 2.")
    );
    // Stopped by the same stop as the rest.
    v.stop();

    // Without a ready voice nothing is said.
    let (v, log) = voice_with(Engines::silent(EngineState::Missing), &VoiceSettings::default());
    v.read_text("Non è successo niente.").unwrap();
    tokio::time::sleep(Duration::from_millis(600)).await;
    assert!(events(&log, ev::SPEAKING).is_empty());
}

/// Short commands stay commands; dictated text never approves anything.
#[tokio::test]
async fn short_commands_are_not_dictation() {
    let (v, log) = voice_with(engines(""), &VoiceSettings::default());
    let mut t = tree();
    t["permissions"] = json!([{"id": "pr_1", "nodeId": "claude:s1", "sessionKey": "claude:s1", "harness": "claude",
        "tool": "Bash", "title": "eseguire?", "detail": "npm test", "context": "", "createdAt": "2026-12-10T14:34:35Z",
        "expiresAt": "2026-12-10T14:35:20Z", "state": "open"}]);
    v.on_tree(&t);
    v.select(Some("claude:s1".into()));
    for said in [
        "approva",
        "Nega.",
        "approva tutto",
        "stop",
        "a che punto siamo?",
    ] {
        v.transcript(said).await;
        assert!(events(&log, ev::DRAFT).is_empty(), "{said} became a draft");
        assert!(v.draft_view().is_none(), "{said}");
    }
    // A sentence that only starts like a command is text: a draft, not an approval.
    v.transcript("approva e poi lancia i test").await;
    let d = v.draft_view().expect("a draft");
    assert_eq!(d.node_id.as_deref(), Some("claude:s1"));
    assert!(d.text.to_lowercase().contains("lancia i test"));
    assert!(
        events(&log, ev::SENT).is_empty(),
        "nothing is sent without an explicit send"
    );
}

/// With a subagent selected (shortcut or voice_select), dictated text is for
/// the main agent of its session: shown, said and sent there.
#[cfg(unix)]
#[tokio::test]
async fn dictation_for_a_subagent_goes_to_its_main_agent() {
    let sock = std::env::temp_dir().join(format!("voice-fake-sub-{}.sock", std::process::id()));
    let seen = fake::start(&sock).await;
    let mut t = tree();
    t["sessions"][1]["nodes"].as_array_mut().unwrap().push(json!({
        "id": "codex:s2/w1", "depth": 1, "role": "coder", "agentType": "worker", "title": "scrive i test",
        "state": "working"}));
    let (v, log) = voice_with(
        engines("scrivi: aggiungi il test del logout"),
        &VoiceSettings::default(),
    );
    v.set_client(Some(DeskClient::new(Endpoint::Unix(sock.clone()))));
    v.on_tree(&t);
    v.select(Some("codex:s2/w1".into()));
    v.ptt(true).await;
    release(&v).await;
    let d = events(&log, ev::DRAFT);
    assert_eq!(d[0]["nodeId"], "codex:s2");
    assert_eq!(d[0]["target"], "shop-web · checkout (Codex)");
    assert_eq!(d[0]["needsTarget"], false);
    // A draft started or moved from the UI on the subagent goes to the root
    // too, and the UI is told (the only echo of a UI change): it shows the root.
    v.discard_draft();
    let before = events(&log, ev::DRAFT).len();
    v.edit_draft("ciao".into(), Some("codex:s2/w1".into()))
        .unwrap();
    assert_eq!(v.draft_view().unwrap().node_id.as_deref(), Some("codex:s2"));
    let d = events(&log, ev::DRAFT);
    assert_eq!(d.len(), before + 1);
    assert_eq!(
        d.last().unwrap(),
        &json!({"text": "ciao", "nodeId": "codex:s2", "target": "shop-web · checkout (Codex)", "needsTarget": false})
    );
    // Typing on the root: no echo.
    v.edit_draft("ciao!".into(), Some("codex:s2".into()))
        .unwrap();
    assert_eq!(events(&log, ev::DRAFT).len(), before + 1);
    // Typing again with the subagent's id: same draft, echoed so the UI catches up.
    v.edit_draft("ciao!!".into(), Some("codex:s2/w1".into()))
        .unwrap();
    assert_eq!(events(&log, ev::DRAFT).len(), before + 2);
    v.retarget_draft(Some("codex:s2/w1".into()));
    assert_eq!(v.draft_view().unwrap().node_id.as_deref(), Some("codex:s2"));
    assert_eq!(
        events(&log, ev::DRAFT).last().unwrap()["nodeId"],
        "codex:s2"
    );
    assert_eq!(events(&log, ev::DRAFT).len(), before + 3);
    v.retarget_draft(Some("codex:s2".into()));
    assert_eq!(events(&log, ev::DRAFT).len(), before + 3);
    assert_eq!(v.send_draft().await.unwrap()["status"], "sent");
    let posts: Vec<_> = seen
        .lock()
        .unwrap()
        .iter()
        .filter(|(m, _, _)| m == "POST")
        .map(|(_, p, _)| p.clone())
        .collect();
    assert_eq!(posts, vec!["/desk/v1/nodes/codex:s2/text".to_string()]);
    let _ = std::fs::remove_file(&sock);
}
