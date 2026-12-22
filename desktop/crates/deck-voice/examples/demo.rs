//! Listens to a `/desk/v1` daemon (normally `agentctl desk-mock`). Lines
//! typed on stdin act as voice transcripts: "a che punto siamo?", "leggi
//! l'ultima risposta", dictated text (a draft) and "invia", "stop",
//! "silenzio per un minuto", "ripeti"… With Piper it speaks; without, it
//! prints each sentence with its timing. Automatic announcements are off
//! unless `--annunci`; voice approvals are off unless `--approvazioni`.
//! `:sel <nodeId>` selects a node (otherwise: the latest `needs_you`).
//!
//!   cargo run --example demo
//!   cargo run --example demo -- --annunci
//!   cargo run --example demo -- --url http://127.0.0.1:7351
//!   cargo run --example demo -- --socket /path/to/daemon.sock
//!   cargo run --features playback --example demo -- --piper piper --voice it_IT-paola-medium.onnx

use deck_voice::audio::{AudioSink, TimedSink};
use deck_voice::commands;
use deck_voice::queue::{Announcer, Priority, QueueConfig};
use deck_voice::readout::NodeView;
use deck_voice::router::{Action, Context, Router, RouterConfig};
use deck_voice::service::{Input, SpeakingState, VoiceEvent, VoiceHandle, VoiceService};
use deck_voice::sse::{self, DeskEvent};
use deck_voice::templates::Templates;
use deck_voice::tts::{find_program, PiperConfig, PiperTts, SilentTts, TtsEngine};
use deck_voice::types::{Answer, JournalKind, PermissionRequest};
use std::collections::HashMap;
use std::io::{BufRead, Read, Write};
use std::path::PathBuf;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

#[derive(Clone)]
enum Target {
    Tcp(String),
    #[cfg(unix)]
    Unix(PathBuf),
}

struct Args {
    target: Target,
    piper: Option<PathBuf>,
    voice: Option<PathBuf>,
    templates: Option<PathBuf>,
    announce_started: bool,
    announce: bool,
    approvals: bool,
}

fn args() -> Args {
    let mut a = Args {
        target: Target::Tcp("127.0.0.1:7351".into()),
        piper: None,
        voice: None,
        templates: None,
        announce_started: false,
        announce: false,
        approvals: false,
    };
    let mut it = std::env::args().skip(1);
    while let Some(arg) = it.next() {
        match arg.as_str() {
            "--url" => {
                let u = it.next().expect("--url needs a value");
                a.target = Target::Tcp(u.trim_start_matches("http://").trim_end_matches('/').to_string());
            }
            #[cfg(unix)]
            "--socket" => a.target = Target::Unix(it.next().expect("--socket needs a path").into()),
            "--piper" => a.piper = it.next().map(PathBuf::from),
            "--voice" => a.voice = it.next().map(PathBuf::from),
            "--templates" => a.templates = it.next().map(PathBuf::from),
            "--subagent-started" => a.announce_started = true,
            "--annunci" => a.announce = true,
            "--approvazioni" => a.approvals = true,
            "-h" | "--help" => {
                println!("demo [--url host:port | --socket path] [--piper bin --voice model.onnx] [--templates it.toml] [--annunci] [--subagent-started] [--approvazioni]");
                std::process::exit(0);
            }
            other => {
                eprintln!("argomento sconosciuto: {other}");
                std::process::exit(2);
            }
        }
    }
    if a.voice.is_none() {
        a.voice = std::env::var_os("DECK_VOICE_PIPER_MODEL").map(PathBuf::from);
    }
    a
}

trait Conn: Read + Write + Send {}
impl<T: Read + Write + Send> Conn for T {}

fn connect(t: &Target) -> std::io::Result<Box<dyn Conn>> {
    match t {
        Target::Tcp(addr) => {
            let s = std::net::TcpStream::connect(addr)?;
            s.set_read_timeout(Some(Duration::from_secs(40)))?; // the daemon pings every 15 s
            Ok(Box::new(s))
        }
        #[cfg(unix)]
        Target::Unix(p) => {
            let s = std::os::unix::net::UnixStream::connect(p)?;
            s.set_read_timeout(Some(Duration::from_secs(40)))?;
            Ok(Box::new(s))
        }
    }
}

/// HTTP/1.0 keeps the body unchunked and closes the connection at the end.
fn request(t: &Target, method: &str, path: &str, body: Option<&str>) -> std::io::Result<(u16, String)> {
    let mut c = connect(t)?;
    let body = body.unwrap_or("");
    write!(
        c,
        "{method} {path} HTTP/1.0\r\nHost: localhost\r\nContent-Type: application/json\r\nContent-Length: {}\r\n\r\n{body}",
        body.len()
    )?;
    let mut resp = String::new();
    c.read_to_string(&mut resp)?;
    let status = resp.split_whitespace().nth(1).and_then(|s| s.parse().ok()).unwrap_or(0);
    let body = resp.split_once("\r\n\r\n").map(|(_, b)| b.to_string()).unwrap_or_default();
    Ok((status, body))
}

#[derive(Default)]
struct Shared {
    permissions: Vec<PermissionRequest>,
    nodes: Vec<NodeView>,
    /// The node of the latest needs_you: stands in for the deck's selection.
    selected: Option<String>,
    /// When each journal seq arrived, for the latency.
    arrived: HashMap<i64, Instant>,
}

fn main() {
    let args = args();
    let t0 = Instant::now();
    let ts = move || format!("[{:>7.2}s]", t0.elapsed().as_secs_f64());

    let templates = match &args.templates {
        Some(p) => {
            Templates::italian_with_overrides(&std::fs::read_to_string(p).expect("templates file")).expect("templates")
        }
        None => Templates::italian(),
    };

    // Piper if we have it, otherwise silence of the right length.
    let mut speaking_for_real = false;
    let tts: Box<dyn TtsEngine> = match (&args.piper, &args.voice) {
        (piper, Some(voice)) => {
            let binary = piper.clone().or_else(|| find_program("piper")).unwrap_or_else(|| PathBuf::from("piper"));
            match PiperTts::new(PiperConfig { binary, model: voice.clone(), ..PiperConfig::default() })
                .and_then(|p| p.synth("Pronto.").map(|_| p))
            {
                Ok(p) => {
                    println!("{} voce: {}", ts(), p.name());
                    speaking_for_real = true;
                    Box::new(p)
                }
                Err(e) => {
                    println!("{} Piper non disponibile ({e}): stampo le frasi", ts());
                    Box::new(SilentTts::default())
                }
            }
        }
        _ => {
            println!("{} nessuna voce Piper (--voice): stampo le frasi con i tempi", ts());
            Box::new(SilentTts::default())
        }
    };
    let sink: Box<dyn AudioSink> = make_sink(speaking_for_real, &ts);

    let mut cfg = QueueConfig { auto_announce: args.announce, ..QueueConfig::default() };
    if !args.announce {
        println!("{} annunci automatici spenti (--annunci per attivarli)", ts());
    }
    if args.announce_started {
        cfg.announce.push(JournalKind::SubagentStarted);
    }
    let shared = Arc::new(Mutex::new(Shared::default()));
    let sh = shared.clone();
    let ts2 = ts;
    let service = VoiceService::start(Announcer::new(cfg, templates.clone()), tts, sink, move |ev| match ev {
        VoiceEvent::Said(a) => {
            let s = sh.lock().unwrap();
            let lat = a
                .seqs
                .iter()
                .filter(|_| a.priority != Priority::Reply)
                .filter_map(|q| s.arrived.get(q))
                .min()
                .map(|t| format!(" (dopo {} ms)", t.elapsed().as_millis()))
                .unwrap_or_default();
            println!("{} >> \"{}\"{lat}", ts2(), a.text);
        }
        VoiceEvent::Speaking(s) => {
            let st = if s.state == SpeakingState::Start { "start" } else { "end  " };
            println!("{}    voice://speaking {st} {}", ts2(), s.node_id);
        }
        VoiceEvent::Done { interrupted: true, .. } => println!("{}    (interrotto)", ts2()),
        VoiceEvent::Done { .. } => {}
        VoiceEvent::Error(e) => println!("{} !! {e}", ts2()),
    });
    let voice = service.handle();

    // Typed lines = voice transcripts.
    {
        let (voice, shared, target, templates) =
            (voice.clone(), shared.clone(), args.target.clone(), templates.clone());
        std::thread::spawn(move || {
            let mut router = Router::with_config(templates, RouterConfig { voice_approvals: args.approvals });
            for line in std::io::stdin().lock().lines() {
                let Ok(line) = line else { break };
                handle_transcript(&line, &mut router, &voice, &shared, &target, &ts);
            }
        });
    }

    println!("{} scrivi un comando (a che punto siamo, leggi l'ultima risposta, stop, testo da dettare e poi invia, annulla, silenzio, ripeti, primo piano, :sel <nodeId>)", ts());
    let mut backoff = Duration::from_secs(1);
    let mut last_id: Option<String> = None;
    loop {
        match listen(&args.target, &mut last_id, &voice, &shared, &ts) {
            Ok(()) => println!("{} connessione chiusa", ts()),
            Err(e) => println!("{} daemon non raggiungibile: {e}", ts()),
        }
        std::thread::sleep(backoff);
        backoff = (backoff * 2).min(Duration::from_secs(10));
    }
}

#[cfg(feature = "playback")]
fn make_sink(real: bool, ts: &dyn Fn() -> String) -> Box<dyn AudioSink> {
    if real {
        match deck_voice::audio::RodioSink::new() {
            Ok(s) => return Box::new(s),
            Err(e) => println!("{} nessuna uscita audio ({e}): solo tempi", ts()),
        }
    }
    Box::new(TimedSink::default())
}

#[cfg(not(feature = "playback"))]
fn make_sink(real: bool, ts: &dyn Fn() -> String) -> Box<dyn AudioSink> {
    if real {
        println!("{} compilato senza la feature playback: sintetizzo ma non riproduco", ts());
    }
    Box::new(TimedSink::default())
}

fn listen(
    target: &Target,
    last_id: &mut Option<String>,
    voice: &VoiceHandle,
    shared: &Arc<Mutex<Shared>>,
    ts: &dyn Fn() -> String,
) -> std::io::Result<()> {
    let mut c = connect(target)?;
    let resume = last_id.as_ref().map(|id| format!("Last-Event-ID: {id}\r\n")).unwrap_or_default();
    write!(c, "GET /desk/v1/events HTTP/1.0\r\nHost: localhost\r\nAccept: text/event-stream\r\n{resume}\r\n")?;
    println!("{} collegato", ts());
    let mut parser = sse::Parser::new();
    let mut in_body = false;
    let mut head = Vec::new();
    let mut buf = [0u8; 8192];
    loop {
        let n = c.read(&mut buf)?;
        if n == 0 {
            return Ok(());
        }
        let mut chunk = &buf[..n];
        if !in_body {
            head.extend_from_slice(chunk);
            let Some(i) = head.windows(4).position(|w| w == b"\r\n\r\n") else { continue };
            let status = String::from_utf8_lossy(&head[..i]).lines().next().unwrap_or("").to_string();
            if !status.contains(" 200") {
                return Err(std::io::Error::other(status));
            }
            in_body = true;
            let rest = head.split_off(i + 4);
            chunk = &[];
            for m in parser.push(&rest) {
                dispatch(&m, voice, shared, ts);
            }
        }
        for m in parser.push(chunk) {
            dispatch(&m, voice, shared, ts);
        }
        if parser.last_id.is_some() {
            last_id.clone_from(&parser.last_id);
        }
    }
}

fn dispatch(m: &sse::Message, voice: &VoiceHandle, shared: &Arc<Mutex<Shared>>, ts: &dyn Fn() -> String) {
    match sse::decode(m) {
        Ok(DeskEvent::Tree { permissions, nodes }) => {
            let mut s = shared.lock().unwrap();
            s.permissions = permissions;
            s.nodes = nodes;
        }
        Ok(DeskEvent::Journal(e)) => {
            {
                let mut s = shared.lock().unwrap();
                s.arrived.insert(e.seq, Instant::now());
                if e.kind == JournalKind::NeedsYou {
                    s.selected = Some(e.node_id.clone());
                }
            }
            let extra =
                [e.reason.as_deref(), e.request_id.as_deref()].into_iter().flatten().collect::<Vec<_>>().join(" ");
            println!("{} journal #{} {} {} {extra}", ts(), e.seq, e.kind.as_str(), e.node_id);
            voice.journal(e);
        }
        Ok(DeskEvent::Permission(p)) => {
            println!("{} permission {} {:?}", ts(), p.id, p.state);
            voice.permission(p);
        }
        Ok(DeskEvent::Other(_)) => {}
        Err(e) => println!("{} !! evento {} non conforme al contratto: {e}", ts(), m.event),
    }
}

fn handle_transcript(
    line: &str,
    router: &mut Router,
    voice: &VoiceHandle,
    shared: &Arc<Mutex<Shared>>,
    target: &Target,
    ts: &dyn Fn() -> String,
) {
    if let Some(id) = line.trim().strip_prefix(":sel") {
        let id = id.trim();
        shared.lock().unwrap().selected = (!id.is_empty()).then(|| id.to_string());
        println!("{} selezionato: {id:?}", ts());
        return;
    }
    let Some(cmd) = commands::parse(line) else {
        println!("{} (niente da fare con {line:?})", ts());
        return;
    };
    println!("{} comando: {cmd:?}", ts());
    let (perms, nodes, selected) = {
        let s = shared.lock().unwrap();
        (s.permissions.clone(), s.nodes.clone(), s.selected.clone())
    };
    let ctx = Context { selected_node: selected.as_deref(), nodes: &nodes, permissions: &perms };
    for action in router.route(cmd, &ctx, Instant::now()) {
        match action {
            Action::Decide { request_id, decision, .. } => {
                let body = serde_json::to_string(&decision).unwrap();
                match request(target, "POST", &format!("/desk/v1/permissions/{request_id}"), Some(&body)) {
                    Ok((code, _)) => println!("{} POST permissions/{request_id} {body} -> {code}", ts()),
                    Err(e) => println!("{} !! {e}", ts()),
                }
            }
            Action::Focus { node_id } => {
                match request(target, "POST", &format!("/desk/v1/nodes/{node_id}/focus-target"), None) {
                    Ok((code, body)) => println!("{} focus {node_id} -> {code} {body}", ts()),
                    Err(e) => println!("{} !! {e}", ts()),
                }
            }
            Action::SendText { node_id, text } => {
                let body = serde_json::json!({ "text": text, "submit": true }).to_string();
                match request(target, "POST", &format!("/desk/v1/nodes/{node_id}/text"), Some(&body)) {
                    Ok((code, body)) => {
                        let how = if body.contains("\"fallback\"") {
                            "copia negli appunti (ripiego dichiarato: NON è una consegna)"
                        } else {
                            "inviato dal daemon"
                        };
                        println!("{} testo a {node_id} -> {code} {how}: {}", ts(), body.trim());
                    }
                    Err(e) => println!("{} !! {e}", ts()),
                }
            }
            Action::Mute(d) => {
                voice.send(Input::Mute(d));
            }
            Action::Unmute => {
                voice.send(Input::Unmute);
            }
            Action::Repeat => {
                voice.send(Input::Repeat);
            }
            Action::Say(text) => {
                voice.reply(text);
            }
            Action::Draft(d) => {
                let to = d.node_id.as_deref().unwrap_or("(nessun destinatario)");
                println!(
                    "{} BOZZA per {to}: {:?}  (di' \"invia\" per mandarla, \"annulla\" per scartarla)",
                    ts(),
                    d.text
                );
            }
            Action::DraftDiscarded => println!("{} bozza scartata", ts()),
            Action::Status { text, node_ids } => {
                voice.send(Input::Reply { text, node_id: node_ids.into_iter().next() });
            }
            Action::ChooseSession { node_ids } => println!("{} scegli tra: {}", ts(), node_ids.join(", ")),
            Action::ReadAnswer { node_id } => {
                // GET …/answer (contract 1.1); without it, the tree's preview.
                let answer = match request(target, "GET", &format!("/desk/v1/nodes/{node_id}/answer"), None) {
                    Ok((200, body)) => serde_json::from_str::<Answer>(&body).ok(),
                    Ok((code, _)) => {
                        println!("{} answer {node_id} -> {code}: leggo l'anteprima", ts());
                        None
                    }
                    Err(e) => {
                        println!("{} !! {e}", ts());
                        None
                    }
                };
                if let Action::Readback { node_id, text, preview } = router.readback(&ctx, &node_id, answer.as_ref()) {
                    println!("{} lettura di {node_id}{}", ts(), if preview { " (solo anteprima)" } else { "" });
                    voice.send(Input::Readback { text, node_id });
                }
            }
            Action::Readback { node_id, text, preview } => {
                println!("{} lettura di {node_id}{}", ts(), if preview { " (solo anteprima)" } else { "" });
                voice.send(Input::Readback { text, node_id });
            }
            Action::StopSpeaking => {
                voice.send(Input::Skip);
            }
        }
    }
}
