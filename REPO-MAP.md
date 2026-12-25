# Repository map

| Folder | What's in it |
| --- | --- |
| `desktop/` | the app: Svelte interface, Rust part in `src-tauri/`, dictation in `crates/deck-voice/` |
| `backend/internal/desk/` | the service: sessions, permissions, hooks, Telegram, other computers |
| `backend/cmd/nido/agentctl/` | the program the app starts and the hooks call |
| `desktop/contract/`, `backend/internal/desk/api/` | the `/desk/v1` contract between service and app |
| `site/` | the public page: `node site/build.mjs` puts it together in `_site/` |
| `docs/` | product, protocol, tests |

Where to start: [README](README.md), [product](docs/PRODUCT.md), [protocol](docs/desk-protocol.md),
[notes for agents](AGENTS.md).
