//! PCM buffers and audio output. Real output (rodio) is behind the
//! `playback` feature; `TimedSink` pretends to play, for tests and machines
//! without a sound card.

use crate::error::{Result, VoiceError};
use std::time::{Duration, Instant};

/// 16-bit signed PCM, interleaved.
#[derive(Debug, Clone, PartialEq, Eq, Default)]
pub struct Pcm {
    pub sample_rate: u32,
    pub channels: u16,
    pub samples: Vec<i16>,
}

impl Pcm {
    pub fn new(sample_rate: u32, channels: u16, samples: Vec<i16>) -> Self {
        Pcm { sample_rate, channels: channels.max(1), samples }
    }

    /// Silence of the given length (mono).
    pub fn silence(sample_rate: u32, d: Duration) -> Self {
        let n = (sample_rate as f64 * d.as_secs_f64()).round() as usize;
        Pcm::new(sample_rate, 1, vec![0; n])
    }

    /// From raw little-endian 16-bit bytes (what `piper --output_raw` writes).
    pub fn from_le_bytes(sample_rate: u32, channels: u16, bytes: &[u8]) -> Self {
        let samples = bytes.chunks_exact(2).map(|b| i16::from_le_bytes([b[0], b[1]])).collect();
        Pcm::new(sample_rate, channels, samples)
    }

    pub fn duration(&self) -> Duration {
        if self.sample_rate == 0 {
            return Duration::ZERO;
        }
        let frames = self.samples.len() as f64 / self.channels.max(1) as f64;
        Duration::from_secs_f64(frames / self.sample_rate as f64)
    }

    pub fn is_empty(&self) -> bool {
        self.samples.is_empty()
    }

    /// The samples scaled by `volume` (0.0–1.0, clamped).
    pub fn with_volume(mut self, volume: f32) -> Self {
        let v = volume.clamp(0.0, 1.0);
        if v < 1.0 {
            for s in &mut self.samples {
                *s = (*s as f32 * v).round() as i16;
            }
        }
        self
    }

    /// Mono at `rate` Hz as f32 in -1..1 (what whisper wants: 16 kHz).
    /// Channels are averaged; resampling is linear, fine for speech.
    pub fn to_mono_f32(&self, rate: u32) -> Vec<f32> {
        let ch = self.channels.max(1) as usize;
        let mono: Vec<f32> = self
            .samples
            .chunks(ch)
            .map(|f| f.iter().map(|&s| s as f32).sum::<f32>() / (f.len() as f32 * 32768.0))
            .collect();
        if self.sample_rate == rate || mono.is_empty() || self.sample_rate == 0 {
            return mono;
        }
        let ratio = self.sample_rate as f64 / rate as f64;
        let n = ((mono.len() as f64) / ratio).floor() as usize;
        (0..n)
            .map(|i| {
                let pos = i as f64 * ratio;
                let j = pos.floor() as usize;
                let frac = (pos - j as f64) as f32;
                let a = mono[j];
                let b = *mono.get(j + 1).unwrap_or(&a);
                a + (b - a) * frac
            })
            .collect()
    }

    /// Mono 16-bit at `rate` Hz.
    pub fn resampled_mono(&self, rate: u32) -> Pcm {
        let samples =
            self.to_mono_f32(rate).into_iter().map(|x| (x.clamp(-1.0, 1.0) * 32767.0).round() as i16).collect();
        Pcm::new(rate, 1, samples)
    }

    /// A RIFF/WAVE file.
    pub fn to_wav(&self) -> Vec<u8> {
        let data_len = (self.samples.len() * 2) as u32;
        let block = self.channels as u32 * 2;
        let mut out = Vec::with_capacity(44 + data_len as usize);
        out.extend_from_slice(b"RIFF");
        out.extend_from_slice(&(36 + data_len).to_le_bytes());
        out.extend_from_slice(b"WAVEfmt ");
        out.extend_from_slice(&16u32.to_le_bytes());
        out.extend_from_slice(&1u16.to_le_bytes());
        out.extend_from_slice(&self.channels.to_le_bytes());
        out.extend_from_slice(&self.sample_rate.to_le_bytes());
        out.extend_from_slice(&(self.sample_rate * block).to_le_bytes());
        out.extend_from_slice(&(block as u16).to_le_bytes());
        out.extend_from_slice(&16u16.to_le_bytes());
        out.extend_from_slice(b"data");
        out.extend_from_slice(&data_len.to_le_bytes());
        for s in &self.samples {
            out.extend_from_slice(&s.to_le_bytes());
        }
        out
    }

    /// Reads a 16-bit PCM WAVE file.
    pub fn from_wav(bytes: &[u8]) -> Result<Pcm> {
        let bad = |m: &str| VoiceError::Audio(format!("wav: {m}"));
        if bytes.len() < 12 || &bytes[0..4] != b"RIFF" || &bytes[8..12] != b"WAVE" {
            return Err(bad("not a RIFF/WAVE file"));
        }
        let (mut rate, mut channels, mut bits) = (0u32, 0u16, 0u16);
        let mut i = 12;
        while i + 8 <= bytes.len() {
            let id = &bytes[i..i + 4];
            let len = u32::from_le_bytes([bytes[i + 4], bytes[i + 5], bytes[i + 6], bytes[i + 7]]) as usize;
            let body = &bytes[i + 8..(i + 8 + len).min(bytes.len())];
            if id == b"fmt " && body.len() >= 16 {
                if u16::from_le_bytes([body[0], body[1]]) != 1 {
                    return Err(bad("only integer PCM is supported"));
                }
                channels = u16::from_le_bytes([body[2], body[3]]);
                rate = u32::from_le_bytes([body[4], body[5], body[6], body[7]]);
                bits = u16::from_le_bytes([body[14], body[15]]);
            } else if id == b"data" {
                if bits != 16 {
                    return Err(bad("only 16-bit samples are supported"));
                }
                return Ok(Pcm::from_le_bytes(rate, channels, body));
            }
            i += 8 + len + (len & 1);
        }
        Err(bad("no data chunk"))
    }
}

/// Something playing. Dropping it does not stop it: call `stop`.
pub trait Playback: Send {
    fn is_done(&self) -> bool;
    fn stop(&mut self);
}

/// Audio output.
pub trait AudioSink: Send {
    /// Starts playing and returns at once.
    fn play(&mut self, pcm: Pcm) -> Result<Box<dyn Playback>>;
    /// 0.0–1.0.
    fn set_volume(&mut self, volume: f32);
}

/// Plays nothing but takes as long as the audio would (divided by `speed`).
#[derive(Debug, Clone)]
pub struct TimedSink {
    pub speed: f32,
}

impl Default for TimedSink {
    fn default() -> Self {
        TimedSink { speed: 1.0 }
    }
}

struct TimedPlayback {
    until: Instant,
    stopped: bool,
}

impl Playback for TimedPlayback {
    fn is_done(&self) -> bool {
        self.stopped || Instant::now() >= self.until
    }
    fn stop(&mut self) {
        self.stopped = true;
    }
}

impl AudioSink for TimedSink {
    fn play(&mut self, pcm: Pcm) -> Result<Box<dyn Playback>> {
        let d = pcm.duration().div_f32(self.speed.max(0.001));
        Ok(Box::new(TimedPlayback { until: Instant::now() + d, stopped: false }))
    }
    fn set_volume(&mut self, _volume: f32) {}
}

#[cfg(feature = "playback")]
pub use rodio_sink::RodioSink;

#[cfg(feature = "playback")]
mod rodio_sink {
    use super::{AudioSink, Pcm, Playback};
    use crate::error::{Result, VoiceError};
    use std::sync::mpsc;
    use std::sync::Arc;

    /// The default output device, through rodio. The output stream lives on
    /// its own thread (it is not `Send` on every platform).
    pub struct RodioSink {
        handle: rodio::OutputStreamHandle,
        volume: f32,
        _keep: mpsc::Sender<()>,
    }

    impl RodioSink {
        pub fn new() -> Result<Self> {
            let (tx, rx) = mpsc::channel();
            let (keep_tx, keep_rx) = mpsc::channel::<()>();
            std::thread::Builder::new().name("deck-voice-audio".into()).spawn(move || {
                match rodio::OutputStream::try_default() {
                    Ok((_stream, handle)) => {
                        let _ = tx.send(Ok(handle));
                        // Keep the stream alive until the sink is dropped.
                        let _ = keep_rx.recv();
                    }
                    Err(e) => {
                        let _ = tx.send(Err(VoiceError::Audio(e.to_string())));
                    }
                }
            })?;
            let handle = rx.recv().map_err(|_| VoiceError::Audio("audio thread ended".into()))??;
            Ok(RodioSink { handle, volume: 1.0, _keep: keep_tx })
        }
    }

    struct RodioPlayback(Arc<rodio::Sink>);

    impl Playback for RodioPlayback {
        fn is_done(&self) -> bool {
            self.0.empty()
        }
        fn stop(&mut self) {
            self.0.stop();
        }
    }

    impl AudioSink for RodioSink {
        fn play(&mut self, pcm: Pcm) -> Result<Box<dyn Playback>> {
            let sink = rodio::Sink::try_new(&self.handle).map_err(|e| VoiceError::Audio(e.to_string()))?;
            sink.set_volume(self.volume);
            sink.append(rodio::buffer::SamplesBuffer::new(pcm.channels, pcm.sample_rate, pcm.samples));
            Ok(Box::new(RodioPlayback(Arc::new(sink))))
        }
        fn set_volume(&mut self, volume: f32) {
            self.volume = volume.clamp(0.0, 1.0);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn wav_round_trip() {
        let pcm = Pcm::new(22050, 1, vec![0, 1, -1, i16::MAX, i16::MIN]);
        let wav = pcm.to_wav();
        assert_eq!(wav.len(), 44 + 10);
        assert_eq!(Pcm::from_wav(&wav).unwrap(), pcm);
        assert!(Pcm::from_wav(b"nope").is_err());
    }

    #[test]
    fn durations_and_resampling() {
        let pcm = Pcm::silence(22050, Duration::from_millis(500));
        assert_eq!(pcm.duration(), Duration::from_millis(500));
        let st = Pcm::new(48000, 2, vec![1000; 96000]);
        assert_eq!(st.duration(), Duration::from_secs(1));
        let m = st.resampled_mono(16000);
        assert_eq!(m.samples.len(), 16000);
        assert_eq!(m.channels, 1);
        assert!((m.samples[100] - 1000).abs() <= 1);
        assert_eq!(Pcm::new(16000, 1, vec![16384]).to_mono_f32(16000), vec![0.5]);
    }

    #[test]
    fn volume() {
        let p = Pcm::new(16000, 1, vec![1000, -1000]).with_volume(0.5);
        assert_eq!(p.samples, vec![500, -500]);
        assert_eq!(Pcm::new(16000, 1, vec![7]).with_volume(3.0).samples, vec![7]);
    }

    #[test]
    fn timed_sink_takes_the_audio_length() {
        let mut s = TimedSink { speed: 1.0 };
        let p = s.play(Pcm::silence(1000, Duration::from_millis(60))).unwrap();
        assert!(!p.is_done());
        std::thread::sleep(Duration::from_millis(80));
        assert!(p.is_done());
        let mut p = s.play(Pcm::silence(1000, Duration::from_secs(10))).unwrap();
        p.stop();
        assert!(p.is_done());
    }
}
