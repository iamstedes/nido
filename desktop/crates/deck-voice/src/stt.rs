//! Speech recognition: the `SttEngine` trait, whisper.cpp as the
//! `whisper-cli` program, and whisper.cpp in-process via whisper-rs
//! (feature `whisper-rs`).

use crate::audio::Pcm;
use crate::error::{Result, VoiceError};
use crate::tts::{no_console_window, wait_timeout};
use std::io::Read;
use std::path::PathBuf;
use std::process::{Command, Stdio};
use std::sync::atomic::{AtomicBool, AtomicU64, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

/// Sample rate whisper expects.
pub const WHISPER_RATE: u32 = 16_000;

/// Encoder frames whisper uses for a full 30 s window (50 per second).
pub const FULL_AUDIO_CTX: usize = 1500;

/// Frames added to the length of the audio (about 5 s). With less, short
/// phrases go wrong: at 128 frames a real voice saying "Infine" came out as
/// "Infine. Infine.", and at 64 "A che punto siamo?" became "La che punto
/// siamo?".
pub const AUDIO_CTX_PAD: usize = 256;

/// How much of the 30 s window whisper encodes for `samples` samples at
/// 16 kHz: the length of the audio plus [`AUDIO_CTX_PAD`], at most a full
/// window. By default whisper encodes 30 s even for a two-word command; the
/// encoder's working memory and time grow with this number.
pub fn audio_ctx(samples: usize) -> usize {
    (samples * 50 / WHISPER_RATE as usize + AUDIO_CTX_PAD).min(FULL_AUDIO_CTX)
}

/// Words that bias whisper towards the commands (its initial prompt).
pub const COMMAND_PROMPT: &str =
    "Approva. Nega. Approva tutto. Conferma. Annulla. Porta in primo piano. Silenzio. Ripeti.";

/// Audio → text.
pub trait SttEngine: Send {
    fn transcribe(&self, audio: &Pcm) -> Result<String>;
    fn name(&self) -> String;
    /// Gets ready for a transcription soon (the push-to-talk key went down),
    /// without waiting. Most engines have nothing to do.
    fn warm(&self) {}
}

/// whisper.cpp models, smallest first.
#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord, serde::Serialize, serde::Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum ModelSize {
    Base,
    Small,
    Medium,
}

impl ModelSize {
    pub fn as_str(self) -> &'static str {
        match self {
            ModelSize::Base => "base",
            ModelSize::Small => "small",
            ModelSize::Medium => "medium",
        }
    }

    /// A model for this hardware. `small` is the target of Phase 5 (a
    /// command under 2 s on a modern CPU); `medium` only with plenty of cores
    /// and memory or a GPU build; `base` on small machines. To be checked on
    /// the two PCs of the plan.
    pub fn recommend(cpus: usize, memory_gb: Option<u64>, gpu: bool) -> ModelSize {
        let mem = memory_gb.unwrap_or(8);
        if cpus < 4 || mem < 4 {
            ModelSize::Base
        } else if (gpu && mem >= 8) || (cpus >= 12 && mem >= 16) {
            ModelSize::Medium
        } else {
            ModelSize::Small
        }
    }

    /// `recommend` for this machine (CPU count only: memory and GPU are the app's to tell).
    pub fn for_this_machine() -> ModelSize {
        let cpus = std::thread::available_parallelism().map(|n| n.get()).unwrap_or(2);
        ModelSize::recommend(cpus, None, false)
    }
}

/// Recognizes nothing; returns a fixed transcript (tests, demos).
#[derive(Debug, Clone, Default)]
pub struct FixedStt(pub String);

impl SttEngine for FixedStt {
    fn transcribe(&self, _audio: &Pcm) -> Result<String> {
        Ok(self.0.clone())
    }
    fn name(&self) -> String {
        "fixed".into()
    }
}

/// `whisper-cli` (whisper.cpp) run once per utterance on a temporary WAV file.
#[derive(Debug, Clone, serde::Serialize, serde::Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct WhisperCliConfig {
    pub binary: PathBuf,
    /// The GGML model (`ggml-small.bin`…).
    pub model: PathBuf,
    pub language: String,
    pub threads: Option<u32>,
    /// Initial prompt; empty for none.
    pub prompt: String,
    pub extra_args: Vec<String>,
    pub timeout_ms: u64,
}

impl Default for WhisperCliConfig {
    fn default() -> Self {
        WhisperCliConfig {
            binary: PathBuf::from(if cfg!(windows) { "whisper-cli.exe" } else { "whisper-cli" }),
            model: PathBuf::new(),
            language: "it".into(),
            threads: None,
            prompt: COMMAND_PROMPT.into(),
            extra_args: Vec::new(),
            timeout_ms: 20_000,
        }
    }
}

#[derive(Debug, Clone)]
pub struct WhisperCli {
    cfg: WhisperCliConfig,
}

impl WhisperCli {
    pub fn new(cfg: WhisperCliConfig) -> Result<Self> {
        if !cfg.model.is_file() {
            return Err(VoiceError::Config(format!("whisper model not found: {}", cfg.model.display())));
        }
        Ok(WhisperCli { cfg })
    }

    fn args(&self, wav: &std::path::Path, samples: usize) -> Vec<String> {
        let mut a = vec![
            "-m".to_string(),
            self.cfg.model.display().to_string(),
            "-l".to_string(),
            self.cfg.language.clone(),
            "-nt".to_string(),
            "-np".to_string(),
        ];
        if let Some(t) = self.cfg.threads {
            a.extend(["-t".to_string(), t.to_string()]);
        }
        if !self.cfg.prompt.is_empty() {
            a.extend(["--prompt".to_string(), self.cfg.prompt.clone()]);
        }
        // Before the extra arguments, so a `-ac` there wins.
        a.extend(["-ac".to_string(), audio_ctx(samples).to_string()]);
        a.extend(self.cfg.extra_args.iter().cloned());
        a.extend(["-f".to_string(), wav.display().to_string()]);
        a
    }
}

static TEMP_COUNTER: AtomicU64 = AtomicU64::new(0);

/// A temporary file removed on drop.
struct TempFile(PathBuf);

impl TempFile {
    fn new(ext: &str) -> TempFile {
        let n = TEMP_COUNTER.fetch_add(1, Ordering::Relaxed);
        TempFile(std::env::temp_dir().join(format!("deck-voice-{}-{n}.{ext}", std::process::id())))
    }
}

impl Drop for TempFile {
    fn drop(&mut self) {
        let _ = std::fs::remove_file(&self.0);
    }
}

impl SttEngine for WhisperCli {
    fn transcribe(&self, audio: &Pcm) -> Result<String> {
        if audio.is_empty() {
            return Ok(String::new());
        }
        let program = self.cfg.binary.display().to_string();
        let perr = |m: String| VoiceError::Process { program: program.clone(), message: m };
        let wav = TempFile::new("wav");
        let mono = audio.resampled_mono(WHISPER_RATE);
        std::fs::write(&wav.0, mono.to_wav())?;
        let mut cmd = Command::new(&self.cfg.binary);
        cmd.args(self.args(&wav.0, mono.samples.len()))
            .stdin(Stdio::null())
            .stdout(Stdio::piped())
            .stderr(Stdio::piped());
        no_console_window(&mut cmd);
        let mut child = cmd.spawn().map_err(|e| perr(e.to_string()))?;
        let mut stdout = child.stdout.take().ok_or_else(|| perr("no stdout".into()))?;
        let mut stderr = child.stderr.take().ok_or_else(|| perr("no stderr".into()))?;
        let out = std::thread::spawn(move || {
            let mut s = String::new();
            let _ = stdout.read_to_string(&mut s);
            s
        });
        let err = std::thread::spawn(move || {
            let mut s = String::new();
            let _ = stderr.read_to_string(&mut s);
            s
        });
        let status =
            wait_timeout(&mut child, Duration::from_millis(self.cfg.timeout_ms)).map_err(|e| perr(e.to_string()))?;
        let text = out.join().unwrap_or_default();
        let err_text = err.join().unwrap_or_default();
        match status {
            Some(s) if s.success() => Ok(clean_transcript(&text)),
            Some(s) => Err(perr(format!("exited with {s}: {}", err_text.lines().last().unwrap_or("").trim()))),
            None => Err(perr(format!("no answer within {} ms", self.cfg.timeout_ms))),
        }
    }

    fn name(&self) -> String {
        format!(
            "whisper-cli {}",
            self.cfg.model.file_name().map(|s| s.to_string_lossy().into_owned()).unwrap_or_default()
        )
    }
}

/// Joins whisper's output lines and drops timestamps if any slipped through.
pub fn clean_transcript(s: &str) -> String {
    s.lines()
        .map(|l| {
            let l = l.trim();
            // "[00:00:00.000 --> 00:00:02.000]   testo"
            match (l.starts_with('['), l.find("]")) {
                (true, Some(i)) if l[..i].contains("-->") => l[i + 1..].trim(),
                _ => l,
            }
        })
        .filter(|l| !l.is_empty())
        .collect::<Vec<_>>()
        .join(" ")
}

/// How long a [`LazyStt`] keeps its engine after the last use.
pub const LAZY_IDLE: Duration = Duration::from_secs(5 * 60);

/// Builds the engine a [`LazyStt`] wraps.
pub type SttLoader = Box<dyn Fn() -> Result<Box<dyn SttEngine>> + Send + Sync>;

/// An engine loaded on first use and dropped after [`LAZY_IDLE`] without
/// one, so a large model (whisper.cpp in the process: hundreds of MB) is not
/// held in memory while nobody dictates. `warm` starts loading in the
/// background, so the load overlaps the recording.
pub struct LazyStt {
    inner: Arc<LazyInner>,
    name: String,
}

struct LazyInner {
    loader: SttLoader,
    idle: Duration,
    state: Mutex<LazyState>,
    loading: AtomicBool,
}

#[derive(Default)]
struct LazyState {
    engine: Option<Box<dyn SttEngine>>,
    last_used: Option<Instant>,
    reaper: bool,
}

impl LazyStt {
    pub fn new(name: impl Into<String>, loader: SttLoader) -> Self {
        LazyStt::with_idle(name, LAZY_IDLE, loader)
    }

    pub fn with_idle(name: impl Into<String>, idle: Duration, loader: SttLoader) -> Self {
        LazyStt {
            inner: Arc::new(LazyInner {
                loader,
                idle,
                state: Mutex::new(LazyState::default()),
                loading: AtomicBool::new(false),
            }),
            name: name.into(),
        }
    }

    /// Whether the engine is in memory now.
    pub fn is_loaded(&self) -> bool {
        self.inner.state.lock().map(|s| s.engine.is_some()).unwrap_or(false)
    }
}

impl LazyInner {
    /// Loads the engine if needed. Call with the state locked.
    fn ensure(&self, st: &mut LazyState) -> Result<()> {
        if st.engine.is_none() {
            st.engine = Some((self.loader)()?);
        }
        Ok(())
    }

    /// Marks a use and makes sure a reaper will drop the engine once idle.
    /// Call with the state locked.
    fn touch(self: &Arc<Self>, st: &mut LazyState) {
        st.last_used = Some(Instant::now());
        if st.reaper {
            return;
        }
        st.reaper = true;
        // The reaper holds only a weak reference: dropping the LazyStt drops
        // the engine at once, without waiting for the timeout.
        let weak = Arc::downgrade(self);
        let idle = self.idle;
        let spawned = std::thread::Builder::new().name("deck-voice-stt-idle".into()).spawn(move || {
            let mut wait = idle;
            loop {
                std::thread::sleep(wait);
                let Some(inner) = weak.upgrade() else { return };
                let Ok(mut st) = inner.state.lock() else { return };
                let since = st.last_used.map(|t| t.elapsed()).unwrap_or(idle);
                if st.engine.is_none() || since >= idle {
                    if st.engine.take().is_some() {
                        eprintln!("deck-voice: speech model released after {}s unused", idle.as_secs());
                    }
                    st.reaper = false;
                    return;
                }
                wait = idle - since;
            }
        });
        if spawned.is_err() {
            st.reaper = false; // no timer: the engine stays until the next use spawns one
        }
    }
}

impl SttEngine for LazyStt {
    fn transcribe(&self, audio: &Pcm) -> Result<String> {
        let mut st = self.inner.state.lock().map_err(|_| VoiceError::Audio("speech engine poisoned".into()))?;
        self.inner.ensure(&mut st)?;
        let res = st.engine.as_ref().map(|e| e.transcribe(audio)).unwrap_or_else(|| Ok(String::new()));
        self.inner.touch(&mut st);
        res
    }

    fn name(&self) -> String {
        self.name.clone()
    }

    fn warm(&self) {
        // Never waits: the push-to-talk worker calls this as the key goes down.
        if self.inner.loading.swap(true, Ordering::SeqCst) {
            return; // a load is already under way
        }
        let needed = match self.inner.state.try_lock() {
            Ok(st) => st.engine.is_none(),
            // Busy: a transcription holds the model, so it is loaded.
            Err(std::sync::TryLockError::WouldBlock) => false,
            Err(std::sync::TryLockError::Poisoned(_)) => false,
        };
        if !needed {
            self.inner.loading.store(false, Ordering::SeqCst);
            return;
        }
        let inner = self.inner.clone();
        let spawned = std::thread::Builder::new().name("deck-voice-stt-load".into()).spawn(move || {
            if let Ok(mut st) = inner.state.lock() {
                match inner.ensure(&mut st) {
                    // Counts as a use: a key press without speech still keeps
                    // the model for the next one.
                    Ok(()) => inner.touch(&mut st),
                    // transcribe tries again and reports the error.
                    Err(e) => eprintln!("deck-voice: speech model: {e}"),
                }
            }
            inner.loading.store(false, Ordering::SeqCst);
        });
        if spawned.is_err() {
            self.inner.loading.store(false, Ordering::SeqCst);
        }
    }
}

#[cfg(feature = "whisper-rs")]
pub use in_process::WhisperRs;

#[cfg(feature = "whisper-rs")]
mod in_process {
    use super::{audio_ctx, clean_transcript, SttEngine, COMMAND_PROMPT, WHISPER_RATE};
    use crate::audio::Pcm;
    use crate::error::{Result, VoiceError};
    use std::path::Path;
    use std::sync::Mutex;
    use whisper_rs::{FullParams, SamplingStrategy, WhisperContext, WhisperContextParameters};

    /// whisper.cpp linked into the process. The model stays loaded, so only
    /// the first transcription pays for loading it.
    pub struct WhisperRs {
        ctx: Mutex<WhisperContext>,
        name: String,
        language: String,
        threads: i32,
    }

    impl WhisperRs {
        pub fn new(model: &Path, language: &str, threads: Option<u32>) -> Result<Self> {
            let path = model.to_str().ok_or_else(|| VoiceError::Config("model path is not UTF-8".into()))?;
            let ctx = WhisperContext::new_with_params(path, WhisperContextParameters::default())
                .map_err(|e| VoiceError::Config(format!("whisper model {}: {e}", model.display())))?;
            let threads = threads
                .map(|t| t as i32)
                .unwrap_or_else(|| std::thread::available_parallelism().map(|n| n.get().min(8) as i32).unwrap_or(4));
            Ok(WhisperRs {
                ctx: Mutex::new(ctx),
                name: format!(
                    "whisper-rs {}",
                    model.file_name().map(|s| s.to_string_lossy().into_owned()).unwrap_or_default()
                ),
                language: language.to_string(),
                threads,
            })
        }
    }

    impl SttEngine for WhisperRs {
        fn transcribe(&self, audio: &Pcm) -> Result<String> {
            if audio.is_empty() {
                return Ok(String::new());
            }
            let samples = audio.to_mono_f32(WHISPER_RATE);
            let ctx = self.ctx.lock().map_err(|_| VoiceError::Audio("whisper context poisoned".into()))?;
            let mut state = ctx.create_state().map_err(|e| VoiceError::Audio(e.to_string()))?;
            let mut params = FullParams::new(SamplingStrategy::Greedy { best_of: 1 });
            params.set_language(Some(&self.language));
            params.set_n_threads(self.threads);
            params.set_initial_prompt(COMMAND_PROMPT);
            params.set_no_timestamps(true);
            params.set_single_segment(true);
            params.set_audio_ctx(audio_ctx(samples.len()) as i32);
            params.set_print_progress(false);
            params.set_print_realtime(false);
            params.set_print_special(false);
            state.full(params, &samples).map_err(|e| VoiceError::Audio(e.to_string()))?;
            let n = state.full_n_segments().map_err(|e| VoiceError::Audio(e.to_string()))?;
            let mut text = String::new();
            for i in 0..n {
                if let Ok(s) = state.full_get_segment_text(i) {
                    text.push_str(&s);
                    text.push('\n');
                }
            }
            Ok(clean_transcript(&text))
        }

        fn name(&self) -> String {
            self.name.clone()
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn audio_ctx_follows_the_length_of_the_audio() {
        assert_eq!(audio_ctx(0), AUDIO_CTX_PAD);
        // 2 s of speech: 100 frames plus the margin.
        assert_eq!(audio_ctx(2 * WHISPER_RATE as usize), 100 + AUDIO_CTX_PAD);
        // Never more than the full 30 s window.
        assert_eq!(audio_ctx(28 * WHISPER_RATE as usize), FULL_AUDIO_CTX);
        assert_eq!(audio_ctx(90 * WHISPER_RATE as usize), FULL_AUDIO_CTX);
    }

    #[test]
    fn model_recommendation() {
        assert_eq!(ModelSize::recommend(2, Some(8), false), ModelSize::Base);
        assert_eq!(ModelSize::recommend(8, Some(2), false), ModelSize::Base);
        assert_eq!(ModelSize::recommend(8, Some(16), false), ModelSize::Small);
        assert_eq!(ModelSize::recommend(4, None, false), ModelSize::Small);
        assert_eq!(ModelSize::recommend(16, Some(32), false), ModelSize::Medium);
        assert_eq!(ModelSize::recommend(6, Some(16), true), ModelSize::Medium);
        let _ = ModelSize::for_this_machine();
    }

    /// A loader that counts loads, and engines that count drops.
    fn counting(fail: bool) -> (SttLoader, Arc<AtomicU64>, Arc<AtomicU64>) {
        struct Counted(Arc<AtomicU64>);
        impl Drop for Counted {
            fn drop(&mut self) {
                self.0.fetch_add(1, Ordering::SeqCst);
            }
        }
        struct Eng(#[allow(dead_code)] Counted);
        impl SttEngine for Eng {
            fn transcribe(&self, _audio: &Pcm) -> Result<String> {
                Ok("Approva.".into())
            }
            fn name(&self) -> String {
                "eng".into()
            }
        }
        let loads = Arc::new(AtomicU64::new(0));
        let drops = Arc::new(AtomicU64::new(0));
        let (l, d) = (loads.clone(), drops.clone());
        let loader: SttLoader = Box::new(move || {
            l.fetch_add(1, Ordering::SeqCst);
            if fail {
                return Err(VoiceError::Config("no model".into()));
            }
            Ok(Box::new(Eng(Counted(d.clone()))) as Box<dyn SttEngine>)
        });
        (loader, loads, drops)
    }

    fn wait_until(what: impl Fn() -> bool) -> bool {
        let end = Instant::now() + Duration::from_secs(5);
        while Instant::now() < end {
            if what() {
                return true;
            }
            std::thread::sleep(Duration::from_millis(5));
        }
        false
    }

    #[test]
    fn lazy_loads_on_first_use_and_releases_when_idle() {
        let (loader, loads, drops) = counting(false);
        let stt = LazyStt::with_idle("lazy", Duration::from_millis(150), loader);
        assert!(!stt.is_loaded());
        assert_eq!(loads.load(Ordering::SeqCst), 0, "nothing loaded before a use");
        let audio = Pcm::new(16_000, 1, vec![1; 160]);
        assert_eq!(stt.transcribe(&audio).unwrap(), "Approva.");
        assert_eq!(stt.transcribe(&audio).unwrap(), "Approva.");
        assert_eq!(loads.load(Ordering::SeqCst), 1, "loaded once, then reused");
        assert!(stt.is_loaded());
        assert!(wait_until(|| !stt.is_loaded()), "released after the idle time");
        assert_eq!(drops.load(Ordering::SeqCst), 1);
        assert_eq!(stt.transcribe(&audio).unwrap(), "Approva.");
        assert_eq!(loads.load(Ordering::SeqCst), 2, "loaded again on the next use");
        assert_eq!(stt.name(), "lazy");
    }

    #[test]
    fn lazy_use_postpones_the_release() {
        let (loader, loads, _) = counting(false);
        let stt = LazyStt::with_idle("lazy", Duration::from_millis(300), loader);
        let audio = Pcm::new(16_000, 1, vec![1; 160]);
        for _ in 0..4 {
            stt.transcribe(&audio).unwrap();
            std::thread::sleep(Duration::from_millis(120));
        }
        assert!(stt.is_loaded(), "each use restarts the idle time");
        assert_eq!(loads.load(Ordering::SeqCst), 1);
    }

    #[test]
    fn lazy_warm_loads_in_the_background() {
        let (loader, loads, _) = counting(false);
        let stt = LazyStt::with_idle("lazy", Duration::from_secs(60), loader);
        stt.warm();
        stt.warm();
        assert!(wait_until(|| stt.is_loaded()));
        stt.transcribe(&Pcm::new(16_000, 1, vec![1; 160])).unwrap();
        assert_eq!(loads.load(Ordering::SeqCst), 1, "warm and transcribe share one load");
    }

    #[test]
    fn lazy_warm_never_waits_for_a_load_in_progress() {
        let loader: SttLoader = Box::new(|| {
            std::thread::sleep(Duration::from_millis(400));
            Ok(Box::new(FixedStt("ok".into())) as Box<dyn SttEngine>)
        });
        let stt = LazyStt::with_idle("lazy", Duration::from_secs(60), loader);
        stt.warm();
        std::thread::sleep(Duration::from_millis(50)); // the loader holds the lock now
        let t = Instant::now();
        stt.warm(); // a second press while the model loads
        assert!(t.elapsed() < Duration::from_millis(100), "warm waited {:?}", t.elapsed());
        assert!(wait_until(|| stt.is_loaded()));
        let t = Instant::now();
        stt.warm(); // loaded: nothing to do, at once
        assert!(t.elapsed() < Duration::from_millis(100));
    }

    #[test]
    fn lazy_reports_a_load_error_and_retries() {
        let (loader, loads, _) = counting(true);
        let stt = LazyStt::with_idle("lazy", Duration::from_secs(60), loader);
        let audio = Pcm::new(16_000, 1, vec![1; 160]);
        assert!(matches!(stt.transcribe(&audio), Err(VoiceError::Config(_))));
        assert!(stt.transcribe(&audio).is_err());
        assert_eq!(loads.load(Ordering::SeqCst), 2);
        assert!(!stt.is_loaded());
    }

    #[test]
    fn lazy_drop_releases_at_once() {
        let (loader, _, drops) = counting(false);
        let stt = LazyStt::with_idle("lazy", Duration::from_secs(60), loader);
        stt.transcribe(&Pcm::new(16_000, 1, vec![1; 160])).unwrap();
        drop(stt);
        assert_eq!(drops.load(Ordering::SeqCst), 1, "no wait for the idle time");
    }

    #[test]
    fn transcript_cleanup() {
        assert_eq!(clean_transcript("  Approva.\n"), "Approva.");
        assert_eq!(
            clean_transcript("[00:00:00.000 --> 00:00:01.500]   Nega,\n[00:00:01.500 --> 00:00:03.000]  non adesso.\n"),
            "Nega, non adesso."
        );
        assert_eq!(clean_transcript("[MUSICA]"), "[MUSICA]");
        assert_eq!(clean_transcript("\n\n"), "");
    }

    #[test]
    fn missing_model_is_a_config_error() {
        let cfg = WhisperCliConfig { model: PathBuf::from("/nonexistent/ggml-small.bin"), ..Default::default() };
        assert!(matches!(WhisperCli::new(cfg), Err(VoiceError::Config(_))));
    }

    /// A shell script stands in for whisper-cli: checks the arguments and the WAV.
    #[cfg(unix)]
    #[test]
    fn whisper_cli_process_protocol() {
        use std::os::unix::fs::PermissionsExt;
        let dir = std::env::temp_dir().join(format!("deck-voice-whisper-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let model = dir.join("ggml-base.bin");
        std::fs::write(&model, b"model").unwrap();
        let bin = dir.join("whisper-cli");
        std::fs::write(
            &bin,
            "#!/bin/sh\n\
             case \"$*\" in *\"-l it\"*) ;; *) echo 'no language' >&2; exit 2;; esac\n\
             case \"$*\" in *-nt*) ;; *) echo 'timestamps' >&2; exit 2;; esac\n\
             case \"$*\" in *\"-ac 261 \"*) ;; *) echo 'audio context' >&2; exit 2;; esac\n\
             while [ $# -gt 1 ]; do shift; done\n\
             head -c 4 \"$1\" | grep -q RIFF || { echo 'not a wav' >&2; exit 3; }\n\
             echo ' Approva.'\n",
        )
        .unwrap();
        std::fs::set_permissions(&bin, std::fs::Permissions::from_mode(0o755)).unwrap();
        let stt = WhisperCli::new(WhisperCliConfig { binary: bin, model, ..Default::default() }).unwrap();
        let audio = Pcm::new(48_000, 2, vec![100; 9600]);
        assert_eq!(stt.transcribe(&audio).unwrap(), "Approva.");
        assert_eq!(stt.transcribe(&Pcm::default()).unwrap(), "");
        assert_eq!(stt.name(), "whisper-cli ggml-base.bin");
        let _ = std::fs::remove_dir_all(&dir);
    }
}
