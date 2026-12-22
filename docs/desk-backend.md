# Backend di Nidō (`internal/desk`)

Come il daemon (`agentctl serve`) serve il contratto [`/desk/v1`](desk-protocol.md). Riferimenti: [PLAN.md](PLAN.md) §2–§4 e i fatti F1–F19 del [report della Fase 0](phase0/report.md).

## Cosa fa

1. **Riceve gli hook globali.** Claude Code avvia `agentctl hook claude` a ogni evento: un hook `command` con `args`, quindi senza shell, che passa dal socket unix (`POST /desk/v1/hooks/claude`). Se il daemon è spento esce con 0 e non scrive niente, così Claude non mostra errori e chiede i permessi da sé. Con un hook `http`, a daemon spento, le sessioni servite a claude.ai rifiutano anche i comandi ([PLAN.md](PLAN.md)). Serve Claude Code 2.1.139 o successivo: con uno più vecchio `install-hooks` si ferma. Gli hook `http` delle versioni precedenti funzionano ancora, sul listener loopback (`127.0.0.1:7350`) con il token nell'header `X-Desk-Token` (file `desk-hook-token` della cartella dati); il listener controlla l'host e accetta un `Origin` assente o uguale all'host, come fa per `/mcp` (F11). Lo stato li dice `outdated` e `install-hooks` li sostituisce. Codex manda tutto con `agentctl hook codex`, che passa dal socket unix (`POST /desk/v1/hooks/codex`).
2. **Costruisce l'albero.** Ogni sessione nasce al primo evento ricevuto, di qualsiasi tipo. Il padre è il nodo `<harness>:<session_id>`, ogni subagente è `<sessione>/<agent_id>`. Un subagente va sotto chi lo ha lanciato: lo dice la `PostToolUse` del tool `Agent` (`tool_response.agentId`), oppure il `toolUseId` del suo `meta.json`, oppure la prima chiamata `Agent` dello stesso tipo non ancora abbinata. Così anche i subagenti annidati finiscono al posto giusto (`depth`).
3. **Media i permessi.** Una `PermissionRequest` resta aperta finché arriva una decisione dal deck o scade l'attesa (`desk.permissionWaitSeconds`, 45 s per default). Vince la prima decisione; le successive ricevono `409`. La richiesta si chiude come `answered_elsewhere` quando l'agente va avanti senza (`PostToolUse`, `PermissionDenied`, un nuovo `PreToolUse` dello stesso nodo, `Stop`, `SessionEnd`) o quando il tool chiude la connessione dell'hook. Allo scadere la risposta è vuota: decide il tool con la sua finestra. La risposta contiene solo `behavior` e `message`, mai `updatedInput`, `updatedPermissions` o `interrupt` (F18).
4. **Conta token e costi per nodo.** Il padre legge il suo transcript. Un subagente di Claude legge il suo `subagents/agent-<id>.jsonl`, perché il transcript principale non contiene il suo uso (F5). La lettura è incrementale: `internal/desk/claudelog` e `internal/desk/codexlog`. Il costo della sessione è quello del padre più quello dei figli, compresi i subagenti tolti dall'albero a un nuovo task. I prezzi vengono da `internal/desk/rates` (Claude e OpenAI). `costExact` è `false` se un modello non ha un prezzo noto. Le tariffe si possono sovrascrivere in `desk.prices`.
5. **Tiene il journal.** Ogni evento ha un `seq` crescente; il daemon ne tiene 500. Un `needs_you` uguale nei 10 s successivi viene scartato. Lo stream `GET /desk/v1/events` riprende da `Last-Event-ID`.
6. **Passa le sessioni a `/v1`.** Un hook di una sessione Claude che `/v1` non conosce la aggiunge come agente esterno, con lo stesso id che userebbe `syncLive`, e la fa passare da `claude.Apply`. Così anche `/v1` la vede in `waiting`. `syncLive` non la toglie finché i suoi hook arrivano. Le sessioni avviate dal deck (tmux) hanno già i loro hook e non vengono toccate.

## Stati

| Evento | Effetto |
|---|---|
| `UserPromptSubmit` | padre `working`. Se il prompt è un `<task-notification>` (F8) il task continua: titolo e timer non cambiano |
| `PreToolUse` | nodo `working` con l'attività; `AskUserQuestion` porta a `needs_attention` (`question`) |
| `PermissionRequest` | nodo `needs_attention` (`permission`), richiesta aperta nel broker. Per `AskUserQuestion` non si apre nessuna richiesta |
| `Notification` | `permission_prompt` porta a `permission`, `elicitation_dialog` e `agent_needs_input` portano a `input`; niente se il nodo è già in attesa. `idle_prompt` chiude un turno rimasto aperto |
| `SubagentStart` / `SubagentStop` | figlio `working` / `completed` con `lastMessage`, durata e costo |
| `Stop` | il turno è finito. Il task finisce (`completed`, `task_done`) solo se `background_tasks` è vuoto (F7) **e** non c'è il risultato di un subagente in background ancora da leggere. Altrimenti il padre resta `working` |
| `StopFailure` | padre `needs_attention` (`error`) |
| `PreCompact` / `PostCompact`, `SessionStart` con `compact` | attività "Compact", poi lo stato di prima |
| `SessionEnd` | richieste chiuse, nodi `completed`, sessione `ended`; esce dall'albero dopo 10 minuti |
| Codex senza `background_tasks` | il task finisce con l'ultimo `SubagentStop` dopo lo `Stop` del padre; `Interrupt` porta il padre a `idle` |

Un nodo `completed` diventa `idle` dopo un po' (subagente 5 minuti, padre 10), oppure quando l'app chiede il suo `focus-target`. Un padre rimasto `working` dopo il suo turno, senza più niente da aspettare, si chiude dopo 90 s senza eventi.

## Comandi

```sh
agentctl install-hooks [claude|codex|all] [--dry-run] [--yes]
agentctl uninstall-hooks [claude|codex|all] [--dry-run] [--yes]
agentctl hooks status
agentctl hook claude|codex          # lo eseguono Claude e Codex, non le persone
```

- `install-hooks` scrive solo i gruppi del deck in `~/.claude/settings.json` (o `$CLAUDE_CONFIG_DIR`) e in `~/.codex/hooks.json` (o `$CODEX_HOME`). Riconosce i propri gruppi dall'URL `…/desk/v1/hooks/claude` o dal comando `agentctl … hook claude|codex`. Una seconda esecuzione non cambia nulla. Prima di scrivere fa un backup `settings.json.desk-AAAAMMGG-HHMMSS.bak` (con `-2`, `-3`… se nello stesso secondo), scrive in modo atomico e conserva l'ordine delle chiavi. Senza `--yes` chiede conferma; `--dry-run` mostra il diff e non scrive nulla.
- Per Codex, gli eventi che non chiedono una risposta hanno `async: true`. `hooks status` dice `untrusted` finché Codex non ha approvato gli hook, cioè finché `config.toml` non ha una tabella `[hooks.state."…hooks.json:<evento>:<gruppo>:<handler>"]` con `trusted_hash` per ciascuno (F17).
- `agentctl hook codex|claude` esce sempre con 0, entro 2 s se il daemon non c'è. Scrive su stdout solo la decisione di una `PermissionRequest`. Non usa una shell.
- Il fork usa la propria cartella dati (`~/.local/share/nido`, `%LOCALAPPDATA%\nido`) e le proprie porte (loopback `7350`, rete `7352`), così può girare accanto ad nido originale.

## Configurazione (`config.json`, blocco `desk`)

```json
{ "desk": { "permissionWaitSeconds": 45, "subagentKeepSeconds": 300, "completedKeepSeconds": 600,
            "endedKeepSeconds": 600, "quietDropHours": 24,
            "roles": { "security-auditor": "reviewer" },
            "prices": { "gpt-5.5-codex": { "input": 1.25, "output": 10, "cacheRead": 0.125 } } } }
```

## Limiti noti

- `surface` e `focus-target` dipendono dal PID della sessione, che arriva da `claude agents --json` (nel vecchio `agentctl` lo legge un watcher di upstream, nel nuovo `internal/desk/service`, dopo i file delle sessioni aperte; manca senza la CLI `claude`). Il tipo (`desktop`/`cli`) si deduce dalla catena dei processi (H9): **da verificare** su Windows e macOS reali. Per Codex il PID non c'è: resta il deep link `codex://threads/<id>`.
- Le sessioni già aperte prima di `install-hooks` compaiono nell'albero solo al primo hook. Claude legge gli hook all'avvio della sessione: probabilmente va riaperta (da verificare).
- `nodes/{id}/text` risponde sempre `fallback: clipboard`: non c'è ancora l'invio diretto (Fase 5). La copia non è un invio.
- `lastMessage` è un'anteprima di al massimo 1.000 caratteri (vedi [VOICE-PILOT.md](VOICE-PILOT.md)).
- Codex: non è verificato se il rollout del padre include l'uso dei subagenti (possibile doppio conteggio). Con `async: true` l'ordine degli eventi non è garantito. Il formato della chiave del trust è letto dai sorgenti e non provato.
- Un account Claude diverso da quello predefinito (upstream `accounts`) non riceve gli hook: `install-hooks` scrive solo nella cartella di configurazione corrente.
- La prima lettura di un transcript molto lungo rallenta l'elaborazione degli eventi successivi; gli hook ricevono comunque risposta subito.
