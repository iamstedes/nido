//! A simple energy-based voice activity check: trims silence around a
//! push-to-talk recording, and tells whether there is any speech at all (so
//! whisper is not asked to transcribe silence, where it invents text).

use crate::audio::Pcm;

#[derive(Debug, Clone, Copy)]
pub struct Vad {
    /// Frame length in milliseconds.
    pub frame_ms: u32,
    /// RMS (0–1) above which a frame counts as voice.
    pub threshold: f32,
    /// Audio kept before the first and after the last voiced frame.
    pub pad_ms: u32,
    /// Fewer voiced frames than this: no speech.
    pub min_voiced_ms: u32,
}

impl Default for Vad {
    fn default() -> Self {
        Vad { frame_ms: 20, threshold: 0.015, pad_ms: 200, min_voiced_ms: 120 }
    }
}

impl Vad {
    fn frame_rms(&self, pcm: &Pcm) -> (usize, Vec<f32>) {
        let ch = pcm.channels.max(1) as usize;
        let frame = ((pcm.sample_rate as usize * self.frame_ms as usize) / 1000).max(1) * ch;
        let rms = pcm
            .samples
            .chunks(frame)
            .map(|c| {
                let sum: f64 = c.iter().map(|&s| (s as f64 / 32768.0).powi(2)).sum();
                (sum / c.len() as f64).sqrt() as f32
            })
            .collect();
        (frame, rms)
    }

    /// The recording without leading and trailing silence; empty if there is
    /// no speech.
    pub fn trim(&self, pcm: &Pcm) -> Pcm {
        let (frame, rms) = self.frame_rms(pcm);
        let voiced: Vec<usize> =
            rms.iter().enumerate().filter(|(_, r)| **r >= self.threshold).map(|(i, _)| i).collect();
        let min_frames = (self.min_voiced_ms / self.frame_ms.max(1)).max(1) as usize;
        if voiced.len() < min_frames {
            return Pcm::new(pcm.sample_rate, pcm.channels, Vec::new());
        }
        let pad = (self.pad_ms / self.frame_ms.max(1)) as usize;
        let first = voiced[0].saturating_sub(pad);
        let last = (voiced[voiced.len() - 1] + 1 + pad).min(rms.len());
        let end = (last * frame).min(pcm.samples.len());
        Pcm::new(pcm.sample_rate, pcm.channels, pcm.samples[first * frame..end].to_vec())
    }

    pub fn has_speech(&self, pcm: &Pcm) -> bool {
        !self.trim(pcm).is_empty()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn tone(rate: u32, ms: u32, amp: i16) -> Vec<i16> {
        let n = (rate * ms / 1000) as usize;
        (0..n).map(|i| if (i / 8) % 2 == 0 { amp } else { -amp }).collect()
    }

    #[test]
    fn trims_silence_around_speech() {
        let rate = 16_000;
        let mut s = vec![0i16; (rate / 2) as usize]; // 500 ms silence
        s.extend(tone(rate, 400, 6000)); // 400 ms "speech"
        s.extend(vec![0i16; rate as usize]); // 1 s silence
        let pcm = Pcm::new(rate, 1, s);
        let t = Vad::default().trim(&pcm);
        let ms = t.duration().as_millis();
        assert!((780..=820).contains(&ms), "{ms} ms");
        assert!(Vad::default().has_speech(&pcm));
    }

    #[test]
    fn silence_and_clicks_are_not_speech() {
        let rate = 16_000;
        let pcm = Pcm::new(rate, 1, vec![30; rate as usize]);
        assert!(!Vad::default().has_speech(&pcm));
        let mut click = vec![0i16; rate as usize];
        click.extend(tone(rate, 40, 20000));
        click.extend(vec![0i16; rate as usize]);
        assert!(!Vad::default().has_speech(&Pcm::new(rate, 1, click)));
        assert!(!Vad::default().has_speech(&Pcm::default()));
    }
}
