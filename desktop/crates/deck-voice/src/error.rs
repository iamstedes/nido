use std::fmt;
use std::path::PathBuf;

/// Errors from engines, assets and audio.
#[derive(Debug)]
pub enum VoiceError {
    Io(std::io::Error),
    /// An external program (piper, whisper-cli) failed.
    Process {
        program: String,
        message: String,
    },
    /// A downloaded or cached file does not have the expected SHA-256.
    Checksum {
        file: PathBuf,
        expected: String,
        actual: String,
    },
    /// The asset has no pinned SHA-256 and the policy requires one.
    Unpinned {
        name: String,
    },
    Download {
        url: String,
        message: String,
    },
    Config(String),
    Audio(String),
    /// The engine or feature is not available in this build or on this machine.
    Unavailable(String),
}

impl fmt::Display for VoiceError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            VoiceError::Io(e) => write!(f, "{e}"),
            VoiceError::Process { program, message } => write!(f, "{program}: {message}"),
            VoiceError::Checksum { file, expected, actual } => {
                write!(f, "{}: SHA-256 is {actual}, expected {expected}", file.display())
            }
            VoiceError::Unpinned { name } => write!(
                f,
                "{name}: no SHA-256 is pinned for it; set one in the configuration (or allow trust on first use)"
            ),
            VoiceError::Download { url, message } => write!(f, "download {url}: {message}"),
            VoiceError::Config(m) => write!(f, "configuration: {m}"),
            VoiceError::Audio(m) => write!(f, "audio: {m}"),
            VoiceError::Unavailable(m) => write!(f, "not available: {m}"),
        }
    }
}

impl std::error::Error for VoiceError {
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        match self {
            VoiceError::Io(e) => Some(e),
            _ => None,
        }
    }
}

impl From<std::io::Error> for VoiceError {
    fn from(e: std::io::Error) -> Self {
        VoiceError::Io(e)
    }
}

pub type Result<T, E = VoiceError> = std::result::Result<T, E>;
