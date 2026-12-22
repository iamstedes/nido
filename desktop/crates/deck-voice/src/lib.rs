//! Voice for Nidō: spoken announcements of `/desk/v1` journal
//! events (Phase 4) and a voice-command prototype (Phase 5).
//!
//! Out: `JournalEvent` → [`queue::Announcer`] (what to say, when) →
//! [`templates::Templates`] (Italian phrases) → [`tts::TtsEngine`] (Piper) →
//! [`audio::AudioSink`], all driven by [`service::VoiceService`], which also
//! reports `speaking` start/end per node.
//!
//! In: push-to-talk ([`capture`], feature `capture`) → [`vad::Vad`] →
//! [`stt::SttEngine`] (whisper.cpp) → [`commands::parse`] →
//! [`router::Router`] → a `Decision` with `by: "voice"`, a focus, text…

pub mod assets;
pub mod audio;
#[cfg(feature = "capture")]
pub mod capture;
pub mod commands;
pub mod error;
pub mod italian;
pub mod pronounce;
pub mod queue;
pub mod readout;
pub mod router;
pub mod service;
pub mod sse;
pub mod stt;
pub mod templates;
pub mod tts;
pub mod types;
pub mod vad;

pub use error::{Result, VoiceError};
