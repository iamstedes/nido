# Memory test on the Mac

Procedure to measure how much RAM Nidō uses on a real Mac and to compare the quality of
dictation between the full whisper model (`small`) and the quantized one (`small-q5_1`), today's
default. On Linux (PR #64): loaded model 478 MB (`small`) and 195 MB (`small-q5_1`), daemon at
rest 20 MB. On an Intel Mac section 2 was run on 19 December 2026: the result is at the bottom.

Note: Mac model, processor (Intel or Apple), macOS version, build commit.

## 1. Build

From the PR branch, with whisper.cpp inside the app and the model download:

```sh
cd desktop
npm ci && npm run sidecar
npm run tauri build -- --bundles app --features voice-audio,voice-whisper-rs,voice-download
```

It is a **release** build: the RAM of a `--debug` build isn't what people will have. You need
`cmake` and the Xcode Command Line Tools (see `docs/voice-mic-test.md`). The app is in
`src-tauri/target/release/bundle/macos/`.

Before starting it:

- in the settings (`~/Library/Application Support/dev.nido.desktop/settings.json`, with the app
  closed) `"daemonMode": "serve"`, so the real daemon runs and not the demo's mock one; or
  "Use my agents" from the first-run screen;
- `"whisperSize"` absent or `""`: the app downloads `ggml-small-q5_1.bin` (190 MB) at first launch;
- two Claude Code sessions open, as in the dictation test.

## 2. Memory at five moments

The script `desktop/scripts/mem-mac.sh` prints the memory of every Nidō process: the app, the daemon
(`agentctl`), the window's WebKit processes and possibly `whisper-cli`. It reports two numbers:
RSS and "footprint", which is the value of the "Memory" column of Activity Monitor. Each measurement is
appended to `mem-mac.log` in the folder you run it from.

Nidō's WebKit processes don't carry its name: the script recognizes them because they are born after the
baseline. So, **before the baseline, close Safari, Mail and the other apps that show
web pages**, and don't open them during the test.

| Step | What to do | Command |
|---|---|---|
| 0 | Nidō closed, other web apps closed | `scripts/mem-mac.sh baseline` |
| 1 | Start Nidō, wait for the model to be downloaded and voice ready (about 1 minute later) | `scripts/mem-mac.sh start` |
| 2 | Open the session list and one inspector, then go back to the pill | `scripts/mem-mac.sh panels` |
| 3 | Dictate a sentence (hold ⌘⇧Space, speak, release), wait for the draft, discard it | `scripts/mem-mac.sh after-dictation` |
| 4 | Don't dictate for 6 minutes | `scripts/mem-mac.sh after-pause` |
| 5 | Leave Nidō open for an hour of normal work with real sessions | `scripts/mem-mac.sh after-one-hour` |

What to expect:

- at step 1 the app **doesn't** contain the model: its memory is that of the interface alone;
- at step 3 the app grows by about 200 MB (model `small-q5_1` loaded) plus what remains of the
  computation state;
- at step 4 it returns close to step 1;
- the daemon stays around 20–30 MB at every step; if it grows a lot after an hour, note it.

The app log is in `~/Library/Logs/dev.nido.desktop/`; the useful line is
`voice: speech model loaded in … ms`. The release after the pause (`deck-voice: speech model released
after 300s unused`) goes to stderr and not to the file: you only see it starting the app from Terminal.
Step 4 verifies it anyway, because memory must drop.

The script hasn't been tried on a Mac, only on Linux with fake processes. In particular the format of
`footprint` isn't verified: if the column shows `-`, read the "Memory" column of
Activity Monitor for the same PIDs and write it down by hand.

## 3. Quality: `small-q5_1` against `small`

The same sentences with the two models, said by the same person in the same place. For each sentence,
note the draft text as it is and the time from releasing the key to the draft. Say them in the language
the app is set to; the ones below are Italian.

1. "A che punto siamo?"
2. "Scrivi: aggiungi il test del logout."
3. "Rinomina la funzione e aggiorna i test che la usano."
4. "Controlla che npm run build passi anche senza il refresh token."
5. "Apri la pull request su main e chiedi la revisione."

First round with the default model (`small-q5_1`). Then close Nidō, put `"whisperSize":
"small"` in the settings, restart (it downloads `ggml-small.bin`, 488 MB, if it isn't there already) and repeat
the five sentences. Also repeat step 3 of section 2 with `small`, to get the memory
difference on the same Mac.

Result to report: how many sentences are identical between the two models, which words only
`small-q5_1` gets wrong, the time difference. If `small-q5_1` gets wrong sentences that `small` recognizes, the
default model must go back to `small` (one line in `default_size`,
`desktop/src-tauri/src/voice/engines.rs`).

## Result of 19 December 2026 (Intel Mac)

MacBook Pro 16,1, Intel i7-9750H, 16 GB, macOS 26.7.4. Release build of `de09594`,
`daemonMode: serve`, default model `small-q5_1`. Section 2 run; section 3 not.
Footprint in MB ("Memory" column of Activity Monitor), from the script:

| Moment | App | Daemon | WebKit (GPU + Networking + WebContent) | Total |
|---|---|---|---|---|
| Start | 34 | 12 | 46 | about 92 |
| After the panels | 35 | 37 | 76 | about 148 |
| After dictation | 232 | 36 | 100 | about 368 |
| After 6 minutes of pause | 46 | 34 | 84 | about 165 |
| After one hour | 51 | 35 | 78–85 | about 165–172 |

- The model loads at dictation (242–281 ms) and is freed after 300 s without use: three
  loads and three releases in the test. The app goes from 35 to 232 MB and back to 46 MB.
- The daemon rises from 12 to 34–37 MB after using the panels and stays there for an hour.
- Before the "after dictation" measurement other actions were done in the interface: WebKit's growth
  must not be attributed to dictation alone.
- "A che punto siamo?" was transcribed correctly.
- The script works on macOS, footprint column included.

Not measured or uncertain: the comparison with `small` (quality and memory: the 478 vs 195 MB remain
Linux measurements); the peak during transcription (whisper.cpp declares about 524 MB of working buffers
beyond the model; since 20 December the encoder works only on the length of the audio plus a margin and on Linux the
peak drops from 680 to 394–562 MB, see [voice-mic-test.md](voice-mic-test.md)); Apple Silicon. After one hour a second WebKit Networking process of 7 MB appears that
might belong to another app, hence the range. In two measurements there is an extra process under
`Nidō.app` of less than 1 MB, of unverified origin (perhaps an `agentctl` command launched
by the app).

## 4. Where to report the results

The lines of `mem-mac.log` and the sentences of section 3 in the PR or in the tests of
`desktop/README.md`, keeping Intel Macs and Apple Silicon separate. Remove paths and personal
names from the log before pasting it.
