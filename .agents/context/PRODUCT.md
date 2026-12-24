# Nidō: context for Impeccable

This file serves only Impeccable (see [docs/design-references/impeccable.md](../../docs/design-references/impeccable.md)).
It doesn't replace [docs/PRODUCT.md](../../docs/PRODUCT.md), which remains the source for vision, milestones
and test status. If the two disagree, `docs/PRODUCT.md` wins. There is no news here about the state of the
work, so it doesn't age.

## Platform

web

(The interface is a Svelte page inside a Tauri 2 window on Linux, Windows 11 and macOS. It is not a
native iOS or Android app.)

## Users

People who work every day with several AI coding agents (Claude Code, Codex) and want to see at a glance
who is working and who is waiting for an answer, without hunting for the right window.

## Goals

- See sessions, subagents, costs and waiting permissions at a glance.
- Approve or deny a permission, or answer a question, from the pill.
- Dictate an instruction, check the text and the recipient, and confirm the send.

## What the interface is

A dark, discreet pill at the top centre of the screen, always on top, on a transparent window. It opens
into a panel with list, details and voice draft. Its main content is the Pixel characters and small state
indicators. It is not a website and has no marketing pages.

## Constraints

- While closing, the centre of the pill stays still.
- Hovering leaves the panel closed. "Collapse" and Esc keep the draft.
- No action changes the recipient while the person is choosing it.
- A send happens only after an explicit confirmation; permissions stay separate from dictated text.
- Audio and transcription stay local. No spoken announcements by default.
- State must be readable without colour and without animation, and the interface respects
  "Reduce motion" and "Reduce transparency".
- Next to an action, show the limit that concerns it, for example "Direct send not available for this
  session".
- For finishing rules (springs, durations, colour per state, glass) see
  [docs/DESIGN-RULES.md](../../docs/DESIGN-RULES.md). Its "to be decided" items are still open.

## Brand commitments

- Dark glass, professional and minimal typography (Inter and Share Tech Mono).
- Original Pixel characters: a bird for each project, and chicks whose accessories tell the roles apart. The
  person can go back to one bird per tool: an orange owl for Claude, a blue bird for Codex.
- The interface text comes in English and Italian and says, from the person's side, what a thing does.

## Terminology

- **Pill**: the compact window at the top centre.
- **Session**: an agent opened by Nidō, in a terminal or in the Claude desktop app.
- **Draft**: the dictated text, editable, before sending.
- **Direct send**: delivery of the text to the chosen session, distinct from copying to the clipboard or
  bringing the window to the front.
