//! Voices and models downloaded on first use, verified with SHA-256.
//!
//! A file is kept next to a `<file>.sha256` record. With a pinned hash the
//! download (and every later load) must match it. Without one the policy
//! decides: `RequirePinned` refuses, `TrustOnFirstUse` keeps what the first
//! download gave and checks later loads against it.

use crate::error::{Result, VoiceError};
use sha2::{Digest, Sha256};
use std::collections::HashMap;
use std::fs;
use std::io::{self, Read, Write};
use std::path::{Path, PathBuf};
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Arc, Mutex, OnceLock};

/// One downloadable file.
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize, serde::Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Asset {
    pub file_name: String,
    pub url: String,
    /// Lower-case hex SHA-256; `None` until someone has checked the file.
    #[serde(default)]
    pub sha256: Option<String>,
}

/// What to do with an asset without a pinned hash.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Default, serde::Serialize, serde::Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum HashPolicy {
    #[default]
    RequirePinned,
    TrustOnFirstUse,
}

/// Downloads a URL into a writer. `download::HttpFetcher` (feature
/// `download`) is the real one; tests use a fake.
pub trait Fetcher {
    fn fetch(&self, url: &str, out: &mut dyn Write) -> Result<u64>;
}

/// A Piper voice: the model and its JSON config.
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize, serde::Deserialize)]
#[serde(deny_unknown_fields)]
pub struct VoiceAssets {
    pub id: String,
    pub onnx: Asset,
    pub json: Asset,
}

/// Where rhasspy/piper-voices keeps a voice, from its id
/// (`it_IT-paola-medium` → `it/it_IT/paola/medium/...`). Hashes are not
/// filled in: see the README (H10).
pub fn piper_voice(id: &str) -> Option<VoiceAssets> {
    let mut parts = id.splitn(3, '-');
    let (locale, name, quality) = (parts.next()?, parts.next()?, parts.next()?);
    let lang = locale.split('_').next()?;
    if lang.is_empty() || name.is_empty() || quality.is_empty() {
        return None;
    }
    let base =
        format!("https://huggingface.co/rhasspy/piper-voices/resolve/main/{lang}/{locale}/{name}/{quality}/{id}");
    Some(VoiceAssets {
        id: id.to_string(),
        onnx: Asset { file_name: format!("{id}.onnx"), url: format!("{base}.onnx"), sha256: None },
        json: Asset { file_name: format!("{id}.onnx.json"), url: format!("{base}.onnx.json"), sha256: None },
    })
}

/// Italian voices in order of preference: the first one found (or
/// downloadable) wins. `it_IT-serena-high` is unverified (H10).
pub const ITALIAN_VOICES: &[&str] = &["it_IT-serena-high", "it_IT-paola-medium", "it_IT-riccardo-x_low"];

/// The pinned SHA-256 of the whisper.cpp models, by size. A model without
/// one is not downloaded under `HashPolicy::RequirePinned` (the app's
/// default): the app can pin one in its settings instead.
///
/// `base` and `small`: SHA-256 of the files at
/// `huggingface.co/ggerganov/whisper.cpp/resolve/main`, computed on a
/// downloaded copy (2026-12-13). `medium` is not verified yet: it can be
/// pinned in the app's settings. The app downloads the `-q5_1` copy when the
/// settings name no size (`default_size` in the app's voice engines).
pub const WHISPER_SHA256: &[(&str, Option<&str>)] = &[
    ("base", Some("60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe")),
    ("small", Some("1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b")),
    ("medium", None),
    // Quantized (5-bit) copies of the same models, from the same place:
    // computed on downloaded copies and matching the LFS SHA-256 Hugging Face
    // lists for them (2026-12-19). Loaded with whisper.cpp in the process
    // (Linux): small 478 MB, small-q5_1 195 MB, base-q5_1 70 MB.
    ("base-q5_1", Some("422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898")),
    ("small-q5_1", Some("ae85e4a935d7a567bd102fe55afc16bb595bdb618e11b2fc7591bc08120411bb")),
];

/// The pinned hash of a whisper model size, if known.
pub fn whisper_sha256(size: &str) -> Option<&'static str> {
    WHISPER_SHA256.iter().find(|(s, _)| *s == size).and_then(|(_, h)| *h)
}

/// whisper.cpp GGML models, with the pinned hash when there is one.
pub fn whisper_model(size: &str) -> Asset {
    Asset {
        file_name: format!("ggml-{size}.bin"),
        url: format!("https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-{size}.bin"),
        sha256: whisper_sha256(size).map(String::from),
    }
}

/// Hex SHA-256 of a reader.
pub fn sha256_of(mut r: impl Read) -> io::Result<String> {
    let mut h = Sha256::new();
    let mut buf = vec![0u8; 64 * 1024];
    loop {
        let n = r.read(&mut buf)?;
        if n == 0 {
            break;
        }
        h.update(&buf[..n]);
    }
    Ok(hex(&h.finalize()))
}

fn hex(bytes: &[u8]) -> String {
    bytes.iter().map(|b| format!("{b:02x}")).collect()
}

struct HashingWriter<W> {
    inner: W,
    hash: Sha256,
}

impl<W: Write> Write for HashingWriter<W> {
    fn write(&mut self, buf: &[u8]) -> io::Result<usize> {
        let n = self.inner.write(buf)?;
        self.hash.update(&buf[..n]);
        Ok(n)
    }
    fn flush(&mut self) -> io::Result<()> {
        self.inner.flush()
    }
}

fn record_path(path: &Path) -> PathBuf {
    let mut p = path.as_os_str().to_owned();
    p.push(".sha256");
    PathBuf::from(p)
}

/// The expected hash: the pinned one, else the recorded one.
fn expected(asset: &Asset, path: &Path) -> Option<String> {
    asset.sha256.as_ref().map(|s| s.trim().to_lowercase()).or_else(|| {
        fs::read_to_string(record_path(path)).ok().map(|s| s.trim().to_lowercase()).filter(|s| s.len() == 64)
    })
}

/// Checks a file already on disk. `Ok(false)`: it is missing.
pub fn verify(asset: &Asset, dir: &Path, policy: HashPolicy) -> Result<bool> {
    let path = dir.join(&asset.file_name);
    if !path.exists() {
        return Ok(false);
    }
    let actual = sha256_of(fs::File::open(&path)?)?;
    match expected(asset, &path) {
        Some(want) if want == actual => Ok(true),
        Some(want) => Err(VoiceError::Checksum { file: path, expected: want, actual }),
        None if policy == HashPolicy::TrustOnFirstUse => {
            fs::write(record_path(&path), &actual)?;
            Ok(true)
        }
        None => Err(VoiceError::Unpinned { name: asset.file_name.clone() }),
    }
}

/// One lock per destination file, so that two `ensure` calls for the same
/// model in this process (two engine builds started close together) do not
/// download it twice or step on each other's files.
fn lock_for(path: &Path) -> Arc<Mutex<()>> {
    static LOCKS: OnceLock<Mutex<HashMap<PathBuf, Arc<Mutex<()>>>>> = OnceLock::new();
    let mut m = LOCKS.get_or_init(Default::default).lock().unwrap_or_else(|e| e.into_inner());
    m.entry(path.to_path_buf()).or_default().clone()
}

/// A temporary name of its own for each download (process id and counter).
fn part_path(dir: &Path, file_name: &str) -> PathBuf {
    static N: AtomicU64 = AtomicU64::new(0);
    dir.join(format!("{file_name}.{}.{}.part", std::process::id(), N.fetch_add(1, Ordering::Relaxed)))
}

/// Returns the path of the asset in `dir`, downloading it first if needed.
///
/// One download at a time per file: a second caller waits, then finds the
/// file already there and verified. The download goes to a temporary
/// `<file>.<pid>.<n>.part`; before the rename the hash is computed again by
/// reading the file back, so what is kept is what was checked.
pub fn ensure(asset: &Asset, dir: &Path, fetcher: &dyn Fetcher, policy: HashPolicy) -> Result<PathBuf> {
    let path = dir.join(&asset.file_name);
    let lock = lock_for(&path);
    let _held = lock.lock().unwrap_or_else(|e| e.into_inner());
    if verify(asset, dir, policy)? {
        return Ok(path);
    }
    if asset.sha256.is_none() && policy == HashPolicy::RequirePinned {
        return Err(VoiceError::Unpinned { name: asset.file_name.clone() });
    }
    fs::create_dir_all(dir)?;
    let part = part_path(dir, &asset.file_name);
    let res = download_to(asset, &part, &path, fetcher);
    if res.is_err() {
        let _ = fs::remove_file(&part);
    }
    res
}

fn download_to(asset: &Asset, part: &Path, path: &Path, fetcher: &dyn Fetcher) -> Result<PathBuf> {
    let file = fs::File::create(part)?;
    let mut w = HashingWriter { inner: io::BufWriter::new(file), hash: Sha256::new() };
    fetcher.fetch(&asset.url, &mut w)?;
    w.flush()?;
    let streamed = hex(&w.hash.finalize());
    let file = w.inner.into_inner().map_err(|e| VoiceError::Io(e.into_error()))?;
    file.sync_all()?;
    drop(file);
    // Read back what is on disk: that is what will be loaded.
    let actual = sha256_of(fs::File::open(part)?)?;
    let want = asset.sha256.as_ref().map(|w| w.trim().to_lowercase()).unwrap_or_else(|| streamed.clone());
    if actual != want || actual != streamed {
        return Err(VoiceError::Checksum { file: path.to_path_buf(), expected: want, actual });
    }
    fs::rename(part, path)?;
    fs::write(record_path(path), &actual)?;
    Ok(path.to_path_buf())
}

/// Both files of a voice; returns the model path.
pub fn ensure_voice(v: &VoiceAssets, dir: &Path, fetcher: &dyn Fetcher, policy: HashPolicy) -> Result<PathBuf> {
    ensure(&v.json, dir, fetcher, policy)?;
    ensure(&v.onnx, dir, fetcher, policy)
}

#[cfg(feature = "download")]
pub use http::HttpFetcher;

#[cfg(feature = "download")]
mod http {
    use super::Fetcher;
    use crate::error::{Result, VoiceError};
    use std::io::Write;

    /// HTTPS through ureq (rustls), honouring `HTTPS_PROXY`.
    pub struct HttpFetcher {
        agent: ureq::Agent,
    }

    impl Default for HttpFetcher {
        fn default() -> Self {
            HttpFetcher {
                agent: ureq::AgentBuilder::new()
                    .try_proxy_from_env(true)
                    .user_agent(concat!("deck-voice/", env!("CARGO_PKG_VERSION")))
                    .build(),
            }
        }
    }

    impl Fetcher for HttpFetcher {
        fn fetch(&self, url: &str, out: &mut dyn Write) -> Result<u64> {
            let err = |m: String| VoiceError::Download { url: url.to_string(), message: m };
            let resp = self.agent.get(url).call().map_err(|e| err(e.to_string()))?;
            let mut body = resp.into_reader();
            std::io::copy(&mut body, out).map_err(|e| err(e.to_string()))
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::cell::Cell;

    struct Fake {
        body: Vec<u8>,
        calls: Cell<usize>,
    }

    impl Fetcher for Fake {
        fn fetch(&self, _url: &str, out: &mut dyn Write) -> Result<u64> {
            self.calls.set(self.calls.get() + 1);
            out.write_all(&self.body)?;
            Ok(self.body.len() as u64)
        }
    }

    fn tmp(name: &str) -> PathBuf {
        let d = std::env::temp_dir().join(format!("deck-voice-test-{}-{name}", std::process::id()));
        let _ = fs::remove_dir_all(&d);
        d
    }

    const HELLO_SHA: &str = "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824";

    #[test]
    fn sha256_known_value() {
        assert_eq!(sha256_of(&b"hello"[..]).unwrap(), HELLO_SHA);
    }

    #[test]
    fn pinned_download_is_verified_and_cached() {
        let dir = tmp("pinned");
        let f = Fake { body: b"hello".to_vec(), calls: Cell::new(0) };
        let a = Asset {
            file_name: "v.onnx".into(),
            url: "https://example.invalid/v.onnx".into(),
            sha256: Some(HELLO_SHA.to_uppercase()),
        };
        let p = ensure(&a, &dir, &f, HashPolicy::RequirePinned).unwrap();
        assert_eq!(fs::read(&p).unwrap(), b"hello");
        ensure(&a, &dir, &f, HashPolicy::RequirePinned).unwrap();
        assert_eq!(f.calls.get(), 1, "second call uses the cached file");

        // A file changed on disk is refused.
        fs::write(&p, b"tampered").unwrap();
        assert!(matches!(ensure(&a, &dir, &f, HashPolicy::RequirePinned), Err(VoiceError::Checksum { .. })));
        let _ = fs::remove_dir_all(&dir);
    }

    #[test]
    fn wrong_download_is_discarded() {
        let dir = tmp("wrong");
        let f = Fake { body: b"evil".to_vec(), calls: Cell::new(0) };
        let a = Asset { file_name: "v.onnx".into(), url: "u".into(), sha256: Some(HELLO_SHA.into()) };
        assert!(matches!(ensure(&a, &dir, &f, HashPolicy::RequirePinned), Err(VoiceError::Checksum { .. })));
        assert!(!dir.join("v.onnx").exists());
        assert!(!dir.join("v.onnx.part").exists());
        let _ = fs::remove_dir_all(&dir);
    }

    #[test]
    fn unpinned_needs_trust_on_first_use() {
        let dir = tmp("tofu");
        let f = Fake { body: b"hello".to_vec(), calls: Cell::new(0) };
        let a = Asset { file_name: "m.bin".into(), url: "u".into(), sha256: None };
        assert!(matches!(ensure(&a, &dir, &f, HashPolicy::RequirePinned), Err(VoiceError::Unpinned { .. })));
        assert_eq!(f.calls.get(), 0, "nothing downloaded without a hash");
        let p = ensure(&a, &dir, &f, HashPolicy::TrustOnFirstUse).unwrap();
        assert_eq!(fs::read_to_string(record_path(&p)).unwrap(), HELLO_SHA);
        // The record now protects the file even under RequirePinned.
        assert!(verify(&a, &dir, HashPolicy::RequirePinned).unwrap());
        fs::write(&p, b"changed").unwrap();
        assert!(verify(&a, &dir, HashPolicy::TrustOnFirstUse).is_err());
        let _ = fs::remove_dir_all(&dir);
    }

    #[test]
    fn voice_urls() {
        let v = piper_voice("it_IT-paola-medium").unwrap();
        assert_eq!(
            v.onnx.url,
            "https://huggingface.co/rhasspy/piper-voices/resolve/main/it/it_IT/paola/medium/it_IT-paola-medium.onnx"
        );
        assert_eq!(v.json.file_name, "it_IT-paola-medium.onnx.json");
        assert!(piper_voice("x_low").is_none());
        assert_eq!(piper_voice("it_IT-riccardo-x_low").unwrap().onnx.file_name, "it_IT-riccardo-x_low.onnx");
        assert!(whisper_model("small").url.ends_with("/ggml-small.bin"));
        assert_eq!(whisper_model("small").sha256.as_deref(), whisper_sha256("small"));
        assert!(whisper_model("medium").sha256.is_none());
    }

    #[test]
    fn pinned_whisper_hashes_are_sha256() {
        for (size, h) in WHISPER_SHA256 {
            if let Some(h) = h {
                assert_eq!(h.len(), 64, "{size}");
                assert!(h.chars().all(|c| c.is_ascii_hexdigit() && !c.is_ascii_uppercase()), "{size}: {h}");
            }
        }
        assert!(whisper_sha256("base").is_some() && whisper_sha256("small").is_some());
        assert!(whisper_sha256("medium").is_none(), "medium is not verified yet");
        assert!(whisper_sha256("huge").is_none());
    }

    /// Sends the body in small pieces, slowly, and counts the calls.
    struct SlowNet {
        body: Vec<u8>,
        calls: std::sync::atomic::AtomicUsize,
    }

    impl Fetcher for SlowNet {
        fn fetch(&self, _url: &str, out: &mut dyn Write) -> Result<u64> {
            self.calls.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
            for chunk in self.body.chunks(16) {
                out.write_all(chunk)?;
                out.flush()?;
                std::thread::sleep(std::time::Duration::from_millis(2));
            }
            Ok(self.body.len() as u64)
        }
    }

    #[test]
    fn two_downloads_of_the_same_model_do_not_clobber_each_other() {
        let d = tmp("parallel");
        let body: Vec<u8> = (0..4096u32).map(|i| (i * 7 % 251) as u8).collect();
        let a = Asset { file_name: "ggml-x.bin".into(), url: "u".into(), sha256: Some(sha256_of(&body[..]).unwrap()) };
        let net = SlowNet { body: body.clone(), calls: Default::default() };
        let results: Vec<Result<PathBuf>> = std::thread::scope(|s| {
            let hs: Vec<_> = (0..3).map(|_| s.spawn(|| ensure(&a, &d, &net, HashPolicy::RequirePinned))).collect();
            hs.into_iter().map(|h| h.join().unwrap()).collect()
        });
        for r in &results {
            assert_eq!(r.as_ref().unwrap(), &d.join("ggml-x.bin"));
        }
        assert_eq!(net.calls.load(std::sync::atomic::Ordering::SeqCst), 1, "downloaded once");
        assert_eq!(fs::read(d.join("ggml-x.bin")).unwrap(), body);
        let left: Vec<_> = fs::read_dir(&d)
            .unwrap()
            .filter_map(|e| e.ok())
            .map(|e| e.file_name().to_string_lossy().into_owned())
            .filter(|n| n.ends_with(".part"))
            .collect();
        assert!(left.is_empty(), "{left:?}");
        let _ = fs::remove_dir_all(&d);
    }
}
