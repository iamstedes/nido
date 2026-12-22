# Mappa del repository

| Cartella | Che cosa c'è |
| --- | --- |
| `desktop/` | l'app: interfaccia Svelte, parte Rust in `src-tauri/`, dettatura in `crates/deck-voice/` |
| `backend/internal/desk/` | il servizio: sessioni, permessi, hook, Telegram, altri computer |
| `backend/cmd/nido/agentctl/` | il programma che l'app avvia e che gli hook chiamano |
| `desktop/contract/`, `backend/internal/desk/api/` | il contratto `/desk/v1` tra servizio e app |
| `docs/` | prodotto, protocollo, prove |

Da dove iniziare: [README](README.md), [prodotto](docs/PRODUCT.md), [protocollo](docs/desk-protocol.md),
[note per gli agenti](AGENTS.md).
