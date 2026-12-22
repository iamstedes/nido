# Nidō — protocollo `/desk/v1`

Il contratto tra il daemon (`agentctl`) e l'app desktop: cosa serve e cosa accetta. È versionato
(`apiVersion` **1.13**) ed è in tre posti che vanno cambiati insieme, **in una sola PR verso
`main`, con un solo responsabile**:

- `backend/internal/desk/api/api.go`: i tipi Go;
- `desktop/contract/desk-api.ts`: gli stessi tipi in TypeScript;
- questo documento. Gli esempi marcati `<!-- example: … -->` sono verificati da un test
  (`backend/internal/desk/api/contract_test.go`), che controlla anche che i campi Go e TypeScript
  coincidano.

L'API `/v1` di upstream non cambia: tutto ciò che il fork aggiunge sta qui.

**Versioni.** Il minor sale quando si aggiungono campi, endpoint o valori; il major quando qualcosa
cambia o sparisce. I client **ignorano i campi che non conoscono**, così un daemon più nuovo non
rompe un'app più vecchia. Cosa è nuovo in 1.1: `Session.tracking` e `Session.capabilities`,
`GET /desk/v1/nodes/{nodeId}/answer`, `tool` e `costExact` in `JournalEvent`, lo stato degli hook
`outdated`, e `fallback: clipboard` che ora vuol dire solo "copiato" (§5). Cosa è nuovo in 1.2: il `kind`
`attention_cleared` in `JournalEvent`. Cosa è nuovo in 1.3: `Tree.pendingRuns` (le sessioni avviate con
`agentctl run` di cui nessun hook ha ancora parlato) e `POST /desk/v1/runs`, con cui `agentctl run` si
annuncia (§4, «Sessione avviata ma muta»). Cosa è nuovo in 1.4: `Server.agents`, quali strumenti (Claude Code,
Codex) il daemon trova sul computer prima che esista una sessione (§4, «Agenti trovati»). Cosa è nuovo in 1.5:
`GET /desk/v1/history`, gli eventi del journal che il daemon tiene in memoria, filtrabili (§4, «Storia degli eventi»). Cosa è nuovo in 1.6: `POST /desk/v1/nodes/{nodeId}/choice`, per scegliere l'opzione di una domanda
con un solo tasto, e `capabilities.choose` (§4, «Rispondere a una domanda»). Cosa è nuovo in 1.7:
`capabilities.sendBlock`, perché non si può inviare a una sessione, e `server.agentctl`, il percorso del
daemon che l'app mette nei comandi che mostra (§5, «Invio diretto»). Cosa è nuovo in 1.8: l'invio a una
sessione Claude Code aperta a mano, attraverso la sua casella dei messaggi (`capabilities.sendVia: "inbox"`,
§5, «Invio nella casella della sessione»), `sendBlock: "bypass"`, `fallback: "check"` e le sessioni già
aperte nell'albero (`tracking: "seen"`). Cosa è nuovo in 1.9: `surface: "cloud"`, una sessione cloud di
Claude Code collegata a una cartella di questo computer, e `sendBlock: "cloud"` (§4, «Sessioni cloud»). Cosa è
nuovo in 1.10: a una domanda si risponde anche con parole proprie (`ChoiceRequest.text`,
`capabilities.chooseText`), e il daemon non preme nulla se il log della sessione dice che la domanda è chiusa
(§5, «Rispondere a una domanda»). Cosa è nuovo in 1.11: la versione di Claude Code, di ogni sessione
(`Session.agentVersion`, `Session.versionTested`) e installata (`AgentInfo.version`, `AgentInfo.versionTested`), e
l'elenco delle versioni provate (`Server.claudeTested`): tutti campi opzionali (§4, «Versione di Claude Code»). Cosa è
nuovo in 1.12: `surface: "editor"`, il plugin di Claude Code in VS Code o in un editor derivato (§4, «Plugin
nell'editor»). Cosa è nuovo in 1.13: `Node.repeat`, facoltativo, un indizio che un agente ripete lo stesso comando
che continua a fallire (§4, «Gira a vuoto»).

Per lo sviluppo c'è un daemon finto che rispetta questo contratto: `agentctl desk-mock` (§6).

## 1. Trasporto e sicurezza

| | |
|---|---|
| App ↔ daemon | HTTP/1.1 sul **socket unix** del daemon (Windows 10 1803+ li supporta). Nessuna porta di rete, nessun cookie: fidarsi del socket vale come fidarsi dell'utente, come per l'app menu bar di upstream |
| Hook di Claude → daemon | `agentctl hook claude` (hook `command` con `args`, senza shell) → `POST /desk/v1/hooks/claude` sul socket unix. Se il daemon è spento esce con 0 senza scrivere niente: Claude va avanti da solo |
| Hook http di Claude (versioni precedenti) | `POST /desk/v1/hooks/claude` sul listener **loopback** (`127.0.0.1`), con il token nell'header `X-Desk-Token`. Nidō non li installa più, ma quelli già scritti funzionano finché non si passa ai nuovi. Si accetta solo l'host giusto e un `Origin` assente o uguale all'host, come per `/mcp` in upstream |
| Hook di Codex → daemon | `agentctl hook codex` (hook `command`) → `POST /desk/v1/hooks/codex` sul socket unix |
| Header interno degli hook `command` | `agentctl hook` manda `X-Desk-Hook-Chain` (i processi sopra l'hook, letti mentre l'hook è ancora in esecuzione: PID e nome, dal padre in su) con `SessionStart` (per Codex anche con `UserPromptSubmit`), per trovare il processo della sessione. È fra `agentctl` e il daemon: accettato **solo sul socket unix**, mai sul loopback http; l'app non lo usa |
| `X-Desk-Run` | il run id di `agentctl run`, mandato dall'hook `SessionStart`; accettato solo sul socket unix. Il canale daemon → run è privato (`<cartella dati>/runs/<id>.sock`, 0600) e non fa parte di /desk/v1 |
| Mai | sul listener di rete (`:7352` nel fork) |

**La rete resta chiusa.** L'app avvia il daemon con `agentctl serve --network-opt-in`: il listener
di rete si apre solo se `config.json` contiene `deviceAddr` oppure c'è già un dispositivo o un
computer accoppiato e approvato (una scheda USB non approvata non conta). Senza, restano solo il socket unix e il loopback, e su Windows
il firewall non chiede niente per il daemon. Per accoppiare il primo dispositivo: scrivi
`"deviceAddr": ":7352"` in `config.json` e riavvia l'app. `agentctl serve` avviato a mano non cambia.
`agentctl doctor` e l'interruttore «Network» della dashboard web leggono solo `config.json`: senza
`deviceAddr` possono mostrare la rete accesa anche se questo daemon non ascolta.

**Dove sta il socket.** `agentctl serve` ascolta su `<cartella dati>/agentd.sock`: sotto macOS e
Linux `~/.local/share/nido`, sotto Windows `%LOCALAPPDATA%\nido`,
oppure `$AGENTSTERM_HOME` se è impostata. Se il percorso supera i 100 byte, il socket va nella
cartella temporanea dell'utente. L'app non lo ricostruisce da sé: chiede a `agentctl desk-socket`,
che stampa il percorso esatto con le stesse regole (e la stessa `AGENTSTERM_HOME`) che userà
`serve`.

Gli errori sono `{"error": "messaggio"}` con uno stato 4xx/5xx, come in `/v1`.

## 2. Endpoint

| Metodo | Percorso | Corpo | Risposta |
|---|---|---|---|
| GET | `/desk/v1/tree` | — | `200` `Tree` |
| GET | `/desk/v1/events` | — | SSE (§3) |
| POST | `/desk/v1/permissions/{id}` | `Decision` | `204`; `400` decisione non valida; `404` sconosciuta; `409` non più aperta (già decisa, scaduta o risposta nell'app) |
| POST | `/desk/v1/runs` | `RunAnnounce` | `204`; `400` id, cartella o programma non validi. Solo sul socket unix: la manda `agentctl run` quando parte, mai l'app. Dalla 1.3 |
| POST | `/desk/v1/nodes/{nodeId}/focus-target` | — | `200` `FocusTarget`: il focus lo fa l'app (§5) |
| POST | `/desk/v1/nodes/{nodeId}/text` | `TextRequest` | `200` `TextResult`; `400` testo vuoto o oltre 4000 byte |
| POST | `/desk/v1/nodes/{nodeId}/choice` | `ChoiceRequest` | `200` `ChoiceResult` (`sent` o `not_sent` con il motivo); `400` né un'opzione da 1 a 9 né un testo di 1–4000 byte, o tutti e due; `404` nodo sconosciuto. Solo sul socket unix. Dalla 1.6 |
| GET | `/desk/v1/nodes/{nodeId}/answer` | — | `200` `Answer` (§5); `404` nodo sconosciuto. Dalla 1.1 |
| GET | `/desk/v1/history` | `?since=&until=&kind=&session=&node=&q=&limit=` | `200` `History` (§4); `400` parametro non valido. Dal 1.5 |
| GET | `/hooks/v1/status` | — | `200` `{"claude": "...", "codex": "..."}` |
| POST | `/hooks/v1/install`, `/hooks/v1/uninstall` | `{"tool": "claude"\|"codex", "dryRun": bool}` | come `agentctl install-hooks`: **l'app chiede sempre conferma** prima di chiamarli senza `dryRun`. Risposta `200` `Change` (`tool`, `file`, `changed`, `written`, `backup`, `diff`, `note`; tipo `HooksChange` in `transport.ts` dell'app: non è nei tipi del pacchetto `api`). Nel `diff` il valore del token degli hook (`X-Desk-Token`) è sostituito da `…`, anche nella stampa di `agentctl`. Solo sul socket unix, non sul loopback |

Gli id dei nodi contengono `/` (`<sessione>/<agent_id>`) e si mettono nel percorso così come sono:
l'azione è sempre l'**ultimo** segmento.

## 3. Eventi (`GET /desk/v1/events`)

`text/event-stream`. Alla connessione arriva subito un evento `tree`. Se il client manda
`Last-Event-ID: <seq>`, seguono gli eventi `journal` successivi a quel `seq` che il daemon ha ancora
(ne tiene 500). Poi:

| Evento | `id` | `data` | Quando |
|---|---|---|---|
| `tree` | — | `Tree` completo | dopo ogni cambiamento, al massimo ogni ~150 ms (nessun delta) |
| `journal` | `seq` | `JournalEvent` | subito, uno per fatto |
| `permission` | — | `PermissionRequest` | quando una richiesta si apre e quando si chiude |

Più un commento `: ping` ogni 15 s. Il client si riconnette con backoff da 1 a 10 s e considera morta
una connessione senza byte per oltre 40 s, come per `/v1`.

**Regola per l'app:** lo stato da mostrare viene **solo** da `tree`; `journal` e `permission` servono
per voce, notifiche e animazioni. Non si ricostruisce lo stato dagli eventi.

## 4. Tipi

### Tree, Session, Node

<!-- example: Tree -->
```json
{
  "server": { "version": "0.3.0", "apiVersion": "1.13", "claudeTested": "2.1.346, 2.1.352, 2.1.353", "time": "2026-12-10T14:34:36Z", "agentctl": "/usr/local/bin/agentctl",
              "hooksClaude": "installed", "hooksCodex": "untrusted",
              "agents": [ { "harness": "claude", "found": true, "version": "2.1.353", "versionTested": "yes" }, { "harness": "codex", "found": false } ] },
  "sessions": [
    {
      "key": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10",
      "harness": "claude", "surface": "desktop",
      "cwd": "/home/user/dev/checkout-api", "folder": "checkout-api",
      "title": "Fix refresh token race", "rootId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10",
      "startedAt": "2026-12-10T14:34:24Z", "lastActive": "2026-12-10T14:34:36Z",
      "costUsd": 0.149276, "tokens": { "input": 134, "output": 1590, "cacheRead": 67200, "cacheWrite": 20700 },
      "tracking": "hooks",
      "capabilities": { "status": true, "answer": true, "focus": true, "copy": true, "send": false, "sendBlock": "not_run" },
      "nodes": [
        {
          "id": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "parentId": "",
          "sessionKey": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "depth": 0,
          "agentType": "main", "role": "main",
          "title": "correggi la race del refresh token in session.ts",
          "state": "working", "stateSince": "2026-12-10T14:34:24Z",
          "activity": { "tool": "Task", "detail": "subagenti al lavoro" }, "attention": null,
          "model": "claude-opus-5-5",
          "tokens": { "input": 76, "output": 960, "cacheRead": 40800, "cacheWrite": 10800 },
          "costUsd": 0.081664, "costExact": true,
          "startedAt": "2026-12-10T14:34:24Z", "endedAt": null, "activeMs": 0
        },
        {
          "id": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10/b72d0c5a91e3f6a28",
          "parentId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10",
          "sessionKey": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "depth": 1,
          "agentType": "general-purpose", "role": "coder",
          "title": "scrivi il test di regressione per il refresh token",
          "state": "needs_attention", "stateSince": "2026-12-10T14:34:35Z",
          "activity": null,
          "attention": { "kind": "permission", "title": "eseguire questo comando?",
                         "detail": "npm test -- src/auth/session.test.ts",
                         "context": "bash · ~/dev/checkout-api", "requestId": "pr_e376a4e6b72a" },
          "model": "claude-opus-5-5",
          "tokens": { "input": 58, "output": 630, "cacheRead": 26400, "cacheWrite": 9900 },
          "costUsd": 0.067612, "costExact": true,
          "startedAt": "2026-12-10T14:34:28Z", "endedAt": null, "activeMs": 7000
        }
      ]
    }
  ],
  "permissions": [
    {
      "id": "pr_e376a4e6b72a",
      "nodeId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10/b72d0c5a91e3f6a28",
      "sessionKey": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "harness": "claude",
      "tool": "Bash", "title": "eseguire questo comando?",
      "detail": "npm test -- src/auth/session.test.ts", "context": "bash · ~/dev/checkout-api",
      "createdAt": "2026-12-10T14:34:35Z", "expiresAt": "2026-12-10T14:35:20Z", "state": "open"
    }
  ],
  "journalSeq": 4,
  "pendingRuns": [
    { "id": "0123456789abcdef", "program": "claude", "cwd": "/home/user/dev/nuova-cartella",
      "folder": "nuova-cartella", "since": "2026-12-10T14:34:30Z" }
  ]
}
```

Regole:

- **Ordine:** sessioni dalla più recente; nodi con il padre per primo, poi i subagenti in ordine di
  avvio, ciascun subagente annidato subito dopo il proprio padre (`depth` per l'indentazione).
- **Stati** (`state`):

  | Stato | Padre | Subagente |
  |---|---|---|
  | `working` | sta lavorando a un turno, oppure il suo turno è finito ma ha subagenti al lavoro | tra `SubagentStart` e `SubagentStop` |
  | `needs_attention` | permesso, domanda, input libero o errore (`attention` dice quale) | idem, se la richiesta viene da lui |
  | `completed` | turno finito, nessun subagente attivo, non ancora guardato | dopo `SubagentStop`; resta visibile qualche minuto |
  | `idle` | in attesa di un nuovo prompt, già guardato | archiviato |

- **Timer:** con `endedAt` a `null` l'app mostra `server.time − startedAt`, avanzando con il proprio
  orologio tra un `tree` e l'altro; con `endedAt` valorizzato mostra la durata finale.
- **Costi:** `costUsd` del nodo è solo suo; quello della sessione include tutti i subagenti. Con
  `costExact: false` il prezzo del modello non è noto: mostrare "≥".
- **Da dove viene lo stato** (`tracking`, 1.1): `hooks` se gli hook della sessione arrivano;
  `seen` (1.8) se il daemon l'ha trovata tra le sessioni che Claude Code ha aperte
  (`<config di Claude>/sessions/`, formato non documentato) e nessun hook l'ha ancora segnalata: per
  esempio una sessione aperta prima di Nidō e rimasta ferma. Di una sessione `seen` si sa se lavora o è
  ferma, cartella, superficie, processo e, dal transcript, titolo, token e modalità dei permessi;
  **approvazioni, domande e subagenti non arrivano** finché non parla un hook, che la porta a `hooks`.
  Sparisce quando si chiude. Non compaiono i `claude -p` e le sessioni avviate da un programma. Codex: no.
  Aperta e raggiungibile sono due cose: su Windows la sessione compare (processo vivo e nato prima
  dell'inizio della sessione, perché Windows riusa i pid) ma non ha una casella che il deck sappia usare,
  quindi `send` è `false`. Su macOS e Linux serve ancora il socket della casella anche per comparire.
- **Capacità** (`capabilities`, 1.1): cosa il deck può fare davvero con la sessione **adesso**.
  Sono separate di proposito: copiare o portare in primo piano non è inviare
  (`docs/VOICE-PILOT.md`).

  | Campo | `true` vuol dire |
  |---|---|
  | `status` | lo stato è aggiornato dagli hook |
  | `answer` | `GET …/answer` può restituire una risposta finale |
  | `focus` | il daemon conosce il processo: l'app può provare a portarlo in primo piano |
  | `copy` | l'app può copiare una bozza per questa sessione (sempre `true`) |
  | `send` | `POST …/text` consegna il testo a **questa** sessione e risponde `sent`. Con `false` risponde `fallback`. Nel daemon vero è `true` per una sessione avviata con `agentctl run`, o una sessione Claude Code con la sua casella dei messaggi (macOS e Linux), ancora aperta e senza un'approvazione o una domanda in attesa; per i subagenti è sempre `false` (si invia all'agente principale) |
  | `sendVia` | (1.8) come arriva il testo quando `send` è `true`: assente, nel terminale di `agentctl run`; `inbox`, nella casella della sessione (§5) |
  | `sendBlock` | (1.7) perché `send` è `false`; assente quando è `true`: `not_run` (nessun terminale di `agentctl run` la tiene e non c'è una casella: per esempio Windows o Codex), `bypass` (1.8: salta le richieste di permesso, Claude Code tratterrebbe il messaggio), `two_runs` (due la tengono), `connecting` (un terminale si sta collegando), `restarted` (il daemon è ripartito e la sessione non ha ancora avuto un turno), `waiting` (approvazione o domanda in attesa), `ended`, `cloud` (1.9: sessione cloud, il deck non ha modo di scriverle) |
  | `choose` | c'è una domanda con opzioni in attesa e `POST …/choice` può premere un'opzione in **questa** sessione (1.6): sessione avviata con `agentctl run`, un solo terminale, la domanda è l'unica cosa in attesa e non c'è un'approvazione di uno strumento aperta |
  | `chooseText` | (1.10) …e può anche scrivere la risposta della persona nel campo libero di quel dialogo («Type something else»): solo Claude Code, con le condizioni di `choose` e opzioni senza anteprima; assente quando è `false` |

- **Plugin nell'editor** (`surface: "editor"`, 1.12): il transcript ha `entrypoint: "claude-vscode"`, sia in VS
  Code sia in un editor derivato (visto in RSCode su Windows 11, non in VS Code). Il plugin avvia Claude da sé: non c'è
  un terminale da chiudere e riaprire con `agentctl run`. Senza una casella (per esempio su Windows) `send` è
  `false` con `sendBlock: "not_run"`: l'app dice che il testo si può solo copiare e non mostra comandi. Finché il
  transcript non è stato letto la sessione può risultare `cli`, dalla catena dei processi.
- **Sessioni cloud** (`surface: "cloud"`, 1.9): una sessione Claude Code che gira nel cloud e che la
  persona ha collegato a una cartella di questo computer. L'app Claude avvia qui
  `claude --attach-serve` per eseguire i suoi comandi, e gli hook di quel processo arrivano al daemon con un
  `session_id` che comincia con `served:` (visto con Claude Code 2.1.353 su macOS; non documentato), da cui
  la chiave `claude:served:session_…`. Questi hook raccontano **solo i comandi eseguiti su questo computer**:
  niente fine del turno, domande, approvazioni fatte nel cloud o subagenti. Per questo il daemon la mette
  `idle` dopo 90 s senza eventi quando non ha più comandi in corso (li conta per `tool_use_id`, anche se si
  sovrappongono; dopo 30 minuti senza eventi anche con un comando rimasto aperto), e la riporta `working` al
  comando successivo:
  `idle` vuol dire «non sta lavorando su questo computer», non «ha finito». Titolo, token e costo restano
  vuoti. `capabilities`: `focus`, `send` e `choose` sono `false`, con `sendBlock: "cloud"`. Le sessioni
  cloud non collegate a questo computer non compaiono.
- **Quando compare una sessione**: al primo hook che arriva. Nella CLI è `SessionStart` (hook
  `command`), quindi la sessione c'è già prima del primo prompt, con `surface: unknown`. Nell'app
  desktop di Claude, su Windows 11, compare solo al primo prompt (su macOS da confermare): l'app non
  deve aspettarsi di vedere una sessione dell'app desktop prima che l'utente scriva.
- **Sessione chiusa** (`ended`): `true` dopo `SessionEnd` (journal `session_ended`). La sessione
  resta nel tree per `endedKeepSeconds` (config del daemon, default 600 s) perché l'app possa
  mostrarla come chiusa, poi sparisce dal tree. I suoi nodi non sono più `working` né
  `needs_attention`; `capabilities.status` e `capabilities.focus` sono `false`. L'app non deve
  offrirla come destinatario del testo.
- **Stato degli hook** (`hooksClaude`, `hooksCodex`): descrive **solo gli hook globali**
  (`~/.claude/settings.json`, `~/.codex/hooks.json`); gli hook di progetto non vengono letti, quindi
  con soli hook di progetto lo stato è `missing` o `partial`. Valori: `installed`; `missing`; `partial` (solo una
  parte degli eventi); `outdated` (gli hook http di una versione precedente, o un altro percorso
  di `agentctl`: va ripetuto `install-hooks`, 1.1); solo per Codex `untrusted` (installati ma non
  ancora approvati in Codex).
- **Ruoli** (`role`) per l'avatar: `main`, `explore`, `coder`, `reviewer`, `planner`, `generic`. La
  mappa `agentType → role` sta nel daemon ed è configurabile.

### Gira a vuoto (`Node.repeat`, 1.13)

Lo stesso strumento, con lo stesso input, fallito almeno **3 volte di fila** nello stesso nodo (padre o
subagente). È un **indizio**, non un errore e non una richiesta: `state`, `attention` e journal non cambiano, e l'app
non notifica e non apre niente. Il campo manca quando non c'è niente da dire e nei daemon più vecchi della 1.13.

<!-- example: Repeat -->
```json
{ "tool": "Bash", "failures": 4 }
```

`failures` conta i fallimenti, non i tentativi in corso. La soglia sta in una costante sola (`RepeatThreshold`,
`backend/internal/desk/repeat.go`).

Un comando Bash che esce con un codice diverso da 0 arriva come `PostToolUseFailure`, con `tool_input` ed `error:
"Exit code 1…"` (registrato con Claude Code 2.1.346 su macOS, `testdata/`). Le regole:

| Evento nel nodo | Serie |
|---|---|
| `PostToolUseFailure`, stesso strumento e stesso input | +1 |
| `PostToolUseFailure` di un'altra chiamata | riparte da 1 con quella |
| `PostToolUse` della stessa chiamata | azzerata |
| `PostToolUse` di uno strumento che può aver cambiato qualcosa: modifica di un file, **un altro comando**, subagente, risposta a una domanda, strumento MCP | azzerata |
| `PostToolUse` di uno strumento che legge soltanto o tiene appunti (`Read`, `Grep`, `Glob`, `WebFetch`, `TodoWrite`…) | invariata |
| `is_interrupt: true` (l'ha fermato la persona), strumenti dell'app Claude (`mcp__ccd_…`) | invariata |
| nuovo prompt dell'utente (solo il padre), fine del turno, fine della sessione | azzerata |

- **«Stesso input»**: gli stessi campi con gli stessi valori, in qualunque ordine. Per Bash e PowerShell non conta
  `description`, che il modello riscrive ogni volta.
- **Privacy**: del comando il daemon tiene solo un hash, in memoria. Niente su disco, e il contratto porta solo il
  nome dello strumento e il numero.
- **Limiti**: meglio perdere un ciclo che chiamare così un lavoro normale. Non si vede un ciclo in cui l'agente
  cambia comando ogni volta, ne esegue un altro con successo tra un tentativo e l'altro, o nasconde l'errore
  (`npm test || true`). Le modifiche fatte da un altro nodo o a mano nell'editor non azzerano la serie. Codex non ha un
  evento di fallimento: per lui il campo non arriva.

### Agenti trovati (`server.agents`, 1.4)

Prima di una sessione l'app deve già poter dire cosa può fare con Claude Code e con Codex: serve sapere se
ci sono. `server.agents` è un elenco di due voci, sempre in questo ordine (`claude`, `codex`), ciascuna con
`found`.

- `found: true`: il comando (`claude`, `codex`) è nel `PATH` del daemon o in una cartella dove di solito
  finisce (`~/.local/bin`, `~/.claude/local`, `~/.npm-global/bin`, `~/.bun/bin`, `~/.volta/bin`,
  `/opt/homebrew/bin`, `/usr/local/bin`; su Windows anche `%APPDATA%\npm`). Deve essere un file, non una
  cartella.
- `found: false` vuol dire **«non trovato lì»**, non «non installato»: uno strumento in un posto insolito
  non si vede, e un daemon avviato da un'app (il Dock, il menu Start) spesso ha un `PATH` più corto di un
  terminale. L'app lo scrive così e non dice mai «non installato».
- Per sapere se c'è, il daemon guarda solo se il file c'è. (Dalla 1.11 lancia `claude --version`, una volta,
  per la versione: vedi sotto.) La risposta
  è tenuta 10 secondi e il daemon la riguarda da solo: se cambia (uno strumento installato mentre l'app è
  aperta) l'albero viene mandato di nuovo, senza riconnettersi.
- Lo stesso elenco di cartelle vale per `agentctl run` (pacchetto `internal/desk/agentpath`): ciò che il
  daemon dice «trovato» è ciò che `agentctl run` sa avviare, anche se il `PATH` della finestra è corto.
- Un daemon più vecchio della 1.4 non manda `agents`: l'app lo tratta come «non so».

### Versione di Claude Code (1.11)

Nidō dipende da parti **non documentate** di Claude Code (`claude agents --json`, l'elenco delle sessioni
aperte, la casella, il formato dei transcript, i menu del terminale), e Claude Code cambia versione spesso.
Il daemon dice quale versione vede e se è tra quelle **provate**, così l'app può avvisare che un problema
può dipendere da lì. Tutti i campi sono opzionali e solo per Claude Code: Codex li lascia vuoti.

| Campo | Cosa è |
| --- | --- |
| `Session.agentVersion` | La versione letta dal campo `version` delle righe del transcript della sessione (non documentato). Più affidabile del `claude` nel `PATH`: l'app desktop e il plugin VS Code usano un proprio binario. Assente se il transcript non la dice o non si legge. |
| `Session.versionTested` | `"yes"` o `"no"`; assente se la versione è sconosciuta. |
| `AgentInfo.version` | Quello che risponde `claude --version` (solo `harness: "claude"`, solo se trovato). Il daemon lo chiede una volta, con un limite di 3 secondi, quando trova lo strumento (all'avvio o quando compare), non a ogni richiesta. Assente se non risponde. |
| `AgentInfo.versionTested` | Come sopra. |
| `Server.claudeTested` | Le versioni provate, da mostrare: l'elenco («2.1.346, 2.1.352, 2.1.353») o, se è lungo, «prima–ultima». |

Regola: una versione è **provata** se è nell'elenco del daemon (`backend/internal/desk/claudeversions.go`),
che contiene solo versioni con una prova reale scritta in [PRODUCT.md](PRODUCT.md) o nel
[registro desktop](../desktop/README.md). Una versione più vecchia della minima provata o più nuova della
massima è «non provata»; il confronto è semantico (major.minor.patch), non di stringhe. Nessun controllo online.
Un daemon più vecchio della 1.11 non manda questi campi: l'app non mostra nulla.

### Storia degli eventi (`GET /desk/v1/history`, 1.5)

Gli eventi del journal (`JournalEvent`, sopra) che il daemon ha ancora, filtrati: per cercare «chi mi ha
chiesto un permesso alle 14» senza riguardare la lista. **Sta solo in memoria**: il daemon non scrive
nessun file di cronologia (decisione D-A, `docs/PLAN.md` §10), quindi «oggi» vuol dire **«da quando il
daemon è acceso»** e un riavvio la azzera. Il daemon tiene gli ultimi 500 eventi: con molti eventi i più
vecchi escono.

Parametri (tutti facoltativi, in AND):

| Parametro | Valore |
|---|---|
| `since`, `until` | tempo RFC 3339; `since` incluso, `until` escluso |
| `kind` | uno o più `kind` del journal, separati da virgola (`needs_you,task_done`) |
| `session`, `node` | chiave della sessione, id del nodo |
| `q` | testo libero, senza distinzione di maiuscole, cercato in `kind`, titolo, dettaglio, cartella, tipo di agente, ruolo, motivo e strumento dell'evento. Al massimo 200 byte |
| `limit` | da 1 a 500, 100 se manca; con più risultati restano i **più recenti** |

Risposta (`History`):

<!-- example: History -->
```json
{
  "events": [
    { "seq": 41, "at": "2026-12-10T14:34:41Z", "kind": "needs_you", "nodeId": "claude:3f1c/b72d",
      "sessionKey": "claude:3f1c", "harness": "claude", "folder": "checkout-api",
      "agentType": "general-purpose", "role": "coder", "title": "scrivi il test",
      "reason": "permission", "detail": "npm test", "requestId": "pr_01", "tool": "Bash" }
  ],
  "total": 1,
  "startedAt": "2026-12-10T14:30:02Z",
  "firstSeq": 1,
  "complete": true
}
```

- `events`: dal più vecchio; vuoto (`[]`), mai assente.
- `total`: quanti eventi corrispondono, prima del `limit`.
- `startedAt`: quando il daemon è partito. **L'app lo scrive** accanto alla storia («dalle 14:30»).
- `firstSeq`: il `seq` del più vecchio evento ancora in memoria; `0` se non ne ha.
- `complete`: `false` se degli eventi più vecchi sono usciti dalla memoria. Con `complete: true` la storia
  è tutta, dall'avvio del daemon; con `false` è solo l'ultima parte e l'app deve dirlo.
- Un daemon più vecchio della 1.5 risponde `404`: l'app tratta la storia come «non disponibile».
- Un `kind` sconosciuto, un tempo non valido o un `limit` non numerico danno `400`.

### Sessione avviata ma muta (`pendingRuns`, 1.3)

Alla prima apertura di Claude Code in una cartella nuova, Claude chiede tema e fiducia **prima** di
poter eseguire un hook: il daemon non sa niente della sessione e, senza altro, la pillola resterebbe
muta. Per questo `agentctl run` si annuncia da sé: appena il programma è partito manda
`POST /desk/v1/runs` sul socket unix e il daemon lo mette in `pendingRuns`.

<!-- example: RunAnnounce -->
```json
{ "run": "0123456789abcdef", "program": "claude", "cwd": "/home/user/dev/nuova-cartella" }
```

- Una `PendingRun` (`id`, `program`, `cwd`, `folder`, `since`) **esce** dall'elenco al primo
  `SessionStart` di quella run, oppure quando la run finisce (anche se la persona risponde «No,
  esci»). Il `SessionEnd` di una sessione già partita non la rimette in elenco.
- `program` è il solo nome del file (`claude`, `codex`), senza percorso; `cwd` è assoluto.
- Il daemon **non** guarda lo schermo del programma e non sa cosa sta aspettando: dice solo che la run
  esiste e non ha ancora parlato. Può essere la domanda su tema e fiducia, un avvio lento o gli hook
  non installati.
- **Quanto aspettare è dell'app:** la finestra tra l'avvio e il primo hook è di norma di uno o due
  secondi, quindi l'app mostra l'avviso solo se `server.time − since` supera una soglia (8 s nella
  prima versione; vedi `desktop/src/lib/desk/derive.ts`). Il testo dice che il programma non ha ancora
  risposto e di guardare il terminale, non che chiede la fiducia.
- Un daemon più vecchio della 1.3 non manda `pendingRuns`: l'app lo tratta come elenco vuoto.
- Se il daemon non c'è quando la run parte, l'annuncio si perde in silenzio: la run funziona come
  sempre e comparirà alla prima sessione. L'annuncio non ritarda mai l'avvio.

### PermissionRequest e Decision

Una richiesta è `open` finché non arriva una `Decision` o scade `expiresAt` (default 45 s, D5). Allo
scadere il daemon non risponde all'hook e decide l'app con la sua finestra (`expired`). Se
l'agente prosegue prima, perché l'utente ha risposto nell'app, diventa `answered_elsewhere`.

<!-- example: Decision -->
```json
{ "decision": "deny", "message": "Non eseguire i test adesso", "by": "voice" }
```

### JournalEvent

Gli eventi da annunciare. Il daemon li deduplica: un solo `needs_you` per richiesta, anche se più
hook la segnalano.

| `kind` | Quando | Campi in più |
|---|---|---|
| `subagent_started` | `SubagentStart` | — |
| `subagent_done` | `SubagentStop` | `durationMs`, `costUsd` (del subagente), `costExact` |
| `needs_you` | permesso, domanda, input o errore | `reason`, `detail`, `requestId` (se il deck può rispondere), `tool` (per un permesso: lo strumento che lo chiede) |
| `permission_closed` | richiesta decisa, scaduta o risposta altrove | `reason` = il nuovo stato, `requestId`: **scarta gli annunci ancora in coda per quella richiesta** |
| `attention_cleared` (1.2) | il nodo non ha più bisogno di te per il motivo annunciato da un `needs_you` **senza** `requestId` (una domanda o un permesso a cui hai risposto nello strumento, un input dato): arriva con il `PostToolUse` o il `PreToolUse` successivo, `UserPromptSubmit`, `Stop`, `SubagentStop` o `SessionEnd` | `reason` = il motivo chiuso (`question`, `permission` o `input`, mai `error`): **scarta gli annunci `needs_you` ancora in coda per quel nodo con quel `reason`**. Le richieste con `requestId` si chiudono sempre con `permission_closed` |
| `task_done` | `Stop` del padre **senza subagenti in background** | `durationMs`, `costUsd` (della sessione intera), `costExact` |
| `session_ended` | `SessionEnd` | — |

Un **errore** (`reason: "error"`) viene solo da `StopFailure`: il turno stesso è fallito (per esempio
`model_not_found`). Uno strumento che fallisce (`PostToolUseFailure`: un file che non c'è, un comando
che esce con 1) fa parte di un turno normale, perché l'agente legge l'errore e prosegue: il nodo resta
`working` e non c'è né `attention` né `needs_you`. Provato con un `StopFailure` vero e fissato da
`TestToolFailureIsNotAnError`.

<!-- example: JournalEvent -->
```json
{
  "seq": 5, "at": "2026-12-10T14:34:38Z", "kind": "subagent_done",
  "nodeId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10/a1f3c9e07b2d44e10",
  "sessionKey": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "harness": "claude",
  "folder": "checkout-api", "agentType": "Explore", "role": "explore",
  "title": "mappa i percorsi di retry dei pagamenti", "durationMs": 11000, "costUsd": 0.077,
  "costExact": true
}
```

<!-- example: JournalEvent -->
```json
{
  "seq": 4, "at": "2026-12-10T14:34:35Z", "kind": "needs_you",
  "nodeId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10/b72d0c5a91e3f6a28",
  "sessionKey": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10", "harness": "claude",
  "folder": "checkout-api", "agentType": "general-purpose", "role": "coder",
  "title": "scrivi il test di regressione per il refresh token",
  "reason": "permission", "detail": "npm test -- src/auth/session.test.ts", "requestId": "pr_e376a4e6b72a",
  "tool": "Bash"
}
```

## 5. Focus e testo

Il **focus lo fa l'app**: subito dopo un clic è lei il processo in primo piano, quindi su Windows può
cedere il foreground. Il daemon dice solo dove guardare.

<!-- example: FocusTarget -->
```json
{
  "kind": "terminal", "pid": 4242, "cwd": "/home/user/dev/shop-web",
  "processChain": [ { "pid": 4242, "name": "node" }, { "pid": 4100, "name": "pwsh.exe" },
                    { "pid": 3900, "name": "WindowsTerminal.exe" } ]
}
```

`kind`: `claude-desktop` / `codex-desktop` (si attiva l'app, non la singola sessione), `terminal`
(si risale `processChain` fino alla prima finestra), `unknown`. `deepLink` (per esempio
`codex://threads/<id>`), quando c'è, si apre per primo.

Su Windows Terminal ed editor tengono più finestre nello stesso processo. Con più finestre l'app sceglie
dal titolo: quello della sessione (se nessun'altra aperta ha lo stesso), poi il nome della cartella come
parte intera del titolo. Se non è sicura non porta avanti niente e lo dice. Per le app desktop di Claude e
Codex porta avanti la finestra in cima: promette l'app, non la conversazione.

<!-- example: TextRequest -->
```json
{ "text": "aggiungi anche il test per il logout", "submit": true }
```

<!-- example: TextResult -->
```json
{ "status": "fallback", "fallback": "clipboard",
  "reason": "the deck can't send to this session yet: the app copies the text, you paste it" }
```

Solo `sent` vuol dire che il testo è arrivato, una volta, alla sessione indicata. Con `fallback: check`
(1.8) il testo è stato scritto nella casella ma la sessione non l'ha confermato: può ancora arrivare. L'app
**non copia** nulla, tiene la bozza e chiede di guardare la sessione prima di reinviare. Con
`fallback: clipboard` l'app **copia** il testo e lo dice ("copiato: incollalo tu nella sessione"),
tenendo la bozza. Può offrire, come azione separata, di portare in primo piano la sessione, ma
**non incolla e non preme Invio** nella finestra attiva: la finestra attiva potrebbe essere
un'altra sessione (`AGENTS.md`, `docs/VOICE-PILOT.md`). Fino alla 1.0 il contratto diceva "copia,
porta in primo piano e incolla": non vale più. Eccezione: un messaggio in attesa della fine del turno
(«Invia quando finisce») non viene copiato, torna solo bozza.

Prima di inviare, `capabilities.send` dice quale delle due risposte aspettarsi; `fallback` resta
possibile anche con `send: true` (per esempio se il terminale si chiude in quel momento). Se il nodo
non c'è più (`404`), l'app tiene la bozza e chiede un nuovo destinatario.

### Invio diretto: `agentctl run`

Per poter inviare da Nidō, avvia Claude con `agentctl run claude [argomenti]` al posto di `claude`:
funziona come sempre; Nidō invia solo a quella sessione e solo finché è aperta.

**Aprire una sessione già pronta.** `agentctl open-terminal [--cwd CARTELLA] [--] [claude [argomenti]]`
apre una **nuova** finestra del terminale nella cartella (di default quella corrente) con dentro
`agentctl run claude [argomenti]`, e torna subito senza aspettare la sessione. Il programma, se non
lo indichi, è `claude`. È il comando che usa il «+» di Nidō (`open_session` nel core Tauri).

| Sistema | Finestra |
|---|---|
| macOS | Terminal: si apre uno script `.command` temporaneo (0700, nella cartella privata `<cartella dati>/launch`) che si cancella da solo. Non servono AppleScript né i permessi di Accessibilità |
| Windows | Windows Terminal (`wt.exe -w new new-tab`) se c'è, altrimenti una nuova console |
| Linux | `x-terminal-emulator -e`, se c'è (best effort) |

La cartella e gli argomenti non passano mai per la shell, Terminal, `wt.exe` o `cmd.exe`: vengono
scritti in un file privato (`<cartella dati>/launch/<id>.json`, 0600), e la finestra esegue solo
`agentctl run --launch <id>`. Quel comando legge il file una volta sola, lo cancella e rifiuta un
file più vecchio di 2 minuti. Una cartella con virgolette, `;` o `&` nel nome resta un nome.
`--print` mostra in JSON cosa verrebbe aperto, senza aprire niente. Codice d'uscita 0: la finestra è
stata chiesta al sistema; diverso da 0: non si è aperto niente, il motivo è su stderr.

**Claude scritto a mano: `agentctl install-shell`.** Una sessione è inviabile solo se il suo terminale è di
`agentctl run`. Perché lo siano anche i `claude` scritti a mano, una volta sola:

```sh
agentctl install-shell            # mostra la modifica e chiede conferma; --dry-run la mostra soltanto
agentctl uninstall-shell          # la toglie
```

Aggiunge al file di avvio della shell (`zsh`: `~/.zshrc`, o `$ZDOTDIR/.zshrc`; `bash`: `~/.bashrc`, su macOS
il primo tra `~/.bash_profile`, `~/.bash_login`, `~/.profile`) un blocco segnato con la funzione `claude`,
dopo una copia di sicurezza del file. Valgono i terminali aperti dopo; una sessione già aperta non cambia.

- In una pipe o in uno script `claude` resta `claude`. Se `agentctl` sparisce (app spostata o tolta), anche.
- Se il file definisce già `claude` (un alias o una funzione), il comando non scrive niente e lo dice.
- `agentctl run claude -p` (o `--print`) non crea il terminale finto: in quella modalità Claude non legge
  tasti, un messaggio andrebbe perso.
- `command claude` avvia Claude senza Nidō, per una volta.

**Windows.** Il comando non scrive il profilo di PowerShell. Se vuoi, aggiungi tu la funzione
(`notepad $PROFILE`); `agentctl` deve essere nel `PATH`, altrimenti scrivi il percorso completo.

```powershell
function claude { agentctl run claude @args }
# per lanciare claude senza Nidō una volta: & (Get-Command claude -CommandType Application)[0]
```

Con i criteri di esecuzione predefiniti di Windows (`Restricted`; si leggono con `Get-ExecutionPolicy`)
PowerShell **non carica il profilo**: all'apertura risponde che l'esecuzione di script è disabilitata,
`claude` parte senza Nidō e la sessione resta «solo copia». Nidō non cambia questo criterio. Senza
cambiarlo:

- apri la sessione dal **+** di Nidō;
- oppure, in PowerShell, scrivi `agentctl run claude` (con il percorso completo se non è nel `PATH`):
  è un programma, non uno script, e non passa dal profilo.

Se preferisci il profilo, il criterio si allarga per il solo utente con
`Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`. È una scelta di sicurezza tua: da quel momento
girano gli script scritti sul computer, non solo questo. Su un PC di lavoro il criterio può essere
imposto dall'azienda, e il comando allora non ha effetto.

**Una sessione già aperta senza `agentctl run`** riceve il testo nella sua casella (sotto). Per mandarle
anche comandi e opzioni si chiude (`/exit`) e si riprende con `agentctl run claude --resume <id>`, che
continua la stessa conversazione: l'app mostra il comando, con il percorso di `server.agentctl`, quando
`sendBlock` è `not_run` (vedi le
[strade provate](../desktop/README.md#invio-a-una-sessione-già-aperta-le-strade-su-macos-26)).

**Di chi è la run.** Il programma avviato riceve l'id della run nell'ambiente, e lo ereditano anche i processi
che lancia: un `claude -p` eseguito da Claude nello strumento Bash manderebbe lo stesso id con un'altra
sessione, e il messaggio per quella finirebbe nel terminale sbagliato. Per questo `agentctl hook`, al
`SessionStart`, controlla che la catena di processi porti al programma della run senza passare da un'altra
shell, e solo allora manda `X-Desk-Run`. Se non riesce a controllare, non lo manda: la sessione resta «solo
copia».

**Riavvio del daemon.** Ogni run ricorda la sessione che il suo hook le ha detto. Un daemon che parte le
interroga e le ricollega; la sessione ricompare al suo primo hook e torna inviabile dopo il primo
`UserPromptSubmit` o `Stop` (prima `sendBlock: restarted`): mentre il daemon non c'era si può essere aperta
una finestra di permesso che lui non ha visto. Le run avviate con un `agentctl` più vecchio non lo sanno dire.

Il testo arriva come un incolla (bracketed paste) seguito da un solo Invio se `submit` è `true`.
Risponde `fallback` (l'app copia il testo e tiene la bozza), con il motivo in `reason`, quando:

- la sessione non è stata avviata con `agentctl run` (o il suo hook `SessionStart` non è arrivato);
- il terminale di `agentctl run` è stato chiuso, o non risponde;
- la stessa sessione è aperta in due `agentctl run`, o un secondo terminale si sta ancora collegando:
  non si sa in quale scrivere;
- la sessione è finita;
- il daemon è ripartito e la sessione non ha ancora avuto un prompt o un turno finito;
- nella sessione aspetta un'approvazione di uno strumento o una domanda (anche se l'attesa di Nidō
  è scaduta e la finestra è ancora nel terminale): il testo potrebbe rispondere al posto tuo. Si
  risponde prima, poi si invia. L'attesa di un input (`input`) o un errore non bloccano;
- il nodo è un subagente: si invia all'agente principale;
- il testo contiene caratteri di controllo (ESC e simili; sono ammessi solo a capo e tab);
- il testo ha più righe ma la sessione non ha attivato l'incolla (bracketed paste);
- il testo è stato consegnato ma la conferma non è arrivata: il daemon non riprova, controlla la
  sessione prima di reinviare.

### Invio nella casella della sessione (1.8)

Una sessione Claude Code che nessun `agentctl run` tiene si raggiunge attraverso la casella che apre da sola
([cross-session messaging](https://code.claude.com/docs/en/cross-session-messaging)): un socket per sessione.
Il daemon non digita nel terminale e non porta finestre davanti. Il percorso del socket è letto in
`<config di Claude>/sessions/<pid>.json`: **il formato di quel file non è documentato**. Se manca o cambia, la
sessione non risulta raggiungibile e resta «solo copia».

- La casella vale solo se il file di una **sola** sessione viva ha quell'id, il processo c'è e il socket è di
  chi usa il daemon.
- La riga scritta è `{"type":"user","message":{"role":"user","content":"…"}}`.
- `sent` solo dopo che il transcript della sessione registra il messaggio in coda (entro 5 s). Altrimenti
  `fallback: check`.
- Claude lo legge come messaggio **di un'altra sessione, non della persona**: non vale come consenso e non
  approva permessi. Le approvazioni restano sugli hook.
- Un comando `/…` arriva come testo e non viene eseguito: il daemon risponde `fallback` e non lo scrive.
  `choose` è `false`. Comandi e opzioni richiedono `agentctl run`.
- `submit: false` non esiste per la casella: `fallback`.
- Se l'ultima modalità nota della sessione è `bypassPermissions`, `send` è `false` (`sendBlock: bypass`).
- **Windows**: secondo la documentazione di Claude Code (v2.1.234 o successiva) la casella è una named pipe per
  sessione, che chiude ogni connessione la cui **prima riga** non sia `{"type":"auth","token":"…"}`. La chiave
  (`CLAUDE_CODE_MESSAGING_TOKEN`, con il percorso `CLAUDE_CODE_MESSAGING_SOCKET`) è data **solo agli hook e ai
  comandi Bash della sessione**, non al file `sessions/<pid>.json`. Per questo il daemon scrive su Windows solo
  nelle sessioni il cui hook (`agentctl hook`, un figlio della sessione) gli ha consegnato socket e chiave
  sul socket unix locale (intestazioni `X-Desk-Inbox-Socket` e `X-Desk-Inbox-Token`, solo Claude, mai sul
  listener loopback degli hook http). La chiave resta **solo in memoria** del daemon: non è scritta, né nei log,
  né nel diario, né in nessuna risposta dell'API. Conta solo se è arrivata dopo l'avvio della sessione
  (una sessione ripresa ha pipe e chiave nuove), il percorso deve essere una pipe locale (`\\.\pipe\…`), e dopo
  l'invio vale la stessa regola degli altri sistemi: `sent` solo se il transcript registra il messaggio. Una
  sessione aperta prima dell'installazione degli hook, o che non ne ha ancora eseguito uno dopo un riavvio del
  daemon, resta «solo copia» fino al suo prossimo hook. Il contratto non cambia (`sendVia: inbox`).
  **Stato: provato solo con test Go su Linux (un socket unix fa la parte della pipe) e compilato per Windows; il
  formato reale del file, del nome della pipe e della riga di autenticazione su Windows 11 non è provato.**
  Passi per la prova: [windows-prove.md](windows-prove.md), prova 19.
  **Codex**: non ha una casella.

Sicurezza: la casella la apre Claude Code, non Nidō, e chi gira con lo stesso utente può già scriverci. Nidō
non apre niente verso la rete: `POST …/text` esiste solo sul socket locale del daemon.

### Rispondere a una domanda (`POST …/choice`, 1.6)

Una domanda con opzioni (`attention.kind: "question"`, `attention.title` la domanda, `attention.detail` **una riga
per opzione**, «etichetta — descrizione», con un a capo dentro un'opzione reso uno spazio e un'opzione vuota
resa «(no text)») si può risolvere nello strumento. Con `capabilities.choose` l'app preme l'opzione **al clic,
senza una seconda conferma** (D-B del [piano 0.4](PLAN.md), deciso il 19 dicembre 2026). Con
`capabilities.chooseText` (1.10) manda anche la risposta scritta dalla persona. Senza, mostra le opzioni e dice di
rispondere nello strumento.

`ChoiceRequest`: `question` è la domanda come la persona l'ha vista (`attention.title`), `detail` sono le opzioni
come le ha viste (`attention.detail`: con le stesse opzioni in un altro ordine non si preme nulla). Poi **uno
solo** fra:

- `option`, il numero da 1 a 9 della riga di `attention.detail`, lo stesso numero del dialogo dello strumento;
- `text` (1.10), da 1 a 4000 byte, senza caratteri di controllo (a capo e tabulazioni sì).

Si risponde solo a **una domanda con una risposta**: per un modulo (più domande) o una domanda a scelta multipla il
daemon non preme nulla e `capabilities.choose` resta `false`.

<!-- example: ChoiceRequest -->
```json
{ "question": "quale stile di test preferisci?", "detail": "Tabellare — un solo test con tanti casi\nUn test per caso", "option": 2 }
```

<!-- example: ChoiceRequest -->
```json
{ "question": "quale stile di test preferisci?", "detail": "Tabellare — un solo test con tanti casi\nUn test per caso", "text": "Niente test, solo una prova a mano" }
```

<!-- example: ChoiceResult -->
```json
{ "status": "not_sent", "reason": "the question changed: look at it again" }
```

**Cosa scrive il daemon** (tramite `agentctl run`):

- con `option`, **un solo tasto**, la cifra, senza Invio e senza incolla (operazione `choose`);
- con `text`, l'operazione `reply`: un incolla di prova, che porta il cursore nel campo libero da qualunque riga;
  i tasti che svuotano il campo (ctrl+k e ctrl+u), perché può contenere una bozza lasciata nel terminale; il testo
  come incolla (bracketed paste); un solo Invio. Dopo ogni incolla il programma deve ridisegnare: se non lo fa,
  non si scrive altro e **Invio non viene premuto**. Non si usa la cifra del campo libero: su un campo già pieno
  invierebbe subito quello che contiene.

**Ogni dubbio è un `not_sent`** (la stessa cifra in un dialogo di permesso approva uno strumento, e un testo con
Invio fuori dal dialogo sarebbe un messaggio nuovo):

- il nodo non fa più una domanda, o la domanda o le opzioni sono diverse da quelle viste;
- il **log della sessione** (transcript) ha già il risultato di quella domanda: è il caso di Esc nel terminale, che
  non chiama nessun hook e lascia la domanda nell'albero fino al turno dopo. Per `text` il log deve anche mostrare
  la domanda: se non si legge, non si scrive;
- a quella domanda è già partita una risposta da Nidō (un doppio clic non preme due volte). Se l'invio è fallito
  senza inviare niente, si può riprovare;
- `option` non è una riga dell'elenco, o la domanda non ha opzioni (le domande con più parti arrivano come
  `kind: input`, senza opzioni: si rispondono nello strumento);
- `text` con opzioni che hanno un'anteprima (il dialogo è diverso) o con un `agentctl run` aperto da una versione
  precedente alla 1.10;
- nella sessione c'è un'approvazione di uno strumento aperta, o aspetta un altro nodo oltre a questo;
- la sessione non è di `agentctl run`, ha due terminali, o è finita.

Solo `sent` vuol dire che i tasti sono arrivati, una volta. Non vuol dire che la domanda abbia avuto la risposta:
quella si vede quando lo strumento la riporta (l'attenzione sparisce dall'albero). L'app tiene il testo scritto
finché non è `sent`, anche se la domanda cambia o sparisce. Provato con Claude Code vero: la cifra da sola sceglie
l'opzione (Linux 2.1.352 e macOS 2.1.353); il testo libero, anche su più righe e con una bozza già nel campo,
arriva com'è scritto (macOS 2.1.353). **Non provato su Windows.** Un daemon più vecchio della 1.6 risponde `404` o
`405`; uno più vecchio della 1.10 risponde `400` a `text`, e l'app non lo offre perché manca `chooseText`.

### Answer (1.1)

L'ultima risposta finale del nodo, **intera**, per leggerla ad alta voce o mostrarla. `lastMessage`
nel `Tree` resta un'anteprima di al massimo 1000 caratteri.

<!-- example: Answer -->
```json
{
  "nodeId": "claude:3f1c2b9e-0d4a-4c7e-9b1a-6a2f5e8d7c10",
  "text": "## Fatto\n\nIl controllo del token ora avviene dopo il login. Test e review ok.",
  "plain": "Fatto\nIl controllo del token ora avviene dopo il login. Test e review ok.",
  "complete": true, "source": "hook", "at": "2026-12-10T14:35:40Z"
}
```

- `text` è com'è stata scritta (markdown), con i segreti oscurati; `plain` è la stessa senza
  recinti di codice, righe di separazione, righe di tabella e `#` dei titoli: è quella da leggere.
- `source`: `hook` (il messaggio finale di `Stop` o `SubagentStop`, intero), `transcript` (letto dal
  transcript; riservato, oggi non usato), `preview` (si conosce solo `lastMessage`), `none` (nessuna
  risposta ancora: `text` è vuoto).
- `complete: false` se il testo è stato tagliato a 64 KiB o se è solo un'anteprima. In quel caso la
  voce lo dice ("ho solo un'anteprima").

### Diagnosi (`agentctl desk-diagnose`)

Non fa parte del contratto: è un comando di sola lettura per capire **come Nidō interpreta** le
sessioni di un computer. Non scrive impostazioni, non installa hook, non manda nulla alle sessioni e
non apre porte. Usa solo `GET /desk/v1/tree`, `GET /desk/v1/history` e `POST …/focus-target` (che
risponde con la catena di processi e non porta nulla in primo piano). `focus-target` segna anche la
sessione come vista, e una sessione `completed` tornerebbe `idle`: per queste il comando non lo chiede.

```sh
agentctl desk-diagnose [--out FILE] [--json] [--history 50] [--socket PATH]
```

Senza `--out` stampa su stdout; `--json` dà la versione strutturata. Sezioni: sistema, Claude Code
(percorso e `claude --version`), hook (settings globali e di progetto), daemon (contratto e, per ogni
sessione: harness, `surface`, `tracking`, stato, `capabilities`, `sendVia`, `sendBlock`, focus-target),
processi `claude` con i genitori, ultimi eventi della cronologia. Una sezione che non si riesce a
leggere dice «non disponibile: motivo»; senza daemon il comando riesce lo stesso.

Cosa non contiene: testo di prompt o risposte, transcript, token degli hook, variabili d'ambiente.
I titoli delle sessioni diventano un hash breve; nei percorsi la cartella utente è `~` (o
`%USERPROFILE%` su Windows) e il nome utente è `<utente>`; della cronologia restano tipo, sessione,
ora e harness.

## 6. Daemon finto

```sh
cd backend && go build -o agentctl ./cmd/nido/agentctl
./agentctl desk-mock                      # socket: <tmp>/nido-mock.sock e http://127.0.0.1:7351
./agentctl desk-mock --speed 4            # lo scenario quattro volte più veloce
./agentctl desk-mock --focus-pid 12345    # un processo vero in testa al focus-target del terminale
./agentctl desk-mock --no-codex           # Codex «non trovato» (`server.agents`)
./agentctl desk-mock --no-hooks           # nessun hook installato e nessuna sessione; POST /hooks/v1/install li «installa» (non scrive nulla)
./agentctl desk-mock --question           # in più, una sessione di terminale con una domanda che resta aperta
./agentctl desk-mock --silent-run         # in più, una run avviata da 20 s che non ha ancora parlato (`pendingRuns`)
./agentctl desk-mock --loop               # in più, una sessione che ripete un comando che fallisce (`repeat`): da 3 a 8 volte, poi una modifica e da capo
curl --unix-socket /tmp/nido-mock.sock http://x/desk/v1/tree
```

Lo scenario si ripete ogni circa 75 s (a velocità 1):

1. una sessione Claude (app desktop) parte; il padre lavora;
2. a 3, 4 e 6 s partono tre subagenti: `Explore` (explore), `general-purpose` (coder) e
   `code-reviewer` (reviewer);
3. a 9 s il turno del padre finisce, ma resta `working` per i figli;
4. a 11 s il coder chiede un permesso (`npm test …`). Si può rispondere con
   `POST /desk/v1/permissions/{id}`; se nessuno risponde entro 45 s scade, e 5 s dopo "qualcuno
   risponde nell'app";
5. a 18 s il reviewer fa una domanda (`needs_you` con `reason: question`, senza `requestId`: il deck
   non può rispondere); a 21 s "qualcuno risponde nello strumento" e arriva `attention_cleared` con
   `reason: question`;
6. explore finisce a 14 s, reviewer a 26 s, coder 8 s dopo il permesso;
7. tutto finito: `task_done`, il padre è `completed`, dopo 20 s `idle`, dopo altri 12 s si riparte
   con una sessione nuova.

C'è anche una sessione Codex (CLI) ferma in `idle`. Nel finto daemon quella sessione fa da
sessione avviata con `agentctl run`: ha `capabilities.send: true` e `/nodes/…/text` risponde `sent`; la
sessione Claude (app desktop) fa da sessione raggiunta dalla casella (`sendVia: "inbox"`, `choose: false`). `GET …/answer` restituisce
`lastMessage` come risposta intera (`source: hook`). Il finto daemon non emette sessioni
`tracking: seen`.

`POST …/focus-target` dà una catena di processi con nomi sintetici, diversa per sistema operativo:
per il terminale `node → pwsh.exe → WindowsTerminal.exe` (Windows e Linux) o `node → zsh → login →
Terminal` (macOS), per l'app `Claude.exe` o `Claude`; per Codex c'è anche `deepLink`. I PID sono
finti, quindi il focus nativo dell'app non trova la finestra e lo dice. Per provarlo davvero,
`--focus-pid <pid>` (o `AGENTS_DESK_MOCK_FOCUS_PID`) mette un processo vero, per esempio quello di
una finestra di terminale aperta apposta, in testa alla catena delle sessioni del terminale.
