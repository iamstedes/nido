//! Push-to-talk microphone capture through cpal (feature `capture`).
//!
//! `start` when the key goes down, `stop` when it comes up: the recording
//! comes back as `Pcm` at the device's rate; `Vad::trim` and
//! `Pcm::to_mono_f32(16000)` prepare it for whisper. The cpal stream is not
//! `Send` on every platform: create and use `PushToTalk` on one thread.

use crate::audio::Pcm;
use crate::error::{Result, VoiceError};
use cpal::traits::{DeviceTrait, HostTrait, StreamTrait};
use std::sync::{Arc, Mutex};
use std::time::Duration;

/// Longest recording kept (anything after is dropped).
pub const MAX_RECORDING: Duration = Duration::from_secs(30);

pub struct PushToTalk {
    device: cpal::Device,
    config: cpal::StreamConfig,
    format: cpal::SampleFormat,
    buf: Arc<Mutex<Vec<i16>>>,
    stream: Option<cpal::Stream>,
}

impl PushToTalk {
    /// The default input device.
    pub fn new() -> Result<Self> {
        let host = cpal::default_host();
        let device = host.default_input_device().ok_or_else(|| VoiceError::Audio("no microphone".into()))?;
        let supported = device.default_input_config().map_err(|e| VoiceError::Audio(e.to_string()))?;
        Ok(PushToTalk {
            device,
            format: supported.sample_format(),
            config: supported.config(),
            buf: Arc::new(Mutex::new(Vec::new())),
            stream: None,
        })
    }

    pub fn device_name(&self) -> String {
        self.device.name().unwrap_or_else(|_| "?".into())
    }

    pub fn is_recording(&self) -> bool {
        self.stream.is_some()
    }

    /// Starts recording (key pressed).
    pub fn start(&mut self) -> Result<()> {
        if self.stream.is_some() {
            return Ok(());
        }
        self.buf.lock().map_err(|_| VoiceError::Audio("poisoned".into()))?.clear();
        let max =
            (self.config.sample_rate.0 as usize) * (self.config.channels as usize) * MAX_RECORDING.as_secs() as usize;
        let err = |e: cpal::StreamError| eprintln!("deck-voice: microphone: {e}");
        let stream = match self.format {
            cpal::SampleFormat::I16 => {
                let buf = self.buf.clone();
                self.device.build_input_stream(
                    &self.config,
                    move |d: &[i16], _| push(&buf, d.iter().copied(), max),
                    err,
                    None,
                )
            }
            cpal::SampleFormat::U16 => {
                let buf = self.buf.clone();
                self.device.build_input_stream(
                    &self.config,
                    move |d: &[u16], _| push(&buf, d.iter().map(|&s| (s as i32 - 32768) as i16), max),
                    err,
                    None,
                )
            }
            cpal::SampleFormat::F32 => {
                let buf = self.buf.clone();
                self.device.build_input_stream(
                    &self.config,
                    move |d: &[f32], _| push(&buf, d.iter().map(|&s| (s.clamp(-1.0, 1.0) * 32767.0) as i16), max),
                    err,
                    None,
                )
            }
            other => return Err(VoiceError::Audio(format!("unsupported sample format {other:?}"))),
        }
        .map_err(|e| VoiceError::Audio(e.to_string()))?;
        stream.play().map_err(|e| VoiceError::Audio(e.to_string()))?;
        self.stream = Some(stream);
        Ok(())
    }

    /// Stops recording (key released) and returns what was heard.
    pub fn stop(&mut self) -> Result<Pcm> {
        drop(self.stream.take());
        let samples = std::mem::take(&mut *self.buf.lock().map_err(|_| VoiceError::Audio("poisoned".into()))?);
        Ok(Pcm::new(self.config.sample_rate.0, self.config.channels, samples))
    }
}

fn push(buf: &Mutex<Vec<i16>>, data: impl Iterator<Item = i16>, max: usize) {
    if let Ok(mut b) = buf.lock() {
        let room = max.saturating_sub(b.len());
        b.extend(data.take(room));
    }
}
