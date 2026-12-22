| 3 | **Capacità effettive** (fatto). Contratto **1.4**: `server.agents` (il daemon trova `claude` e `codex`). In Impostazioni, «Strumenti»: per ciascuno trovato, stato, lettura, primo piano, copia, invio diretto, **prima** di ogni sessione. Per Codex nessun «sì» finché non è provato con uno vero. | `backend/internal/desk/agents.go`, `derive.ts`, `AgentsPanel.svelte` | Nessun «sì» che il daemon non abbia verificato; il non trovato dice cosa manca. | Reale per il rilevamento su Linux; Codex solo rilevazione; macOS e Windows da provare |
# Nidō — piano di implementazione desktop

Per le decisioni di prodotto, le milestone 0.2–1.0 e lo stato delle prove, partire dalla
[roadmap di Nidō](PRODUCT.md). Le fasi qui sotto conservano la pianificazione tecnica originale.

Il lavoro corrente usa una sola app Tauri per Linux, Windows 11 e macOS. Su Linux
il riferimento iniziale è Debian 13 con XFCE su X11. Per riprodurre le prove vedere
[build e collaudo Linux](../desktop/README.md#linux-debian-13-e-xfce). Verificare su
ciascun sistema la stessa revisione prima di dichiarare la parità delle funzioni.

> Piano per Windows 11 e macOS 26: overlay desktop (Tauri) con albero
> padre → subagenti, inspector, permessi dal deck, focus delle finestre e voce (Piper + whisper.cpp).
>
> **Piano iniziale approvato** (§7). Per le verifiche di partenza e il lavoro in parallelo vedere [phase0/report.md](phase0/report.md) e §7.1.
> Le note "Fase 0" in questo documento riportano quanto già verificato.
> **Base analizzata:** codice di partenza al commit `7a3fd0e` (6 dicembre 2026).

## Legenda

Nel documento ogni affermazione ha una delle tre etichette:

- **[V-codice]**: verificato leggendo il codice upstream (indico il file).
- **[V-doc]**: verificato sulla documentazione ufficiale o sui sorgenti del tool (Claude Code: pagina
  *Hooks* di code.claude.com; Codex: sorgenti di `openai/codex`, `codex-rs/hooks`, letti il 10/12/2026).
- **[IPOTESI]**: da verificare nella Fase 0.

---

## 0. Cose da sapere prima di approvare

Prima del piano, cinque scoperte che cambiano alcune decisioni già prese:

1. **Licenza [V-codice].** Al commit analizzato upstream non contiene un file `LICENSE`, e
   `packaging/linux/copyright` dice esplicitamente `License: none-yet — The repository has no licence
   file yet`. Hai scritto che la licenza è verificata: forse c'è un accordo con l'autore o una licenza
   aggiunta dopo. Senza una licenza vale "tutti i diritti riservati", e GitHub permette il fork ma non la
   modifica né la ridistribuzione. Ti chiedo di confermarlo prima della Fase 0 (vedi Domande aperte, D1).
2. **Codex non ha hook HTTP [V-doc].** In `codex-rs/hooks` i tipi di handler sono solo `command`,
   `mcp_tool`, `prompt` e `agent`. Per Codex quindi l'ingest passa da un hook `command` che lancia
   `agentctl.exe hook codex`: è un binario Go, quindi niente bash e funziona nativamente su Windows.
   Per Claude restano gli hook `http`, come deciso.
3. **Codex ha più eventi di quelli elencati [V-doc]:** `SessionStart`, `UserPromptSubmit`,
   `PreToolUse`, `PermissionRequest`, `PostToolUse`, `PreCompact`, `PostCompact`, `SubagentStart`,
   `SubagentStop`, `Stop`, `Interrupt` (più `SessionEnd`). Questo permette una macchina a stati quasi
   pari a quella di Claude.
4. **Upstream oggi non riceve hook dalle sessioni avviate a mano [V-codice].** `agentctl hook` inoltra
   l'evento solo se è presente `AGENTSTERM_ID` (`cmd/agentctl/main.go:314`), cioè solo per gli agenti
   che il deck avvia in tmux. Le sessioni esterne, compresa l'app desktop di Claude, sono solo
   "osservate" tramite transcript e `claude agents --json`, e la roadmap upstream lo dice: *"needs you"
   isn't visible without hooks*. Gli hook globali sono quindi davvero la parte nuova del fork.
5. **Su Windows upstream non avvia né controlla agenti [V-codice].** `internal/tmux/run_windows.go`
   restituisce `ErrUnsupported`, `processTTYs` su Windows è vuoto e il focus non c'è. In compenso
   **il daemon compila** per `windows/amd64` e `darwin/arm64` (verificato qui con `CGO_ENABLED=0 go build`).

---

## 1. Architettura attuale di nido (sintesi)

### 1.1 Componenti

| Parte | Cosa fa | Riuso nel fork |
|---|---|---|
| `backend/cmd/agentctl` | un solo binario: daemon (`serve`), CLI, `hook`, `statusline`, `mcp`, `install` come servizio | **sì**, esteso |
| `backend/internal/daemon` | orchestrazione: watcher (live, codex, orca, herdr, cmux), azioni (answer, focus, interrupt), `Hook()` | **sì**, con estensioni in file separati |
| `backend/internal/claude` | `hooks.go` (macchina a stati da hook), `transcript.go` (tail JSONL, token, costo, modello, ultima risposta), `subagents.go` (ciclo di vita dei subagenti dal transcript), `live.go` (`claude agents --json`, scansione dei processi) | **sì**, quasi tutto |
| `backend/internal/codex` | thread dell'app e della CLI di Codex dai rollout `~/.codex/sessions/…/rollout-*.jsonl` (sqlite3 opzionale, assente su Windows) | **sì** |
| `backend/internal/store` | `Entry` (Agent + stato interno), persistenza, `Subscribe()` per gli SSE, griglia "Needs you", tempo lavorato (`worked.go`) | **sì** |
| `backend/internal/model` | tipi wire del protocollo v1 (`Agent`, `Prompt`, `Subagent`, `Tokens`…) | **sì**, senza modifiche |
| `backend/internal/server` | API `/v1` su tre listener: socket unix (hook, CLI, app), `127.0.0.1:7340` (web, cookie) e `:7341` (TLS 1.3 con certificato client) | **sì** + nuovo namespace `/desk/v1` |
| `backend/internal/pricing` | tariffe Claude per milione di token, costo e finestra di contesto | **sì** + tariffe OpenAI |
| `backend/internal/proc` | processi, `Open()`, CPU, con varianti `_windows.go` | **sì** |
| `backend/internal/web/static` | `deck-core.js`, `pets.js`, `pet-poses.js`: pixel art in **JS puro, senza DOM** | **sì**, nella UI Tauri (se la licenza lo permette) |
| `clients/flutter`, `clients/macos`, `firmware/`, `link/`, `ble/`, `telegram/` | UI Flutter, app menu bar, schede ESP32, Deck Link, Telegram | **no**: restano nel repo, intatti e fuori dalla build, per facilitare i merge da upstream |
| `packaging/windows/nido.iss` | installer Inno Setup per utente, senza amministratore | da sostituire con il bundler di Tauri (Fase 6) |

### 1.2 Modello e stati [V-codice]

- `model.Agent`: `id`, `status` (`starting | running | waiting | idle | error | exited`), `activity`
  (tool e dettaglio), `waiting` (`Prompt` con `kind` `permission | question | input` e opzioni),
  `tokens` (input, output, cacheRead, cacheWrite), `context`, `costUsd`, `turns`, `unseen` (turno
  finito e non ancora guardato), `subagents[]`, `startedAt`, `statusSince`, `lastActive`.
- **I subagenti non sono agenti**: `model.Subagent` ha solo `{id, title, type, tool}` e compare
  solo finché lavora. Non ha token, costo, durata o stato proprio. Il ciclo di vita viene ricostruito
  dal transcript principale (`async_launched`, `task-notification`, `resumedAgentId`) e dai file
  `<session>/subagents/agent-<id>.jsonl` con `.meta.json` (`agentType`, `description`).
- Le transizioni sono in `claude.Apply` (`hooks.go`): `UserPromptSubmit`/`PreToolUse` portano a
  `running`, `PermissionRequest` e `Notification(permission_prompt | elicitation_dialog)` portano a
  `waiting`, `Stop` porta a `idle` + `unseen` (oppure resta `running` se ci sono subagenti in
  background), `SessionEnd` porta a `exited`. Gli eventi con `agent_id` vengono attribuiti al
  subagente e non cambiano lo stato del padre, tranne le richieste di attenzione.
- `claude.Settle` chiude i turni che gli hook non hanno chiuso, leggendo il transcript (Esc, hook
  persi).

### 1.3 API ed eventi [V-codice, `docs/protocol.md`]

- `GET /v1/state` e `GET /v1/events` (SSE): un evento `state` con **lo stato completo** a ogni
  modifica (debounce di circa 150 ms), più `: ping` ogni 15 s. Non ci sono delta.
- Azioni: `POST /v1/agents/{id}/answer | prompt | focus | interrupt | dismiss`.
  `answer` **digita il tasto nel terminale** (tmux, herdr, cmux, Orca). Per le sessioni esterne
  restituisce un errore.
- Regola di upstream (`AGENTS.md`): ogni nuovo campo di `Agent` o endpoint `/v1` richiede il
  corrispondente in `link.proto`, altrimenti un test fallisce. **Per questo il fork non tocca `/v1`.**
- Esiste già un modo sicuro di modificare il `settings.json` di Claude: `claude/accountstatus.go`
  preserva l'ordine delle chiavi, fa il backup in `settings.json.nido.bak` e scrive in modo
  atomico. Lo riuso per `install-hooks`.

### 1.4 Stato su Windows [V-codice + README]

| Funzione | Windows upstream |
|---|---|
| build del daemon, servizio all'avvio, aggiornamenti, socket unix (`%LOCALAPPDATA%\nido\agentd.sock`) | sì (mai provato su un PC reale) |
| sessioni Claude osservate (`claude agents --json`, oppure processi via PowerShell) | sì, senza TTY |
| avviare agenti, digitare nei terminali, saltare alla finestra | **no** |
| tray app | **no** (apre il browser) |

### 1.5 Test

`go vet ./...` è pulito. `go test ./...` passa in 34 pacchetti su 35. Qui fallisce solo
`daemon/TestWatchedHandStartedSession`, che dipende dalla scansione dei processi nel container: è un
problema di ambiente, non del codice. Da ricontrollare su macOS e Windows reali in Fase 0.

---

## 2. Architettura target

### 2.1 Diagramma

```mermaid
flowchart LR
  subgraph Tools["Agenti (Windows / macOS)"]
    CD["Claude Desktop app<br/>(scheda Code)"]
    CC["Claude Code CLI"]
    XD["Codex app"]
    XC["Codex CLI"]
  end

  subgraph Disk["File locali"]
    CT["~/.claude/projects/**/*.jsonl<br/>+ subagents/agent-*.jsonl"]
    XT["~/.codex/sessions/**/rollout-*.jsonl"]
  end

  subgraph Daemon["agentctl serve (Go, sidecar)"]
    HIN["/desk/v1/hooks/claude<br/>(HTTP, loopback + token)"]
    HCX["/desk/v1/hooks/codex<br/>(socket unix)"]
    PERM["Permission broker<br/>(richieste in attesa + timeout)"]
    TREE["internal/desk: albero<br/>Session → Agent(parent_id)"]
    UP["upstream: store + claude.Apply<br/>+ Tail + Subagents + codex"]
    EVJ["Journal degli eventi<br/>(subagent_done, needs_you, task_done)"]
    SSE["/desk/v1/events (SSE)<br/>+ /v1 invariato"]
  end

  subgraph App["Nidō (Tauri)"]
    RS["Core Rust: client SSE (socket unix),<br/>tray, hotkey, focus Win32/AppKit"]
    UI["Webview: overlay pixel-art,<br/>albero, inspector"]
    TTS["Coda TTS → Piper"]
    STT["PTT → whisper.cpp → router comandi"]
  end

  CD & CC -- "hook http" --> HIN
  XD & XC -- "hook command:<br/>agentctl hook codex" --> HCX
  CD & CC -. scrive .-> CT
  XD & XC -. scrive .-> XT
  CT & XT -. tail .-> UP
  HIN & HCX --> UP --> TREE --> EVJ --> SSE
  HIN & HCX <--> PERM
  SSE --> RS --> UI
  RS --> TTS
  STT --> RS -- "decisione / testo" --> PERM
  RS -- "focus finestra" --> CD & CC & XD & XC
```

### 2.2 Decisioni (tue, con le precisazioni emerse)

| # | Decisione | Precisazione |
|---|---|---|
| 1 | Shell Tauri 2 | Il core Rust parla con il daemon **attraverso il socket unix**, che esiste anche su Windows 10 1803+ [V-codice], e inoltra gli eventi alla webview. In questo modo non servono cookie, porte esposte o pairing: è lo stesso modello di fiducia dell'app menu bar di upstream. |
| 2 | Daemon come sidecar | Upstream installa `agentctl` come **servizio al login**, attivo anche ad app chiusa. Da sidecar il daemon vive solo con l'app. Quando il daemon è giù, un hook HTTP di Claude fallisce in modo non bloccante e Claude prosegue normalmente [V-doc]; `agentctl hook codex` esce subito con 0. Propongo il sidecar come default e il servizio al login come opzione (D4). **Il fork usa una cartella dati e porte proprie** (es. `nido`, `127.0.0.1:7350`), così può convivere con un nido originale installato. |
| 3 | Hook globali | Claude: `type: "command"` con `agentctl hook claude` dal 20 dicembre 2026 (prima `type: "http"`: a daemon spento Claude mostrava un errore a ogni evento, vedi §3.1). Codex: `type: "command"` con `agentctl hook codex` (vedi §0.2). |
| 4 | Token dai transcript | Si riusa `claude.Tail` sul transcript principale **e su ogni `subagents/agent-<id>.jsonl`** (percorso esatto in `SubagentStop.agent_transcript_path` [V-doc]). Per Codex si legge `token_count` nei rollout. |
| 5 | Permessi dal deck | Si usa la risposta della richiesta HTTP, o lo stdout di `agentctl hook codex`. Allo scadere si risponde 2xx a corpo vuoto, oppure exit 0 senza output: **[IPOTESI]** l'app mostra allora la propria finestra di dialogo (la doc non lo dice esplicitamente). |
| 6 | Focus delle finestre | Lo fa **il processo Tauri**, non il daemon. Il click sul deck rende l'app il processo in primo piano, e su Windows il processo in primo piano può cedere il foreground (`AllowSetForegroundWindow` e `SetForegroundWindow`): è il modo più affidabile per aggirare il foreground lock. Il daemon fornisce solo il bersaglio (tipo di app, PID, catena dei processi). |
| 7–8 | Piper, whisper.cpp | Nel processo Tauri, dietro le interfacce `TtsEngine` e `SttEngine`. |

### 2.3 Moduli nuovi e modificati

Il principio: **aggiungere file, non riscriverli.** Le modifiche ai file upstream sono piccole e
isolate (registrazione di watcher, rotte e comandi).

```
backend/
  internal/desk/                 NUOVO: tutto ciò che è specifico del fork
    tree.go                      albero Session → Agent, stati derivati, timer
    claudehook.go                mappatura evento Claude → albero (+ inoltro a claude.Apply)
    codexhook.go                 mappatura evento Codex → albero
    broker.go                    richieste di permesso in attesa (canali, timeout, annullamento)
    journal.go                   eventi semantici per voce e notifiche (ring buffer + id progressivo)
    usage.go                     token e costo per subagente (tail dei file subagents/)
    roles.go                     agent_type → ruolo/avatar (configurabile)
    install.go                   install-hooks / uninstall-hooks (riusa settingsDoc + backup)
    server.go                    rotte /desk/v1/* (registrate da server.go con 3 righe)
  internal/codex/hooks.go        NUOVO: parsing dei payload hook Codex
  internal/pricing/openai.go     NUOVO: tariffe GPT/Codex (tabella sovrascrivibile da config)
  cmd/agentctl/desk.go           NUOVO: `hook codex`, `hook claude` (fallback), `install-hooks`,
                                 `uninstall-hooks`, `hooks status`
  internal/daemon/desk.go        NUOVO: collega desk.Tree allo store e ai watcher
  internal/server/server.go      MODIFICA MINIMA: monta /desk/v1 su unix e loopback
  cmd/agentctl/main.go           MODIFICA MINIMA: avvia desk, nuovi sottocomandi
desktop/                         NUOVO: app Tauri 2
  src-tauri/
    src/daemon.rs                avvio sidecar, health check, riavvio
    src/sse.rs                   client SSE su socket unix → eventi Tauri
    src/focus/{windows,macos}.rs focus delle finestre
    src/voice/tts/{mod,piper}.rs trait TtsEngine + coda
    src/voice/stt/{mod,whisper}.rs trait SttEngine + PTT
    src/input/{pty,clipboard}.rs invio di testo
    tauri.conf.json              sidecar `binaries/agentctl-<triple>`, tray, always-on-top
  src/                           UI (TypeScript + Svelte 5 + Vite)
    lib/pixel/                   riuso di pets.js / deck-core.js (vedi D1)
    components/{Deck,AgentNode,Inspector,PermissionCard,Settings}.svelte
  resources/voices/, models/     scaricati al primo avvio, non nel repo
docs/PLAN.md, docs/desk-protocol.md, docs/phase0-report.md
```

### 2.4 Modello ad albero

```go
// internal/desk/tree.go
type Session struct {
    Key       string    // "claude:<session_id>" | "codex:<session_id>"
    Harness   string    // claude | codex
    Surface   string    // desktop | cli | unknown   (da Fase 0: come distinguerle)
    Cwd       string
    DeckID    string    // id dell'Agent upstream corrispondente (collega /v1 e /desk/v1)
    RootID    string    // id del nodo padre
    PID       int       // da `claude agents --json` / scansione processi; 0 se ignoto
}

type Node struct {
    ID         string     // root: "<sessionKey>"; subagente: "<sessionKey>/<agent_id>"
    ParentID   string     // "" per il padre
    SessionKey string
    AgentType  string     // "Explore", "general-purpose", "Plan", custom…; "main" per il padre
    Role       string     // explore | coder | reviewer | planner | generic (roles.go)
    Title      string     // descrizione del task (meta.json / SubagentStart / prompt)
    State      DeskState  // WORKING | NEEDS_ATTENTION | COMPLETED | IDLE
    Activity   *model.Activity
    Attention  *Attention // motivo, prompt, richiesta di permesso aperta
    Tokens     model.Tokens
    CostUSD    float64
    CostExact  bool       // false se il modello non è in tabella
    StartedAt  time.Time
    EndedAt    time.Time  // zero se in corso → timer live
    ActiveFor  time.Duration // tempo effettivo in WORKING (per il padre: worked.go)
    Transcript string
    LastMessage string    // last_assistant_message di SubagentStop/Stop
}
```

**Mappatura degli stati.** Upstream resta la fonte di verità per il padre:

| DeskState | Padre (da `model.Agent`) | Subagente |
|---|---|---|
| `WORKING` | `starting`, `running` (anche `Background`) | tra `SubagentStart` e `SubagentStop`, senza richieste aperte |
| `NEEDS_ATTENTION` | `waiting` (permission, question, input) oppure `error` | evento che chiede attenzione con il suo `agent_id` (`WaitAgent` upstream) |
| `COMPLETED` | `idle` + `unseen` (turno finito, non ancora visto) oppure `exited` | dopo `SubagentStop`, resta visibile N minuti (configurabile), poi viene archiviato |
| `IDLE` | `idle` già visto | — |

---

## 3. Contratto degli eventi

### 3.1 Ingresso Claude Code (HTTP hook) — [V-doc] salvo dove indicato

> **Cambiato il 20 dicembre 2026.** Tutti gli eventi usano ora un hook `command` con `args`
> (`agentctl`, `["hook", "claude"]`) verso il socket unix. La configurazione `http` qui sotto è quella
> di prima: funziona ancora e `install-hooks` la sostituisce. Motivo: con un hook `http` un
> collegamento rifiutato è sempre un errore visibile in Claude e la documentazione non offre un'opzione
> per tacerlo; in una sessione servita a claude.ai blocca anche i comandi (sotto). Eventi, campi e risposte non cambiano.

Configurazione scritta da `install-hooks` in `~/.claude/settings.json`, **solo con il tuo consenso
esplicito**:

```jsonc
{
  "hooks": {
    "PermissionRequest": [{ "matcher": "*", "hooks": [{
      "type": "http",
      "url": "http://127.0.0.1:7350/desk/v1/hooks/claude",
      "headers": { "X-Desk-Token": "<token generato>" },  // letterale: vedi R5
      "timeout": 90                                          // > attesa del deck (default 45 s)
    }]}],
    "PreToolUse":  [{ "matcher": "*", "hooks": [{ "type": "command", "command": "\"…agentctl\" hook claude", "timeout": 10 }]}],
    // dal 20 dicembre 2026 anche PreToolUse passa da agentctl: vedi sotto
    "SessionStart": [{ "hooks": [{ "type": "command", "command": "\"…agentctl\" hook claude", "timeout": 5 }]}]
    // Fase 0 (F2): SessionStart non arriva con un hook http, solo con uno command
    // + UserPromptSubmit, PostToolUse, PostToolUseFailure, PermissionDenied, Notification,
    //   SubagentStart, SubagentStop, Stop, StopFailure, PreCompact, PostCompact, SessionEnd
  }
}
```

- Ogni gruppo aggiunto porta un marcatore (URL `…/desk/v1/hooks/claude`) che permette a
  `uninstall-hooks` di togliere **solo** i propri gruppi e lasciare intatti gli hook dell'utente.
- Ogni gruppo `command` del deck è riconosciuto da `agentctl … hook claude`, per lo stesso motivo.
- `onFailure` non viene **mai** impostato: con il default, un fallimento non blocca nulla [V-doc]. **Eccezione
  verificata il 20 dicembre 2026 su macOS:** in una sessione servita a claude.ai (una sessione cloud
  che usa il Mac via Remote Control) un hook `http` `PreToolUse` che non trova il daemon (Nidō chiuso
  o `daemonMode: external` senza servizio) blocca ogni comando con «gave no verdict»; con il daemon
  acceso il comando passa. Per questo `PreToolUse` passa da `agentctl hook claude`, che con il
  servizio spento esce subito (0, nessun output: circa 6 ms su Linux). Lo stesso
  giorno ci sono passati anche gli altri eventi (nota in testa a questa sezione). Dopo l'aggiornamento `hooks status` dice `outdated` finché non si
  reinstallano gli hook.
- Campi comuni [V-doc]: `session_id`, `prompt_id`, `transcript_path`, `cwd`, `permission_mode`,
  `hook_event_name`, `agent_id` e `agent_type` (presenti quando l'evento viene da un subagente).

| Evento | Campi usati | Effetto sull'albero | Journal |
|---|---|---|---|
| `SessionStart` (hook `command`, F2) | `source`, `model`, `agent_type`, `session_title` | arricchisce la Session; la Session nasce comunque **al primo evento di qualsiasi tipo**; `source=compact` chiude la compattazione | — |
| `UserPromptSubmit` | `prompt` | padre → WORKING; `lastPrompt` (con redazione dei segreti, già in upstream) | — |
| `PreToolUse` | `tool_name`, `tool_input`, `tool_use_id`, `agent_id` | attività del nodo (padre o subagente); `AskUserQuestion` → NEEDS_ATTENTION | — |
| `PermissionRequest` | `tool_name`, `tool_input`, `permission_suggestions`, `agent_id` | nodo → NEEDS_ATTENTION; **la richiesta resta aperta nel broker** | `needs_you` |
| `PermissionDenied` | | chiude la richiesta aperta | — |
| `PostToolUse` / `PostToolUseFailure` | `tool_use_id`, `agent_id` | chiude l'attesa (risposta data altrove), attività azzerata | — |
| `Notification` | `notification_type` ∈ {`permission_prompt`, `elicitation_dialog`, `agent_needs_input`, `idle_prompt`, `agent_completed`…}, `message` | attenzione o idle (come `claude.Apply`) | `needs_you` (deduplicato) |
| `SubagentStart` | `agent_id`, `agent_type` | crea un nodo figlio WORKING, `StartedAt` | `subagent_started` (non annunciato di default) |
| `SubagentStop` | `agent_id`, `agent_type`, `agent_transcript_path`, `last_assistant_message`, `background_tasks` | figlio → COMPLETED, `EndedAt`, tail finale dei token | `subagent_done` |
| `Stop` | `last_assistant_message`, `background_tasks` | `background_tasks` vuoto → padre COMPLETED; altrimenti resta WORKING per i figli (F7) | `task_done` solo con `background_tasks` vuoto |
| `StopFailure` | | padre → NEEDS_ATTENTION (errore) | `needs_you` (errore) |
| `PreCompact` / `PostCompact` | `trigger` | attività "Compact" | — |
| `SessionEnd` | `reason` | padre → COMPLETED/exited; i figli aperti vengono chiusi | — |

Nota Fase 0: `UserPromptSubmit` arriva anche per le notifiche di fine dei subagenti in background
(`<task-notification>`, F8): vanno riconosciute e non trattate come un prompt nuovo.

**Risposta HTTP**

- Tutti gli eventi tranne `PermissionRequest`: `204`/`200` a corpo vuoto, entro pochi millisecondi
  (l'elaborazione è asincrona).
- `PermissionRequest`: la risposta resta in attesa finché arriva una decisione dal deck o scade il
  tempo.
  - allow: `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"}}}`
  - deny: `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"deny","message":"Negato dal deck"}}}`
    (il formato del deny segue i campi documentati; la doc non ne dà un esempio completo → verifica in Fase 0)
  - timeout del deck, deck chiuso o errore: `200` a corpo vuoto, cioè "nessuna decisione".
    **[IPOTESI H3]** l'app mostra allora la sua finestra di dialogo.
  - Niente `updatedPermissions` ("consenti sempre") nell'MVP: scriverebbe nelle impostazioni
    dell'utente. Possibile più avanti, come opzione esplicita.

### 3.2 Ingresso Codex (hook command) — [V-doc] dai sorgenti `codex-rs/hooks`

```jsonc
// ~/.codex/hooks.json (su Windows %USERPROFILE%\.codex\hooks.json; oppure CODEX_HOME)
{ "hooks": {
    "PermissionRequest": [{ "hooks": [{ "type": "command",
        "command": "\"C:\\…\\agentctl.exe\" hook codex", "timeout": 90 }]}],
    "SessionStart": […], "UserPromptSubmit": […], "PreToolUse": […], "PostToolUse": […],
    "SubagentStart": […], "SubagentStop": […], "Stop": […], "PreCompact": […], "PostCompact": […]
} }
```

- Formato di `hooks.json` **[V-doc, Fase 0 F13]**: `{"description"?, "hooks": {"<Evento>": [{"matcher"?,
  "hooks": [{"type": "command", "command", "commandWindows"?, "timeout"?, "async"?, "statusMessage"?,
  "onFailure"?}]}]}}`. Per gli eventi che non chiedono risposta si usa `"async": true`.
- Fiducia: cambiare il comando cambia l'hash e richiede una nuova approvazione (F17), quindi
  `agentctl` deve stare in un percorso stabile tra un aggiornamento e l'altro.
- **Trust [V-doc]:** Codex calcola un hash degli hook non gestiti e li esegue solo dopo
  l'approvazione dell'utente (`hook_trusted_hash`, `bypass_hook_trust`). Un amministratore può
  imporre `allow_managed_hooks_only` in `requirements.toml`. `install-hooks` lo dice chiaramente e
  `hooks status` mostra se Codex li ha approvati **[IPOTESI H7: come leggerlo]**.
- Payload: `PermissionRequest` → `session_id`, `cwd`, `model`, `permission_mode`, `agent_id`,
  `agent_type`, tool e input. `SubagentStart` → `agent_id`, `agent_type`, `transcript_path`,
  `turn_id`. `SubagentStop` → in più `agent_transcript_path`, `last_assistant_message`,
  `stop_hook_active`.
- Uscita per `PermissionRequest`: `{"hookSpecificOutput":{"hookEventName":"PermissionRequest","decision":{"behavior":"allow"|"deny","message":"…"}}}`.
  `updatedInput`, `updatedPermissions` e `interrupt` sono **riservati** e Codex li rifiuta. Non vanno inviati.
- `agentctl hook codex`: legge stdin (max 1 MiB) e lo invia con POST al socket unix
  (`/desk/v1/hooks/codex`). Per `PermissionRequest` attende la risposta e la scrive su stdout; per
  tutto il resto non scrive niente. **Esce sempre con 0**, ed entro 2 s se il daemon non risponde.
  Non usa shell né bash.

### 3.3 Uscita verso la UI — `/desk/v1` (solo socket unix e loopback, mai in rete)

| Metodo | Percorso | Contenuto |
|---|---|---|
| GET | `/desk/v1/tree` | `{ sessions: [Session & { nodes: Node[] }], journalSeq }` |
| GET | `/desk/v1/events` | SSE: `tree` (stato completo, debounce di 150 ms, come upstream), `journal` (un evento semantico alla volta, con `seq`), `permission` (richiesta aperta o chiusa) |
| POST | `/desk/v1/permissions/{reqId}` | `{"decision":"allow"\|"deny","message"?}` → `204`; `409` se è già chiusa o scaduta |
| POST | `/desk/v1/nodes/{id}/focus-target` | `{kind: "claude-desktop"\|"codex-desktop"\|"terminal", pid, processChain[], cwd}`: il focus lo esegue Tauri |
| POST | `/desk/v1/nodes/{id}/text` | `{"text": "..."}` → il PTY se la sessione è gestita dal deck (§5), altrimenti `422` con `fallback: "clipboard"` |
| POST | `/hooks/v1/install`, `/hooks/v1/uninstall`, GET `/hooks/v1/status` | come la CLI; la UI chiede sempre conferma prima di scrivere |
| POST | `/desk/v1/hooks/claude` | ingresso degli hook (solo loopback, header `X-Desk-Token`) |
| POST | `/desk/v1/hooks/codex` | ingresso degli hook (solo socket unix) |

Evento del journal:

```jsonc
{ "seq": 412, "at": "2026-12-10T14:03:11Z",
  "kind": "subagent_done" | "needs_you" | "task_done" | "subagent_started" | "error",
  "nodeId": "claude:3f…/agent-def456", "sessionKey": "claude:3f…",
  "agentType": "Explore", "role": "explore", "title": "mappa i percorsi di retry",
  "reason": "permission" | "question" | "input" | "error" | null,
  "detail": "npm test",   // già redatto
  "durationMs": 81234, "costUsd": 0.42 }
```

`/v1` resta **identico**, quindi l'interfaccia web di upstream continua a funzionare sullo stesso
daemon.

---

## 4. Roadmap

Stime indicative per una persona: S ≤ 2 giorni, M 3–5, L 1–2 settimane.

### Fase 0 — Verifiche iniziali (M)

**Obiettivo:** sapere cosa arriva davvero prima di scrivere logica.

**Task**

1. Preparazione del repo (dopo la tua approvazione): importare upstream con la storia
   (`git remote add upstream …`, merge con `--allow-unrelated-histories` in `main` del fork),
   così i merge futuri da upstream restano semplici. Aggiungere `docs/PLAN.md`.
2. Build e test del daemon **su Windows 11 reale** e su macOS 26: `go build`, `go vet`, `go test ./...`
   (annotando i test che dipendono da tmux o pty). Avvio di `agentctl serve` e verifica del socket
   unix su Windows.
3. `agentctl hook-probe`: un comando **temporaneo** in un file separato, che apre un endpoint HTTP su
   loopback e salva in `probe/<data>.jsonl` ogni payload grezzo, intestazioni comprese. Per Codex
   usa un `command` che salva stdin.
4. Con il tuo permesso esplicito, file per file: configurare gli hook **in un profilo di prova**.
   Per Claude conviene `CLAUDE_CONFIG_DIR` puntato a una cartella di prova, se l'app desktop lo
   rispetta; altrimenti `settings.json` reale con backup. Per Codex, `CODEX_HOME` di prova.
5. Scenari da registrare in ognuno dei quattro casi (Claude Desktop, Claude CLI, Codex app, Codex CLI)
   su entrambi gli OS:
   - prompt semplice, poi tool, poi Stop;
   - richiesta di permesso: **la finestra dell'app appare mentre l'hook è in attesa?** Cosa succede
     se rispondo dall'app? E se l'hook risponde vuoto, allow o deny? (H3, H4)
   - 2–3 subagenti in parallelo, uno in background, uno che chiede un permesso;
   - domanda (AskUserQuestion), compattazione, interruzione con Esc, chiusura.
6. Transcript: dove finiscono i file dei subagenti (Claude: `<session>/subagents/agent-*.jsonl` e
   `.meta.json` [V-codice]; Codex: rollout separati? collegati al padre come?), se **l'uso dei
   subagenti è incluso o escluso** dal transcript principale (H8), e come distinguere Desktop da CLI
   (campo `entrypoint`? processo padre?) (H9).
7. PID e finestre: `claude agents --json` su Windows (con `pid`), catena dei processi fino alla
   finestra (Windows Terminal, conhost, VS Code), processo dell'app Claude e dell'app Codex.
8. Voce: test di Piper con la voce italiana (esistenza di `it_IT-serena-high`, H10) e latenza;
   whisper.cpp `small` e `medium` sui due PC.

**Uscita:** `docs/phase0-report.md`, con una tabella evento × superficie × OS (arriva / non arriva /
campi), le fixture anonimizzate in `backend/internal/desk/testdata/` (niente percorsi, nomi o
host reali, come chiede `AGENTS.md`) e le decisioni aggiornate.

**Criteri di accettazione:** ogni ipotesi H1–H12 è confermata o smentita, con una prova;
il daemon gira su Windows reale; ci sono fixture per ogni evento usato in Fase 1.

**Rischi:** l'app Codex non esegue gli hook utente o richiede l'approvazione a ogni modifica;
l'app desktop di Claude ignora `CLAUDE_CONFIG_DIR` (si lavora allora sul file reale, con backup).

### Fase 1 — Backend (L)

**Obiettivo:** il daemon espone un albero corretto in tempo reale e media i permessi.

**Task**

1. `internal/desk`: `tree.go`, `claudehook.go` e `codexhook.go`, che mappano il payload su un
   evento interno comune e poi sull'albero.
2. Adozione automatica: un hook di una sessione sconosciuta crea l'`Entry` upstream come sessione
   esterna osservata (`External: true`, `tool: claude|codex`), riusando la logica di
   `AddLive`/`syncLive`, e la passa a `claude.Apply`. Così anche `/v1` vede finalmente `waiting`.
   Si evitano duplicati con `syncLive` tramite `SessionID`.
3. `broker.go`: mappa `reqId → chan Decision`, attesa configurabile (default 45 s, < timeout
   dell'hook), annullamento su `PostToolUse`, `PermissionDenied` o `SessionEnd`, una decisione sola
   (la prima vince).
4. `usage.go`: tail incrementale dei transcript dei subagenti (stesso codice di `claude.Tail` su
   un'`Entry` ombra), costo per nodo e totale dell'albero. Per Codex, `token_count` dai rollout.
5. `pricing/openai.go` e override delle tariffe da `config.json`; `CostExact=false` per i modelli
   sconosciuti.
6. `journal.go`: deduplica (stesso `needs_you` dalla `Notification` e dal `PermissionRequest`),
   ring di 500 eventi, `seq` monotono, ripresa SSE con `Last-Event-ID`.
7. Timer: `StartedAt`/`EndedAt` per nodo; per il padre, tempo effettivo da `worked.go`.
8. `install-hooks` / `uninstall-hooks` / `hooks status`:
   - idempotente: una seconda esecuzione non cambia nulla;
   - backup con timestamp prima di ogni scrittura (`settings.json.desk-YYYYMMDD-HHMMSS.bak`),
     scrittura atomica, ordine delle chiavi conservato (riuso di `settingsDoc`);
   - tocca solo i gruppi con il marcatore del deck; `--dry-run` mostra il diff;
   - **nessuna scrittura senza `--yes` o conferma interattiva.**
9. Configurazione: porta, cartella dati, attesa dei permessi, archiviazione dei subagenti, mappa dei
   ruoli.
10. `docs/desk-protocol.md`.

**File:** `backend/internal/desk/*` (nuovi), `internal/codex/hooks.go`, `internal/pricing/openai.go`,
`cmd/agentctl/desk.go`, modifiche di poche righe a `internal/server/server.go` e
`cmd/agentctl/main.go`.

**Criteri di accettazione**

- Test con fixture reali della Fase 0: per ogni scenario, la sequenza di stati attesa di padre e
  figli (test table-driven).
- Test del broker: allow, deny, timeout → risposta vuota, risposta data dall'app → annullata,
  decisione doppia → `409`.
- `install-hooks` su file di esempio: idempotente, conserva hook e chiavi dell'utente, `uninstall`
  riporta il file a uno equivalente all'originale.
- `go vet ./...` e `go test ./...` verdi su Linux, macOS e Windows (CI); i test upstream invariati
  passano.
- Overhead: meno di 5 ms per hook non bloccante sul daemon.

**Rischi:** cambi di formato nei transcript o negli hook (mitigazione: parsing tollerante e test
sulle fixture); doppio conteggio quando lo stesso evento arriva dall'hook e dal transcript.

### Fase 2 — App Tauri MVP (L)

**Obiettivo:** l'overlay sempre visibile che mostra l'albero.

**Task**

1. Scaffold Tauri 2 in `desktop/`, con `agentctl` come `externalBin` (sidecar) per triple
   `x86_64-pc-windows-msvc`, `aarch64-pc-windows-msvc`, `aarch64-apple-darwin`, `x86_64-apple-darwin`.
2. `daemon.rs`: avvio con cartella dati del fork, health check sul socket, riavvio con backoff,
   arresto alla chiusura (oppure lascia attivo il servizio, D4).
3. `sse.rs`: client HTTP su socket unix (`hyper` + `tokio::net::UnixStream`; su Windows
   `uds_windows` o un named pipe **[IPOTESI H11]**: se il socket unix non funziona da Rust, si ripiega
   su loopback con un token), riconnessione con backoff 1→10 s e watchdog dei 40 s (come upstream).
4. Finestra overlay: senza decorazioni, `alwaysOnTop`, trasparente, trascinabile, posizione
   ricordata, una sola pillola che si espande per mostrare l’albero. Tray con stato aggregato (icona
   arancione se qualcuno ti aspetta), mostra/nascondi, impostazioni, esci.
5. UI: card della sessione → padre in alto, figli indentati; avatar per ruolo (pixel art riusata, o
   nuova se D1 non lo permette), badge di stato, timer live, costo.
6. Inspector: token in/out/cache read/cache write, costo (con "stima"), durata, attenzione con
   motivo e dettaglio, azioni (in Fase 2 i pulsanti approva/nega sono disattivati).

**Criteri di accettazione:** con 1 padre e 5 subagenti reali gli stati si aggiornano in meno di 1 s;
il timer avanza; dopo un riavvio del daemon l'overlay si riconnette da solo; consumo a riposo sotto
1% di CPU e 150 MB di RAM (app + daemon); funziona su Windows 11 e macOS 26.
Misura del 19 dicembre 2026 su Mac Intel ([dettagli](ram-mac-test.md#esito-del-19-dicembre-2026-mac-intel)):
a riposo app + daemon 46–86 MB, che salgono a circa 165–172 MB contando i processi WebKit della
finestra; subito dopo una dettatura circa 368 MB, finché il modello non si libera (5 minuti).

**Rischi:** trasparenza e always-on-top con più monitor e DPI diversi su Windows; macOS che nasconde
le finestre always-on-top negli Spaces a schermo intero (`NSWindowCollectionBehavior` da regolare).

### Fase 3 — Attenzione e azioni (M) — *chiude l'MVP*

**Task**

1. Approva/nega nell'inspector e nella card ("needs you" in evidenza), con conto alla rovescia della
   scadenza; quando scade la card dice "rispondi nell'app".
2. Focus:
   - Windows (`windows` crate): mappa PID → finestre con `EnumWindows` e
     `GetWindowThreadProcessId`; per le CLI risale la catena dei padri (`CreateToolhelp32Snapshot`)
     fino a un processo con finestra visibile (Windows Terminal, conhost, Code). Poi
     `ShowWindow(SW_RESTORE)` + `SetForegroundWindow`, chiamati mentre il deck è in primo piano. Di
     riserva: `AttachThreadInput` sul thread in primo piano, o il trucco del tasto ALT simulato.
   - macOS (`objc2-app-kit`): `NSRunningApplication(processIdentifier:).activate(options:)`. Per le
     CLI attiva l'app del terminale e, per iTerm2, la scheda tramite TTY, riusando la logica di
     upstream (`iterm2`) attraverso il daemon.
   - App desktop: si porta in primo piano l'**app**, non la singola sessione. Per Codex esiste anche
     il deep link `codex://threads/<id>` [V-codice: `focusExternal`], forse anche su Windows **[H12]**.
3. Notifiche di sistema (`tauri-plugin-notification`) per `needs_you` e `task_done`; il clic apre
   l'inspector del nodo.

**Criteri di accettazione:** un permesso approvato dal deck sblocca la sessione in meno di 1 s, sia
in Claude Desktop sia in Codex, su entrambi gli OS; alla scadenza compare la finestra dell'app; il
focus funziona per Claude Desktop, Codex app, Windows Terminal e Terminal/iTerm2 di macOS.

**Rischi:** foreground lock di Windows (mitigato agendo dal processo che ha appena ricevuto il clic);
se la finestra dell'app appare comunque durante l'attesa (H4), lo stesso permesso potrebbe essere
deciso due volte. Il broker annulla la richiesta quando arriva `PostToolUse`.

### Fase 4 — Voce in uscita (M)

**Task**

1. `trait TtsEngine { fn synth(&self, text, voice) -> Result<Pcm>; }`; implementazione Piper come
   sidecar (`piper.exe` o `piper`, voce `.onnx` + `.json` scaricata al primo uso con verifica
   SHA-256); riproduzione con `rodio`.
2. Coda: un annuncio alla volta, priorità (`needs_you` > `task_done` > `subagent_done`), fusione
   delle raffiche ("tre subagenti hanno finito"), scarto degli annunci diventati inutili (per
   esempio il permesso già deciso), limite di frequenza.
3. Template in italiano (`desktop/src-tauri/voice/it.toml`), per esempio:
   - `subagent_done`: "{ruolo} ha finito: {titolo_breve}."
   - `needs_you` (permission): "{agente} chiede il permesso di {azione}."
   - `task_done`: "Il task principale di {progetto} è finito, in {durata}."
4. Avatar "sta parlando": la UI riceve `speaking{nodeId, start/end}` dalla coda.
5. Impostazioni: eventi da annunciare, silenzioso (e muto temporaneo dalla tray), volume, voce.

**Criteri di accettazione:** nessuna sovrapposizione con 10 eventi in 2 s; latenza dall'evento alla
voce sotto 1,5 s su entrambi i PC; un cambio di motore richiede solo una nuova implementazione del
trait.

**Rischi:** dimensione delle voci (60–120 MB per una `high`); qualità della pronuncia dei nomi
tecnici (mitigazione: normalizzazione del testo, per esempio `npm` → "enne pi emme").

### Fase 5 — Voce in entrata (L)

**Task**

1. Push-to-talk con `tauri-plugin-global-shortcut` (stati premuto e rilasciato), cattura audio con
   `cpal` a 16 kHz mono, VAD semplice per tagliare i silenzi.
2. `trait SttEngine`; whisper.cpp tramite `whisper-rs` (oppure sidecar `whisper-cli`), con modello
   `base`, `small` o `medium` scelto in base all'hardware e scaricato al primo uso. Lingua `it`.
3. Router dei comandi: grammatica breve prima del testo libero ("approva", "nega", "approva tutto"
   con conferma, "focus", "silenzio", "ripeti"). Se c'è un permesso aperto sul nodo selezionato, va
   al broker.
4. Testo libero verso l'agente selezionato:
   - **sessioni CLI gestite dal deck:** `agentctl run claude|codex …` le avvia in un PTY proprio
     (ConPTY su Windows, pty su macOS), che inoltra input e output al terminale dell'utente e
     permette al deck di scriverci. È l'unico modo affidabile e multipiattaforma;
   - **sessioni CLI avviate a mano:** su macOS si riusa iTerm2 (API di upstream), su Windows
     `AttachConsole` + `WriteConsoleInput` in modo **sperimentale**; altrimenti si ripiega sul punto
     successivo;
   - **app desktop: SPERIMENTALE.** Testo negli appunti, focus dell'app e incolla simulato
     (`SendInput` Ctrl+V / `CGEvent` Cmd+V), **senza Invio automatico** di default. Su macOS servono
     i permessi di Accessibilità; gli appunti precedenti vengono ripristinati.
5. Conferma visiva (e vocale, se attiva) del testo riconosciuto prima dell'invio, con 2 s per
   annullare.

**Criteri di accettazione:** "approva" e "nega" funzionano al 95% in una stanza silenziosa;
trascrizione del comando sotto 2 s con `small` su CPU moderna; l'invio alla CLI gestita dal deck
funziona su entrambi gli OS; l'invio all'app desktop è segnalato come sperimentale nella UI.

**Rischi:** permessi del microfono su macOS (entitlement e `NSMicrophoneUsageDescription`);
l'incolla simulato può finire nel campo sbagliato; antivirus o EDR su Windows che bloccano
`SendInput` o `WriteConsoleInput`.

### Fase 6 — Distribuzione (M)

**Task:** bundler di Tauri (Windows: NSIS per utente, senza amministratore, come oggi upstream;
macOS: `.dmg` universale), avvio automatico (`tauri-plugin-autostart`), aggiornamenti
(`tauri-plugin-updater` con chiave Ed25519; un solo canale per app e sidecar, al posto dell'updater
di upstream), firma opzionale (Authenticode, Developer ID + notarizzazione), CI su
`windows-latest` e `macos-latest`. All'uninstall, `uninstall-hooks` viene proposto **con conferma**.

**Criteri di accettazione:** installazione pulita su una VM Windows 11 e su un Mac senza strumenti di
sviluppo; aggiornamento tra due versioni; disinstallazione che non lascia hook attivi (o lo segnala).

**Rischi:** SmartScreen e Gatekeeper senza firma; i modelli voce e STT non vanno nell'installer
(dimensione), si scaricano al primo uso.

---

## 5. Rischi trasversali

| # | Rischio | Impatto | Mitigazione |
|---|---|---|---|
| R1 | Licenza upstream assente (§0.1) | bloccante per la ridistribuzione e per il riuso della pixel art | conferma o permesso scritto dell'autore (D1) |
| R2 | La finestra di permesso dell'app non appare finché l'hook attende (H3/H4) | ritardo se l'utente non guarda il deck | attesa breve (45 s, configurabile), conto alla rovescia visibile, annuncio vocale immediato |
| R3 | Formati di hook e transcript cambiano spesso (sono tool in evoluzione rapida) | stati sbagliati | parsing tollerante, fixture versionate, `hooks status` che mostra la versione del tool |
| R4 | L'app Codex non esegue gli hook utente o ne richiede l'approvazione | niente Codex dal vivo | ripiego sul watcher dei rollout già presente in upstream (stato senza permessi) |
| R5 | Token letterale in `settings.json` | un processo locale potrebbe inviare eventi finti; anche un agente può leggere il token da `settings.json` (nella verifica su Mac, dopo un deny, l'agente cercava da solo la causa nei file di `.claude/`). Impatto limitato: il token permette solo di inviare hook, non di leggere né di decidere; il caso peggiore sono eventi o richieste finte nel deck | endpoint solo su loopback, token a scopo ristretto (può solo inviare hook, non leggere né agire), rotazione con `install-hooks --rotate`; il messaggio di deny chiede al modello di non indagare sul blocco né leggere la configurazione degli hook |
| R6 | Doppio conteggio dei token (padre e subagenti) | costi gonfiati | verifica H8 in Fase 0 e test dedicato |
| R7 | Conflitti di merge con upstream | manutenzione | modifiche confinate in `internal/desk` e `desktop/`; patch di poche righe a `server.go`/`main.go`; merge periodico |
| R8 | Focus su Windows (foreground lock, Windows Terminal con più schede) | si attiva la finestra, non la scheda | dichiararlo; per le schede si valuta più avanti `wt.exe focus-tab` |
| R9 | Daemon come sidecar: niente stato ad app chiusa | si perde lo storico | servizio al login opzionale (D4); lo stato si ricostruisce comunque dai transcript |

## 6. Ipotesi da verificare in Fase 0

| # | Ipotesi |
|---|---|
| H1 | Gli hook `http` di `~/.claude/settings.json` scattano nell'app desktop di Claude su **Windows e macOS** (la doc dice "Desktop app" in generale) |
| H2 | L'app Codex (Windows e macOS) esegue gli hook di `~/.codex/hooks.json` come la CLI |
| H3 | `PermissionRequest` con risposta vuota fa comparire la normale finestra di permesso (Claude e Codex) |
| H4 | La finestra di permesso **non** compare finché l'hook è in attesa (oppure compare e "vince il primo") |
| H5 | `deny` con `message` viene mostrato a Claude e Codex come motivo, senza interrompere la sessione |
| H6 | Struttura esatta di `hooks.json` di Codex (matcher, nome del campo timeout) |
| H7 | Come si vede e si concede il trust degli hook di Codex dall'app e dalla CLI |
| H8 | L'uso di token dei subagenti è **escluso** dal transcript principale di Claude (sta solo in `subagents/`); Codex: come vengono registrati i subagenti nei rollout |
| H9 | Come distinguere una sessione Desktop da una CLI (campo del payload o del transcript, processo padre) |
| H10 | La voce Piper `it_IT-serena-high` esiste: nel catalogo che conosco ci sono `it_IT-paola-medium` e `it_IT-riccardo-x_low`, va controllato |
| H11 | Il socket unix funziona da Rust su Windows (altrimenti loopback con token) |
| H12 | `codex://threads/<id>` funziona anche su Windows |

## 7. Decisioni (10/12/2026)

| # | Decisione |
|---|---|
| D1 | Licenza: confermata dall'utente, si procede |
| D2 | Storia di upstream importata nel repo; Flutter, firmware e simili restano intatti ma fuori dalla build |
| D3 | Codex tramite hook `command` (`agentctl hook codex`): obbligato, Codex non ha hook HTTP |
| D4 | Daemon come **sidecar** (si ferma con l'app), con un'opzione nelle impostazioni per tenerlo come servizio al login |
| D5 | Attesa sui permessi **45 s** (configurabile), poi decide l'app con la sua finestra |
| D6 | Fase 0 con hook di progetto in una cartella di prova; nessun file globale toccato |
| D7 | UI in **Svelte 5 + TypeScript + Vite** (default proposto, accettato) |
| D8 | Ruoli: explore, coder, reviewer, planner, generic; mappa `agent_type → ruolo` configurabile (default proposto, accettato) |
| D9 | UI in italiano, con i testi in un file di traduzione fin da subito (default proposto, accettato) |

## 7.1 Lavoro in parallelo

Il contratto tra daemon e app è in [desk-protocol.md](desk-protocol.md), con un daemon finto
(`agentctl desk-mock`) che lo rispetta. **`main` è il ramo di lavoro**: ogni sessione parte da `main`,
lavora sul proprio branch e apre una PR verso `main`. Fino alla milestone 0.3 faceva da ramo di
integrazione: ora è in pari con `main` e non si usa più.

| Sessione | Branch | Lavoro | Cartelle |
|---|---|---|---|
| A — Backend | `claude/desk-backend` | Fase 1 | `backend/internal/desk/` (tranne `api/`, `mock/`, `probe/`), `backend/cmd/agentctl/desk*.go` |
| B — App | `claude/desk-app` | Fase 2 sul daemon finto | `desktop/` (tranne `desktop/crates/`) |
| C — Voce | `claude/desk-voice` | Fase 4 e prototipo della Fase 5 | `desktop/crates/deck-voice/` |

Il contratto (`backend/internal/desk/api`, `desktop/contract/`, `docs/desk-protocol.md`) cambia solo
con una PR verso `main`, con un solo responsabile.

## 8. Prossimi passi

Seguire la [prossima verifica di prodotto](PRODUCT.md#prossima-verifica) e i criteri del
[pilot vocale](VOICE-PILOT.md). Registrare separatamente i risultati con simulatore e sessioni reali.

Il [confronto con Decepticon](design-references/decepticon-vincoli.md) raccoglie il ragionamento
e i criteri di verifica proposti per i limiti delle sessioni cloud e le approvazioni vocali.

## 9. Milestone 0.3 · Primo avvio e sessioni (piano)

Obiettivo da [PRODUCT.md](PRODUCT.md#milestone): su una macchina pulita si arriva alla prima
sessione o a una demo in circa un minuto; il pulsante + sceglie progetto e agente; Claude e Codex
mostrano le capacità davvero disponibili. Si parte da Claude Code; Codex segue senza bloccare.

**Base.** Ramo `claude/laughing-curie-8496yr`, portato a `a648607` (ramo di integrazione dopo
la PR 29). Le PR di questa milestone puntavano al ramo di integrazione; i passi 1–4 sono su `main`
(PR 31 e 32).

**Dipendenza.** Il + apre una sessione con `agentctl open-terminal`, che è nella bozza
[#23](https://github.com/iamstedes/nido-archivio/pull/23) (daemon e contratto, area di un altro responsabile).
Nel passo 2 la PR 23 è un prerequisito: va unita prima, oppure il + resta dietro `capabilities.send`
e non apre nulla. Non la riscrivo da qui.

| Passo | Cosa | Dove | Criterio di uscita | Tipo di prova |
|---|---|---|---|---|
| 1 | **Primo avvio di Claude in una cartella nuova** (fatto, strada 2). `agentctl run` si annuncia al daemon (`POST /desk/v1/runs`, contratto **1.3**) e il daemon elenca la run in `Tree.pendingRuns` finché non arriva il primo hook. Dopo 8 s di silenzio la pillola dice «Claude non ha ancora risposto: guarda il terminale». Non legge lo schermo di Claude, non scrive in `~/.claude`, non risponde da sola alla fiducia. | `backend/internal/desk/` (+ contratto), `desktop/src/` | Con una cartella nuova la pillola non resta muta: dice cosa serve e dove. | Fatto con Claude Code vero su Linux; finestra nativa, macOS e Windows da provare |
| 2 | **Pulsante +** (fatto su Linux con Claude vero; finestra nativa, macOS e Windows da provare). Scelta di cartella e agente, poi `open-terminal`. L'agente non installato è disattivato con il motivo. | `desktop/src/components/`, `desktop/src-tauri/` | Dal + si apre una sessione che compare nell'albero e può ricevere un invio. Con due candidate, il messaggio arriva solo a quella scelta. | Linux reale; macOS e Windows da provare |
| 3 | **Capacità effettive.** Mostrare per Claude e Codex: installato, hook collegati, invio diretto, lettura, focus. Ogni limite accanto all'azione. | `Capabilities.svelte`, `derive.ts` | Nessun «sì» che il daemon non abbia verificato; il non installato dice cosa manca. | Reale per Claude; Codex solo rilevazione |
| 4 | **Primo avvio guidato e demo** (fatto per gli hook di Claude e il passaggio demo → agenti veri; Codex e macchina pulita da provare). Rileva Claude e Codex, spiega i permessi, propone gli hook (`install-hooks`) con consenso esplicito, microfono facoltativo. Senza agenti, demo su richiesta. | `desktop/src/`, `agentctl install-hooks` | Da app appena installata alla prima sessione o alla demo senza terminale né socket a mano. | Mock + Linux; **macchina pulita da provare dall'utente** |
| 5 | **Misura del minuto.** Cronometrare dall'installazione alla prima sessione o alla demo. | `.deb`, README | Tempo e passaggi registrati in PRODUCT.md. | Ambiente pulito: non disponibile in questo container |

**Ordine.** 1 → 3 → 4 → 2 (il + dopo la PR 23) → 5. Un passo = una PR piccola, ciascuna con
l'elenco di cosa è verificato davvero, cosa è mock e cosa resta da provare.

**Fuori da questa milestone.** Sessioni aperte prima degli hook (`tracking: seen`), Wayland,
errore dopo la chiusura (0.4), voce.

**Rischi.** Il passo 1 non dipende dall'output di Claude Code (non lo legge), ma la soglia di 8 s è una scelta e non una misura. Un terminale avviato a mano non si annuncia. L'ordine dei passi 2 e 4 dipende dalla PR 23.

## 10. Milestone 0.4 · Conversazione e storia (piano)

Obiettivo da [PRODUCT.md](PRODUCT.md#milestone): lettura, dettatura, invio confermato, risposte alle
domande e riepiloghi funzionano con più sessioni; posso cercare gli eventi di oggi e distinguere
costi stimati e dati mancanti. Questo è un piano: ciò che è fatto è nella riga «Stato» qui sotto.

**Stato.** Passo 2 fatto (PR verso `main`): `GET /desk/v1/history`, contratto 1.5, sull'anello in
memoria (500 eventi, nessun file). Provato con test Go, mock e un daemon vero su Linux (filtri,
parametri sbagliati → 400, nessun file di cronologia). Non provato: sessioni vere con molti eventi,
il tetto di 500 misurato su un giorno di lavoro.

Passo 3 fatto (PR verso `main`): pannello «Oggi» (◷) con filtri e ricerca, che dice «dal HH:MM, da quando il daemon è acceso» e se i più vecchi sono stati scartati. Provato con vitest, `cargo test` del client e Chromium + daemon finto; **non** nella finestra Tauri nativa né con sessioni vere.

Passo 6, rivisto il 19 dicembre (contratto 1.10): niente conferma né «Copia», opzioni come righe cliccabili e risposta libera, provata con Claude Code vero su macOS; vedi [protocollo](desk-protocol.md#rispondere-a-una-domanda-post-choice-16). Quanto segue è lo stato precedente. Passo 6, parte di lettura, fatta (PR verso `main`): l'ispettore mostra la domanda e le opzioni numerate, con «Copia»; nessun invio della scelta e nessun cambio di contratto. Provato con Claude Code vero su Linux e con vitest. **Invio diretto della scelta** (D-B) fatto dopo la prova: il tasto del numero basta (Claude Code vero su Linux), contratto 1.6 (`POST …/choice`, `capabilities.choose`), con conferma esplicita e un rifiuto per ogni dubbio; provato con due sessioni insieme, il tasto arriva solo a quella scelta. Non provato: più parti, più di 9 opzioni, macOS, Windows, Codex, finestra nativa.

Passo 4 fatto (PR verso `main`): riepilogo «Cosa è successo mentre ero via?» in cima a «Oggi», composto da regole dagli eventi, con periodo a scelta; chi ti aspetta ancora viene dall'albero; nessun costo; lettura ad alta voce solo a richiesta, dal pulsante «Leggi il riepilogo» (comando `voice_read_text`, D-D); da ascoltare con un motore vero. Provato con vitest e Chromium + daemon finto; **non** nella finestra nativa né con sessioni vere.

Passo 5 fatto (PR verso `main`): riga «Spesa stimata delle sessioni in elenco» con «≥», «prezzo non noto» e «senza dati». Provato con vitest e Chromium + daemon finto; **non** nella finestra nativa né con un modello vero senza prezzo.

**Base.** `main` (0.3 dentro). Ogni passo è una PR verso `main`, piccola, con l'elenco di cosa è
verificato davvero, cosa è mock e cosa resta da provare. Il contratto condiviso cambia in una PR sola,
con un solo responsabile (vedi sezione 7.1).

**Prima di cominciare.** La 0.3 non è chiusa: mancano le prove nella finestra Tauri nativa (scheda di
primo avvio e +), su macOS e Windows 11, e il passo 5 (il minuto su una macchina pulita). Non
bloccano i passi qui sotto che stanno nel daemon, ma i passi 1 e 6 hanno bisogno del tuo computer.

### Cosa c'è già e cosa manca (letto nel codice, non supposto)

| Voce | Oggi | Manca |
|---|---|---|
| Lettura | `GET /desk/v1/nodes/{id}/answer` (risposta intera dal hook `Stop`), `voice_read_answer` | Provarla sull'intero ciclo con più sessioni; distinguere sempre anteprima (`lastMessage`) e risposta intera |
| Dettatura e invio confermato | Bozza modificabile, scelta del destinatario, invio solo dopo conferma, prove con due sessioni Claude su Linux (testo, senza microfono) | Il ciclo completo con il microfono vero sulla stessa build, con due candidate |
| Domande | Si leggono in Nidō, con le opzioni numerate (passo 6) e «Copia», e si risolvono nello strumento (stato all'apertura della milestone) | Nessun modo di rispondere da Nidō (invio diretto: solo dopo la prova, D-B) |
| Cronologia | Anello di 500 eventi **in memoria** (`JournalKeep`), perso al riavvio del daemon; `GET /desk/v1/history` (1.5) lo filtra e lo cerca | Tetto da misurare (D-A: niente disco); l'app lo usa dal passo 3 |
| Riepilogo | Niente | «Cosa è successo mentre ero via?» |
| Costi | `costUsd` e `costExact` per nodo e per evento; con `costExact: false` l'app scrive «≥»; «n/d» quando non c'è; dal passo 5 un totale che dice cosa manca | Totale per un periodo (serve la storia: oggi solo le sessioni in elenco) |

### Decisioni

| | Decisione | Proposta | Perché conta |
|---|---|---|---|
| D-A | La cronologia va su disco? | **No (deciso il 18 dicembre).** Nessun file, nessuna cronologia su disco: gli eventi restano in memoria nel daemon finché è acceso e si perdono al riavvio | Un permesso può contenere un comando che hai chiesto di eseguire: non lo scriviamo su disco. Conseguenza: «gli eventi di oggi» vuol dire «da quando il daemon è acceso», e l'app lo dice |
| D-B | Si risponde alle domande da Nidō? | **Come proposto (deciso).** Non subito: prima domanda e opzioni leggibili e copia della risposta; l'invio diretto solo dopo una prova con Claude vero che dimostri quale tasto arriva dove. **Rivista il 19 dicembre 2026**: dopo la prova, l'utente ha deciso che **un clic sull'opzione risponde subito, senza conferma**, che si possa anche scrivere una risposta propria e che non ci sia «Copia» | È un invio in una schermata dello strumento che non controlliamo. Va tenuto separato dai permessi e dal testo dettato. Al posto della conferma: il daemon rifiuta se la domanda è cambiata o chiusa e accetta una sola risposta per domanda |
| D-C | Il riepilogo è testo composto dal daemon/app o scritto da un modello? | **Regole, per ora (deciso il 18 dicembre; si può rivedere).** Composto da regole sugli eventi: nessun modello, nessun invio di dati fuori dal computer | Il pilot tiene audio e trascrizione in locale; un riepilogo con un modello esterno sarebbe una scelta di prodotto |
| D-D | Il riepilogo è anche letto ad alta voce? | **Come proposto (deciso).** Solo a richiesta, mai come annuncio automatico; separato dagli annunci di stato e dalla lettura della risposta di un agente | Regola già scritta in AGENTS.md |

### Passi

| Passo | Cosa | Dove | Criterio di uscita | Tipo di prova |
|---|---|---|---|---|
| 1 | **Ciclo vocale con più sessioni.** Dettare a una sessione, cambiare finestra, confermare: il messaggio arriva una volta sola a quella scelta, con due candidate. Lettura della risposta intera, con l'anteprima segnata come tale | solo prove, nessun codice nuovo previsto | Un messaggio confermato arriva una volta alla sessione scelta; destinazione sparita o ambigua → bozza conservata | **Il tuo computer** (microfono, finestre). Nel container solo con la voce finta |
| 2 | **Cronologia in memoria** (D-A: niente disco). `GET /desk/v1/history?since=&kind=&session=&q=` (contratto **1.5**) sull'anello che il daemon già tiene; il tetto (oggi 500 eventi) va deciso misurando con sessioni vere. La risposta dice da quando parte e se l'anello si è riempito | `backend/internal/desk/`, contratto | La ricerca filtra per sessione, tipo e testo; la risposta dice se mancano eventi più vecchi; il daemon non scrive nessun file di cronologia | Test Go + daemon vero su Linux |
| 3 | **Pannello «Oggi».** Elenco degli eventi dall'avvio del daemon (la scritta lo dice) con filtri e ricerca, dall'app | `desktop/src/` | Trovo «chi mi ha chiesto un permesso alle 14» senza uscire da Nidō | Mock + daemon vero; finestra nativa da provare |
| 4 | **Riepilogo «Cosa è successo mentre ero via?»** (D-C, D-D). Lavori finiti, blocchi, decisioni in attesa, spesa stimata, calcolati dagli eventi dall'ultima volta che ho guardato | `derive.ts` (+ voce a richiesta) | Il riepilogo nomina solo ciò che è negli eventi; senza eventi dice che non è successo niente | Prove su dati sintetici, poi con Claude vero |
| 5 | **Costi: stimato, esatto, mancante.** Ogni totale dice quanto è esatto, quanto stimato (≥) e per quante sessioni non ci sono dati | `derive.ts`, componenti dei costi | Nessun totale senza dire cosa manca; nessun numero inventato | Prove su dati sintetici |
| 6 | **Domande** (D-B). Prima: domanda e opzioni leggibili, copia della risposta. Poi, solo dopo una prova con Claude vero, invio diretto della scelta alle sessioni gestite (dal 19 dicembre senza conferma, D-B) | contratto (se serve un campo per le opzioni), daemon, app | Una domanda aperta si capisce da Nidō senza aprire il terminale; l'invio diretto, se arriva, è dimostrato con una domanda vera | Claude vero (Linux) per la parte di lettura; l'invio diretto **solo dopo** la prova |

**Ordine.** 2 → 3 → 5 → 4 → 6, con 1 in parallelo appena hai il computer. I passi 2 e 6 toccano il
contratto: una PR sola per volta, un responsabile.

**Fuori da questa milestone.** Wayland, sessioni aperte prima degli hook (`tracking: seen`), Codex vero,
aggiornamenti automatici, installazione su macchina pulita (1.0).

**Rischi.** Senza disco, un riavvio del daemon cancella la storia e «oggi» può essere meno di un giorno: l'app deve dirlo, non lasciarlo intendere. Un
riepilogo costruito da regole può dire poco: meglio poco e vero. Le opzioni di una domanda non sono
nel contratto di oggi: potrebbe servire un campo nuovo, e quindi un cambio di versione. L'invio di
una scelta in una schermata dello strumento dipende dal modo in cui Claude Code disegna quella schermata
e può cambiare con una sua versione.
