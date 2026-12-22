# Fase 0 — report

Stato: **parziale**. Le verifiche fatte nel container di sviluppo (Linux, Claude Code CLI 2.1.341,
modalità non interattiva `-p`) sono complete. Su macOS 26 Intel sono fatte Claude Code CLI
(interattiva) e app desktop di Claude: vedi [macOS 26 Intel](#macos-26-intel-12122026). Il daemon Desk
è verificato dal vero su macOS (vedi [verifica del daemon](#macos-26-intel-verifica-del-daemon-pr-8)). Mancano
Windows 11 e Codex (CLI e app): si fanno con il [runbook](README.md).

## Strumenti prodotti

| Cosa | Dove |
|---|---|
| `agentctl hook-probe serve`: endpoint HTTP su loopback, registra ogni hook di Claude e risponde ai permessi secondo una politica (empty, allow, deny, con attesa) | `backend/internal/desk/cli/probe.go`, `backend/internal/desk/probe/` |
| `agentctl hook-probe codex`: hook `command` per Codex, stessa registrazione e stesse risposte | idem |
| `hook-probe setup-project`: crea una cartella di prova con hook **di progetto** (non tocca i file globali) e gli scenari in `PROBE.md` | idem, `project.go` |
| `hook-probe summary` e `hook-probe anonymize` | idem |
| Prima fixture reale (29 eventi, padre e 2 subagenti, permessi negati) | `backend/internal/desk/testdata/claude-cli-linux-2.1.341-subagents.jsonl` |
| Fixture macOS 26: CLI 2.1.346 interattiva (124 eventi) e app desktop, Claude Code 2.1.345 (63 eventi), scenari S1–S8 | `backend/internal/desk/testdata/claude-cli-macos-2.1.346-scenarios.jsonl`, `claude-desktop-macos-2.1.345-scenarios.jsonl` |

Il daemon compila per `windows/amd64`, `windows/arm64`, `darwin/arm64` e `darwin/amd64`. Un daemon di
prova (`AGENTSTERM_HOME`, porta 7350) parte e risponde a `status` e `ls` (verificato su Linux).

## Fatti verificati

### Claude Code (CLI 2.1.341, Linux, `-p`)

| # | Fatto | Conseguenza per il piano |
|---|---|---|
| F1 | Gli hook `http` arrivano per `UserPromptSubmit`, `PreToolUse`, `PermissionRequest`, `PostToolUse`, `SubagentStart`, `SubagentStop`, `Stop` e `SessionEnd` | il contratto §3.1 regge |
| F2 | **`SessionStart` non arriva con un hook `http`, ma arriva con uno `command`** (stessa sessione, stesso file di impostazioni) | la Session si crea al primo evento ricevuto. Se servono `source` e `model`, si aggiunge **un solo** hook `command` (`agentctl hook claude`) su `SessionStart`. Il piano è aggiornato |
| F3 | Gli eventi dei subagenti hanno `agent_id` (17 caratteri esadecimali, **senza** il prefisso `agent-` dell'esempio della doc) e `agent_type` (`Explore`) | l'id del nodo figlio è `agent_id` così com'è |
| F4 | `SubagentStop` porta `agent_transcript_path` = `<session>/subagents/agent-<agent_id>.jsonl` e `last_assistant_message` | token del figlio dal suo file; la frase per la voce dal messaggio finale |
| F5 | **H8 confermata**: il transcript principale contiene 0 messaggi dei subagenti; il loro uso (input, output, cache) sta solo nei file `subagents/`. Nella prova: padre 1.664 token di output, figli 929 + 1.113 | upstream **sottostima il costo** delle sessioni con subagenti; `usage.go` (Fase 1) li somma |
| F6 | Accanto al transcript del subagente ci sono `.meta.json` (`agentType`, `description`, `toolUseId`, `spawnDepth`, `requestShape: background`, `model`) e `.prefix.json` | titolo e ruolo del nodo; `spawnDepth` indica subagenti annidati, da supportare nell'albero |
| F7 | `Stop` porta `background_tasks`: `[{id, type:"subagent", status:"running", description}]` mentre i subagenti lavorano, `[]` quando hanno finito | **"task principale finito" = `Stop` con `background_tasks` vuoto** (niente euristiche) |
| F8 | Con subagenti in background ci sono più turni: `Stop` (figli ancora attivi) → `UserPromptSubmit` (la notifica di fine di un figlio, iniettata come turno) → `Stop` … | `UserPromptSubmit` non è sempre un prompt tuo: va riconosciuto (`<task-notification>`) per non annunciare un "nuovo task" |
| F9 | La risposta `deny` dell'hook a `PermissionRequest` blocca il tool anche nei subagenti; il modello lo vede come "bloccato da un hook" e prosegue (H5 in CLI) | il deny dal deck funziona; il messaggio va scritto pensando che lo legge il modello |
| F10 | `PermissionRequest` porta `permission_suggestions` (es. `setMode acceptEdits`, `addRules` per Bash) | in futuro: "consenti sempre" dal deck. Non nell'MVP |
| F11 | Il client HTTP degli hook è `axios`, con `Content-Type: application/json`, e non manda `Origin`. Il listener loopback di upstream (`server.go`, `webHandler`) **rifiuta** le scritture senza un `Origin` uguale all'host; fa eccezione solo `/mcp`, che accetta `Origin` assente e si autentica con un token | `/desk/v1/hooks/claude` va gestito come `/mcp`: controllo dell'host, `Origin` assente o uguale, token nell'header |

### Codex (sorgenti `openai/codex`, `codex-rs/hooks` e `codex-rs/protocol`, letti il 10/12/2026)

| # | Fatto | Conseguenza |
|---|---|---|
| F12 | Tipi di handler: `command`, `mcp_tool`, `prompt`, `agent`. **Nessun `http`** | `agentctl hook codex` (già deciso, D3) |
| F13 | **H6 risolta.** `hooks.json` = `{"description"?, "hooks": {"<Evento>": [{"matcher"?, "hooks": [{"type":"command", "command", "commandWindows"?, "timeout"?, "async"?, "statusMessage"?, "onFailure"?}]}]}}`. La radice rifiuta campi sconosciuti | `install-hooks` deve generare esattamente questo; `async: true` per gli eventi che non chiedono una risposta |
| F14 | Eventi: `PreModelRequest`, `PostModelRequest`, `PreToolUse`, `PermissionRequest`, `PostToolUse`, `PreCompact`, `PostCompact`, `SessionStart`, `SessionEnd`, `UserPromptSubmit`, `SubagentStart`, `SubagentStop`, `Stop`, `Interrupt` | macchina a stati quasi pari a Claude; `Interrupt` sostituisce la deduzione di upstream sui turni interrotti |
| F15 | Su Windows il comando gira con `cmd.exe /C "<comando>"`, altrove con `sh -lc` | percorso dell'`.exe` tra virgolette; nessuna dipendenza da bash |
| F16 | Gli hook vengono letti da `hooks.json` o dalla tabella `hooks` di `config.toml` in ogni livello di configurazione, **compreso quello di progetto** (`.codex/`) | la Fase 0 usa gli hook di progetto; in produzione `~/.codex/hooks.json` |
| F17 | **H7 in parte.** La fiducia è salvata in `config.toml` come `[hooks.state."<chiave>"]` con `trusted_hash`/`enabled`; la chiave è del tipo `file:<percorso>/hooks.json:<evento>:<gruppo>:<handler>`. Un amministratore può imporre `allow_managed_hooks_only` | `hooks status` può leggere se l'utente ha approvato gli hook del deck. **Cambiare il comando cambia l'hash**: un aggiornamento che sposta `agentctl.exe` richiede una nuova approvazione → percorso stabile dell'eseguibile |
| F18 | `PermissionRequest` → uscita `hookSpecificOutput.decision.behavior` = `allow`/`deny` (+ `message`). `updatedInput`, `updatedPermissions` e `interrupt` sono riservati e fanno fallire l'hook | il deck invia solo `behavior` e `message` |
| F19 | `SubagentStop` di Codex ha `agent_transcript_path` e `last_assistant_message` (possono essere null); `SubagentStart` ha `agent_id`, `agent_type`, `turn_id` | stesso modello ad albero di Claude |

## macOS 26 Intel (12/12/2026)

Mac Intel (x86_64), macOS 26.7, senza Homebrew. Go 1.27.5 dall'archivio ufficiale di go.dev.
Superfici provate: **Claude Code CLI 2.1.346** in modalità interattiva (installer ufficiale) e
**app desktop di Claude, scheda Code** (che usa una sua copia di Claude Code, 2.1.345). Hook solo
di progetto, in una cartella di prova nuova. La prova non ha modificato file globali; la data di
modifica di `~/.claude/settings.json` è cambiata durante la configurazione iniziale della CLI al primo
avvio (tema, login), cosa che fa la CLI stessa. Codex non provato.
Fixture: `backend/internal/desk/testdata/claude-cli-macos-2.1.346-scenarios.jsonl` (124 eventi) e
`claude-desktop-macos-2.1.345-scenarios.jsonl` (63 eventi).

### Build, test e daemon

- `go build`, `go vet ./...`: puliti. `go test ./...`: **tutti i 42 pacchetti passano**, compresi
  `internal/daemon` (`TestWatchedHandStartedSession`) e `cmd/agentctl` (`TestCompletionFromEachScript`)
  che fallivano nel container Linux: lì era l'ambiente, non il codice.
- 30 test saltati, tutti per l'ambiente: niente `tmux`; niente mbedTLS 3 (i test Bluetooth "with
  the kit" compilano una board simulata che lo cerca dove lo mette Homebrew); test live o hardware
  spenti di default (`ORCA_LIVE`, `ITERM_LIVE`, `KEYCHAIN_TEST`, `DECK_LINK_HW_PORT`, …).
- Daemon di prova (`AGENTSTERM_HOME`, `localAddr` 127.0.0.1:7350, `deviceAddr` vuoto): parte, si
  dichiara "test deck" (non osserva le altre app), `status` e `ls` rispondono tramite il socket
  unix, ascolta solo su loopback, si ferma con SIGTERM. Dopo l'arresto il file `agentd.sock` resta
  nella cartella dati (il `.pid` no).

### Fatti verificati

| # | Fatto | Superficie | Conseguenza |
|---|---|---|---|
| M1 | **Gli hook `http` di progetto scattano nell'app desktop** come nella CLI: stessi eventi, stessi campi, stesso client (`axios/1.15.2`, senza `Origin`) | app | H1 confermata su macOS; F11 vale anche per l'app |
| M2 | **`SessionStart` via `http` non arriva** né nella CLI interattiva né nell'app | CLI, app | H14: non dipende da `-p`. Resta la soluzione di F2 (un hook `command`) |
| M3 | Campi in più rispetto a Linux: `model`, `effort.level`, `context_window.context_window_size`, `prompt_id`, `scratchpad_dir` negli eventi di tool e di fine turno; `session_crons` in `Stop` | CLI, app | `model` arriva già dagli eventi di tool: non serve `SessionStart` per mostrarlo |
| M4 | `Notification` arriva: `auth_success` al login, `idle_prompt` dopo ~60 s di attesa, `permission_prompt` **6 s dopo** che la finestra di permesso resta aperta. Nell'app il testo nomina il tool ("…permission to use Write") | CLI, app | H13 confermata. `permission_prompt` arriva anche per le domande (M10): non distingue permesso e domanda |
| M5 | Con risposta vuota dell'hook compare la finestra di permesso del terminale o dell'app | CLI, app | H3 confermata |
| M6 | **La finestra compare mentre l'hook è ancora in attesa** (CLI: dopo ~2 s con l'hook in attesa 30 s; app: risposta dell'utente 7 s dopo il `PermissionRequest`). Chi risponde prima vince: se risponde l'utente, il tool parte subito; **la richiesta HTTP dell'hook resta aperta** fino alla sua scadenza e la risposta tardiva non ha effetto visibile (verificato nella CLI; nell'app il record di quella richiesta manca, probabilmente perché il probe è stato riavviato prima della scadenza). Se risponde l'hook (`allow`/`deny`), **la finestra si chiude da sola** | CLI, app | H4 smentita. Il deck non "blocca" la finestra: è un secondo posto dove rispondere. Il daemon non riceve un segnale "ha risposto l'utente": lo deduce da `PostToolUse` dello stesso `tool_use_id` (o dal turno successivo) e deve chiudere la sua richiesta |
| M7 | Subagente in background con permesso: **nell'app** la finestra compare subito (risposta 1,8 s dopo il `PermissionRequest`); **nella CLI** l'utente l'ha vista solo dopo ~25 s, verso la fine dell'attesa di 30 s; tre permessi di tre subagenti sono comparsi insieme | CLI, app | da capire (vedi "Da provare"): ipotesi, la CLI accoda le richieste dei subagenti |
| M8 | `deny` con messaggio: il tool mostra "Denied by the Nidō hook probe" / "Denied by PermissionRequest hook", la sessione continua. **Dopo il deny non arrivano `PermissionDenied` né `PostToolUseFailure`**, anche se configurati | CLI, app | H5 confermata. Il daemon deve ricordare da solo cosa ha negato |
| M9 | Una scelta di approvazione nel terminale può cambiare modalità a metà turno: `permission_mode` passa da `default` (in `PreToolUse`) ad `auto` (in `PostToolUse` dello stesso tool) | CLI | la modalità corrente si legge da ogni evento |
| M10 | **`AskUserQuestion` passa da `PermissionRequest`** (`tool_name: AskUserQuestion`, domande in `tool_input`, senza `permission_suggestions`); la domanda compare subito; la risposta scelta arriva in `PostToolUse.tool_response.answers` (`{testo domanda: etichetta}`) | CLI, app | il deck **non deve** rispondere `allow`/`deny` a queste richieste come a un permesso; può mostrare la domanda e leggere la risposta |
| M11 | **`SubagentStop` "orfani"**: senza `SubagentStart`, con `agent_type` vuoto e un `agent_transcript_path` che non esiste su disco. Li producono funzioni interne: il suggerimento del prossimo prompt (dopo quasi ogni `Stop`; `last_assistant_message` è il testo suggerito), il recap dopo ~2 min di inattività, il riassunto di `/compact` | CLI, app | ignorarli: non sono figli. Riconoscibili da `agent_type` vuoto e assenza di `SubagentStart` |
| M12 | I subagenti partono **in background** di default: `PostToolUse` di `Agent` subito con `status: async_launched`; `Stop` del padre con `background_tasks` (`type: subagent`, `running`). La fine di ogni figlio: `SubagentStop` → `UserPromptSubmit` con `<task-notification>` → `Stop`. L'ultimo `Stop` ha `background_tasks: []`. Nel `SubagentStop` di un figlio, `background_tasks` elenca ancora quel figlio come `running` | CLI, app | F7 e F8 confermate su macOS |
| M13 | `background_tasks` contiene anche comandi `Bash` lanciati in background (`type: shell`, `command`) | CLI | "finito" = `background_tasks` vuoto, di qualunque tipo |
| M14 | **Interruzione** (Esc nella CLI, stop nell'app): **nessun evento**: né `Stop`, né `StopFailure`, né `Notification`. Chiusura: `SessionEnd` con `reason: prompt_input_exit` (`/exit`) o `other` (sessione eliminata dall'app). `/compact`: `PreCompact` (`trigger: manual`) → `SubagentStop` orfano → `PostCompact` con `compact_summary`, senza `Stop` | CLI, app | Claude Code non ha un `Interrupt` (Codex sì, F14): senza deduzione dal transcript o un timeout una sessione interrotta resta "al lavoro" |
| M15 | H8 su macOS: il transcript principale ha 0 righe dei subagenti; ogni figlio ha `subagents/agent-<id>.jsonl` e `.meta.json` (`spawnDepth: 1`, `requestShape: background`). I subagenti nascosti (M11) non hanno file | CLI | come F5–F6 |
| M16 | Desktop o CLI: ogni riga del transcript ha `entrypoint` = `cli` o `claude-desktop`. Processi: l'app esegue `Claude.app/…/MacOS/Claude` → `Claude.app/Contents/Helpers/disclaimer` → `~/Library/Application Support/Claude/claude-code/<versione>/…/claude`, una copia di Claude Code **separata** da quella installata per la CLI (versioni diverse) | CLI, app | H9 risolta su macOS |
| M17 | Solo nell'app: `UserPromptSubmit` porta **`session_title`** (dal secondo prompt), il titolo mostrato nella barra laterale. L'app aggiunge i suoi tool MCP (es. `mcp__ccd_turn__update_plan`, con `mcp_server`), che generano `PreToolUse`/`PostToolUse` | app | titolo della conversazione per scegliere il destinatario a voce; i tool MCP dell'app vanno filtrati dagli annunci |
| M18 | Eliminare una sessione nell'app **cancella il suo transcript**: resta solo `<id>.desktop-released.json` con `{"reason": "delete"}` | app | il deck non può rileggere una sessione eliminata |
| M19 | `claude agents --json` elenca le sessioni attive con `pid`, `cwd`, `kind: interactive`, `sessionId`, `name` (titolo), `status` (`busy`), `startedAt`. `kind` non distingue l'app dalla CLI | CLI | per la superficie usare M16 |
| M20 | Codex su questo Mac: l'app Codex è **dentro `ChatGPT.app`** (`Codex Framework.framework`), con una sua CLI (`codex-cli 0.177.1`, `ChatGPT.app/Contents/Resources/codex-cli/`) che gira come `app-server` ed `exec-server`. Nessun `codex` nel `PATH` | — | il rilevamento dei processi Codex su macOS deve cercare anche lì |

Nota: `last_assistant_message` riporta quello che dice il modello, non lo stato reale. In tre prove
(due nella CLI, una nell'app) l'agente ha detto che `note.txt` c'era già, mentre era stato cancellato.

### Differenze da Linux (container, CLI 2.1.341 `-p`)

- I due test che fallivano su Linux (`TestWatchedHandStartedSession`, `TestCompletionFromEachScript`)
  passano: dipendevano dall'ambiente del container.
- In modalità interattiva arrivano `Notification` (mai viste in `-p`), le finestre di permesso e le
  domande; `SessionStart` via `http` manca come in `-p`.
- Eventi e campi in più (M3); i `SubagentStop` orfani (M11) non comparivano in `-p`.
- I subagenti partono in background di default anche senza chiederlo.
- `agent_id` ha sempre 17 caratteri; in tutte le prove su macOS inizia con `a`.

### Da provare

- **Codex** (CLI e app): non provato. Per non scrivere nel `~/.codex/config.toml` reale (la fiducia
  negli hook va lì, F17), usare un `CODEX_HOME` di prova con un login separato.
- **M7**: perché nella CLI la finestra di permesso di un subagente in background compare solo verso
  la fine dell'attesa dell'hook. Prova mirata: subagente in background con `--hold 60s` e annotare
  quando compare la finestra; poi lo stesso con un subagente in primo piano.
- **H8 nell'app**: ripetere S3 in una sessione dell'app che non si elimina e contare i token.
- **Interruzione**: confermare che dopo Esc o stop non arriva davvero niente, anche più tardi, e
  cosa compare nel transcript (per la deduzione). La fine di un `sleep 90` in background dopo
  un'interruzione non ha generato eventi.
- S2 con `--hold 0s` e S3/S6 nell'app non ripetuti (la CLI ha dato gli stessi risultati degli
  scenari ripetuti).
- `claude agents --json` con sessioni CLI e app aperte insieme (ne ha vista solo una, nell'app).
- Hook dal `~/.claude/settings.json` globale (in produzione) invece che di progetto.

## macOS 26 Intel: verifica del daemon (PR #8)

12/12/2026, stesso Mac. Daemon Desk vero (`agentctl serve` dal branch di integrazione al merge
`a926418`, contratto 1.2) in modalità di prova (`AGENTSTERM_HOME`, `localAddr` 127.0.0.1:7350,
`deviceAddr` vuoto). Hook: il blocco `hooks` stampato da `agentctl install-hooks claude --dry-run`,
copiato in `.claude/settings.local.json` di una cartella di prova nuova (un hook `command` su
`SessionStart`, gli altri `http` con `X-Desk-Token`). File globali non modificati (impronta di
`~/.claude/settings.json` uguale prima e dopo; `~/.codex/hooks.json` assente). Osservati
`GET /desk/v1/events` (registrato per tutta la prova) e `GET /desk/v1/tree`.

Superfici: **Claude Code CLI 2.1.346** interattiva e **app desktop, scheda Code**, una sessione
ciascuna nella stessa cartella. Modello `claude-opus-5-5`. Codex non provato. Un'interfaccia
sola per volta: la prova non copre due sessioni candidate aperte insieme, né l'invio di testo.

### Esito

| Scenario | Atteso | CLI | App |
|---|---|---|---|
| a) turno semplice | un `task_done`, nessun `subagent_done` fantasma (M11), surface giusta (M16), modello, titolo | **ok**: un `task_done`, nessun figlio, `surface: cli`, modello e titoli presenti | **ok**: idem, `surface: desktop` |
| b) permesso risposto nello strumento | `needs_you(permission)` → `permission_closed answered_elsewhere` → nodo `working` (M6); decisione tardiva `409` non applicata | **ok** (risposta dopo 7 s; `working` 1 s prima del `task_done`); `POST` tardivo `allow` → `409` "answered in the agent's own dialog; this decision was not applied", il file scritto una volta | **ok**, uguale (risposta dopo 6 s; `POST` tardivo `deny` → `409`) |
| c) deny dal deck | il tool si ferma, il nodo non resta appeso (M8) | **ok**: `POST` `deny` → `204`, `permission_closed denied`, nodo `working` subito, il terminale mostra il `message` ("Error: prova", "Denied by PermissionRequest hook"). Seguito: vedi V1 e V2 | **ok**: `204`, `permission_closed denied`, `task_done` 2 s dopo (prompt che chiedeva di fermarsi) |
| d) domanda (`AskUserQuestion`) | `needs_you(question)` senza `requestId`, poi `attention_cleared(question)`; il deck non decide (M10) | **ok**: nessuna voce in `permissions`, `detail` con le opzioni, `attention_cleared` alla risposta | **ok**, uguale |
| e1) due subagenti `Explore` in background | due nodi figli, `task_done` solo alla fine (M12) | **ok**: 2 `async_launched`, 2 `subagent_started`/`subagent_done`, padre `working` fino a un solo `task_done` | **ok**, uguale |
| e2) `sleep 60` in background | niente `task_done` mentre il comando gira (M13) | **ok**: `working` con `activity` "1 background command running" per 60 s, `task_done` alla fine (`durationMs` 62464) | **ok** (`durationMs` 62989) |
| f) interruzione (Esc / stop) | niente `task_done`; il nodo esce da `working` quando il transcript mostra l'interruzione (M14) | **ok**: `idle` **31 s** dopo la riga "[Request interrupted by user for tool use]" | **ok**: `idle` **32 s** dopo; le righe che l'app aggiunge dopo l'interruzione non la confondono |
| `/exit` | `session_ended` | **ok** | non provato (sessione dell'app lasciata aperta) |

Differenze tra CLI e app: nessuna nel comportamento del daemon. Il costo del turno più semplice
(a) è più alto nell'app (0,185 $ contro 0,085 $), coerente con i tool MCP che l'app aggiunge (M17):
ipotesi, non misurata.

### Osservazioni e possibili bug

| # | Cosa | Eventi | Stato |
|---|---|---|---|
| V1 | Nella CLI un **"No" nella finestra di permesso è un'interruzione** (il transcript scrive "[Request interrupted by user for tool use]"): nessun hook. Se la richiesta del deck era già scaduta, il nodo resta `needs_attention` (permesso senza `requestId`) finché non lo chiude la rilettura del transcript | `needs_you` Bash 21:45:02 → `permission_closed expired` 21:45:47 → "No" 21:46:17 (transcript) → `idle` 21:46:48, nessun `task_done` | comportamento corretto, chiusura dopo 31 s come in f). Il "No" nell'app non provato |
| V2 | **Dopo un deny dal deck, l'agente ha cercato da solo la causa**: un `ls` della cartella e poi `find .claude -type f -exec … cat …`, che avrebbe letto il file degli hook **con il token**. Fermato dall'utente nella finestra di permesso | `needs_you` Bash con `detail` "find …/.claude -type f …" | **rischio**: in produzione il token sta in `~/.claude/settings.json`, leggibile dall'agente. Proposta: un `message` di deny che dica al modello di non indagare sul blocco |
| V3 | Il costo della sessione non è cresciuto con il turno finale dopo un comando in background nella CLI (fermo a 0,3626 $ dopo il `task_done` di e2, poi di nuovo in crescita con f); nell'app è cresciuto | tree prima e dopo `task_done` | **ipotesi**, da verificare contro il transcript |
| V4 | Prima del primo prompt la sessione c'è già (dall'hook `command` di `SessionStart`) con `surface: unknown`, `idle`, modello noto; diventa `cli`/`desktop` al primo prompt | primo `tree` | atteso; la UI deve accettare `unknown` |
| V5 | `activity` compare (`Bash`, `Task` "N background command running") solo per strumenti che durano: con `Read` e `Write` di pochi ms il tree non lo mostra mai | `tree` ogni ~150 ms | atteso, non un bug |

Nessuna fixture nuova: il daemon non registra gli hook grezzi, e gli scenari ripetono quelli già
coperti da `claude-cli-macos-2.1.346-scenarios.jsonl` e `claude-desktop-macos-2.1.345-scenarios.jsonl`.
Il journal di questa prova non è salvato nel repository (contiene percorsi e prompt locali).

Da fare: lo stesso giro su Windows 11 + Claude Code (vedi la sezione che segue); il "No" nell'app;
due sessioni candidate aperte insieme con l'invio di testo; `/exit` e chiusura nell'app.

## Windows 11: verifica del daemon

13/12/2026. Procedura: [README.md](README.md) §8, sezioni 8.1–8.8, su un clone nuovo del branch
il ramo di integrazione di allora (commit `2fb8e5d`). Daemon Desk in modalità di prova
(`AGENTSTERM_HOME` in una cartella di prova, `localAddr` 127.0.0.1:7350, `deviceAddr` vuoto), hook
nel `.claude/settings.local.json` di una cartella di progetto nuova, ottenuti da
`install-hooks claude --dry-run` con `CLAUDE_CONFIG_DIR` su una cartella vuota (rimasta vuota). Il token
non compare in questo report. Codex non provato.

### Ambiente

| | |
|---|---|
| Windows | 11 Pro 26H2, build 10.0.26300 |
| Claude Code | CLI 2.1.346 (installer ufficiale); app desktop, scheda Code |
| Modello | `claude-opus-5-5` |
| Go | 1.27.4 (installato con `winget`; il modulo chiede 1.24.1) |
| git / curl.exe | 2.54.0 / 8.23.0, con la feature `UnixSockets` |
| `bash` nel PATH | `System32\bash.exe` (WSL). Git Bash esiste ma non è nel PATH |
| Nome utente | senza lettere accentate (il caso del socket accentato di 8.6 non è stato provato) |

`go vet ./...` pulito; `agentctl.exe` compilato. Il daemon parte, `agentctl status` risponde, `curl.exe
--unix-socket` legge il tree. `desk-socket` stampa `%USERPROFILE%\nido-desk\deck\agentd.sock` (43
byte, sotto il limite di 100). `agentd.log` non è nella cartella di prova.

**File globali**: `%USERPROFILE%\.codex\hooks.json` non toccato (ultima modifica prima della prova,
nessuna traccia del daemon). `%USERPROFILE%\.claude\settings.json`: l'impronta **non** è uguale a
quella di 8.1, ma nessuna traccia del daemon (nessun `nido-desk`, `desk/v1`, `X-Desk-Token`, `7350`).
Cambiamenti osservati: uno tra 8.1 e il primo avvio, durante l'installazione di Claude Code (causa non
verificata), e uno al primo avvio della CLI, che ha aggiunto la chiave `theme`, come prevede 8.1.
`%LOCALAPPDATA%\nido-desktop` non esiste.

Le sessioni dell'app e della CLI non erano in finestre dello stesso tipo: la prima CLI girava nel
pannello Terminale dell'app Claude desktop (vedi W3); i controlli di 8.6 sono stati ripetuti in
Windows Terminal.

### Esito

| Scenario | Atteso | CLI | App |
|---|---|---|---|
| a) turno semplice | un `task_done`, nessun `subagent_done`, surface, modello, titolo | **ok**: `surface: cli`, `claude-opus-5-5`, titolo del primo prompt | **ok**: `surface: desktop`; la sessione compare solo al primo prompt (W2) |
| b) permesso risposto nello strumento | `needs_you(permission)` → `permission_closed answered_elsewhere`; `POST` tardivo `409` | **ok**: `POST` tardivo `allow` → `409` "answered in the agent's own dialog; this decision was not applied", file scritto una volta | **ok**, uguale |
| c) deny dal deck | `204`, `permission_closed denied`, nodo non appeso | **ok**: `204`, `denied`, `task_done` 2 s dopo, file non creato. V2: non riferito dall'utente | **ok**, uguale. V2: non riferito dall'utente |
| d) domanda | `needs_you(question)` senza `requestId`, `attention_cleared` | **ok**: nessuna voce in `permissions` | **ok**, uguale |
| e1) due subagenti | 2 `subagent_started`/`subagent_done`, un `task_done` | **ok** | **ok**; in più ogni subagente ha aperto un `needs_you(permission)`, chiuso `answered_elsewhere` (nella CLI no) |
| e2) comando in background | `working` con "1 background command running" ~60 s, un `task_done` | **ok**: ~62 s, un `task_done` (`durationMs` 65316) | **ok**: ~62 s (`durationMs` 67289) |
| f) interruzione | niente `task_done`; `idle` ~30 s dopo | **non ottenuto**: nessun `task_done`, ma il nodo è rimasto `working` per più di 2 minuti (W4) | **ok**: `idle` 30,6 s dopo la riga d'interruzione del transcript, nessun `task_done` |
| `/exit` | `session_ended` | **ok** | non provato |

### Controlli di 8.6 e 8.7

- **SessionStart** (CLI): la sessione era nel tree **prima** del primo prompt (`surface: unknown`, `idle`,
  `model: claude-opus-5-5`, `journalSeq: 0`): l'hook `command` è partito. Nessun errore da riportare,
  `claude --debug` non è stato usato.
- **Socket**: nome utente senza accenti; `status` e `curl.exe --unix-socket` funzionano.
- **Shell di `Bash`**: lo strumento si chiama `Bash`; `Start-Sleep 60` è rimasto in background ~62 s,
  coerente con una shell PowerShell (ipotesi: la shell reale non è stata letta).
- **focus-target** (W3): CLI nel pannello Terminale dell'app, CLI in Windows Terminal e app danno tutti
  `{"kind":"unknown","cwd":…}`, senza `processChain`, anche dopo il primo turno. `capabilities.focus` è
  `false`. Catene reali: `claude.exe ← powershell.exe ← claude.exe (app) ← explorer.exe` e `claude.exe ←
  powershell.exe ← WindowsTerminal.exe ← explorer.exe`.
- **V3** (costo dopo il turno finale di e2): il costo sale dopo il `task_done`, CLI da 0,4586 a 0,4705
  entro 5 s, app da 0,6057 a 0,6220 entro 5 s, poi fermo fino a +22 s. L'ultima riga `assistant` del
  transcript è 13 ms (CLI) e 20 ms (app) **prima** del `task_done`: l'uso dopo lo `Stop` non arriva da
  una nuova riga `assistant`.
- **Processi**: esportati 49 processi (`processes.csv`, non nel repository). Nella CLI in Windows
  Terminal la catena arriva a `WindowsTerminal.exe`, ma il daemon non la riporta (W3).

### Test (`go test ./...`)

49 test falliti in 16 pacchetti su 41 (25 ok); nessun panic. Pacchetti: `cmd/agentctl` (2),
`internal/accounts` (3), `admin` (6), `ble` (12), `claude` (4), `daemon` (7), `desk` (2), `desk/api` (1),
`devices` (2), `herdr` (1), `link` (2), `pki` (1), `queue` (1), `serial` (1), `telegram` (3), `update` (1).
Quelli di Desk sono stati letti:

- `desk.TestWindowsHookCommands`: `bash -c: exit status 1` con il `bash` WSL di `System32` in testa al
  PATH; **passa** con `C:\Program Files\Git\bin` davanti nel PATH (verificato).
- `desk.TestInstallClaude`: `install_test.go:67: mode -rw-rw-rw-`; il test si aspetta `0644`.
- `desk/api.TestDocExamples`: `contract_test.go:43: only 0 examples found`. `desk-protocol.md` ha fine
  riga CRLF (`core.autocrlf=true`) e il test cerca <code>```json\n</code>: ipotesi compatibile, non provata.
- `cmd/agentctl.TestNextStatusLine` e `TestDevicesResetStartsOver`, e gli altri pacchetti, **non
  analizzati**: sono di upstream o non Desk.

### Problemi trovati

| # | Cosa | Messaggio / evidenza | Stato |
|---|---|---|---|
| W1 | `go test` fallisce su Windows in tre test di Desk | vedi sopra: `exit status 1`, `mode -rw-rw-rw-`, `only 0 examples found` | test o ambiente; non corretti |
| W2 | Nell'app la sessione compare solo al primo prompt, non prima come nella CLI | primo evento alle 09:19:39Z, già con `task_done` | da confermare (non provato senza un prompt). Su macOS (V4) la sessione c'era prima del primo prompt, ma il report non distingue CLI e app. Ipotesi: l'app avvia il processo di Claude Code solo al primo messaggio, oppure non esegue l'hook `command` di `SessionStart`. Documentato in `desk-protocol.md` §4 («Quando compare una sessione»): l'app non deve aspettarsi una sessione dell'app desktop prima del primo prompt. Da provare: aprire una sessione nell'app senza scrivere, controllare `claude.exe` nei processi e il tree |
| W3 | `focus-target` dà `kind: unknown` senza `processChain` per CLI e app, anche in Windows Terminal | `{"kind":"unknown","cwd":"%USERPROFILE%\\nido-desk-project"}`, `capabilities.focus: false`. Il codice (`focus.go`) restituisce `unknown` se il PID è 0; il PID viene da `SessionPID` (`internal/daemon/desk.go`), che cerca nelle sessioni "reported" del daemon | ipotesi: la lista non è popolata dal daemon di prova (`hooksClaude: missing`); non verificata |
| W4 | CLI: dopo Esc il nodo non va `idle` | `working` dal prompt (09:11:59Z) per più di 2 minuti, nessun `task_done`; nel transcript solo `api-request` dopo il prompt. Nell'app `idle` dopo 30,6 s | non riprodotto in pulito; l'Esc potrebbe non essere arrivato alla CLI (ipotesi) |
| W5 | Le sessioni chiuse restano nel tree | `session_ended` presente, ma il nodo resta `idle` (`bb2fadf8`, `f6cd3023`) | osservato |
| W6 | La CLI non mostra il testo in streaming: "forging" un minuto e poi tutto insieme | riferito dall'utente | non legato al daemon |

Il journal, `processes.csv` e `gotest.txt` non sono nel repository: contengono percorsi e prompt locali.

## Ipotesi: stato

| # | Ipotesi | Stato |
|---|---|---|
| H1 | Gli hook `http` scattano nell'app desktop di Claude (Windows, macOS) | **confermata su macOS** (M1, hook di progetto); da verificare su Windows |
| H2 | L'app Codex esegue gli hook utente | da verificare |
| H3 | `PermissionRequest` con risposta vuota → compare la finestra dell'app | **confermata su macOS**, CLI e app (M5) |
| H4 | La finestra non compare mentre l'hook attende | **smentita su macOS**: compare in parallelo, vince chi risponde prima (M6); eccezione da capire per i subagenti nella CLI (M7) |
| H5 | `deny` con `message` | **confermata** in CLI Linux (F9) e su macOS in CLI e app (M8) |
| H6 | Formato di `hooks.json` di Codex | **risolta** (F13) |
| H7 | Trust degli hook di Codex | **in parte** (F17): resta come appare nell'app |
| H8 | Uso dei subagenti escluso dal transcript principale | **confermata in CLI** Linux (F5) e macOS (M15); nell'app desktop da ricontrollare (il transcript della prova è stato cancellato con la sessione) |
| H9 | Distinguere Desktop da CLI | **risolta su macOS** (M16): `entrypoint` del transcript e percorso del processo |
| H10 | Voce `it_IT-serena-high` di Piper | da verificare (fuori dalla rete di questo ambiente) |
| H11 | Socket unix da Rust su Windows | da verificare in Fase 2; il socket dal Go si prova con `status` (runbook §2) |
| H12 | `codex://threads/<id>` su Windows | da verificare |
| H13 (nuova) | Le notifiche `Notification` (`permission_prompt`, `idle_prompt`, `agent_needs_input`) arrivano in modalità interattiva | **confermata su macOS** per `permission_prompt`, `idle_prompt`, `auth_success` (M4); `agent_needs_input` non visto |
| H14 (nuova) | `SessionStart` via `http` non è supportato in nessuna modalità, o solo in `-p` | **confermata su macOS**: non arriva né in CLI interattiva né nell'app (M2) |

## Test

- `go vet ./...`: pulito.
- `go test ./...`: tutti i pacchetti passano tranne `internal/daemon` (`TestWatchedHandStartedSession`),
  che fallisce in questo container anche senza le modifiche del fork (dipende dalla scansione dei
  processi). Su macOS 26 Intel passa; da ricontrollare su Windows.
  Anche `cmd/agentctl` (`TestCompletionFromEachScript`) fallisce qui, già prima del fork: il
  container non ha `zsh`.
- `go test ./internal/desk/...`: 10 test del probe, verdi.
