//! Speech synthesis: the `TtsEngine` trait and its implementations.
//! Changing engine means writing one more implementation of the trait.

use crate::audio::Pcm;
use crate::error::{Result, VoiceError};
use std::io::{Read, Write};
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::time::Duration;

/// Text → PCM. The voice is part of the engine's configuration.
pub trait TtsEngine: Send {
    fn synth(&self, text: &str) -> Result<Pcm>;
    /// For logs ("piper it_IT-paola-medium").
    fn name(&self) -> String;
}

/// Produces silence as long as reading the text would take: for tests and for
/// running without Piper.
#[derive(Debug, Clone)]
pub struct SilentTts {
    /// Speaking speed; about 14 characters per second for Italian speech.
    pub chars_per_second: f32,
    pub sample_rate: u32,
}

impl Default for SilentTts {
    fn default() -> Self {
        SilentTts { chars_per_second: 14.0, sample_rate: 16000 }
    }
}

impl TtsEngine for SilentTts {
    fn synth(&self, text: &str) -> Result<Pcm> {
        let secs = text.chars().count() as f32 / self.chars_per_second.max(0.1);
        Ok(Pcm::silence(self.sample_rate, Duration::from_secs_f32(secs)))
    }
    fn name(&self) -> String {
        "silent".into()
    }
}

/// Piper run as an external program, once per sentence:
/// `piper --model <voice.onnx> --config <voice.onnx.json> --output_raw`,
/// text on stdin, 16-bit mono PCM on stdout.
#[derive(Debug, Clone, serde::Serialize, serde::Deserialize)]
#[serde(default, deny_unknown_fields)]
pub struct PiperConfig {
    /// The piper executable (`piper` / `piper.exe`), or a bare name looked up in PATH.
    pub binary: PathBuf,
    /// The voice model (`.onnx`). Its config is `<model>.json` unless `config` is set.
    pub model: PathBuf,
    pub config: Option<PathBuf>,
    /// Multi-speaker voices only.
    pub speaker: Option<u32>,
    /// Larger is slower (Piper's `--length_scale`).
    pub length_scale: Option<f32>,
    /// Pause between sentences, seconds (`--sentence_silence`).
    pub sentence_silence: Option<f32>,
    /// Anything else to pass, for a different Piper build.
    pub extra_args: Vec<String>,
    /// Kill piper if a sentence takes longer than this.
    pub timeout_ms: u64,
}

impl Default for PiperConfig {
    fn default() -> Self {
        PiperConfig {
            binary: PathBuf::from(if cfg!(windows) { "piper.exe" } else { "piper" }),
            model: PathBuf::new(),
            config: None,
            speaker: None,
            length_scale: None,
            sentence_silence: None,
            extra_args: Vec::new(),
            timeout_ms: 15_000,
        }
    }
}

/// The Piper engine.
#[derive(Debug, Clone)]
pub struct PiperTts {
    cfg: PiperConfig,
    config_path: PathBuf,
    sample_rate: u32,
}

impl PiperTts {
    /// Checks the files and reads the sample rate from the voice config.
    pub fn new(cfg: PiperConfig) -> Result<Self> {
        let config_path = cfg.config.clone().unwrap_or_else(|| {
            let mut p = cfg.model.as_os_str().to_owned();
            p.push(".json");
            PathBuf::from(p)
        });
        if !cfg.model.is_file() {
            return Err(VoiceError::Config(format!("piper voice not found: {}", cfg.model.display())));
        }
        let json = std::fs::read_to_string(&config_path)
            .map_err(|e| VoiceError::Config(format!("{}: {e}", config_path.display())))?;
        let sample_rate = voice_sample_rate(&json)?;
        Ok(PiperTts { cfg, config_path, sample_rate })
    }

    pub fn sample_rate(&self) -> u32 {
        self.sample_rate
    }

    fn args(&self) -> Vec<String> {
        let mut a = vec![
            "--model".to_string(),
            self.cfg.model.display().to_string(),
            "--config".to_string(),
            self.config_path.display().to_string(),
            "--output_raw".to_string(),
        ];
        if let Some(s) = self.cfg.speaker {
            a.extend(["--speaker".to_string(), s.to_string()]);
        }
        if let Some(l) = self.cfg.length_scale {
            a.extend(["--length_scale".to_string(), l.to_string()]);
        }
        if let Some(s) = self.cfg.sentence_silence {
            a.extend(["--sentence_silence".to_string(), s.to_string()]);
        }
        a.extend(self.cfg.extra_args.iter().cloned());
        a
    }
}

/// `audio.sample_rate` of a Piper voice config.
pub fn voice_sample_rate(json: &str) -> Result<u32> {
    let v: serde_json::Value =
        serde_json::from_str(json).map_err(|e| VoiceError::Config(format!("voice config: {e}")))?;
    v["audio"]["sample_rate"]
        .as_u64()
        .map(|r| r as u32)
        .ok_or_else(|| VoiceError::Config("voice config has no audio.sample_rate".into()))
}

impl TtsEngine for PiperTts {
    fn synth(&self, text: &str) -> Result<Pcm> {
        let program = self.cfg.binary.display().to_string();
        let perr = |m: String| VoiceError::Process { program: program.clone(), message: m };
        let mut cmd = Command::new(&self.cfg.binary);
        cmd.args(self.args()).stdin(Stdio::piped()).stdout(Stdio::piped()).stderr(Stdio::piped());
        no_console_window(&mut cmd);
        let mut child = cmd.spawn().map_err(|e| perr(e.to_string()))?;
        // One line: Piper reads a sentence per line.
        let line = text.replace(['\n', '\r'], " ");
        {
            let mut stdin = child.stdin.take().ok_or_else(|| perr("no stdin".into()))?;
            // A broken pipe means piper already exited: its status says why.
            let _ = stdin.write_all(format!("{line}\n").as_bytes());
        }
        let mut stdout = child.stdout.take().ok_or_else(|| perr("no stdout".into()))?;
        let mut stderr = child.stderr.take().ok_or_else(|| perr("no stderr".into()))?;
        let reader = std::thread::spawn(move || {
            let mut b = Vec::new();
            stdout.read_to_end(&mut b).map(|_| b)
        });
        let err_reader = std::thread::spawn(move || {
            let mut s = String::new();
            let _ = stderr.read_to_string(&mut s);
            s
        });
        let status =
            wait_timeout(&mut child, Duration::from_millis(self.cfg.timeout_ms)).map_err(|e| perr(e.to_string()))?;
        let bytes = reader.join().map_err(|_| perr("reader panicked".into()))??;
        let err_text = err_reader.join().unwrap_or_default();
        match status {
            Some(s) if s.success() => {}
            Some(s) => return Err(perr(format!("exited with {s}: {}", last_line(&err_text)))),
            None => return Err(perr(format!("no answer within {} ms", self.cfg.timeout_ms))),
        }
        if bytes.is_empty() {
            return Err(perr(format!("no audio: {}", last_line(&err_text))));
        }
        Ok(Pcm::from_le_bytes(self.sample_rate, 1, &bytes))
    }

    fn name(&self) -> String {
        let voice = self.cfg.model.file_stem().map(|s| s.to_string_lossy().into_owned()).unwrap_or_default();
        format!("piper {voice}")
    }
}

fn last_line(s: &str) -> &str {
    s.lines().rev().find(|l| !l.trim().is_empty()).unwrap_or("").trim()
}

/// Waits for the child, killing it after `timeout`. `None`: it timed out.
pub(crate) fn wait_timeout(
    child: &mut std::process::Child,
    timeout: Duration,
) -> std::io::Result<Option<std::process::ExitStatus>> {
    let start = std::time::Instant::now();
    loop {
        if let Some(s) = child.try_wait()? {
            return Ok(Some(s));
        }
        if start.elapsed() >= timeout {
            let _ = child.kill();
            let _ = child.wait();
            return Ok(None);
        }
        std::thread::sleep(Duration::from_millis(5));
    }
}

/// On Windows, do not flash a console window for each sentence.
pub(crate) fn no_console_window(cmd: &mut Command) {
    #[cfg(windows)]
    {
        use std::os::windows::process::CommandExt;
        const CREATE_NO_WINDOW: u32 = 0x0800_0000;
        cmd.creation_flags(CREATE_NO_WINDOW);
    }
    #[cfg(not(windows))]
    let _ = cmd;
}

/// Looks for an executable in PATH (and next to the current executable,
/// where a Tauri sidecar would be).
pub fn find_program(name: &str) -> Option<PathBuf> {
    let names: Vec<String> = if cfg!(windows) && !name.ends_with(".exe") {
        vec![format!("{name}.exe"), name.to_string()]
    } else {
        vec![name.to_string()]
    };
    let mut dirs: Vec<PathBuf> =
        std::env::current_exe().ok().and_then(|p| p.parent().map(Path::to_path_buf)).into_iter().collect();
    if let Some(path) = std::env::var_os("PATH") {
        dirs.extend(std::env::split_paths(&path));
    }
    dirs.iter().flat_map(|d| names.iter().map(move |n| d.join(n))).find(|p| p.is_file())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn silent_tts_length_follows_text() {
        let t = SilentTts { chars_per_second: 10.0, sample_rate: 1000 };
        assert_eq!(t.synth("0123456789").unwrap().duration(), Duration::from_secs(1));
    }

    #[test]
    fn sample_rate_from_voice_config() {
        assert_eq!(voice_sample_rate(r#"{"audio": {"sample_rate": 22050, "quality": "medium"}}"#).unwrap(), 22050);
        assert!(voice_sample_rate("{}").is_err());
        assert!(voice_sample_rate("nope").is_err());
    }

    #[test]
    fn missing_voice_is_a_config_error() {
        let cfg = PiperConfig { model: PathBuf::from("/nonexistent/voice.onnx"), ..PiperConfig::default() };
        assert!(matches!(PiperTts::new(cfg), Err(VoiceError::Config(_))));
    }

    /// A shell script stands in for piper: checks the arguments, echoes the
    /// text length as samples.
    #[cfg(unix)]
    #[test]
    fn piper_process_protocol() {
        use std::os::unix::fs::PermissionsExt;
        let dir = std::env::temp_dir().join(format!("deck-voice-piper-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let model = dir.join("it_IT-test-medium.onnx");
        std::fs::write(&model, b"model").unwrap();
        std::fs::write(dir.join("it_IT-test-medium.onnx.json"), br#"{"audio":{"sample_rate":22050}}"#).unwrap();
        let bin = dir.join("piper");
        std::fs::write(
            &bin,
            "#!/bin/sh\n\
             case \"$*\" in *--output_raw*) ;; *) echo 'missing --output_raw' >&2; exit 2;; esac\n\
             case \"$*\" in *--length_scale\\ 1.2*) ;; *) echo 'missing length_scale' >&2; exit 2;; esac\n\
             read line\n\
             [ \"$line\" = 'Ciao a tutti.' ] || { echo \"bad text: $line\" >&2; exit 3; }\n\
             printf '\\001\\000\\377\\377'\n",
        )
        .unwrap();
        std::fs::set_permissions(&bin, std::fs::Permissions::from_mode(0o755)).unwrap();
        let cfg = PiperConfig {
            binary: bin.clone(),
            model: model.clone(),
            length_scale: Some(1.2),
            ..PiperConfig::default()
        };
        let tts = PiperTts::new(cfg).unwrap();
        assert_eq!(tts.name(), "piper it_IT-test-medium");
        let pcm = tts.synth("Ciao a\ntutti.").unwrap();
        assert_eq!(pcm.sample_rate, 22050);
        assert_eq!(pcm.samples, vec![1, -1]);

        let cfg = PiperConfig { binary: bin, model, ..PiperConfig::default() };
        let err = PiperTts::new(cfg).unwrap().synth("x").unwrap_err().to_string();
        assert!(err.contains("missing length_scale"), "{err}");
        let _ = std::fs::remove_dir_all(&dir);
    }
}
