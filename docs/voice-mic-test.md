# Test of the microphone and push-to-talk (Mac and Windows)

Short procedure for the first real test of voice input: shortcut, microphone, whisper.cpp,
draft. In the development container all of this runs only with fake engines; here it is tried on the real
computer. Note OS and version, whisper model, and for each step "ok", "no" or what happened.

## 1. Build with voice

The audio features are off by default. The test needs `voice-audio` (speakers and
microphone) and `voice-download` (downloads the model from Settings → Dictation → "Download the model").

```sh
cd desktop
npm ci && npm run sidecar
npm run tauri build -- --features voice-audio,voice-download
```

whisper.cpp in one of two forms:

- **External `whisper-cli`** (simplest): macOS `brew install whisper-cpp`; Windows the
  `whisper-bin-x64` zip from the whisper.cpp releases, with `whisper-cli.exe` in the `PATH` or next to the app.
  Alternatively put the path in `whisperProgram` in the settings.
- **In-process**: add the `voice-whisper-rs` feature. It builds whisper.cpp, so you need
  `cmake` and a C/C++ compiler (Xcode Command Line Tools on Mac, Visual Studio Build Tools on
  Windows).

On the Mac the microphone permission applies to the signed `.app` **bundle** (`Info.plist` with
`NSMicrophoneUsageDescription`, entitlement `com.apple.security.device.audio-input`). With
`npm run tauri dev` the request is attributed to the terminal: fine for a quick try, but
the permission test is done on the packaged app.

## 2. The whisper model

The model is downloaded, when you press "Download the model" in Settings → Dictation, into `models/` inside the app's data folder, and is kept only
if the SHA-256 matches the pinned one. For `base` and `small` the hashes are pinned in the code
(`WHISPER_SHA256` in `desktop/crates/deck-voice/src/assets.rs`); you just choose the size:
`"whisperSize": "small"` (or `"base"`). For `medium` the hash isn't pinned: the download is
refused and `voice://status` says so (`sttError`), unless you give it with `"whisperSha256"`.

Without `whisperSize` the app downloads the quantized copy (`small-q5_1`, or `base-q5_1` on a small
machine), also with a pinned hash. Measurement of 19 December 2026 (Linux, whisper.cpp in-process,
4 threads): loaded model 478 MB for `small`, 195 MB for `small-q5_1` and 70 MB for `base-q5_1`.

During a transcription whisper.cpp adds working memory, mostly for the encoder. By default it
always encodes a 30-second window, even for two words. Since 20 December Nidō has it encode
only the length of the audio plus about 5 s of margin (`audio_ctx` with 256 frames of margin, both
in-process and with `whisper-cli`, which gets `-ac`).

Measurements of 20 December 2026, Linux, release build, `small-q5_1`, 4 threads. Process peak and
transcription time with sentences read by espeak-ng:

| Audio | full 30 s | Margin 256 |
| --- | --- | --- |
| "A che punto siamo?" (~1 s) | 680 MB, 3.9 s | 394 MB, 0.8 s |
| 6 s sentence | 680 MB, 3.9 s | 451 MB, 1.5 s |
| 15.6 s sentence | 682 MB, 4.6 s | 562 MB, 2.9 s |

Quality with real voice, without a microphone: 35 sentences read in Italian from the FLEURS `dev` set (5–20 s) and
10 sentence starts cut at 2–3 s, like a short command. On whole sentences the wrong words are
8.3% with full 30 s, 8.8% with margin 128 and 8.5% with 256 and 384. On the short starts, with margin
128 two out of ten come out repeated ("Infine. Infine.") and one takes 4 s instead of 0.7; with 256, 384 and
512 no repetition. With 64 frames even espeak-ng's "A che punto siamo?" became "La che punto
siamo?".

The margin was 128 in the first version. On the Intel Mac (see PR #84), with the real microphone and
margin 128, "A che punto siamo?" came out repeated three times and in 5.05 s instead of 3.91; in the long
sentence part of the beginning disappeared. The peak had dropped from 807 to 549 MB and from 814 to 675 MB. Margin 256
hasn't been tried on the Mac yet.

Flash attention was tried and discarded: it removes another 120–240 MB but doubles the time on CPU and changes
words in long sentences.

The quality of `small-q5_1` against `small` with a real voice hasn't been compared yet: the sentences read by espeak-ng came out similar, but you can't judge from that
synthetic voice. To go back to the full model: `"whisperSize": "small"`. Whoever already has
`ggml-small.bin` in the models folder downloads the quantized copy from the same button; the old
file stays on disk and can be deleted.

Alternatively you can download the file by hand, check it with `shasum -a 256 ggml-small.bin`
(Windows: `Get-FileHash ggml-small.bin`) and point to it with `"whisperModel": "<path>"`.

With `voice-whisper-rs` the model enters memory only at the first press of the key and leaves it after
5 minutes without dictation. To note in the test: the time of `voice: speech model loaded in … ms`
in the log; whether the first sentence arrives late compared to the following ones; the app's memory (Activity
Monitor or Task Manager) before the first dictation, right after and after 5 minutes of pause. On the
Mac the full procedure, with a script that measures every process, is in `docs/ram-mac-test.md`.

The settings are in `settings.json` in the app's configuration folder
(`dev.nido.desktop`: on macOS in `~/Library/Application Support/`, on Windows in
`%APPDATA%\`). Change them with the app closed. Compare `base` and `small` (VOICE-PILOT): note for
both the time from releasing the key to the draft.

Only the model goes over the network, once. Audio stays on the computer: no external service.

## 3. Microphone permission

**macOS (Intel, macOS 26).**

1. Start the app. The first press of the shortcut opens the system prompt with the text of
   `NSMicrophoneUsageDescription`. Answer "Allow".
2. If the prompt doesn't appear: System Settings → Privacy & Security → Microphone, the app
   must be there and enabled. To start over: `tccutil reset Microphone dev.nido.desktop`.
3. Refuse once on purpose: the press must give a readable error in the UI
   (`voice://listening` with `error`), not a frozen app.

**Windows 11.**

1. Settings → Privacy & security → Microphone: "Microphone access" and "Let desktop apps access your
   microphone" on.
2. Turn the second switch off and press the shortcut: readable error, no freeze.
   Turn it back on and restart the app.

## 4. Shortcut and dictation

Default shortcut: `CommandOrControl+Shift+Space` (⌘⇧Space on Mac, Ctrl+Shift+Space on
Windows). It can be changed in the voice settings.

Voice commands and spoken sentences are Italian only. With two Claude Code sessions open, one selected in the deck:

1. The voice settings show `stt` ready and the shortcut registered.
2. Hold, say "a che punto siamo?" (where are we?), release: listening indicator on and off
   right away, then the status of the selected session.
3. Hold and dictate "scrivi: aggiungi il test del logout" (write: add the logout test): the **editable draft
   with the recipient visible** appears. Nothing leaves until you send it.
4. Switch to another window or tab, then say "invia" (send) or press the Send button: the text arrives **once**
   at the draft's session, not the foreground one. With a session that doesn't accept
   direct send: copy stated, draft kept, nothing pasted.
5. Say "approva" (approve; voice approvals off): only a reply, no draft, no
   decision. "Approva e poi lancia i test" (approve and then run the tests) becomes a draft, not an approval.
6. Press and release without speaking: no draft, no invented text.
7. Hold while the previous transcription is in progress: the microphone turns back on right away and
   the second sentence isn't lost.
8. Hold more than 30 seconds: recording stops at 30 s.
9. Change the shortcut to one already used by another app: the UI shows `pttError`.
10. Hold the key long: the key's auto-repeat must not restart the
    recording.

To note: release → draft latency, Italian sentences and technical terms gotten wrong (repo names,
"npm", "refresh token"), and whether the shortcut works with the app in the background and in full screen.
