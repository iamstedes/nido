# Notes for coding agents

Nidō is a desktop app for Windows 11, macOS and Linux: Tauri 2, Svelte and TypeScript, a Go service,
and a Rust voice module. Windows 11 with Claude Code in the VS Code plugin comes first.

## Read first

- [docs/PRODUCT.md](docs/PRODUCT.md): direction, interaction rules and what was tested. Update it when a result changes.
- [docs/VOICE-PILOT.md](docs/VOICE-PILOT.md): scope and acceptance criteria.
- [docs/desk-protocol.md](docs/desk-protocol.md): the contract between service and app.
- [docs/DESIGN-RULES.md](docs/DESIGN-RULES.md): finishing rules. Items marked "da decidere" are not rules yet.
- [docs/BACKEND-NOSTRO.md](docs/BACKEND-NOSTRO.md): where the backend's code comes from.

If the documents disagree, or something isn't in the code or tested, say so before changing behaviour.

Pull request numbers up to #112 in the documents belong to the earlier private repository, `nido-archivio`.

## Rules of the product

- A message goes only to the session the person chose, never to the window in front. If the target is
  uncertain or gone, keep the draft and ask again. Copying, focusing and pasting don't count as sending.
- No permission is approved without the person. Keep approvals apart from dictated text.
- Dictation shows its text and waits for an explicit send. Audio and transcription stay on the computer.
- Nothing listens on the network until the person turns it on. Other computers are paired one by one, over TLS 1.3.
- `lastMessage` is a preview. Call it so, and use the verified final answer for the whole text.

## Languages

- Code, comments, documents and commit messages are in English.
- What the person reads is in English and Italian. In the app, add each key to both
  `desktop/src/lib/i18n/en.json` and `it.json`; in the service, write both texts with `lang.Pick`.
  Anything that isn't Italian gets English.

## Code

- The backend uses only Go's standard library. `boundary_test.go` checks it.
- A change to the contract touches Go (`backend/internal/desk/api/`), TypeScript, the mock,
  `desktop/contract/` and `docs/desk-protocol.md` together.
- New pixel poses go through `desktop/src/lib/pixel/` and `Avatar.svelte`. Check 40 px, 60 px and reduced motion.
- Don't bring in code without a clear licence. List what comes from others in `THIRD-PARTY-LICENSES.md`.
  After a change to `Cargo.lock` or `package-lock.json`, run `npm run licenses` from `desktop/`.
- No secrets, personal paths, host names, real transcripts or work data. Examples use `192.0.2.x` and made-up names.

## Before a pull request

- Backend: `cd backend && go vet ./... && go test ./...`
- App: from `desktop/`, `npm run check && npm test`; for Linux windows also `npm run build:linux && npm run test:linux`
- Rust: `cargo test --workspace` from `desktop/src-tauri/`; `cargo test` from `desktop/crates/deck-voice/` for the voice
- Say which system, client and cases were really tried. The mock and a compile for another system prove neither
  hooks, nor the microphone, nor delivery to a session.
