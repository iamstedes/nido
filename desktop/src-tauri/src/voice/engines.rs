//! The voice engines the app runs with, chosen from the build's features and
//! the settings: Piper and the speakers (`voice-playback`), the microphone
//! (`voice-capture`) and whisper.cpp (`whisper-cli`, or in-process with
//! `voice-whisper-rs`). Whatever is missing is replaced by a silent engine,
//! so events and commands work the same, and `voice://status` says which.

use std::path::PathBuf;

use deck_voice::audio::{AudioSink, Pcm, TimedSink};
use deck_voice::stt::SttEngine;
use deck_voice::tts::{SilentTts, TtsEngine};
use serde::Serialize;

/// `voice://status` `tts` / `stt`.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum EngineState {
    /// Works.
    Ready,
    /// Built in, but its model, program or device is missing.
    Missing,
    /// Not in this build (feature off).
    Off,
}

/// Push-to-talk recording: `start` when the key goes down, `stop` when it
/// comes up.
pub trait Recorder: Send {
    fn start(&mut self) -> Result<(), String>;
    fn stop(&mut self) -> Result<Pcm, String>;
}

/// Where the engines' files are (Settings; "" for none).
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct EngineConfig {
    /// Piper voice (`.onnx`, with its `.onnx.json` next to it).
    pub piper_model: String,
    /// The piper program; "" looks for `piper` next to the app and in PATH.
    pub piper_program: String,
    /// whisper.cpp model (`ggml-small.bin`…).
    pub whisper_model: String,
    /// The whisper-cli program; "" looks for `whisper-cli`.
    pub whisper_program: String,
    /// Model size downloaded when `whisper_model` is "": "base", "small",
    /// "medium"; "" picks one for this machine.
    pub whisper_size: String,
    /// SHA-256 to pin the downloaded model to, when the app has none built in.
    pub whisper_sha256: String,
    /// Where downloaded models go (the app's data folder); None: no download.
    pub models_dir: Option<PathBuf>,
}

pub struct Engines {
    pub tts: Box<dyn TtsEngine>,
    pub sink: Box<dyn AudioSink>,
    pub tts_state: EngineState,
    pub stt: Option<Box<dyn SttEngine>>,
    pub recorder: Option<Box<dyn Recorder>>,
    pub stt_state: EngineState,
    /// Why `stt` is not ready, for `voice://status` (`sttError`).
    pub stt_error: Option<String>,
}

impl Engines {
    /// Silent output, no microphone: what tests and a build without audio use.
    pub fn silent(state: EngineState) -> Engines {
        Engines {
            tts: Box::new(SilentTts::default()),
            sink: Box::new(TimedSink::default()),
            tts_state: state,
            stt: None,
            recorder: None,
            stt_state: state,
            stt_error: None,
        }
    }

    pub fn build(cfg: &EngineConfig) -> Engines {
        let (tts, sink, tts_state) = output(cfg);
        let (stt, recorder, stt_state, stt_error) = input(cfg);
        log::info!("voice: tts {tts_state:?}, stt {stt_state:?} {stt_error:?}");
        Engines {
            tts,
            sink,
            tts_state,
            stt,
            recorder,
            stt_state,
            stt_error,
        }
    }
}

/// The whisper model to use: the one named in the settings, else the one in
/// `models_dir`, downloaded on first use when a `fetcher` is given. The
/// download is accepted only with a pinned SHA-256 (built in, or
/// `whisper_sha256`), checked before the file is kept; a file already there
/// is checked again. Audio never leaves the computer: only the model is
/// fetched, once.
pub fn whisper_model_path(
    cfg: &EngineConfig,
    fetcher: Option<&dyn deck_voice::assets::Fetcher>,
) -> Result<PathBuf, String> {
    use deck_voice::assets::{self, HashPolicy};
    let named = cfg.whisper_model.trim();
    if !named.is_empty() {
        let p = PathBuf::from(named);
        return if p.is_file() {
            Ok(p)
        } else {
            Err(format!("modello whisper non trovato: {named}"))
        };
    }
    let dir = cfg
        .models_dir
        .as_ref()
        .ok_or("nessun modello whisper: indica il file nelle impostazioni")?;
    let size = match cfg.whisper_size.trim() {
        "" => default_size(deck_voice::stt::ModelSize::for_this_machine().as_str()),
        s @ ("base" | "small" | "medium" | "base-q5_1" | "small-q5_1") => s.to_string(),
        other => return Err(format!("dimensione del modello whisper sconosciuta: {other}")),
    };
    let mut asset = assets::whisper_model(&size);
    let pin = cfg.whisper_sha256.trim().to_lowercase();
    if !pin.is_empty() {
        if pin.len() != 64 || !pin.chars().all(|c| c.is_ascii_hexdigit()) {
            return Err("whisperSha256 non è uno SHA-256 (64 cifre esadecimali)".into());
        }
        asset.sha256 = Some(pin);
    }
    let path = dir.join(&asset.file_name);
    let msg = |e: deck_voice::VoiceError| match e {
        deck_voice::VoiceError::Unpinned { .. } => format!(
            "ggml-{size}.bin: manca lo SHA-256 da verificare, quindi non lo scarico (impostazione whisperSha256)"
        ),
        deck_voice::VoiceError::Checksum { .. } => {
            format!("ggml-{size}.bin: lo SHA-256 non corrisponde, file scartato")
        }
        other => format!("ggml-{size}.bin: {other}"),
    };
    match fetcher {
        Some(f) => assets::ensure(&asset, dir, f, HashPolicy::RequirePinned).map_err(msg),
        None => match assets::verify(&asset, dir, HashPolicy::RequirePinned).map_err(msg)? {
            true => Ok(path),
            false => Err(format!(
                "ggml-{size}.bin non c'è in {} e questa build non scarica (feature voice-download)",
                dir.display()
            )),
        },
    }
}

/// The model picked when the settings name none: the quantized copy of
/// `size` (about a third of the memory) once its SHA-256 is pinned in the
/// code, else `size` itself.
fn default_size(size: &str) -> String {
    let quantized = format!("{size}-q5_1");
    if deck_voice::assets::whisper_sha256(&quantized).is_some() {
        quantized
    } else {
        size.to_string()
    }
}

#[allow(dead_code)] // unused without the audio features
fn program(configured: &str, name: &str) -> Option<PathBuf> {
    if configured.trim().is_empty() {
        deck_voice::tts::find_program(name)
    } else {
        Some(PathBuf::from(configured.trim()))
    }
}

type Output = (Box<dyn TtsEngine>, Box<dyn AudioSink>, EngineState);

fn silent_output(state: EngineState) -> Output {
    (
        Box::new(SilentTts::default()),
        Box::new(TimedSink::default()),
        state,
    )
}

/// Reading aloud is off: no local voice the owner accepts yet. The UI has the
/// same switch (`lib/voice/features.ts`). `Off` also keeps spoken replies and
/// "Sto parlando" quiet; dictation is not affected.
#[cfg(feature = "voice-playback")]
const READING: bool = false;

#[cfg(feature = "voice-playback")]
fn output(cfg: &EngineConfig) -> Output {
    if !READING {
        return silent_output(EngineState::Off);
    }
    use deck_voice::audio::RodioSink;
    use deck_voice::tts::{PiperConfig, PiperTts};
    if cfg.piper_model.trim().is_empty() {
        return silent_output(EngineState::Missing);
    }
    let Some(binary) = program(&cfg.piper_program, "piper") else {
        log::warn!("voice: piper not found");
        return silent_output(EngineState::Missing);
    };
    let piper = PiperTts::new(PiperConfig {
        binary,
        model: cfg.piper_model.trim().into(),
        ..PiperConfig::default()
    });
    match (piper, RodioSink::new()) {
        (Ok(t), Ok(s)) => (Box::new(t), Box::new(s), EngineState::Ready),
        (t, s) => {
            if let Err(e) = t {
                log::warn!("voice: piper: {e}");
            }
            if let Err(e) = s {
                log::warn!("voice: audio output: {e}");
            }
            silent_output(EngineState::Missing)
        }
    }
}

#[cfg(not(feature = "voice-playback"))]
fn output(_cfg: &EngineConfig) -> Output {
    silent_output(EngineState::Off)
}

type Input = (
    Option<Box<dyn SttEngine>>,
    Option<Box<dyn Recorder>>,
    EngineState,
    Option<String>,
);

#[cfg(feature = "voice-capture")]
fn input(cfg: &EngineConfig) -> Input {
    let mut errors = Vec::new();
    let recorder: Option<Box<dyn Recorder>> = match mic::MicRecorder::spawn() {
        Ok(r) => Some(Box::new(r)),
        Err(e) => {
            log::warn!("voice: microphone: {e}");
            errors.push(format!("microfono: {e}"));
            None
        }
    };
    #[cfg(feature = "voice-download")]
    let fetcher = deck_voice::assets::HttpFetcher::default();
    #[cfg(feature = "voice-download")]
    let fetcher: Option<&dyn deck_voice::assets::Fetcher> = Some(&fetcher);
    #[cfg(not(feature = "voice-download"))]
    let fetcher: Option<&dyn deck_voice::assets::Fetcher> = None;
    let stt = match whisper_model_path(cfg, fetcher).and_then(|m| stt_engine(cfg, &m)) {
        Ok(e) => Some(e),
        Err(e) => {
            log::warn!("voice: {e}");
            errors.push(e);
            None
        }
    };
    let state = if recorder.is_some() && stt.is_some() {
        EngineState::Ready
    } else {
        EngineState::Missing
    };
    let error = (!errors.is_empty()).then(|| errors.join("; "));
    (stt, recorder, state, error)
}

#[cfg(not(feature = "voice-capture"))]
fn input(_cfg: &EngineConfig) -> Input {
    (None, None, EngineState::Off, None)
}

/// whisper.cpp on `model`: in the process with `voice-whisper-rs`, else the
/// `whisper-cli` program. Language "it".
///
/// In the process the model is loaded on first use (or when the
/// push-to-talk key goes down) and released after `LAZY_IDLE` unused: it
/// takes hundreds of MB and most of the day nobody dictates. If it fails to
/// load, `whisper-cli` takes over when it is installed.
#[allow(dead_code)]
fn stt_engine(cfg: &EngineConfig, model: &std::path::Path) -> Result<Box<dyn SttEngine>, String> {
    let cli = whisper_cli(cfg, model);
    #[cfg(feature = "voice-whisper-rs")]
    {
        use deck_voice::stt::{LazyStt, WhisperRs};
        let path = model.to_path_buf();
        let fallback = cli.as_ref().ok().cloned();
        let name = format!(
            "whisper-rs {}",
            model.file_name().map(|s| s.to_string_lossy().into_owned()).unwrap_or_default()
        );
        let loader: deck_voice::stt::SttLoader = Box::new(move || {
            let started = std::time::Instant::now();
            match WhisperRs::new(&path, "it", None) {
                Ok(w) => {
                    log::info!("voice: speech model loaded in {} ms", started.elapsed().as_millis());
                    Ok(Box::new(w) as Box<dyn SttEngine>)
                }
                Err(e) => match &fallback {
                    Some(c) => {
                        log::warn!("voice: whisper-rs: {e}; using whisper-cli");
                        Ok(Box::new(c.clone()) as Box<dyn SttEngine>)
                    }
                    None => Err(e),
                },
            }
        });
        return Ok(Box::new(LazyStt::new(name, loader)));
    }
    #[allow(unreachable_code)]
    cli.map(|w| Box::new(w) as Box<dyn SttEngine>)
}

/// The `whisper-cli` program on `model`.
#[allow(dead_code)]
fn whisper_cli(
    cfg: &EngineConfig,
    model: &std::path::Path,
) -> Result<deck_voice::stt::WhisperCli, String> {
    let binary = program(&cfg.whisper_program, "whisper-cli")
        .ok_or("whisper-cli non trovato (né accanto all'app né nel PATH)")?;
    use deck_voice::stt::{WhisperCli, WhisperCliConfig};
    WhisperCli::new(WhisperCliConfig {
        binary,
        model: model.into(),
        language: "it".into(),
        ..WhisperCliConfig::default()
    })
    .map_err(|e| format!("whisper-cli: {e}"))
}

/// The microphone on its own thread: cpal's stream is not `Send` everywhere.
#[cfg(feature = "voice-capture")]
mod mic {
    use super::Recorder;
    use deck_voice::audio::Pcm;
    use deck_voice::capture::PushToTalk;
    use std::sync::mpsc;

    enum Cmd {
        Start(mpsc::Sender<Result<(), String>>),
        Stop(mpsc::Sender<Result<Pcm, String>>),
    }

    pub struct MicRecorder(mpsc::Sender<Cmd>);

    impl MicRecorder {
        pub fn spawn() -> Result<MicRecorder, String> {
            let (tx, rx) = mpsc::channel::<Cmd>();
            let (ready_tx, ready_rx) = mpsc::channel();
            std::thread::Builder::new()
                .name("deck-voice-mic".into())
                .spawn(move || {
                    let mut ptt = match PushToTalk::new() {
                        Ok(p) => {
                            log::info!("voice: microphone {}", p.device_name());
                            let _ = ready_tx.send(Ok(()));
                            p
                        }
                        Err(e) => {
                            let _ = ready_tx.send(Err(e.to_string()));
                            return;
                        }
                    };
                    for cmd in rx {
                        match cmd {
                            Cmd::Start(r) => {
                                let _ = r.send(ptt.start().map_err(|e| e.to_string()));
                            }
                            Cmd::Stop(r) => {
                                let _ = r.send(ptt.stop().map_err(|e| e.to_string()));
                            }
                        }
                    }
                })
                .map_err(|e| e.to_string())?;
            ready_rx.recv().map_err(|e| e.to_string())??;
            Ok(MicRecorder(tx))
        }
    }

    impl Recorder for MicRecorder {
        fn start(&mut self) -> Result<(), String> {
            let (tx, rx) = mpsc::channel();
            self.0.send(Cmd::Start(tx)).map_err(|e| e.to_string())?;
            rx.recv().map_err(|e| e.to_string())?
        }
        fn stop(&mut self) -> Result<Pcm, String> {
            let (tx, rx) = mpsc::channel();
            self.0.send(Cmd::Stop(tx)).map_err(|e| e.to_string())?;
            rx.recv().map_err(|e| e.to_string())?
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use deck_voice::assets::{sha256_of, Fetcher};
    use std::cell::Cell;
    use std::io::Write;

    struct FakeNet {
        body: Vec<u8>,
        calls: Cell<usize>,
    }
    impl Fetcher for FakeNet {
        fn fetch(&self, url: &str, out: &mut dyn Write) -> deck_voice::Result<u64> {
            assert!(url.starts_with("https://"), "{url}");
            self.calls.set(self.calls.get() + 1);
            out.write_all(&self.body)?;
            Ok(self.body.len() as u64)
        }
    }

    fn cfg(dir: &std::path::Path) -> EngineConfig {
        // medium: no hash built in, so the settings decide.
        EngineConfig { whisper_size: "medium".into(), models_dir: Some(dir.to_path_buf()), ..EngineConfig::default() }
    }

    #[test]
    fn the_model_is_downloaded_only_with_a_pinned_sha256() {
        let dir = tempfile::tempdir().unwrap();
        let net = FakeNet { body: b"finto modello ggml".to_vec(), calls: Cell::new(0) };
        let good = sha256_of(&net.body[..]).unwrap();

        // No pin built in (yet) and none in the settings: refused, nothing fetched.
        let e = whisper_model_path(&cfg(dir.path()), Some(&net)).unwrap_err();
        assert!(e.contains("SHA-256"), "{e}");
        assert_eq!(net.calls.get(), 0);

        // A wrong pin: fetched, checked, thrown away.
        let wrong = EngineConfig { whisper_sha256: "0".repeat(64), ..cfg(dir.path()) };
        let e = whisper_model_path(&wrong, Some(&net)).unwrap_err();
        assert!(e.contains("non corrisponde"), "{e}");
        assert!(!dir.path().join("ggml-medium.bin").exists());

        // The right pin: kept, then found again without the network.
        let pinned = EngineConfig { whisper_sha256: good.to_uppercase(), ..cfg(dir.path()) };
        let p = whisper_model_path(&pinned, Some(&net)).unwrap();
        assert_eq!(p, dir.path().join("ggml-medium.bin"));
        let calls = net.calls.get();
        assert_eq!(whisper_model_path(&pinned, Some(&net)).unwrap(), p);
        assert_eq!(whisper_model_path(&pinned, None).unwrap(), p);
        assert_eq!(net.calls.get(), calls, "no second download");

        // The file changed on disk: refused at the next start.
        std::fs::write(&p, b"altro").unwrap();
        assert!(whisper_model_path(&pinned, None).unwrap_err().contains("non corrisponde"));
    }

    #[test]
    fn named_models_sizes_and_builds_without_download() {
        let dir = tempfile::tempdir().unwrap();
        let named = EngineConfig { whisper_model: dir.path().join("mio.bin").display().to_string(), ..cfg(dir.path()) };
        assert!(whisper_model_path(&named, None).unwrap_err().contains("non trovato"));
        std::fs::write(dir.path().join("mio.bin"), b"x").unwrap();
        assert_eq!(whisper_model_path(&named, None).unwrap(), dir.path().join("mio.bin"));

        let bad = EngineConfig { whisper_size: "huge".into(), ..cfg(dir.path()) };
        assert!(whisper_model_path(&bad, None).unwrap_err().contains("sconosciuta"));
        let bad_pin = EngineConfig { whisper_sha256: "abc".into(), ..cfg(dir.path()) };
        assert!(whisper_model_path(&bad_pin, None).unwrap_err().contains("64"));

        let pinned = EngineConfig { whisper_sha256: "a".repeat(64), ..cfg(dir.path()) };
        assert!(whisper_model_path(&pinned, None).unwrap_err().contains("voice-download"));
        let nowhere = EngineConfig { models_dir: None, ..EngineConfig::default() };
        assert!(whisper_model_path(&nowhere, None).is_err());
    }

    #[test]
    fn the_quantized_copy_is_the_default_once_pinned() {
        assert_eq!(default_size("small"), "small-q5_1");
        assert_eq!(default_size("base"), "base-q5_1");
        assert_eq!(default_size("medium"), "medium", "no pinned quantized medium");

        // Named in the settings, and picked when none is: both pinned.
        let dir = tempfile::tempdir().unwrap();
        let net = FakeNet { body: b"non il vero modello".to_vec(), calls: Cell::new(0) };
        for size in ["small-q5_1", "base-q5_1", ""] {
            let c = EngineConfig { whisper_size: size.into(), ..cfg(dir.path()) };
            let e = whisper_model_path(&c, Some(&net)).unwrap_err();
            assert!(e.contains("q5_1.bin") && e.contains("non corrisponde"), "{size:?}: {e}");
        }
        assert_eq!(net.calls.get(), 3);
    }

    #[test]
    fn a_built_in_hash_rejects_another_file() {
        let dir = tempfile::tempdir().unwrap();
        let net = FakeNet { body: b"non il vero ggml-small".to_vec(), calls: Cell::new(0) };
        let small = EngineConfig { whisper_size: "small".into(), ..cfg(dir.path()) };
        let e = whisper_model_path(&small, Some(&net)).unwrap_err();
        assert!(e.contains("non corrisponde"), "{e}");
        assert_eq!(net.calls.get(), 1);
        assert!(!dir.path().join("ggml-small.bin").exists());
    }
}
