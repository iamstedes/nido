# Nidō pilot: status and quick replies

> The file is still called `VOICE-PILOT.md` so links don't break. Since 19 December 2026 voice is no longer the centre of the pilot.

A product note that complements the [implementation plan](PLAN.md) and the [daemon contract](desk-protocol.md). It says what to try first, which sessions the product must cover and when the pilot is over. It doesn't replace the technical decisions of the plan. There are no results here about **what was tested**: the "In short" matrix in [PRODUCT.md](PRODUCT.md#test-status) is the reference.

## Goal

Nidō is a comfortable place to see the state of your Claude Code sessions and answer quickly, **without moving from one tab to another**. Answering means:

- approving or denying a permission;
- answering a question;
- sending a short follow-up ("Continue with the tests").

It is a personal project, for developers: anyone who wants to can try it. It is not a company pilot and has no office or colleague constraints.

Voice is a help, not the centre:

- **Dictation**: stays, as an optional shortcut for the follow-up. Secondary.
- **Reading aloud**: off since 19 December 2026, because no voice that was tried was accepted. Paused.

The maintainer's main system is **Windows 11**, working with the Claude plugin for VS Code. So the first target is Windows 11 + VS Code. macOS and Linux remain supported.

## Which sessions the product must cover

The sessions are **Claude Code** ones. Codex is part of the product goal but doesn't block the pilot.

| Claude Code session | Observation (state) | Answering permissions and questions | Sending a follow-up |
| --- | --- | --- | --- |
| Started by Nidō (+ button or `agentctl run`) | Shows up with state and time. | Approve, deny, read the question and pick an option. | Direct send: the first route to try. |
| Already open in a terminal | Must be recognised without reopening it from Nidō (global hooks, or the list of open sessions). | With the hooks, as above. Without `agentctl run`, picking an option isn't possible: you answer in the terminal. | Check that it reaches the **exact tab and session**, especially on Windows. |
| Claude desktop app, **local** or **cloud** | Local: must be recognised. Cloud: shows up only if connected to a folder on the computer; where state or answer are missing, the UI says so. | With the hooks, for the sessions that run them. | Local: check whether the **exact conversation** can be addressed. Cloud: sending is blocked in the contract. Bringing the app to the front and pasting is a manual fallback, not a delivery. |
| **Claude plugin for VS Code** | **Neither planned for nor tested today.** To find out how Nidō classifies it and what it calls it. | To test: does the permission show up in Nidō and can it be approved there? | To test: does the send reach the right session? Does "Bring to front" find the right VS Code window? |

Cells without a written test remain questions, not promises. For what is true today, system by system, see the matrix in [PRODUCT.md](PRODUCT.md#test-status).

Detection, state, answering permissions, focus, copy and direct send are **distinct** capabilities. The UI must show which are available for each session, and say why when one is missing.

### Delivery rules (still valid)

- A confirmed message arrives **once** at the chosen session.
- No sending to the front window as an automatic fallback.
- Copy, focus and paste don't count as sending.
- If the session is gone or the recipient isn't unique, the draft stays and you are asked to choose again.
- Permission approvals stay separate from dictated text.

To test them with external sessions: open two sessions in the same terminal (or two conversations in the app, or two VS Code windows), choose a recipient in Nidō, change window or tab, confirm a short harmless message. It passes only if the message arrives once at the intended session and doesn't appear in the wrong one.

## Pilot flow

1. **State.** At a glance I see who is working, who has finished and who is waiting for me. Several sessions of the same project stay distinct.
2. **Answering.** If a session is waiting, I see project, agent and reason. I approve or deny a permission, pick an option or write an answer, all from the pill. Approvals never go through dictated text.
3. **Follow-up.** I write a short message, check the recipient and press "Send". If direct send isn't there for that session, the UI says so and offers a copy that is labelled as such.

**Message held in Nidō.** While the session works, "Send when it finishes" keeps the message in Nidō until the end of the turn, for that recipient only. One per session, to edit or cancel while it waits. It lives in memory only: if Nidō closes, it is lost. If the turn ends badly, the session disappears or delivery isn't confirmed, it becomes a draft again with the reason and doesn't go out on its own. At the end of a turn Nidō never writes to the clipboard.

**Optional shortcut: dictation.** Instead of typing, I hold the shortcut and speak. Nidō shows an editable transcription with the recipient clearly visible, and doesn't send until I confirm. Audio and transcription stay on the computer. Automatic voice announcements stay off.

## Order of the tests

1. **Windows 11 + VS Code plugin, first.** Follow [docs/windows-prove.md](windows-prove.md); test 18 is about VS Code. First the basic tests settle (build, connection to the daemon, hooks), then the session in VS Code: name, permission, send, focus. With two VS Code windows open, as for the other external sessions.
2. **Windows 11 with a terminal and the Claude desktop app**, local and then cloud. This is the rest of `windows-prove.md`.
3. **macOS and Linux**, so as not to lose what already works. Same revision, results recorded separately. A minimal check with Codex is optional.

The results of each round go into the matrix in [PRODUCT.md](PRODUCT.md#test-status) and, with reproducible details, into the [desktop log](../desktop/README.md).

## Exit criteria

The pilot is over when all of these are true:

- The maintainer uses Nidō for **a real working week** on Windows 11 with the VS Code plugin, without going back.
- An **answer to a permission** reaches the right session **without changing window**.
- No message reaches the wrong session, or arrives twice, in the whole week. A single exception restarts the count.
- For each of the four session types the UI says honestly what can and can't be done.
- The same basic test was repeated on macOS and Linux, without getting worse.

These are exit criteria, not results: none is proven today.

## What stays out

- **Reading aloud** and voice announcements: paused since 19 December 2026.
- **Wake word** and voice approvals.
- **Code signing.** No certificates (neither Apple Developer ID nor Windows). For now **unsigned** builds, meant for developers, with instructions to get past Gatekeeper and SmartScreen.
- **Automatic updates.**
- A physical display and an iPhone companion.

## Technical choices that stand

- **Desktop:** Tauri 2, Svelte/TypeScript and the Go backend. No rewrite. The [Global Shortcut plugin](https://v2.tauri.app/plugin/global-shortcut/) exposes press and release, useful for push-to-talk.
- **Dictation:** [whisper.cpp](https://github.com/ggml-org/whisper.cpp), locally. It listens for the language of the interface; speech with repository names and English technical terms is compared between `base` and `small`.
- **Reading:** the code is still there, turned off by a switch (see [PRODUCT.md](PRODUCT.md#test-status)). If it reopens, before distributing a build the version, the [licences of the engine and the voice](https://github.com/OHF-Voice/piper1-gpl/blob/main/docs/LICENSING.md) and the model hashes must be checked. No external speech service.
- **Preview and full answer.** The `lastMessage` field is a preview cut at 1,000 characters, not the full answer. If reading reopens, the full answer needs a verified source; a preview must be called a preview.

## Estimates

The estimates in days and weeks of this document's previous version are **obsolete**: they were built on the company pilot with Mac and Windows, were never measured, and were removed. There is no new estimate. Sending to VS Code must be estimated after the first test on Windows 11.
