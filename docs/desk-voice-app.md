# Voice in the app: interface between the Tauri core and the UI

Working specification for wiring the `desktop/crates/deck-voice` crate into the app. It splits it in two:
the **core** (Rust, `desktop/src-tauri/src/voice/`) and the **UI** (Svelte, `desktop/src/`). Whoever changes
a name or a field here agrees it with the other side and updates this file in the same PR.

Product rules (from `docs/VOICE-PILOT.md` and `AGENTS.md`):

- automatic announcements **off** by default; voice approvals off (post-pilot);
- dictation becomes an editable **draft** with the recipient visible; it is sent only with
  an explicit action. If the recipient disappears or is ambiguous, the draft stays and you are asked to
  choose it again. Never a send or a paste into the active window;
- status and reading the answer are separate actions; reading uses
  `GET /desk/v1/nodes/{id}/answer` (contract 1.1) and says if it is only a preview;
- audio and transcription stay on the computer.

## Events (core → UI)

| Event | Payload | When |
|---|---|---|
| `voice://speaking` | `{ nodeId: string \| null, state: "start" \| "end" }` | start and end of every spoken sentence (announcement, answer, readback); `nodeId` is the agent being talked about, for the animation; `null` for a sentence without an agent (reply to a command, project announcement): no node animation |
| `voice://draft` | `{ text, nodeId \| null, target \| null, needsTarget: bool }` or `null` | the draft changes **from the core**: dictated, recipient lost (from `tree` or from a `404`), `null` after a `sent` send or a discard by voice. After `fallback` the draft stays. **No echo** of changes made by the UI (`voice_edit_draft`, `voice_retarget_draft`, `voice_discard_draft`), except when the core moves the recipient: a subagent becomes the session's main agent, and the draft arrives with the root's `nodeId` and `target` |
| `voice://listening` | `{ state: "start" \| "end" \| "error", message?: string }` | microphone on and off, right at press and release; transcription follows separately (one at a time, in order), and its error arrives later as `error` (`message` in the app's language, to show) |
| `voice://readback` | `{ nodeId, state: "start" \| "end" \| "stopped", preview: bool }` | reading of an answer; `stopped` if interrupted (`voice_stop`, "stop", push-to-talk) |
| `voice://status` | `VoiceStatus` (below) | at startup, when the engines change and after `voice_settings` |
| `voice://choose` | `{ nodeIds: string[] }` | the spoken "a che punto siamo con X?" (where are we with X?) matches several sessions: the UI highlights them and has you choose (then `voice_select`) |
| `voice://sent` | `{ nodeId, result: TextResult \| null, error: { status, message } \| null }` | only for sends **spoken** ("invia", "conferma": send, confirm), which don't go through a command. `result` is like that of `voice_send_draft` (with `copied`/`copyError`, below) |

`target` is the recipient's label built by the core (`folder · title (Claude|Codex)`)
when the node is in the `tree`; with `null` the UI builds it itself. `needsTarget` is true if the
recipient is missing or no longer in the `tree`.

`VoiceStatus`:

```ts
{ tts: "ready" | "missing" | "off", stt: "ready" | "missing" | "off",
  announcements: boolean, voiceApprovals: boolean,
  ptt: string,          // the shortcut registered now, "" if none
  pttError?: string,    // why it isn't registered (invalid, already taken)
  sttError?: string,    // why stt isn't ready (model, SHA-256, microphone) or what it is doing (download)
  sttDownload?: true }  // the model isn't on this computer and `voice_download_model` would fetch it
```

`off`: the build doesn't have the audio feature (`voice-playback` for `tts`, `voice-capture` for `stt`).
`missing`: the feature is there but the model, the program (`piper`, `whisper-cli`) or the device is missing.
With `stt` other than `ready` the UI disables the push-to-talk button and says why. With `tts`
other than `ready` the voice runs with a mute engine and **doesn't** emit `speaking` or `readback`:
no "I'm speaking" for a sentence nobody hears. `voice_status` returns the sentence anyway.

The spoken draft and the written draft are **the same**: the UI keeps it in the store (`draft`,
`store.svelte.ts`) and the core syncs it with `voice://draft` and the commands below.

## Commands (UI → core)

Errors are `{ status, message }` as for the other commands (`status` 0 if local).

| Command | Arguments | Returns | Effect |
|---|---|---|---|
| `voice_snapshot` | — | `{ status: VoiceStatus, draft: VoiceDraft \| null, ptt: string }` | what arrived before the listeners |
| `voice_settings` | `{ settings: { announcements, voiceApprovals, ptt } }` | — | saves (in `settings.rs`) and applies; `ptt` is the global shortcut (pressed/released), `""` for none. Error if invalid or taken. **Only** this command changes these three fields: `save_settings` ignores them |
| `voice_download_model` | — | — | the person asked for the transcription model: rebuilds the engines, downloading it if it's missing. Nothing else downloads it. Progress and errors arrive with `voice://status` |
| `voice_select` | `{ nodeId \| null }` | — | the node selected in the deck: dictation, "where are we" and "read" from the shortcut concern it |
| `voice_ptt` | `{ down: bool }` | — | push-to-talk from a UI button, like the shortcut |
| `voice_edit_draft` | `{ text, nodeId }` | — | text edited by hand. Without a draft it creates one for `nodeId`; with a draft for another recipient → `409` (changing it is only `voice_retarget_draft`). Empty `text` discards |
| `voice_retarget_draft` | `{ nodeId \| null }` | — | explicit choice of a new recipient |
| `voice_send_draft` | — | `TextResult` + `copied?`, `copyError?` | explicit send: **one** `POST …/text` to the draft's recipient, never retried by itself. `sent` clears the draft; `fallback: clipboard` keeps it. With copy in the core (`Voice::set_copy`) the core copies the text and adds `copied: bool` and, if it fails, `copyError: string`; the voice says "copied" only with `copied: true`. Without `copied` the UI does the copy, and the voice only says it couldn't send it. No draft, empty text or `needsTarget` → `409` without a request; node unknown to the daemon → `404` and `voice://draft` with `needsTarget`; daemon unreachable or timeout → error, the draft stays |
| `voice_discard_draft` | — | — | discards |
| `voice_read_answer` | `{ nodeId }` | `{ preview: bool }` | reads the answer: `GET …/answer`, `plain`; whole only with `complete` and `source` `hook`/`transcript`, otherwise it calls it a preview. Without `…/answer` (daemon 1.0) it reads `lastMessage` as a preview |
| `voice_stop` | — | — | stops what it is saying |
| `voice_status` | `{ nodeId \| null }` | `string` (the spoken sentence) | says the status of the selected session, or of the project |

## Engines and settings

Features of `desktop/src-tauri` (off by default): `voice-playback` (Piper + speakers),
`voice-capture` (microphone), `voice-whisper-rs` (whisper.cpp in-process), `voice-download`;
`voice-audio` = playback + capture, the one for a pilot build. `piper` and `whisper-cli` are
external programs looked up next to the app and in the `PATH`.

With `voice-whisper-rs` the whisper model isn't loaded at startup. It is loaded at the first press of the
dictation key, while you speak, and freed after 5 minutes without dictation (`LAZY_IDLE` in
`crates/deck-voice/src/stt.rs`). `ggml-small.bin` takes hundreds of MB of RAM: keeping it always
loaded weighed even when nobody was dictating. The cost is a load at the first dictation after
a pause, which appears in the log as `voice: speech model loaded in … ms`. If the model doesn't load
and `whisper-cli` is installed, transcription moves to `whisper-cli`.

In `Settings` (`settings.rs`, editable with `save_settings`): `piperModel`, `piperProgram`,
`whisperModel`, `whisperProgram` (`""` = none / look in the `PATH`), `whisperSize` (`base`,
`small`, `medium`, `base-q5_1`, `small-q5_1`; `""` = the quantized copy of the size chosen for
the machine) and `whisperSha256` (the SHA-256 to require for the
downloaded model). With `whisperModel` empty and the `voice-download` feature the model is downloaded into the app's data folder
only by `voice_download_model` (the button in Settings → Dictation; until then the microphone isn't looked for either), and is kept only if the SHA-256 matches (pinned in the
code for `base`, `small` and their `-q5_1` copies, or in `whisperSha256`); without a hash the download is refused. The language
of speech recognition follows the app's language (`language` setting: English or Italian). Voice commands
and spoken sentences are Italian only. Testing on
real computers: `docs/voice-mic-test.md`. Changing them restarts the voice
engines, keeping draft and settings. `announcements` (default `false`), `voiceApprovals`
(default `false`) and `ptt` (default `CommandOrControl+Shift+Space`) are changed only by `voice_settings`.

## Verification

Without audio or models (Linux container) the core runs with fake engines: the tests go through the mock
(`agentctl desk-mock`) and check events and commands. Microphone, Piper, whisper.cpp and global
shortcut must be tried on real Macs and Windows, and the report says what was really tried.
