# deck-voice

Nidō's voice. On request it says where a session is and reads an agent's
last answer. It prepares dictated text as a draft and sends it only when you say so. If
you turn it on, it also announces the daemon's events (Phase 4). The input side is the prototype of
Phase 5. It is a standalone Rust crate: it has an empty `[workspace]` in its own `Cargo.toml` and the
integration session connects it to the Tauri app.

**It speaks and understands Italian only.** The spoken phrases below are quoted as they are said, with an
English gloss.

The pilot's scope is in [`docs/VOICE-PILOT.md`](../../../docs/VOICE-PILOT.md) and this crate
follows it:

- automatic announcements are off by default;
- status and reading the last answer are two distinct actions;
- dictated text becomes an editable draft, with a recipient and explicit send;
- voice approvals are post-pilot: there is an option, off by default.

The contract with the daemon is in [`docs/desk-protocol.md`](../../../docs/desk-protocol.md); the types the
voice needs are in `src/types.rs`.

## What it does

**Automatic announcements (off by default).** With `QueueConfig.auto_announce` at `false` (the
default) `journal` events only serve to track permissions opened and closed, and the voice
says only what the user asks. When the user turns them on explicitly
(`QueueConfig::announcing()`, app settings), events become sentences in Italian:

| Event | Sentence (default) |
|---|---|
| `needs_you` (permission) | "Il programmatore di checkout api chiede il permesso di eseguire enne pi emme test." (The coder of checkout api asks permission to run npm test.) |
| `needs_you` (question, input, error) | "L'agente principale di checkout api ti fa una domanda." (The main agent of checkout api has a question for you.) … |
| `task_done` | "Il task principale di checkout api è finito, in un minuto e cinque secondi. Costo: quindici centesimi." (The main task of checkout api is done, in one minute and five seconds. Cost: fifteen cents.) |
| `subagent_done` | "L'esploratore ha finito: mappa i percorsi di retry dei pagamenti." (The explorer is done: map the payment retry paths.) |
| several `subagent_done` close together | "Tre subagenti di checkout api hanno finito." (Three subagents of checkout api are done.) |
| `subagent_started`, `session_ended` | off by default, turned on in the configuration |

Queue rules (`src/queue.rs`):

- one announcement at a time, with at least 300 ms of silence between two;
- priority `needs_you` > `task_done` > `subagent_done`; replies to voice commands go before everything;
- `subagent_done`s wait 700 ms and are merged with others in the queue, including those that arrived
  while the voice was speaking;
- `permission_closed` (or a `permission` event no longer `open`) removes that request's
  announcements from the queue and interrupts the current one, if it concerns it; a `needs_you` arriving after
  closure is ignored;
- at most 12 announcements a minute (`needs_you` excluded); what waits too long is dropped
  (`subagent_done` after 20 s, `task_done` after 60 s, `needs_you` after 2 minutes);
- **silent**: announces nothing; **muted** (for a time or until further notice): interrupts and
  discards, but answers voice commands;
- "ripeti" (repeat) repeats the current or last announcement;
- events and `needs_you` reasons to announce, cost yes/no, times and limits are in `QueueConfig`
  (serde: loads from TOML or JSON).

**`speaking` events.** `VoiceService` (`src/service.rs`) calls a callback with
`VoiceEvent::Speaking(SpeakingEvent { node_id, state })` at the start and end of each announcement,
for each node that "speaks" (several nodes for a merged burst). `SpeakingEvent` already serializes as
`{"nodeId": "...", "state": "start" | "end"}`: the app forwards it as the Tauri event `voice://speaking`.

**Sentences.** They are in [`voice/it.toml`](voice/it.toml) (included in the binary): roles, sentences per event,
actions per tool (`Bash` → "eseguire {comando}", run {command}; `Edit` → "modificare {file}", edit {file}…), replies to
commands and a pronunciation lexicon. A user file with the same tables overrides only the keys
it contains (`Templates::italian_with_overrides`); an unknown placeholder is an error.

**Pronunciation.** Before being read, titles, folders and commands go through `src/pronounce.rs`:
`npm` → "enne pi emme", `src/auth/session.test.ts` → "session punto test punto ti esse",
`refreshToken` → "refresh Token", `checkout-api` → "checkout api", flags and URLs shortened, numbers in
words. Numbers, durations and costs in Italian are in `src/italian.rs` ("ventitré", "un'ora e tre
minuti", "un dollaro e quarantanove").

**Voice commands.** `commands::parse` turns a transcript into a `Command`:

| Said | Command |
|---|---|
| "a che punto siamo?", "a che punto siamo con il checkout?", "come va il login?", "stato" (where are we?, where are we with checkout?, how is login going?, status) | `Status { query }` |
| "leggi l'ultima risposta", "leggimi la risposta", "cosa ha risposto?" (read the last answer, what did it answer?) | `ReadLast` |
| "stop", "fermati", "basta così" (stop, that's enough) | `Stop` |
| "scrivi: …", "digli che …", any other sentence (write: …, tell it that …) | `Text` (becomes a draft) |
| "invia", "invialo", "manda il messaggio" (send) | `Send` (sends the draft) |
| "conferma", "sì" / "annulla", "no", "lascia stare" (confirm, yes / cancel, no, leave it) | `Confirm` / `Cancel` |
| "porta in primo piano", "mostrami la finestra", "focus" (bring to front, show me the window) | `Focus` |
| "silenzio", "zitto", "silenzio per cinque minuti", "per mezz'ora" (quiet, quiet for five minutes, for half an hour) | `Silence { duration }` |
| "riattiva la voce", "puoi parlare" (turn the voice back on, you can talk) | `Unmute` |
| "ripeti", "come?", "cosa hai detto?" (repeat, sorry?, what did you say?) | `Repeat` |
| *post-pilot:* "approva", "consenti", "procedi" (approve, allow, proceed) | `Approve` |
| *post-pilot:* "nega", "rifiuta", "nega perché i test sono lenti" (deny, refuse, deny because the tests are slow) | `Deny { message }` |
| *post-pilot:* "approva tutto", "approvali tutti" (approve all) | `ApproveAll` (asks for confirmation) |

A command must be the whole sentence, apart from fillers and courtesies: "approva e poi lancia i test"
(approve and then run the tests) is free text, not an approval. The parser tolerates capitals, accents,
punctuation, fillers ("ehm", "allora", "per favore"), one or two wrong letters in long words ("aprova")
and the sentences whisper invents on silence ("Sottotitoli creati dalla comunità Amara.org"), which give `None`.
"Sì" and "no" on their own only count as confirmation or cancellation, never as approval.

`router::Router` turns the command into actions for the app.

- **Status** (`Action::Status`). If there is a query, it answers for the sessions whose folder or
  title contains it; otherwise for the selected node. If several sessions match, even from
  the same project, it asks which with `Action::ChooseSession` and "Ci sono due sessioni: …
  Quale intendi?" (There are two sessions: … Which do you mean?). Possible states are: working, waiting for you,
  finished, idle, unavailable.
- **Reading the last answer** (`Action::ReadAnswer`, then `Router::readback` →
  `Action::Readback`). It is an action separate from status and stops with "stop". Without daemon 1.1 the
  source is `Node.lastMessage`, a preview of at most 1000 characters:
  the voice says so ("Ho solo un'anteprima dell'ultima risposta di …", I only have a preview of the last answer of …) and `preview: true` tells
  the app. Code isn't read ("qui c'è del codice, non lo leggo", there's code here, I won't read it) and Markdown marks
  are removed. `ReadSource::Final` is ready for the whole answer, which since contract 1.1 is
  requested with `GET /desk/v1/nodes/{id}/answer` (`plain` is the text to read, `complete` says whether it is
  whole). The app wires it in `desktop/src-tauri/src/voice/`, and `Input::Readback` marks the sentence
  so the app emits `voice://readback`.
- **Dictation** (`Action::Draft`). Dictated text becomes a draft with a recipient, that is the
  node selected at that moment, and the app shows it editable (`edit_draft`,
  `retarget_draft`, `discard_draft`). Sending (`Action::SendText`) happens only with "invia" or
  "conferma", or with the app's button (`send_draft`), and always goes to the draft's
  recipient, even if another node was selected in the meantime. If the recipient wasn't
  chosen or is no longer in the tree, the draft stays and the voice asks you to select it again. The
  text never goes to the foreground window. "Inviato." (Sent) is said by the app, and only when the daemon
  confirms `sent`: the `fallback: clipboard` fallback is a stated copy, not a delivery.
- **Voice approvals** (post-pilot). They are off by default (`RouterConfig.voice_approvals`):
  "approva", "nega" and "approva tutto" only get "Le approvazioni a voce non sono attive:
  rispondi dal deck." (Voice approvals aren't active: answer from the deck.) With the option on they produce `Decide` with `Decision { by: "voice" }` on the
  open permission of the selected node; if no node is selected and there is only one open
  permission, that one is used. "Approva tutto" waits for "conferma" for 15 s and approves only the requests
  still open. Dictating text never approves anything.
- **Other actions**: `Focus`, `Mute`/`Unmute`/`Repeat`/`StopSpeaking` for the service, and `Say` with
  the reply to speak.

## Engines

| | Trait | Implementations |
|---|---|---|
| Synthesis | `tts::TtsEngine` (`synth(text) -> Pcm`) | `PiperTts`: the `piper` program launched per sentence (`--model … --config … --output_raw`, text on stdin, 16-bit PCM on stdout), with a timeout and no console window on Windows; `SilentTts`: silence as long as the sentence (tests, machines without Piper) |
| Audio output | `audio::AudioSink` | `RodioSink` (feature `playback`); `TimedSink`: doesn't play, but lasts as long as the audio |
| Recognition | `stt::SttEngine` (`transcribe(&Pcm) -> String`) | `WhisperCli`: `whisper-cli -m <model> -l <language> -nt -np --prompt <commands> -f <wav>` on a temporary 16 kHz WAV (the app passes its own language); `WhisperRs` (feature `whisper-rs`): whisper.cpp in-process, model loaded once; `FixedStt` for tests |
| Microphone | — | `capture::PushToTalk` (feature `capture`, cpal): `start()` on key press, `stop() -> Pcm` on release, at most 30 s |

Changing engine means writing another implementation of the trait. `vad::Vad` trims the silence
before and after a recording and discards those without voice, so whisper doesn't transcribe silence.
`stt::ModelSize::recommend(cpu, memory, gpu)` chooses `base`, `small` or `medium`.

**Voices and models** are downloaded when the caller asks for them (`assets::ensure`, `ensure_voice`; the app does it for the
transcription model only after “Download the model” in its settings), into a `.part` file
renamed only if the SHA-256 matches; next to the file stays `<file>.sha256`, checked at every start.
With a hash pinned in the configuration the file must match; without it, the `RequirePinned` policy
(default) refuses the download and `TrustOnFirstUse` keeps what arrives the first time. The HTTPS
download is in the `download` feature (ureq + rustls, honors `HTTPS_PROXY`); where to save files is up to
the app (Tauri's data folder). `assets::ITALIAN_VOICES` lists the voices in order of
preference: `it_IT-serena-high`, `it_IT-paola-medium`, `it_IT-riccardo-x_low`.

## Features

| Feature | What it adds | Needed to build |
|---|---|---|
| (none) | everything except audio, microphone, download and whisper-rs | — |
| `playback` | `audio::RodioSink` | on Linux the ALSA headers (`libasound2-dev`) |
| `capture` | `capture::PushToTalk` | same |
| `download` | `assets::HttpFetcher` | — |
| `whisper-rs` | `stt::WhisperRs` | `cmake` and `clang` (builds whisper.cpp) |

## Trying it

```sh
cargo test                       # no sound card, microphone, network or model
cargo clippy --all-targets --all-features

# in another terminal, the mock daemon
cd backend && go build -o agentctl ./cmd/nido/agentctl && ./agentctl desk-mock --speed 4

cargo run --example demo                         # prints sentences with timings
cargo run --example demo -- --annunci            # with automatic announcements
cargo run --example demo -- --approvazioni       # with voice approvals (post-pilot)
cargo run --example demo -- --socket <path of the mock's socket>
cargo run --features playback --example demo -- --piper piper --voice it_IT-paola-medium.onnx
```

The demo connects to `/desk/v1/events` (TCP or unix socket, with reconnection and `Last-Event-ID`),
and prints every event, the spoken sentence, the `voice://speaking` events and the latency from the arrival
of the event. Lines written on stdin act as transcripts:

- "a che punto siamo?" and "leggi l'ultima risposta" read status and preview from the tree;
- a free sentence prints the DRAFT with the recipient, and "invia" sends it to `/nodes/{id}/text`
  (the demo says whether the daemon sent it or it is only a copy to the clipboard);
- "primo piano" asks for the focus target;
- with `--approvazioni`, "approva" sends `POST /desk/v1/permissions/{id}` with
  `{"decision":"allow","by":"voice"}`.

The "selected" node is that of the last `needs_you`, or the one chosen with `:sel <nodeId>`.
Without `--voice` (or `DECK_VOICE_PIPER_MODEL`), or if Piper doesn't start, it uses `SilentTts`.

## Integration in the app

Done in `desktop/src-tauri/src/voice/` (events and commands in `docs/desk-voice-app.md`). The scheme:

1. The app's SSE client passes `journal` and `permission` to `VoiceHandle::journal` / `::permission`
   (`sse::Parser` and `sse::decode` can be reused).
2. The `VoiceService::start` callback forwards `VoiceEvent::Speaking` as `voice://speaking`.
3. Settings → `Input::SetConfig` (automatic announcements are turned on with
   `auto_announce: true`, an explicit user choice), `SetSilent`, `SetVolume`;
   voice approvals → `Router::set_config`. Mute from the tray → `Input::Mute`.
4. Push-to-talk: global shortcut → `PushToTalk::start/stop` → `Vad::trim` → `SttEngine` →
   `commands::parse` → `Router::route`, with the selected node, the nodes of the `tree`
   (`sse::DeskEvent::Tree { nodes, .. }` or `readout::nodes_from_tree`) and `Tree.permissions`.
5. Dispatching the actions:
   - `Draft` shows the editable preview with the recipient and a Send button
     (`Router::send_draft`); `DraftDiscarded` hides it;
   - `SendText` goes to the daemon: the app says "Inviato." only with `status: "sent"`, while `fallback`
     is shown as a copy;
   - `Status`, `Readback` and `Say` go to `VoiceHandle::send(Input::Reply { text, node_id })`;
     `StopSpeaking` goes to `Input::Skip`;
   - `Focus` and `Decide` go to the daemon (`Decide` only with voice approvals on).

## What remains to verify

- **Complete final answer.** Wired: the app asks `GET /desk/v1/nodes/{id}/answer` (contract
  1.1) and reads it with `ReadSource::Final` (`Router::readback`, `readout::readback_for`); if the
  daemon gives only a preview or a cut text, the voice says so. The real daemon must be tried with
  a real Claude session.
- **Delivery to the right recipient.** The router sends the text only to the draft's node, but that it
  arrives once at the expected session (two open sessions, window change) must be tried
  on the real app and daemon.

- **H10, the `it_IT-serena-high` voice.** It couldn't be checked: from the container the network doesn't
  reach the Piper voice catalog. In the catalog I know there are `it_IT-paola-medium` and
  `it_IT-riccardo-x_low`; I'm not sure `serena` exists. The voice is configurable
  (`PiperConfig.model`, `assets::piper_voice(id)`) and the preference list tries `serena-high`,
  then `paola-medium`. To do: look at rhasspy/piper-voices' `voices.json`, choose the voice
  and **pin the SHA-256** of its `.onnx` and `.onnx.json` (the catalog only gives MD5).
- **SHA-256 of the whisper models** (`ggml-base/small/medium.bin`): to be pinned the same way.
- **Real Piper**: protocol tested with a fake `piper` (shell script). To be tried with the real
  binary on Windows and macOS: the flag names (`--output_raw`, `--length_scale`) are those
  of Piper in C++; another build adapts with `extra_args`. Latency: Piper loads the voice for every
  sentence; if on the two PCs the 1.5 s of the Phase 4 criterion is exceeded, the next step is a
  persistent Piper process.
- **whisper**: `WhisperRs` compiles (whisper.cpp included) but hasn't been run with a model;
  `WhisperCli` is tested with a fake `whisper-cli`. Command accuracy and timings (Phase 5
  criteria) are to be measured on the two PCs.
- **Real audio and microphone**: `RodioSink` and `PushToTalk` compile on Linux, but the container has
  neither a sound card nor a microphone. On macOS the app needs `NSMicrophoneUsageDescription` and the microphone
  entitlement.
- **Windows and macOS**: no build tried; the specific code is only `CREATE_NO_WINDOW` for
  external processes and the lookup of `piper.exe`/`whisper-cli.exe`.
