# Nidō — app

L'overlay sempre in primo piano che mostra le sessioni di Claude Code e Codex con i loro subagenti
(Fase 2 di [docs/PLAN.md](../docs/PLAN.md), più i pulsanti della Fase 3 che non richiedono codice
nativo). Tauri 2, UI in Svelte 5 + TypeScript + Vite, core in Rust. Parla con il daemon `agentctl`
secondo [docs/desk-protocol.md](../docs/desk-protocol.md); i tipi TypeScript vengono da
[contract/desk-api.ts](contract/desk-api.ts).

![Vista estesa](docs/screenshots/estesa.png)

## Struttura

| Percorso | Cosa |
|---|---|
| `src/` | UI: `App.svelte`, `components/` (card di sessione, nodo, inspector, permesso, vista compatta, capacità, impostazioni) |
| `src/lib/desk/` | stato derivato puro e testato (`derive.ts`), store Svelte, trasporto Tauri o browser |
| `src/lib/i18n/it.json` | **tutti** i testi, letti dalla UI e dal tray in Rust |
| `src/lib/pixel/` | personaggi di Nidō (`birds.ts`), ruoli e pose (`avatar.ts`) |
| `src-tauri/desk-client/` | crate Rust senza Tauri: HTTP e SSE su socket unix o loopback, riconnessione, watchdog |
| `src-tauri/src/` | core: sidecar, connessione, eventi verso la webview, comandi, finestra, tray, `focus/` |
| `scripts/` | sidecar per ogni tripla, icone, screenshot, immagini del README (`readme-media.mjs`), sincronizzazione della pixel art |

## Avvio

Serve Go (per `agentctl`), Node 20+, Rust stabile e, su Linux, le dipendenze di sistema di Tauri
(`libwebkit2gtk-4.1-dev`, `libayatana-appindicator3-dev`, `librsvg2-dev`, `libxdo-dev`).

```sh
cd desktop
npm install
npm run sidecar            # agentctl per questa macchina in src-tauri/binaries/ (--all: tutte le triple)
npm run tauri dev          # l'app; avvia da sola agentctl desk-mock come sidecar
```

Solo la UI nel browser, collegata al mock in HTTP tramite il proxy di Vite:

```sh
(cd ../backend && go build -o agentctl ./cmd/nido/agentctl && ./agentctl desk-mock) &
npm run dev                # http://127.0.0.1:1420/?view=compact|expanded|pill&select=waiting
```

Nella console del browser `deskDebug.speak("<id nodo>", 3000)` simula l'evento della voce.

### Una sola copia

Avviare Nidō quando è già aperto mostra la finestra di quello aperto (anche se era nascosta dal
tray) e il nuovo processo esce. Su macOS vale anche riaprirlo da Finder o dal Dock. La build di
sviluppo e quella installata hanno lo stesso identificativo: prima di `npm run tauri dev` chiudere
quella installata. Per provarlo, con Nidō chiuso:

```sh
npm run sidecar && npx tauri build --debug --no-bundle
npm run test:single-instance
```

### Linux Debian 13 e XFCE

La build di prova include la UI, il core Tauri e `agentctl`. Usa il mock al primo avvio
e lascia spenti i motori vocali. Servono Go compatibile con `backend/go.mod`, Node 22
aggiornato, npm e Rust stabile. Su Debian 13 installare le dipendenze di compilazione
e quelle del test grafico con un account amministratore.

```sh
sudo apt install build-essential pkg-config libwebkit2gtk-4.1-dev libgtk-3-dev libayatana-appindicator3-dev librsvg2-dev
sudo apt install xvfb xauth xfwm4 xdotool wmctrl x11-utils dbus-daemon
```

Dalla cartella `desktop/` eseguire i comandi seguenti.

```sh
npm ci
npm run build:linux
npm run test:linux
```

Il pacchetto di debug si trova in `src-tauri/target/debug/bundle/deb/`. Per provare
l'app senza installarla eseguire `./src-tauri/target/debug/nido`.
Tenere `agentctl` nella stessa directory. Il test usa un profilo temporaneo, un
display Xvfb dedicato e un mock lento sul socket locale. Le prove su Wayland e
il comando per portare in primo piano la finestra dell'agente restano aperti.

## Come funziona

- **Collegamento.** Il core apre `GET /desk/v1/events` sul socket unix del daemon (impostazione
  `transport: "http"` per il loopback `http://127.0.0.1:7351`, solo indirizzi di loopback). Si
  riconnette con backoff 1→10 s, chiude una connessione muta per 40 s, riprende il journal con
  `Last-Event-ID`. Inoltra alla webview `desk://tree`, `desk://journal`, `desk://permission`,
  `desk://connection`, `desk://sidecar`. Lo stato mostrato viene solo da `tree`.
- **Sidecar (D4).** `externalBin` è `binaries/agentctl`; `scripts/build-sidecar.mjs` lo compila
  come `agentctl-<tripla>[.exe]` per `x86_64-pc-windows-msvc`, `aarch64-pc-windows-msvc`,
  `aarch64-apple-darwin`, `x86_64-apple-darwin` e Linux. Modalità nelle impostazioni: `mock`
  (default, `agentctl desk-mock`), `serve` (argomenti configurabili, default `serve`) o `external`.
  Health check ogni 5 s, riavvio con backoff 1→30 s dopo un'uscita o 3 controlli falliti. Se un
  daemon risponde già sull'endpoint, l'app lo usa invece di avviarne un secondo.
  In modalità `serve` l'app aggiunge `--network-opt-in`: il daemon non apre porte di rete se non
  lo chiede `config.json` (`deviceAddr`) o un dispositivo già approvato
  (`docs/desk-protocol.md` §1).
- **Finestra.** Pillola senza decorazioni, trasparente, sempre in primo piano. Il plugin
  salva posizione e dimensioni. Su macOS usa FullScreenAuxiliary e il livello status, e il primo clic su
  Nidō inattiva agisce subito (`acceptFirstMouse`), anche se cade su Approva o Nega.
- **Pannelli.** Impostazioni, nuova sessione, «Oggi» e ispettore coprono l'elenco delle sessioni, che
  resta montato; titolo e × restano in vista mentre si scorre. Il contatore «ti aspetta» diventa il
  pulsante che torna all'elenco. Se va scelto il destinatario della voce, l'elenco resta visibile.
- **Tray.** Mostra/nascondi, riduci a pillola, impostazioni, esci. L’icona segnala le attese.
- **Avatar.** Claude è un gufo arancione e Codex un uccellino azzurro. I pulcini dei subagenti
  portano un cappello da esploratore, un casco da programmatore, gli occhiali del revisore
  o il basco e la matita del pianificatore. Il pulcino generico non ha accessori.
  Il portatile indica lavoro, la testa inclinata riflessione, il saltello conclusione e le Z pausa.
  La lettura vocale muove il becco. Le richieste (?) e gli errori (!) hanno sempre precedenza.
  Riduci movimento mantiene la posa statica.
- **Permessi.** Il titolo lo compone l'app in italiano dallo strumento («Vuole eseguire un
  comando», «Vuole modificare un file»…, `src/lib/desk/titles.ts`), con il dettaglio sotto; il
  daemon resta neutro rispetto alla lingua. Mentre il puntatore è sulla lista, o è aperto un
  permesso, le card non cambiano ordine; ogni Approva/Nega agisce sulla richiesta (`requestId`)
  disegnata nella sua card. Approva / Nega nella card e nell'inspector, con il conto alla rovescia fino a
  `expiresAt` sul clock del daemon; allo scadere, o con un `409`, la UI dice "rispondi nell'app".
- **Capacità per sessione** ([docs/VOICE-PILOT.md](../docs/VOICE-PILOT.md)). Rilevamento, stato,
  lettura, primo piano, copia e invio diretto sono mostrati separatamente. Il contratto non ha ancora
  un campo per dirle, quindi la UI le deriva in modo prudente: l'app desktop non riceve testo
  ("invio diretto: no"), il terminale "da verificare", il primo piano "no" finché il focus nativo non
  c'è, la lettura "in parte" perché `lastMessage` è un'anteprima.
- **Testo.** Il destinatario è sempre scritto sopra la bozza e l'invio è esplicito. Se il daemon
  risponde `fallback: clipboard`, l'app **copia soltanto** (dal core, con
  `tauri-plugin-clipboard-manager`: non serve un gesto dell'utente nella webview), lo dice e conserva la bozza: non porta in
  primo piano e non incolla da sola (diversamente da quanto suggerisce §5 del contratto, vedi sotto).
- **Focus (Fase 3).** `focus_node` chiede `focus-target` al daemon e lo passa a `focus::NativeFocuser`,
  subito dopo il clic. Per l'app Codex apre prima il deep link `codex://…`. Poi prova i processi della
  catena dal tool in su: su Windows il primo con una finestra visibile (`EnumWindows`,
  `ShowWindow(SW_RESTORE)`, `SetForegroundWindow`, `AttachThreadInput` di riserva); su macOS la prima
  app (`NSRunningApplication.activate`). Per l'app Claude o Codex porta in primo piano l'app, non la
  conversazione. Non scrive mai nella finestra. La UI dice l'esito: in primo piano, nessuna finestra
  trovata, rifiutato dal sistema; su Linux «l'app non porta le finestre in primo piano». Con il mock i
  PID sono finti: `agentctl desk-mock --focus-pid <pid>` mette un processo vero in testa alla catena
  del terminale.
- **Notifiche di sistema.** Per «ti aspetta» (`needs_you`) e «finito» (`task_done`), spente di
  partenza (Impostazioni → «Notifiche di sistema», `tauri-plugin-notification`). Solo eventi recenti,
  non quelli riletti a una riconnessione. Le notifiche desktop non dicono all'app il clic: se torni a
  Nidō (la sua finestra prende il focus) entro 2 minuti da una notifica, si apre l'inspector di quell'agente.
- **Invio.** Il bottone dice «Invia» con `capabilities.send` e «Copia negli appunti» senza (la bozza
  resta). Una sessione chiusa (`ended`) è attenuata con «chiusa», senza primo piano né invio; una bozza
  per lei resta e l'app chiede un altro destinatario.
- **Voce.** L'app integra `desktop/crates/deck-voice` (PR #6 e #7): il core in
  `src-tauri/src/voice/`, la UI in `src/lib/voice/`, l'interfaccia in
  [docs/desk-voice-app.md](../docs/desk-voice-app.md). Nella UI: push-to-talk (pulsante e
  scorciatoia globale), bozza dettata da controllare e inviare a mano, «Leggi»/«Stop», «Dimmi lo
  stato», avatar che parla, impostazioni della voce (annunci automatici spenti di partenza). Senza le
  feature `voice-*` la build gira con motori spenti: niente audio, la UI lo dice.

## Pillola

Sul desktop la pillola è l'unica forma, anche con una configurazione precedente.
Il passaggio del mouse ingrandisce leggermente la pillola. Un clic su un uccellino apre i suoi dettagli, mentre la freccia o il contatore mostrano tutte le sessioni. Per richiuderla usa **Riduci**,
Esc o Ctrl+Maiusc+L con la finestra attiva, oppure **Riduci a pillola** dal menu del tray.
La chiusura manuale conserva la bozza e lascia il permesso in attesa. Una nuova richiesta
può aprire una nuova anteprima. La chiusura automatica continua a rispettare le bozze.
**Temi.** In Impostazioni → Tema si sceglie tra Essenziale (nero, quello di partenza), Carta (chiaro) e
Tramonto (viola). Cambia subito e resta dopo il riavvio (`nido.theme` nella webview). I colori sono in
`src/themes.css`. Provato il 22 dicembre 2026 con vitest, in
Chromium e nella finestra vera su Linux (XFCE/X11 sotto Xvfb, daemon finto); non su macOS e Windows.

**Pannello dall'icona.** Un clic sull'icona di Nidō nella barra dei menu o nel tray apre il pannello con
tutti gli agenti, al posto della pillola; un altro clic, Esc o un clic altrove lo chiudono. Nel menu
dell'icona c'è anche «Apri il pannello»: su Linux è l'unica strada, perché lì il clic apre solo il menu.
Per nascondere la pillola si usa «Mostra / Nascondi» nel menu. Provato con vitest e in Chromium
(22 dicembre 2026); **non provato** il clic vero sull'icona su macOS, Windows e Linux.
**Fissa in alto al centro** è attivo di default. Disattivalo per trascinare dai margini,
riattivalo per ricentrare sul monitor corrente. La preferenza resta nella webview.
Le viste separate estesa e compatta restano solo per le prove nel browser.

La striscia mostra fino a cinque avatar. Le richieste di attenzione, la voce e il lavoro in corso
hanno la precedenza. Il contatore indica quanti altri agenti sono presenti. La finestra nativa
è alta 52 punti a riposo e si ridimensiona agli estremi della transizione. La molla smorzata
dura 410 ms ed è disattivata con Riduci movimento. Il filtro CSS
può vedere solo la pagina nella webview, quindi la tinta scura mantiene il contrasto.

Prova da radice, con le dipendenze già presenti, in due terminali:

```sh
cd backend && go run ./cmd/nido/agentctl desk-mock
```

```sh
cd desktop && npm run dev
```

1. Apri `http://127.0.0.1:1420/?view=pill`. Controlla gli avatar, il bordo di attesa e
   la nuvoletta con `deskDebug.speak(null, 3000)` nella console.
2. Verifica che il solo passaggio non apra il pannello. Usa clic, Invio o Spazio. Allontanati per 360 ms, rientra per
   annullare la chiusura. Prova anche Esc e la preferenza di sistema Riduci movimento.
3. Al secondo 11 del ciclo, con il puntatore fuori, controlla il comando, il tempo e
   Approva/Nega. Prova le due decisioni in cicli diversi. Con più richieste compare la
   prima aperta, un clic sulla striscia mostra tutte le carte. Verifica l’ordine stabile.
4. Prova `deskDebug.dictate({text:"Prova",nodeId:null,target:null,needsTarget:true})`.
   Le carte restano visibili anche fuori dalla finestra. Ricarica per azzerare il mock vocale.

Per Tauri ferma Vite e il mock esterno, poi dalla radice esegui
`cd desktop && npm run sidecar && npm run tauri dev` in modalità mock. Su macOS e Windows
restano da provare il focus digitando in un editor all’arrivo del permesso, la fluidità
su schermi a DPI diversi, la trasparenza su sfondi bianchi e neri e il ripristino dopo
spostamento e riavvio. I controlli di rendering Svelte con dati simulati non coprono questi casi.

## Messaggio nel nido

Mentre una sessione lavora e riceve testo (`capabilities.send`), accanto a «Invia» c'è «Invia quando
finisce». La macchina a stati è in `src/lib/desk/queued.ts`.

- Parte solo dopo un `task_done` di quella sessione con `seq` successivo alla conferma, e dopo aver
  riletto l'albero dal daemon (comando `desk_tree`): sessione presente, aperta, ferma, senza richieste
  aperte e con `send` vero. Se lavora ancora o chiede qualcosa, aspetta il `task_done` successivo.
- Una sola `POST …/text`. Se non risponde `sent`, il messaggio torna bozza con il motivo e non riparte da
  solo. Con `clipboard` Nidō **non tocca gli appunti** (deciso il 22 dicembre 2026: a fine turno la persona
  sta facendo altro); con `check` o un timeout può essere già arrivato, e lo dice.
- Torna bozza anche con errore, sessione chiusa o sparita, invio perso, daemon ripartito, o se la sessione
  resta ferma 5 s senza `task_done` (per esempio dopo Esc).
- Non è offerto alle sessioni `tracking: seen`: senza hook la fine del turno non arriva.
- Resta solo in memoria: chiudendo Nidō si perde.

## Verifiche fatte

Il manutentore ha confermato il funzionamento della voce con microfono reale in una prova
successiva e distinta dalla sessione storica riportata qui sotto.

### macOS 26 Intel

12/12/2026, Mac Intel (x86_64), macOS 26.7, senza Homebrew. Go 1.27.5, Node 26.15.0 (archivio
ufficiale), Rust 1.100.1 (rustup, profilo minimal), Command Line Tools di Apple (clang 21). Prima
build per `x86_64-apple-darwin`. Voce esclusa dalla prova (nessun modello Piper o whisper).

**Build** (tempi su questo Mac, con la cache di npm e di cargo vuota):

| Comando | Esito | Tempo |
|---|---|---|
| `npm install` | ok, 0 vulnerabilità; npm 11 non esegue lo script di `fsevents` (avviso `allowScripts`), senza effetti visibili | 7 s |
| `npm run sidecar` | ok, `agentctl-x86_64-apple-darwin` | 21 s |
| `npm run check` | ok, 0 errori e 0 avvisi | 9 s |
| `npm test` | ok, 53 test | 5 s |
| `cargo test --workspace` | ok, 33 test, nessun avviso (compreso il download delle crate) | 155 s |
| `AGENTCTL=… cargo test -p desk-client --test mock_daemon` | ok | 26 s |
| `npm run tauri dev` (prima compilazione dell'app) | ok | 67 s |
| `npm run tauri build -- --debug --bundles app` | ok, `Nidō.app` di 66 MB | 76 s |

**App con il daemon finto** (`tauri dev` e poi il bundle `.app` di debug, sempre col sidecar
`desk-mock`). Le prove a mano le ha fatte l'utente; clic e screenshot della finestra anche con
computer use, che vede solo un'app con un bundle: per questo il bundle.

| Punto | Esito | Visto |
|---|---|---|
| a) finestra | ok | senza bordi, sfondo trasparente, resta sopra le altre app (livello di finestra 5), si trascina dall'intestazione; dopo «Esci» e riavvio riparte dove era stata lasciata. Il file di stato salva `width: 0, height: 0` e `decorated: true` (vedi B5) |
| b) tray | ok | icona presente, «!» quando qualcuno aspetta, menu, mostra/nascondi, cambio vista |
| c) viste e avatar | ok | compatta (la finestra prende l'altezza del contenuto, 85 px) ed estesa; padre e tre subagenti indentati; pose: «?» quando aspetta, festa a fine lavoro, zZ in pausa, corona del padre e cappelli per ruolo, Codex blu |
| d) permesso | ok | «Approva» dalla card → «Approvato», il coder riparte; al giro dopo «Nega» dall'inspector → «Negato»; conto alla rovescia fino a «Scade tra 2 s», poi «Scaduto: rispondi nell'app» e i pulsanti spariscono |
| e) domanda del reviewer | ok | a +18 s avatar con «?» e «2 ti aspettano», a +21 s sparisce (`needs_you` 23:33:52, `attention_cleared` 23:33:55 nel journal) |
| f) inspector | ok | stato, «in corso da», modello, token (input, output, cache), motivo dell'attenzione con comando e contesto, ultima risposta in markdown (marcata «anteprima» solo se lo è). Dal 18 dicembre 2026 niente costo e niente tabella delle capacità (questa resta nelle impostazioni, `AgentsPanel`) |
| g) Spaces e schermo intero | **in parte** | l'overlay segue il cambio di scrivania; **non compare sopra un'app a schermo intero** (Safari). Vedi B1 |
| h) robustezza | ok | `kill -9` del sidecar → `agentctl exited (code None); restarting in 1s`, nuovo sidecar dopo 1 s e UI di nuovo «Collegato»; «Esci» dal tray → `sidecar: stopping pid …`, nessun processo rimasto |
| i) bozza verso la sessione | ok | sopra la bozza c'è «A: checkout-api · … (Claude, app)»; «Invia» con un clic vero → «Non inviato: copiato negli appunti», bozza conservata, niente incollato altrove. Con un clic sintetico (computer use, finestra in background) `navigator.clipboard` viene rifiutato: la UI lo dice e conserva la bozza (B3). Quando la sessione destinataria sparisce, un avviso in alto lo dice e conserva la bozza |

Screenshot (solo il daemon finto): `docs/screenshots/macos-*.png`.

**App con sessioni Claude vere.** Daemon di prova dal branch di integrazione (`agentctl serve` con
`AGENTSTERM_HOME` in una cartella di prova, `localAddr` 127.0.0.1:7350, `deviceAddr` vuoto). Hook
**solo di progetto**: il blocco di `agentctl install-hooks claude --dry-run` in
`.claude/settings.local.json` di una cartella sintetica. `~/.claude/settings.json` uguale prima e
dopo (SHA-256), `~/.codex/hooks.json` assente. Nell'app: Impostazioni → «Già avviato da me»
(`external`) e il percorso stampato da `agentctl desk-socket`, poi «Salva e ricollega»: il sidecar
del mock si ferma e l'app si collega al daemon vero, tutto dalla UI. Superfici: **Claude Code CLI
2.1.346** in un terminale e **app desktop di Claude, scheda Code**, aperte insieme sulla stessa
cartella. Codex non provato.

| Scenario | Esito | Visto |
|---|---|---|
| turno semplice (CLI) | ok | la sessione compare al `SessionStart` (superficie sconosciuta, poi «terminale»); «al lavoro» → «finito», un `task_done`, costo e titolo |
| permesso approvato dall'app | ok | «1 ti aspetta», comando e conto alla rovescia; «Approva» → la CLI scrive «Allowed by PermissionRequest hook», il comando gira |
| permesso negato dall'app | ok | «Nega» → la CLI scrive «permission denied · The user denied this from Nidō» e il file non viene creato. L'agente non ha cercato la causa del blocco (V2 della verifica del daemon non si è ripetuto) |
| permesso risposto nel terminale | ok | «Yes» nella CLI → `permission_closed answered_elsewhere` dopo meno di 1 s e l'avviso nell'app sparisce da solo |
| domanda (AskUserQuestion) | ok | «1 ti aspetta» con la domanda e la prima opzione, senza Approva/Nega; alla risposta nel terminale `attention_cleared question` e l'avviso sparisce |
| due subagenti in background | ok | padre e due figli indentati, durata e costo per nodo, un solo `task_done` dopo i figli. I figli sono durati 3 s: lo stato «al lavoro» dei figli non è stato visto |
| Esc | ok, in ritardo | nessun hook: il nodo resta «al lavoro» circa 30 s, poi «in pausa» (`idle`) quando il daemon rilegge il transcript; nessun `task_done` (come V1) |
| CLI e app insieme | ok | due card: «app · deck-project · <titolo della barra laterale>» e «terminale · deck-project · <titolo>». Con un permesso aperto in ciascuna, «Approva» sulla card dell'app e «Nega» su quella della CLI: il file dell'app creato, quello della CLI no, ogni decisione registrata sulla sessione giusta. Nell'app Claude l'utente non ha cliccato nulla; se il suo riquadro di conferma sia comparso non è stato osservato |
| «Porta in primo piano» | come atteso | la UI scrive «Ho chiesto il primo piano: finestra sconosciuta. Non è un invio.»; log `focus (not implemented yet): kind=unknown pid=None chain=[]`. Nessuna finestra si muove (Fase 3; il daemon dà `focus: false`) |

Testo verso le sessioni vere non provato: il daemon vero risponde sempre `fallback` (`send: false`).

#### Bug e differenze trovati su macOS

- **B1. L'overlay non compare sopra le app a schermo intero.** Passi: app avviata; Safari a schermo
  intero con il pulsante verde. Atteso: l'overlay resta visibile, come sulle altre scrivanie.
  Visto: l'overlay non c'è (sulle scrivanie normali sì). Ipotesi già nel README, non verificata nel
  codice: alla finestra serve `NSWindowCollectionBehaviorFullScreenAuxiliary` oltre a
  `CanJoinAllSpaces` (`visibleOnAllWorkspaces`).
- **B2. La voce dice «testo copiato» anche quando la copia fallisce.** Letto nel codice, non
  sentito (TTS spento): `send_draft` in `src-tauri/src/voice/mod.rs` chiama
  `say("testo_copiato")` appena il daemon risponde `fallback`, prima e indipendentemente da
  `navigator.clipboard.writeText` nella webview. Passi: bozza verso la sessione Claude del mock,
  «Invia» con la copia rifiutata (vedi B3). Atteso: nessun annuncio di copia se la copia fallisce.
  Visto: la UI dice «Non inviato e non copiato» e intanto compare per un attimo «Sto parlando /
  Zitto», cioè la risposta vocale senza nodo, anche con la voce spenta.
- **B3. Copia rifiutata senza un gesto dell'utente.** La copia avviene dopo l'`await` della
  risposta del daemon (`sendDraft` in `src/lib/desk/store.svelte.ts`). Con un clic vero
  WKWebView la accetta; con un clic sintetico su finestra in background la rifiuta con
  `NotAllowedError`. Non è un problema per l'utente, ma per i test automatici e, forse, per un
  invio a voce (nessun clic). Il messaggio è misto: «Non inviato e non copiato: The request is not
  allowed by the user agent… permission.. La bozza resta qui.» (inglese e doppio punto).
- **B4. Intestazione su due righe.** In vista estesa, con «1 ti aspetta», «NIDŌ» va a capo.
  Solo estetico.
- **B5. Stato della finestra con dimensioni a zero.** `~/Library/Application Support/<identifier>/.window-state.json`
  salva `width: 0, height: 0, decorated: true`; la posizione è giusta e al riavvio la finestra torna
  400×600. Nessun effetto visto.
- **B6. «Stato: in parte» con gli hook di progetto.** Con hook solo di progetto il daemon dice
  `hooksClaude: missing` (guarda solo il file globale) e la UI mostra lo stato «in parte», anche se
  gli hook arrivano. Effetto della configurazione di prova; con gli hook globali non provato.
- **B7. Titolo del permesso in inglese.** La card dice «run this command?» (arriva così dal daemon)
  in una UI tutta in italiano.
- **B8. Le card cambiano ordine mentre le guardi.** Le sessioni sono ordinate dalla più recente:
  dopo un'approvazione la card dell'altra sessione può salire in cima. Con due permessi aperti
  un clic dato a colpo d'occhio può cadere sulla card sbagliata. Non è successo nella prova; è un
  rischio per Approva/Nega.
- **Documentazione:** «Come funziona → Voce» dice che l'app non integra `deck-voice`, ma
  `src-tauri` dipende da `deck-voice` e la UI mostra microfono, «Leggi», «Dimmi lo stato» e
  il banner «Sto parlando».
- Nota: all'avvio dopo un «Esci» il socket del mock è ancora sul disco
  (`Connection refused` nel log per un secondo), poi il nuovo mock lo sostituisce. Il log
  dell'app ha gli orari in UTC.

#### Stato dei bug (branch `claude/app-macos-fixes`)

Corretti nel codice e coperti dai test nel container; **da riprovare sul Mac** (passi sotto):

| Bug | Correzione | Provato nel container | Solo un Mac può confermare |
|---|---|---|---|
| B8 ordine delle card | l'ordine resta fermo con il puntatore o il focus sulla lista e con un permesso aperto; i pulsanti sono legati al `requestId` della card | test vitest: ordine fermo, nuove sessioni in fondo, decisione al `requestId` dato | — (stesso codice) |
| B1 schermo intero | `NSWindowCollectionBehavior` `CanJoinAllSpaces` + `FullScreenAuxiliary` + `Stationary` e livello `NSStatusWindowLevel` (25), solo `cfg(target_os = "macos")` | `cargo check` e `clippy` per `x86_64-apple-darwin` | che l'overlay compaia sopra un'app a schermo intero |
| B3 copia senza gesto | copia dal core (`tauri-plugin-clipboard-manager`, registrato una volta): per `voice_send_draft` la fa il core voce in Rust e la UI si fida di `copied`/`copyError` senza ricopiare; per il vecchio `send_text` la UI copia con `writeText` del plugin. Il messaggio di errore è solo in italiano | test vitest: copia dal transport, «non copiato» se fallisce, bozza conservata | che la copia riesca anche con un clic sintetico |
| B4 intestazione | nome e badge non vanno a capo, il testo della connessione si accorcia | — | visto il 18 dicembre in WKWebView: non va a capo ([dettagli](#correzioni-di-finitura-dellinterfaccia)) |
| B5 stato della finestra | nessun cambio di comportamento: il plugin salva solo `POSITION`, gli altri campi sono i suoi valori predefiniti e non vengono riletti. Documentato in «Finestra» | lettura del codice del plugin 2.5.1 | — |
| B6 «in parte» | `hooksClaude`/`hooksCodex` riguardano solo gli hook globali: lo stato è «da verificare» con «Hook globali: mancanti…» | test vitest | — |
| B7 titolo in inglese | titolo composto in italiano dallo strumento; senza una `PermissionRequest` (permesso noto solo da `Notification`) «Chiede un permesso: » seguito dal testo del daemon, che è l’unico dettaglio | test vitest | — |
| B2 voce «testo copiato» | della voce (core di V) | — | — |

Passi sul Mac:

1. `npm run tauri dev`; nel log cercare `window: collection behavior 0x111, level 25` (B1).
2. Safari a schermo intero (pulsante verde): l'overlay deve restare visibile sopra Safari. Se non
   compare, provare con l'app in modalità accessoria (senza icona nel Dock), che macOS richiede per
   alcune finestre sopra lo schermo intero: è un cambio di comportamento, da decidere prima.
3. Con il mock, due permessi aperti: tenere il puntatore sulla lista e approvarne uno; l'altra
   card non deve spostarsi (B8).
4. Bozza verso la sessione Claude del mock, «Invia» con un clic sintetico (computer use): la UI deve
   dire «Non inviato: copiato negli appunti» e gli appunti devono contenere la bozza (B3).
5. «1 ti aspetta» in vista estesa: intestazione su una riga (B4). Titolo del permesso in italiano (B7).

### macOS 26 Intel · milestone 0.4 (finestra nativa, Claude Code vero)

18 dicembre 2026, Mac Intel (x86_64), macOS 26.7.4, Claude Code 2.1.346, build `a2fb175` di `main`
(`npm run tauri build -- --debug --bundles app --features voice-audio`: `Nidō.app` di debug, 74,6 MiB).
`npm run check` senza errori, `npm test` 138 test. Daemon vero (`agentctl serve`) nella cartella dati di
default, solo locale (`deviceAddr` vuoto); app in modalità `external`. Hook **solo di progetto**
(`.claude/settings.local.json` in due cartelle sintetiche): `~/.claude/settings.json` identico prima e dopo
(SHA-256), `~/.codex/hooks.json` assente. La scheda di primo avvio, che proponeva gli hook globali, è stata
chiusa con «Non ora». App pilotata in background con computer use (clic e digitazione sintetici).

| Scenario | Esito | Visto |
|---|---|---|
| Pulsante + (Terminal.app) | ok | «Apri un terminale» apre Terminal.app senza AppleScript né permessi; la sessione compare dopo circa 12 s con `tracking: hooks`, `send: true`, `pendingRuns` vuoto. Provato con una cartella; la seconda sessione è stata aperta con `agentctl open-terminal` da shell (lo stesso comando), perché il campo del percorso non rispondeva in modo affidabile al controllo in background |
| Due sessioni gestite, invio dopo il cambio di finestra | ok | bozza digitata nell'ispettore, destinatario visibile («A: proj-alfa · main (Claude, terminale)»), TextEdit in primo piano, «Invia alla sessione»: nel transcript di alfa **un solo** messaggio utente con il marcatore, nessuno in quello di beta |
| Destinazione sparita | ok | processo `claude` di beta chiuso con la bozza pronta: «La sessione della bozza (…) è chiusa. La bozza è conservata: scegli un altro agente…»; la bozza non è in nessun transcript. Non viene reindirizzata da sola: «Usala per questo destinatario» o «Scarta la bozza» |
| Sessione aperta in un terminale senza `agentctl run` | ok | `send: false`: «Copia» mette il testo negli appunti, dice «incollalo tu nella conversazione. La bozza resta qui», non incolla né invia (nessun transcript lo contiene) |
| Anteprima e lettura | in parte | l'ultima risposta è marcata «anteprima» e «Leggi» si attiva dopo il primo `Stop`; **non udibile**: sintesi e dettatura risultano «non installato» (nessun Piper, nessun modello whisper, build senza `voice-download`) |
| «Scegli» | ok | domanda a scelta singola posta da Claude (`AskUserQuestion`, `choose: true`): un pulsante «Scegli» e «Copia» per opzione; «Scegli» sulla 2 chiede «Premere l'opzione 2 («Verde») nella sessione proj-alfa? Non si può annullare.», «Sì, premi 2» → Claude risponde «Verde» |
| Pannello «Oggi» | ok | «Dal 19:04, da quando il daemon è acceso. Niente è salvato su disco…»; 7 eventi in ordine (lavoro finito, sessione chiusa, ha una domanda, non ti aspetta più…); la ricerca «beta» dà «1 di 1» |
| Riepilogo «Cosa è successo mentre ero via?» | in parte | visto solo lo stato vuoto («Nessun evento dalle HH:MM»). Con la finestra pilotata in background i turni provocati cadevano prima del momento «via» e il menu del periodo (controllo nativo) non si apre in background: **il caso con eventi non è stato visto** |
| «Porta in primo piano» | **non conclusivo** | «Non riesco a portarla in primo piano: macOS did not activate Terminale (29608)»; Safari è rimasto davanti. Il clic era sintetico e Nidō non era l'app attiva: va ripetuto con un clic vero |

Trovato:

- **Opzioni di una domanda su una riga.** Nel riquadro della card e in «Oggi» le opzioni compaiono unite
  («Rosso — Rosso Verde — Verde Blu — Blu»); nell'ispettore sono separate. Solo estetico. Corretto con
  [#51](https://github.com/iamstedes/nido-archivio/pull/51) ([dettagli](#correzioni-di-finitura-dellinterfaccia)).
- **`open-terminal` e la cartella dati.** Lo script `.command` che apre Terminal non passa `AGENTSTERM_HOME`: con
  una cartella dati di prova la nuova finestra cercherebbe il file di lancio e il socket in quella di default.
  La prova è stata fatta con la cartella di default.
- **Campo di testo del pannello +.** Con clic e digitazione sintetici in background il campo del percorso ha
  concatenato due percorsi invece di sostituire il primo; non osservato con un uso reale. Ricontrollato con un
  clic a schermo intero, cmd+A e digitazione: il testo si sostituisce, nessuna modifica.

Non provato: microfono, scorciatoia e dettatura (nessun motore installato; scaricare il modello e whisper-cli
richiede un permesso esplicito); sessione nell'app desktop di Claude; trascinamento, ricentraggio, schermo intero
e clic su un'altra app con una bozza o un permesso in sospeso; Codex (non trovato nel `PATH`); subagenti ed Esc
su questa build; il riepilogo con eventi; «Porta in primo piano» con un clic vero.

#### Correzioni di finitura dell'interfaccia

18 dicembre 2026, stesso Mac, `Nidō.app` di debug. Difetti riprodotti su `main` `305ddca` e corretti in
quattro PR, poi unite in `main`. **Sessioni finte**: eventi hook sintetici mandati a un `agentctl serve`
di prova con dati propri, e `agentctl desk-mock` nel browser. Nessuna sessione Claude vera.

| Difetto | Correzione | Visto nella finestra nativa |
|---|---|---|
| Opzioni di una domanda unite su una riga | [#51](https://github.com/iamstedes/nido-archivio/pull/51): una per riga, numerate | tre righe numerate nella card e in «Oggi» |
| Pannelli stretti, con la card fissa sopra che copre | [#52](https://github.com/iamstedes/nido-archivio/pull/52): il pannello copre l'elenco, intestazione fissa | «Oggi», impostazioni e ispettore a tutta altezza; il contatore riporta all'elenco |
| Il primo clic su Nidō inattiva non apriva la pillola (riprodotto con TextEdit davanti) | [#53](https://github.com/iamstedes/nido-archivio/pull/53): `acceptFirstMouse` | un clic apre l'elenco, che resta aperto |
| Stato del collegamento tagliato («Daemon non raggiun») | [#54](https://github.com/iamstedes/nido-archivio/pull/54): «Scollegato», «Mi collego…» | visto il testo intermedio «Non collegato», ancora tagliato; «Scollegato» non rivisto |

La prova nativa è stata fatta con le quattro correzioni unite, prima dell'ultimo cambio di testo della
#54. Su `main` dopo le unioni: `npm run check` senza errori, `npm test` 197 test. Movimento ridotto:
in Chrome senza finestra, forzato, 0 animazioni e 0 transizioni in elenco, impostazioni, «Oggi» e
ispettore.

Non provato: «Scollegato» a schermo, sessioni Claude vere, un clic con mouse o trackpad fatto da una
persona, il primo clic su un gufo o su Approva/Nega, la scelta del destinatario a voce con un pannello
aperto, il pannello «Nuova sessione», «Riduci movimento» dalle impostazioni di macOS, Windows, Linux.

### macOS 26 Intel · dettatura con il microfono vero

18 dicembre 2026, stesso Mac (macOS 26.7.4 Intel), build da `main` `850e244`
(`npm run tauri build -- --debug --bundles app --features voice-audio,voice-whisper-rs`, `Nidō.app` di debug da
75,5 MiB). whisper.cpp è compilato **dentro** l'app (`cmake` 4.5.1 da PyPI in un venv). `npm run check` senza
errori, `npm test` 196 test. Modello `ggml-small.bin` (487.601.967 byte) scaricato a mano da Hugging Face in
`models/` della cartella dati dell'app, usato solo dopo aver controllato che lo SHA-256 sia quello fissato in
`WHISPER_SHA256` (`crates/deck-voice/src/assets.rs`); la build non ha `voice-download`. Nessun motore di sintesi
(Piper non installato). Due sessioni Claude Code gestite (`agentctl open-terminal`), hook solo di progetto, daemon
vero. A parlare e a premere «Invia» è stata la persona; io ho letto il log dell'app e i transcript.

| Scenario | Esito | Visto |
|---|---|---|
| Microfono e motore | ok | log: `voice: microphone Microfono MacBook Pro`, poi `stt Ready`, `tts Missing`. Il passaggio del permesso di macOS non è stato osservato (la dettatura ha funzionato) |
| Dettatura | ok | frasi italiane riconosciute senza errori: «A che punto siamo?» e «Aggiungi il test del logout.» (`voice: heard …`; la seconda senza «scrivi:» nel log: non è chiaro se detto e tolto, o non detto) |
| Invio confermato a una sessione | ok | dopo «Invia» il log dice `text sent to` la sessione di proj-alfa; nel suo transcript **un solo** messaggio utente «Aggiungi il test del logout.»; zero in proj-beta e nella vecchia sessione di alfa chiusa; Claude risponde che nella cartella non c'è codice di logout (cartella sintetica) |
| Lettura a voce | non provabile | `tts Missing`: nessuna sintesi, quindi nessun annuncio né lettura della risposta |

Non verificato: la finestra in primo piano al momento dell'invio (il log non la registra e non è stato annotato se
la persona abbia cambiato finestra); la latenza dal rilascio del tasto alla bozza (il log non registra il rilascio); il
destinatario e il testo mostrati sulla bozza (visti dalla persona, non registrati); rifiuto del permesso del
microfono; pressione senza parlare; registrazione oltre 30 s; scorciatoia già usata da un'altra app; ripetizione
automatica del tasto; `base` contro `small`; «approva» a voce; la scorciatoia con l'app a schermo intero; Windows 11.
Con il clic sintetico la nuova pillola non si apre: per questa prova la selezione e l'«Invia» sono state fatte dalla
persona.

### macOS 26 Intel · invio alle sessioni scritte a mano

18 dicembre 2026, stesso Mac (macOS 26.7.4 Intel), Claude Code 2.1.352 (`--model haiku`), branch
`claude/determined-bell-1459b4`, contratto 1.7. Daemon vero (`agentctl serve`) nella cartella dati di
default, hook **solo di progetto** nelle due cartelle sintetiche. `agentctl install-shell` eseguito su un
`.zshrc` di prova (`ZDOTDIR`): quello vero e `~/.claude/settings.json` sono identici prima e dopo
(SHA-256). Le finestre di Terminal.app sono state aperte con file `.command` che eseguono
`zsh -i -c claude`: la shell e la funzione sono vere, il comando **non è stato digitato da una persona**. I
messaggi sono partiti con la stessa richiesta che fa l'app (`POST …/text` sul socket), **non** dalla
finestra dell'app.

| Scenario | Esito | Visto |
|---|---|---|
| `install-shell`: anteprima, senza conferma, con `--yes`, rimozione | ok | `--dry-run` e la risposta vuota non scrivono; con `--yes` blocco e copia di sicurezza; `zsh -i` vede la funzione; `uninstall-shell` la toglie |
| Tre sessioni vere: due con la funzione, una con `command claude` | ok | le due con la funzione `send: true`; quella a mano `send: false`, `sendBlock: not_run` |
| Invio con TextEdit in primo piano | ok | `sent`; nel transcript di alfa **un solo** messaggio utente col marcatore, nessuno altrove; TextEdit davanti prima e dopo |
| Invio alla sessione a mano | ok | `fallback`; il marcatore non è in nessun transcript |
| Destinazione sparita (processo `claude` di alfa chiuso) | ok | `fallback: the session has ended`; il marcatore non è in nessun transcript, beta non riceve niente |
| Daemon riavviato con le sessioni aperte | ok | subito dopo, nessuna sessione e `404` (l'app tiene la bozza); dopo un prompt scritto in beta (imitato scrivendo sul socket della run) `send: true` e il messaggio arriva **una volta** |
| `claude -p` lanciato dentro la sessione (modalità `!`) | ok | compare come sessione a sé, chiusa e non inviabile; la sessione che lo contiene resta inviabile |
| Comando «riapri» (`agentctl run claude --resume <id>`) | ok | stesso id di sessione, `send: true`, messaggio arrivato **una volta** |
| `agentctl run claude -p` | ok | risposta sullo stdout, nessun socket di run creato |
| Riquadro «perché non si può inviare» | in parte | visto nel browser (Vite) con un albero vero del daemon servito in sola lettura, con una sessione **segnata a mano** `not_run`; non visto nella finestra Tauri, e «Copia il comando» non è stato premuto |

Coperto solo da test Go (non visto con Claude vero): la stessa conversazione in due terminali, l'attesa di
un'approvazione dopo il riavvio, un alias `claude` già presente. Il controllo sul Claude annidato è provato
anche al contrario: tolto, il test con due run vere fallisce. Non provato: iTerm2 (non installato), bash
come shell interattiva, Linux, Windows 11 (il controllo sulla catena di processi e il passaggio diretto di
`-p` compilano, non sono mai stati eseguiti), Codex, installazioni di Claude Code via npm, il nuovo
`Nidō.app` con `agentctl` incluso nel pacchetto.

#### Seconda prova: `.zshrc` vero e app costruita

18 dicembre 2026, stesso Mac, branch con `main` unito. `Nidō.app` di debug copiato fuori dal worktree;
`agentctl install-shell` eseguito sul `.zshrc` vero; `claude --model haiku` avviato in due terminali
interattivi (schede del terminale dell'app Claude Code, non Terminal.app). Il comando è stato scritto
nella shell da uno strumento, non a tastiera.

| Scenario | Esito | Visto |
|---|---|---|
| La funzione del `.zshrc` avvia `agentctl run` | ok | due sessioni con `send: true` |
| Messaggio ad alfa | ok | `sent`; un messaggio nel transcript di alfa, nessuno in quello di beta |
| Terminale di beta chiuso, poi messaggio a beta | ok | `fallback`, in nessun transcript. La sessione chiusa resta però in elenco come «non inviabile» (`not_run`), non come chiusa |

Non provato: il pulsante «Invia alla sessione» nella finestra nativa (lo schermo del Mac era bloccato; i
messaggi sono partiti con la stessa richiesta `POST …/text`), la bozza conservata nell'app, e il comando
scritto a mano da una persona.

### Invio a una sessione già aperta: le strade su macOS 26

Domanda: un Claude aperto a mano **senza** `agentctl run` si può raggiungere scrivendo solo nel suo
terminale? Le prime due strade sono state provate su terminali finti creati dalla prova; `do script` su
finestre di Terminal aperte dalla prova (nessuna finestra dell'utente).

| Strada | Provata? | Esito su macOS 26.7.4, utente normale |
|---|---|---|
| `write()` su `/dev/ttysNNN` (di chi lo usa, modo `crw--w----`) | sì | il testo compare **sullo schermo**; il programma non lo riceve. Non è un invio |
| `ioctl(TIOCSTI)` sul tty di un altro | sì | rifiutata: `EACCES` (`EPERM` se aperto in sola scrittura), anche senza terminale di controllo. Funziona solo sul proprio terminale di controllo. Da root passerebbe (letto nel sorgente di XNU, non provato): Nidō non deve girare da root |
| Il lato «master» del pty | no | lo tiene solo il terminale che l'ha creato; non c'è un modo previsto per prenderlo |
| Terminal.app, `do script … in` la scheda con quel `tty` | sì | scrive davvero nella scheda scelta, senza portarla davanti, ma **solo un testo breve su una riga parte da solo** (vedi sotto). Chiede il permesso «Automazione» di macOS |
| iTerm2, `write text` nella sessione con quel `tty` | no | stessa idea; iTerm2 non è installato |
| Hook di Claude Code con `asyncRewake` | sì | **sveglia una sessione ferma aperta senza Nidō** e Claude esegue la richiesta (vedi sotto). Arriva come nota dell'hook, non come frase della persona |

#### `do script` provato con Claude Code vero

Claude Code 2.1.352, `--model haiku`, due sessioni aperte senza Nidō (`proj-alfa`, `proj-beta`). Il testo è
partito da uno script di prova con `osascript`, non da Nidō. Controllo fatto nei transcript.

| Prova | Esito |
|---|---|
| Testo breve su una riga ad alfa, con TextEdit in primo piano | arrivato **una volta**, solo ad alfa; TextEdit è rimasto davanti |
| Scheda scelta solo in base al `tty` | non basta: una scheda già chiusa aveva lo stesso `tty` di quella viva. Serve chiedere anche che tra i processi ci sia `claude` |
| Byte ricevuti (un registratore al posto di Claude) | un blocco unico con l'Invio in coda, **senza** i marcatori di «incolla»; 1500 caratteri arrivano in due pezzi (il primo di 1022 byte); i caratteri di controllo passano così come sono |
| Tre righe (117 caratteri), senza altro | **non parte**: resta nel riquadro di Claude |
| Messaggio successivo mandato con il precedente ancora nel riquadro | i due si sono fusi in un messaggio solo, e mancavano 146 delle 550 parole del secondo |
| 105 caratteri, e quattro righe (85), seguiti da un secondo Invio (`do script ""`) | arrivati identici |
| 945 caratteri, seguiti da un secondo Invio | arrivato intero, dentro un blocco `pasted_content` |
| 3886 caratteri, seguiti da un secondo Invio | arrivato spezzato in quattro blocchi `pasted_content`, con righe vuote **in mezzo alle parole** |
| Claude sospeso con Ctrl-Z | la scheda risulta ancora occupata da `claude`, ma **la shell ha eseguito il testo** |

Per confronto, con `agentctl run` 945 e 3886 caratteri partono da soli e arrivano in un solo blocco
`pasted_content` (58 caratteri in più, cioè la sola cornice). Quindi un messaggio lungo è registrato da Claude
Code come testo incollato anche con la strada scelta.

**Conclusione su `do script`: non implementato.** Per usare `do script` servirebbe un secondo Invio, che può approvare una
richiesta di permesso comparsa nel frattempo, e il controllo «in primo piano c'è Claude» resterebbe a rischio di
un cambio fra il controllo e l'invio: se c'è una shell, il testo viene **eseguito**. Il permesso Automazione vale
per **tutte** le schede di Terminal. La strada resta `agentctl run`: un canale verso un solo programma, senza
permessi di macOS, uguale su Linux.

Non provato: la richiesta di permesso per `Nidō.app` (nella prova il permesso era dell'app che eseguiva lo
script), un invio mentre Claude sta rispondendo, iTerm2.

#### Hook `asyncRewake`: provato, funziona

18 dicembre 2026, Claude Code 2.1.353, sessione avviata con `command claude --model haiku` (senza `agentctl
run`), hook di prova **solo di progetto** su `SessionStart` e `Stop`: un programma aspetta un file con il nome
della sessione e, quando compare, scrive il testo su stderr ed esce con codice 2.

| Scenario | Esito |
|---|---|
| Messaggio a una sessione ferma, mai usata | la sessione si sveglia e risponde |
| Richiesta di creare un file (sessione in modalità auto) | file creato e risposta |
| Come lo vede Claude | «Stop hook feedback» in un `system-reminder`, non un messaggio della persona |

Non è ancora in Nidō: la prova è uno script a parte. Da provare: l'attesa oltre il `timeout` dell'hook (nella
prova 600 s), una sessione già aperta quando l'hook viene installato, l'app desktop di Claude, un messaggio
mentre Claude lavora, due sessioni insieme, un rifiuto da parte di Claude perché il testo non risulta della
persona. Un comando come `/context` per questa via non è un comando (non provato); con `agentctl run` invece
viene eseguito.

#### La casella della sessione (cross-session messaging): la strada migliore

18 dicembre 2026, Claude Code 2.1.353. Ogni sessione apre un socket proprio (documentato in
[cross-session messaging](https://code.claude.com/docs/en/cross-session-messaging); percorso letto in
`~/.claude/sessions/<pid>.json`, il cui formato non è documentato). Provato con uno script su una sessione
`command claude` (senza `agentctl run`, senza hook aggiunti), con altre due sessioni di prova accese, una nella
stessa cartella. Riga inviata: `{"type":"user","message":{"role":"user","content":"…"}}`.

| Scenario | Esito |
|---|---|
| Messaggio breve a sessione ferma | parte un turno; solo nel transcript della destinazione |
| 3885 caratteri | arrivato intero, non spezzato |
| Richiesta di creare un file (modalità auto) | file creato |
| Messaggio mentre Claude sta lavorando | letto durante lo stesso turno (compare come `queue-operation`, non come riga `user`) |
| `/context` | **non eseguito**: arriva come testo |
| Destinazione chiusa | connessione rifiutata, in nessun transcript |

Claude lo riceve come «messaggio di un'altra sessione, non scritto dal tuo utente»: non vale come consenso e non
approva permessi. Secondo la documentazione una sessione che salta i permessi lo trattiene. Non provato: modalità
con richiesta di permesso, Windows 11 (lì serve il token), Linux. Codex non ha un canale
simile per le sessioni già aperte. Rende inutile l'hook `asyncRewake` qui sopra.

**Costruito in Nidō (contratto 1.8) e provato con il daemon vero**, stesso giorno, con l'invio fatto come
dall'app (`POST …/text`):

| Scenario | Esito |
|---|---|
| Due `command claude` in due cartelle | `send: true`, `sendVia: inbox` |
| Messaggio a ciascuna | `sent` in 0,2 s; solo nel transcript della destinazione |
| Circa 3900 caratteri | `sent`, un solo messaggio |
| Messaggio mentre lavora | `sent`, entra nella risposta in corso |
| `/context` | `fallback` con il motivo, non scritto |
| Destinazione chiusa | `fallback`, in nessun transcript |
| Sessione dell'app desktop di Claude (Code) | `sent`, il messaggio compare nella conversazione. La sessione è stata annunciata al daemon di prova con un `SessionStart` scritto a mano: non aveva gli hook |

Non provato: la dettatura fino a una sessione, la modalità con richiesta di permesso, quella che li salta
(`bypass`, bloccata dal daemon), Windows 11, Linux.

#### Le sessioni già aperte compaiono senza hook

Prima Nidō conosceva una sessione solo quando un suo hook la annunciava: una già aperta e ferma mancava.
Ora il daemon legge ogni secondo l'elenco delle sessioni aperte di Claude Code
(`<config di Claude>/sessions/`, non documentato) e le mostra subito (`tracking: seen`). Provato con il
daemon vero e l'app, stesso giorno:

| Scenario | Esito |
|---|---|
| Daemon appena avviato, nessun evento | compaiono tutte le sessioni aperte, terminale e app desktop |
| Sessione senza nessun hook (`--setting-sources user`), mai usata | compare; `sent`; poi arrivano i token |
| Primo evento di una sessione con gli hook | passa a `hooks` |
| Sessione senza hook chiusa | sparisce; un invio successivo è un errore e non arriva a nessuno |
| Pulsante «Invia alla sessione» nella finestra, due sessioni nella stessa cartella | «Inviato a proj-alfa»; un messaggio solo, solo in quella scelta |

**Cosa non si sa di una sessione senza hook:** approvazioni, domande e subagenti. Per quelli servono gli
hook installati.

### Linux, nel container

#### Claude Code reale su Linux

Prova del 18 dicembre in un container Linux, con Claude Code e il daemon vero
(`agentctl serve` su una cartella dati isolata). Gli hook non sono globali: sono
passati con `claude --settings`, e per la conversazione in corso in
`.claude/settings.local.json`, ricaricato a caldo da Claude Code. La UI è la pagina
servita da Vite e collegata al socket tramite un ponte TCP, vista in Chromium.
**Non è la finestra Tauri**: qui manca `webkit2gtk-4.1`.

Provato con sessioni vere:

- una sessione `claude -p` viene rilevata e compare con il suo nome;
- la conversazione in corso compare, in lavorazione, con lo strumento in uso;
- un subagente `general-purpose` compare annidato sotto il padre, con durata e avatar;
- un permesso Bash viene segnalato. Senza una risposta scade dopo 45 s e il comando non parte;
- **approvare** dal client (`POST /desk/v1/permissions/{id}`) fa partire il comando una sola volta,
  **negare** lo blocca e Claude riporta il messaggio del rifiuto; una seconda decisione risponde `409`;
- completamento e fine sessione si vedono, con l'ultima risposta;
- con `endedKeepSeconds` a 20 s una sessione conclusa sparisce dal tree dopo 20 s. Il valore
  predefinito (600 s) non è stato atteso;
- un modello inesistente produce un vero `StopFailure`: il daemon emette `needs_you` con motivo
  `error` e dettaglio `model_not_found`;
- una sessione `--model haiku` mostra «n/d» al posto del costo;
- **dai pulsanti della UI** (Playwright in Chromium contro il daemon vero): «Approva» ha eseguito
  il comando una volta sola (`echo run >> file`, una riga), «Nega» l'ha bloccato, la card mostra
  «Approvato» o «Negato», e un secondo clic subito dopo non ha mandato una seconda decisione;
- **hook globali**: con gli hook scritti da `install-hooks` nel `settings.json` della cartella di
  configurazione (`CLAUDE_CONFIG_DIR`), una sessione `claude -p` compare senza `--settings`;
- **invio diretto** (`agentctl run claude`, due sessioni interattive in un pty, cartella già fidata):
  entrambe risultano con `send: true`; un messaggio confermato alla A risponde `sent`, la A risponde,
  la B resta ferma, e nel transcript della A c'è un solo messaggio utente con quel testo. Non provato
  dopo un cambio di finestra in primo piano: era senza schermo;
- **movimento ridotto**: con `prefers-reduced-motion` ogni avatar resta su un solo fotogramma nelle
  viste compatta, estesa e inspector (40×34 e 60×51 px); senza, si animano. Provato con `desk-mock`.

Provato solo con eventi sintetici, non con Claude vero:

- la card rossa «1 ti aspetta», con il titolo «Il turno non è riuscito» e il testo dell'errore:
  l'evento `StopFailure` è stato inviato all'hook su una sessione fittizia, perché la sessione
  vera si chiude subito.

Trovato e corretto:

- una sessione lanciata dalla shell di un'altra (per esempio `claude -p`) risultava «app», perché
  il processo `claude` sopra di lei veniva preso per l'app desktop. Su Linux l'app non esiste: il
  nome vale ora solo su macOS e Windows. Con test;
- il costo di `claude-haiku-5-5` era «≥ $0,00»: la tabella dei prezzi ha solo `haiku 4.5` e il
  prezzo di Haiku 5.5 non è noto. La UI mostra «n/d» quando il prezzo è ignoto e il totale è zero.
  Il prezzo non serve aggiungerlo: i costi sono destinati a sparire dalla UI, e con loro questa
  correzione. Nel frattempo si può impostare in `desk.prices` di `config.json`;
- il titolo dell'avviso di errore era in inglese («the turn failed»): ora lo scrive l'app.

Corretti dopo la prova (nello stesso branch):

- in modalità `external` senza `socketPath` l'app usava il socket del mock e mostrava sessioni
  inventate senza dirlo: ora usa quello dove ascolta `serve`. Con test Rust;
- `npm run test:linux` ora imposta da sé un locale UTF-8 e, se la finestra non compare, lo dice.

Deciso: uno strumento che fallisce (per esempio la lettura di un file che non esiste) **non** è un
errore da segnalare. L'avviso nasce solo da `StopFailure`. Scritto in `docs/desk-protocol.md` e
fissato da un test.

#### Sessione avviata ma muta (milestone 0.3, passo 1)

Contratto 1.3: `agentctl run` si annuncia al daemon (`POST /desk/v1/runs`) e il daemon lo elenca in
`Tree.pendingRuns` finché la sessione non manda il primo hook. L'app, dopo 8 s di silenzio, mostra una
scheda «Claude non ha ancora risposto» con la cartella, un «?» nella pillola e apre la pillola una volta
per qualche secondo. Non legge lo schermo di Claude: dice solo che la run esiste e tace.

Provato con **Claude Code vero** su Linux, il 18 dicembre, con `agentctl serve` vero e una cartella mai
vista da Claude (la domanda «Do you trust this folder?», con «No, exit» preselezionato, era sullo schermo):

- la run compare in `pendingRuns` dopo 0,5 s dall'avvio e ci resta per tutta la domanda (oltre 12 s);
- dopo la risposta la sessione compare dopo 20,8 s con `tracking: hooks` e `send: true`, e `pendingRuns`
  torna vuoto;
- chiusa la sessione, `pendingRuns` resta vuoto.

Provato anche: test Go con un `agentctl run` vero (programma `sleep`) e un daemon vero su socket unix
(compare e sparisce alla fine della run), rifiuto di id, cartella e programma non validi, ordine, due
annunci della stessa run, una run il cui socket non risponde, un daemon assente (l'annuncio non rallenta
mai l'avvio). Interfaccia in Chromium con `agentctl desk-mock --silent-run`: scheda, «?» nella pillola,
movimento ridotto. 96 prove frontend, `svelte-check` senza errori.

Non verificato: la scheda nella finestra Tauri nativa; macOS e Windows 11 (l'annuncio usa il socket unix,
che Windows 10 1803+ ha, ma non è stato provato); Codex; il valore di 8 s su un computer lento (è una
scelta, non una misura); una sessione che non passa da `agentctl run` (un terminale avviato a mano o
l'app desktop di Claude non si annunciano).

#### Strumenti trovati e capacità prima della sessione (milestone 0.3, passo 3)

Contratto 1.4: `server.agents` dice se il daemon trova `claude` e `codex` sul computer. In Impostazioni, righe
«Claude Code» e «Codex», l'app mostra per ciascuno cosa può fare **prima** che esista una sessione: trovato, stato, lettura,
primo piano, copia, invio diretto. Il daemon guarda solo se il file c'è (nel `PATH` e in poche cartelle solite),
non lancia lo strumento.

Regole scritte nel codice (`agentCapabilities`, con prove):

- uno strumento non trovato dice «non trovato», mai «non installato», e blocca tutto tranne la copia;
- **per Codex non c'è mai un «sì»**: nessun Codex vero è stato provato, quindi ciò che sarebbe un sì è «da verificare»;
- stato e lettura dipendono dagli hook (se mancano, «da verificare» con lo stato degli hook);
- l'invio diretto, per Claude, è «in parte»: solo per le sessioni avviate da Nidō o con `agentctl run`.

Provato: con `agentctl serve` vero su Linux il daemon dice `claude` trovato e `codex` non trovato, come è davvero
(`codex` non c'è in questo container); con `PATH=/usr/bin:/bin` anche `claude` risulta non trovato (il limite
scritto nel contratto: un daemon avviato da un'app può avere un `PATH` più corto); con `claude` in `~/.local/bin`
e lo stesso `PATH` corto risulta trovato. Prove Go (ordine, risposta tenuta 10 s, `PATH`, cartelle solite, una
cartella non è lo strumento), prove frontend (102), interfaccia in Chromium con `agentctl desk-mock --no-codex`.

Dopo la review di Codex: l'elenco di cartelle è condiviso con `agentctl run` (uno strumento «trovato» in
`~/.local/bin` si avvia anche con un `PATH` corto, con prova) e il daemon riguarda l'elenco ogni 10 s, mandando
l'albero di nuovo se cambia (provato con un `agentctl serve` vero e un client SSE aperto: `claude` da non trovato a
trovato dopo che il file è comparso).

Non verificato: la finestra Tauri nativa; macOS e Windows (cartelle solite e `.cmd`/`.exe` non provati là);
qualunque comportamento di un Codex vero; la versione dello strumento (non la leggiamo).

Non verificato: finestra Tauri nativa, Wayland, più monitor, Windows 11, Codex, l'app desktop di
Claude e una sessione già aperta prima degli hook (oggi non rilevata: `tracking: seen` non c'è
ancora). Nella conversazione in corso l'hook `PermissionRequest` era escluso.
In `go test ./...` falliscono tre prove, già prima della correzione: `TestCompletionFromEachScript`
(manca `zsh`), `TestLiveSessionsFindsAHandStartedClaude` e `TestWatchedHandStartedSession`
(sintassi BSD di `script`).

#### Primo avvio guidato (milestone 0.3, passo 4)

Una scheda in cima alla lista (vista estesa; dentro l'app, al primo avvio la pillola si apre una volta sola per
mostrarla). Chiusa la scheda, o quando un nuovo stato del daemon dice che non serve più, l'app torna alla
pillola, solo se la vista estesa l'aveva aperta lei e nessuno nel frattempo ha cambiato vista; se nella vista sono
aperti un pannello, una sessione o una bozza aspetta che si chiudano. Tra un passo e l'altro della scheda resta
aperta. Il ritorno alla pillola è provato con vitest su un trasporto finto, non nella finestra nativa. `firstRunStep` (in `derive.ts`) decide cosa chiedere, solo da ciò che dicono il daemon e le
impostazioni:

| Caso | Cosa dice la scheda | Azioni |
|---|---|---|
| l'app usa il daemon finto (è così che parte) | «Stai guardando una demo»: le sessioni sono inventate | «Usa i miei agenti» (salva `daemonMode: serve`, le impostazioni riavviano il daemon), «Resta nella demo» |
| daemon vero, nessuno strumento trovato | «Non trovo Claude Code né Codex» (non vuol dire non installato) | «Guarda la demo», «Non ora» |
| daemon vero, strumento trovato, hook globali mancanti (`missing`, `partial`, `outdated`) | «Collega Nidō ai tuoi agenti» | «Mostra cosa cambia» (`POST /hooks/v1/install` con `dryRun`), poi «Installa gli hook di …» (senza `dryRun`), «Non ora» |

Il consenso è in due passi: il pulsante di installazione compare solo dopo l'anteprima e solo se c'è qualcosa da
cambiare. Il daemon scrive il file con una copia di prima; l'app mostra il percorso della copia. Le righe del
diff stanno in «Vedi le righe» e **il token degli hook è nascosto** (`maskHookToken`): il diff del daemon
contiene il token vero. `untrusted` di Codex non si chiede (la fiducia si dà in Codex); uno strumento che ha già
una sessione con `tracking: hooks` non si chiede (gli hook funzionano, magari da un progetto). «Non ora» chiude
la scheda per sempre (`localStorage`, `nido.firstRun.done`). Dopo l'installazione il risultato resta sulla scheda
finché non si chiude; le sessioni già aperte non usano gli hook finché non si riaprono.

Provato:
- daemon vero (`agentctl serve`, Linux) con `CLAUDE_CONFIG_DIR` temporanea che aveva già un tema e un hook
  `Stop` dell'utente: l'anteprima non scrive; l'installazione scrive, fa la copia `.bak`, conserva tema e hook
  dell'utente, stato `installed`; la seconda volta `changed: false`;
- `cargo test --test mock_daemon` (client Rust → `install_hooks`, anteprima, installazione, tool sconosciuto
  → 400) e `cargo check` del core Tauri;
- interfaccia in Chromium con `agentctl desk-mock --no-hooks` (il finto daemon non mostra sessioni finché gli hook
  non sono «installati», come il vero; scrive niente) e prove vitest (`firstRunStep`, store, token nascosto).

Non verificato: la finestra Tauri nativa (comando `install_hooks`, apertura della vista estesa, salvataggio di
`serve` dal pulsante); il passaggio dalla demo al daemon vero dentro l'app; macchina pulita (passo 5); macOS e
Windows 11; Codex (hook e fiducia); il microfono (solo una riga che dice che è facoltativo). Dal browser
(`npm run dev`) con un daemon vero `/hooks/v1` è solo sul socket unix, non sul loopback: l'installazione non funziona da lì
(non provato quale errore dia); si prova con `desk-mock`.

#### Pulsante + (milestone 0.3, passo 2)

Nella vista estesa, «+» (accanto a ⚙) apre il pannello «Nuova sessione»: strumento (Claude Code o Codex), cartella
(le cartelle recenti dall'albero, più un campo per il percorso completo) e «Apri un terminale». Il core Tauri
(`open_session`) lancia `agentctl open-terminal --cwd CARTELLA -- claude|codex` (il comando della PR 23: nessuna
shell, cartella e programma sono argomenti). **Riuscire vuol dire che il sistema ha avuto la richiesta di aprire la
finestra**, non che lo strumento sia partito: la sessione compare nell'albero al primo hook, e la prima volta in una
cartella nuova Claude può prima chiedere tema e fiducia (la scheda «non ha ancora risposto» del passo 1 lo dice).

Regole nel codice (`newSessionBlock`, `newSessionAgents`, con prove):
- nella demo e nel browser il pannello si apre ma non fa niente, e dice perché (il core lo rifiuta comunque: 409);
- uno strumento che il daemon non ha trovato è spento con «non trovato»; Codex è acceso ma segnato «da verificare»;
- la cartella deve essere un percorso assoluto di una cartella esistente (controllo del core); nessun selettore
  nativo di cartelle: serve un plugin in più che qui non c'è.

Provato, **su Linux, con Claude Code vero** (`agentctl serve` vero, Xvfb con xterm come terminale, cartella già fidata
per non dover premere tasti): gli hook installati con l'endpoint del passo 4 (`outdated` → `installed`);
`agentctl open-terminal --cwd … -- claude` esce con 0; la sessione compare dopo 1,0 s con `tracking: hooks` e
`send: true`, `pendingRuns` vuoto; un invio diretto (`{"text": …, "submit": true}`) risponde `sent` e Claude risponde
«ok». `cargo check` del core; prove vitest del pannello; interfaccia in Chromium (pannello bloccato nel browser).

Non verificato: il pulsante dentro la finestra Tauri nativa (comando `open_session` e sidecar `agentctl` inclusi);
la cartella non fidata (domanda su tema e fiducia) aperta da qui; macOS (Terminal.app) e Windows 11 (Windows
Terminal / console: il comando c'è dalla PR 23, mai provato lì); **«il messaggio arriva solo alla sessione scelta,
con due candidate»**: provato con una sola sessione, non con due; Codex vero; un percorso con spazi o caratteri
insoliti dal pannello; `agentctl run` dentro la nuova finestra presume il socket solito del daemon: con un socket
personalizzato nelle impostazioni la sessione non si annuncia.

#### Scegliere l'opzione di una domanda da Nidō (milestone 0.4, passo 6, invio diretto)

Dopo la prova con Claude vero (sotto), l'ispettore può anche **premere** l'opzione di una domanda, ma solo per una
sessione avviata con `agentctl run` (`capabilities.choose`, contratto 1.6). «Scegli» non invia niente: chiede
una conferma («Premere l'opzione 2 («Beta») nella sessione X? Non si può annullare.») e solo «Sì, premi 2» manda
`POST /desk/v1/nodes/{id}/choice` con **la domanda e le opzioni come la persona le ha viste** e il numero. Il daemon scrive **un solo
tasto**, la cifra, senza Invio e senza incolla, e rifiuta (`not_sent`) ogni dubbio: la domanda o le sue opzioni sono cambiate (anche solo di ordine), l'opzione non
è nell'elenco, c'è un'approvazione di uno strumento aperta o un altro nodo che aspetta (la stessa cifra approverebbe
uno strumento), la sessione non è nostra o ha due terminali, la domanda non è «una domanda, una risposta» (un
modulo con più domande o una domanda a scelta multipla: lì la cifra sposta la scheda o spunta una casella, e il
tasto da solo non risponderebbe: `choose` resta `false` e non c'è il pulsante). Non c'è nessun invio alla finestra in primo piano né
nessun secondo tentativo: se qualcosa non torna la domanda resta, e si risponde nello strumento. «Inviato» non dice
che la domanda sia risolta: sparisce quando lo strumento la riporta.

Provato **con Claude Code vero su Linux**, `agentctl run` dentro tmux (prova di tasto: Claude Code 2.1.352):
- il tasto da solo, senza Invio, sceglie e conferma l'opzione: «2» → Beta, «1» → Alpha, e il modello risponde con
  l'etichetta scelta (due volte, in due prove);
- **due sessioni insieme, ognuna con la sua domanda** (via API del daemon, versione 1.6, `choose: true` per tutte e due):
  una domanda sbagliata → `not_sent`; opzione 4 di 3 → `not_sent`; opzione 0 → 400; dopo i rifiuti entrambe aspettano
  ancora; «2» alla B → `sent`: B risponde «Beta», **A aspetta ancora con il suo dialogo a schermo**; una seconda
  pressione su B (niente aperto) → `not_sent`; «1» alla A → `sent`, A risponde «Alpha»;
- vitest (store e regole), prove Go delle regole di rifiuto (`choice_test.go`) e del tasto (`run`), con la correzione
  provata togliendo ogni regola.

Non verificato: domande con **più parti** o a **scelta multipla** (si leggono e si copiano, non si premono: la
regola è provata con una sessione finta, non con Claude vero); domande con **più di 9 opzioni** (il pulsante c'è solo fino a 9: un tasto solo); l'opzione «Type something else» del
dialogo (non è nell'elenco e non si preme); una pressione mentre la persona digita nel terminale (la cifra finirebbe
nel testo: il daemon non vede cosa c'è sullo schermo, vede solo che la domanda è ancora aperta nell'albero); la corsa
tra la risposta nello strumento e il clic su «Sì»; altre versioni di Claude Code (il tasto dipende da come disegna il
dialogo); Codex; macOS e Windows; la finestra Tauri nativa; il comando `choose_option` dall'app vera.

#### Domande (milestone 0.4, passo 6, parte di lettura)

Quando una sessione fa una domanda con delle opzioni (`AskUserQuestion` di Claude Code), l'ispettore (clic sul nodo
che ti aspetta) la mostra leggibile: la domanda, poi le opzioni **numerate come nel dialogo dello strumento**
(`questionView`, con prove), ognuna con il suo «Copia», più «Copia domanda e opzioni». **Nidō non invia la scelta**:
si risponde nello strumento, premendo il numero (D-B). Per una domanda con più parti o con risposta libera il daemon
manda `kind: input` senza opzioni: l'ispettore lo dice e rimanda allo strumento.

Niente cambia nel contratto: `attention.title` è la domanda, `attention.detail` ha un'opzione per riga come
«etichetta — descrizione» (tagliato a 2000 caratteri: se finisce con «…» l'app avvisa che l'ultima può mancare).
Il titolo arriva dal daemon con la prima lettera minuscola. Dopo la review di Codex il daemon rende ogni opzione **una riga sola**:
un a capo dentro un'etichetta o una descrizione diventa uno spazio e un'opzione senza testo diventa «(no text)», così i numeri
mostrati sono quelli del dialogo dello strumento (prova `TestQuestionOptionsStayOneLineEach`, che falla senza la correzione).

Provato **con Claude Code vero su Linux** (`agentctl serve` vero, Xvfb con xterm, `agentctl open-terminal`): chiesto
via invio diretto di fare una domanda con due opzioni, dopo 3 s il nodo è `needs_attention` con `kind: question`,
titolo «which test style do you prefer?», `detail` «Table-driven — one table, many cases» e «One test per case — Each
case gets its own separate test», `context` «question · 1 of 1»; l'evento `needs_you` con `reason: question` è nella
storia. Vitest sulle regole; interfaccia in Chromium con il daemon finto.

Non verificato: **l'invio diretto della scelta** (D-B: serve prima una prova che dica quale tasto arriva dove, e il
codice non c'è); la domanda con più parti con Claude vero (il daemon la manda come `input` per costruzione, non
l'ho vista); domande di Codex; la finestra Tauri nativa; il tasto «Copia» negli appunti veri (macOS, Windows).

#### Riepilogo «Cosa è successo mentre ero via?» (milestone 0.4, passo 4)

In cima al pannello «Oggi» c'è il riepilogo. È composto **da regole** (D-C: nessun modello, niente esce dal
computer) dagli eventi che il daemon ricorda (`summarize`, con prove) e nomina solo ciò che gli eventi contengono:
lavori finiti per progetto, permessi e domande chiesti, fermate per errore, permessi chiusi (approvati, negati,
scaduti, risolti nello strumento), sotto-agenti finiti, sessioni chiuse. Senza eventi dice che non è successo niente.
**Chi ti aspetta ancora** si legge dall'albero di adesso, non dagli eventi: una domanda vecchia può avere già risposta.
Non c'è nessun costo: il costo di «lavoro finito» è quello di tutta la sessione fino a lì, e sommarli lo conterebbe
due volte.

Il periodo si sceglie: «da quando ero via», «ultima ora» o «da quando il daemon è acceso». «Via» vuol dire la finestra
di Nidō senza il focus (o nascosta) per almeno un minuto; il riepilogo parte da lì. Il limite: la pillola sta sempre
in vista, quindi «via» dice «non hai usato Nidō», non «non hai guardato». Per questo il periodo si può cambiare. Il
riepilogo chiede al daemon i suoi eventi per conto suo (fino a 500), senza i filtri del pannello; se l'anello si è
riempito dice che i più vecchi mancano.

**Si legge solo se lo chiedi** (D-D: la voce solo a richiesta). Il pulsante «Leggi il riepilogo» manda al motore vocale
(`voice_read_text`, un comando nuovo del core) le stesse righe che vedi, una frase ciascuna, più l'avviso «eventi più
vecchi scartati» quando c'è. Nessuna lettura parte da sola. È una frase sul progetto, non un annuncio di stato né la
risposta di un agente: l'avatar non si anima, «Zitto» la ferma (lo stesso stop del resto). Con la voce spenta o il
motore non pronto il pulsante è disattivato e dice perché. Come ogni risposta parlata, in modo silenzioso non si sente.
Il testo è al massimo 4000 caratteri; vuoto o più lungo → errore 400.

Provato: vitest (regole, conteggi, nome dei progetti, chi aspetta dall'albero, nessun costo, finestra «via» da un
minuto, richiesta con `since` e limite 500 senza toccare la lista del pannello); interfaccia in Chromium con il daemon
finto (periodi «ultima ora» e «da quando il daemon è acceso»). Non verificato: la finestra Tauri nativa (i
segnali di focus e di visibilità del webview); il periodo «da quando ero via» con una persona che sta davvero
lontana; eventi di sessioni vere; la lettura ad alta voce con un motore vero (Piper) e le cuffie: provata solo con la voce finta (vitest, Chromium con il pulsante disattivato perché senza motori) e con `cargo test` (il comando manda la frase al motore finto, rifiuta testo vuoto o troppo lungo, non fa niente senza voce pronta).

#### Totale della spesa (milestone 0.4, passo 5): tolto il 18 dicembre 2026

> **Non più nella UI.** Per decisione del responsabile (18 dicembre 2026) l'app non mostra più nessuna cifra in dollari:
> molti utenti hanno un abbonamento e non pagano a consumo, quindi la stima è fuorviante. `SpendLine`, il costo per nodo
> e i relativi helper sono stati rimossi; il daemon continua a mandare `costUsd` e `costExact` nel contratto. Il testo
> qui sotto è la storia di quello che c'era e delle prove di allora, non il comportamento attuale.

In cima alla lista (vista estesa) una riga dice la **spesa stimata delle sessioni in elenco**: la somma dei costi delle
sessioni (che già comprendono i subagenti). È una stima dai token e dal prezzo del modello, non una fattura. La riga
non nasconde cosa manca (`costTotals`, con prove):
- «≥ $X» quando almeno una sessione ha un modello senza prezzo noto (`costExact: false` in un suo nodo): la cifra è un minimo;
- «N con prezzo del modello non noto» per le sessioni con una cifra parziale;
- «N senza dati» per quelle senza prezzo e senza niente contato: valgono zero nella somma ma non si leggono come
  «$0»; se sono tutte così, il totale è «n/d».

Il totale riguarda le sessioni nell'albero ora (anche quelle chiuse da poco), non «oggi»: l'albero non conserva le sessioni
oltre pochi minuti dalla chiusura e niente va su disco (D-A). Per questo la riga dice «in elenco».

Provato: vitest (somma, parziale, senza dati, numero non valido), interfaccia in Chromium con il daemon finto
(«≥ $1,02 · 1 con prezzo del modello non noto»). Non verificato: la finestra Tauri nativa; costi di sessioni vere con
un modello senza prezzo (nel daemon vero `costExact` resta `true` finché il modello è noto: l'unico caso a `false` che
abbiamo visto è nel mock); una somma con valute o prezzi diversi dal listino del daemon.

#### Pannello «Oggi» (milestone 0.4, passo 3)

Nella vista estesa, «◷» (accanto a «+») apre «Oggi»: gli eventi che il daemon ha in memoria, dal più recente, con
filtro per tipo e per sessione e ricerca di testo. Dal 22 dicembre 2026 si apre sul riepilogo e sugli ultimi 8
eventi principali; l'elenco completo con i filtri è dietro «Tutti, con ricerca». Il core Tauri (`desk_history`) chiama `GET /desk/v1/history`
(contratto 1.5) e il daemon fa il filtro: il pannello non tiene una copia sua. Si aggiorna quando arriva un
evento nuovo.

Dice sempre da dove parte: «dal HH:MM, da quando il daemon è acceso, niente è salvato su disco» (decisione D-A), e se
l'anello si è riempito (`complete: false`) dice che i più vecchi sono stati scartati. Mostra solo ciò che c'è negli
eventi (titolo, dettaglio, cartella): niente è aggiunto o dedotto. Un daemon senza l'endpoint (404/405) dà un
messaggio a parte.

Provato: prove vitest dei calcoli (`historyRows`, `historyNote`, `historySessionOptions`) e dello store (solo l'ultima
risposta chiesta vale, daemon vecchio); `cargo test` del client (costruzione dell'URL, caratteri speciali);
`cargo check` del core; interfaccia in Chromium con il daemon finto (64 eventi; filtro per tipo: 12 di 12).

Non verificato: il pannello nella finestra Tauri nativa (comando `desk_history` incluso); con un daemon vero e
sessioni vere (solo con il finto); l'ordine con più sessioni vere; il tetto di 500 eventi su una giornata di lavoro;
la ricerca dopo un riavvio del daemon (la lista riparte da zero, com'è deciso).

#### Finestra Tauri nativa su Linux (Ubuntu 24.04)

Prova del 18 dicembre nello stesso container, dopo aver installato le dipendenze con `apt`
(`libwebkit2gtk-4.1-dev` 2.52, `libgtk-3-dev`, `libayatana-appindicator3-dev`, `librsvg2-dev`,
`libxdo-dev`, `xvfb`, `xfwm4`, `xdotool`, `wmctrl`, `x11-utils`, `xmessage`). Compilata con
`npm run build:linux` (debug, `.deb` incluso).

- `npm run test:linux` **passa**: focus, ricentraggio, apertura, trascinamento, Esc, clic esterno e
  schermo intero su XFCE (xfwm4) sotto Xvfb. Serve un locale UTF-8 (`LANG=C.UTF-8`): con il locale
  predefinito del container `xdotool` non trova il titolo «Nidō» e il test scade.
- L'app nativa collegata al daemon vero (`daemonMode: external` e `socketPath` nelle impostazioni,
  in `dev.nido.desktop/settings.json`) mostra la conversazione in corso e una sessione con
  errore. Senza `socketPath`, in modalità `external` l'app usa il socket dove ascolta `serve` (come dice
  `agentctl desk-socket`): prima usava quello del mock e mostrava sessioni inventate senza dirlo.
- **Wayland** (Weston 13 headless, `GDK_BACKEND=wayland`): l'app parte e mostra le due sessioni, ma la
  pillola non è al centro in alto: la posiziona il compositore (nella prova, sotto la barra, a
  destra). Sempre in primo piano e centratura non sono verificabili su Wayland con questa
  impostazione. Con `arboard` gli appunti ripiegano sul protocollo X11.
- **Più monitor**: non provato. Xvfb non offre monitor virtuali via RandR, e due schermi X uniti con
  Xinerama non sono due monitor per GTK. Serve un server con più uscite (per esempio Xorg con il
  driver dummy) o una macchina reale.
- **Non provato**: installazione del `.deb` su una macchina pulita, schermo reale, GPU.

#### Verso la 0.2 · Debian 13 amd64 · Tauri e XFCE su X11

Build di debug locale basata su `7560a9b` con le modifiche Linux, versione interna
`0.1.0`. Debian accetta `nido` come identificatore del pacchetto. Il menu e la finestra
mostrano Nidō. Verificati nome e checksum del pacchetto, eseguiti i binari estratti
senza installazione di sistema. Nel cloud GTK e WebKitGTK sono stati estratti in una
directory privata adattando il percorso dei processi WebKit. Il test usa Xvfb a
1280×800, Xfwm4 e compositing WebKit disattivato solo nel test.

- Il core avvia il proprio `agentctl desk-mock` e la richiesta sul socket restituisce
  le sessioni simulate. Il test grafico usa un secondo avvio con mock esterno rallentato.
- Con una finestra di sfondo attiva, la pillola si centra senza prendere il focus.
  Il clic sulla freccia apre il pannello a 420×540. Sblocco e trascinamento spostano
  il centro di 140 pixel verso destra e la finestra di 120 pixel verso il basso.
  Xfwm4 può ignorare la riduzione durante il trascinamento. Il trasporto Linux
  ricontrolla le dimensioni dopo lo spostamento. Con la correzione dello scatto,
  il contenitore GTK torna a 420×52 e la zona cliccabile a 178×52 nel mock lento.
- Su X11 il ridimensionamento e il riposizionamento separati spostavano gli avatar
  per alcuni fotogrammi. La finestra mantiene la larghezza del pannello e GTK
  ritaglia la parte visibile e cliccabile. In tre cicli con Esc, su 720 campioni
  per build, il centro dei pixel arancioni del gufo passava da circa 596 a 473
  o 717 pixel. Dopo la correzione resta tra 594 e 599. Il test X11 controlla
  che durante la chiusura il bordo sinistro resti fermo e che ai due lati della
  pillola il puntatore raggiunga la finestra sottostante. Una prova di ricentraggio
  sotto carico è fallita. Due ripetizioni consecutive del test finale sono riuscite.
- Riapertura, blocco al centro, Esc e primo clic sulla finestra sottostante riusciti.
  Con la finestra di sfondo a schermo intero la pillola rimane visibile sotto il
  puntatore e il focus rimane alla finestra di sfondo.
- `go vet ./...` e `go test ./...` superati senza adattamenti esterni. Su Linux il
  rilevamento della cartella usa procfs. Le prove con un processo simulato usano
  la sintassi di util-linux e le prove dei permessi impostano il modo iniziale.
  Superati anche 90 test Vitest, il controllo Svelte e 45 test Rust del workspace Tauri.
- Restano da verificare installazione su un sistema pulito, più monitor, Wayland,
  voce e sessioni vere. Per ripetere la prova sul binario estratto, passare a
  `npm run test:linux --` il percorso assoluto di `usr/bin/nido`.

#### Verso la 0.2 · `7560a9b` · Chrome e mock HTTP

- `npm run check` senza errori o avvisi, `npm test` con 90 test superati e
  `npm run build` riuscita. Compilato `agentctl` dallo stesso commit.
- Con `agentctl desk-mock --speed 0.1 --addr 127.0.0.1:7352` su socket dedicato e
  `DESK_HTTP=http://127.0.0.1:7352 npm run dev -- --port 1431`, aprire
  `http://127.0.0.1:1431/?view=pill`. Con «Mostra sessioni» attivo, Invio apre
  ed Esc riduce. Il focus resta sul pulsante. Anche apertura con clic e «Riduci»
  funzionano. Il primo tentativo di togliere la spunta a «Fissa in alto al centro»
  subito dopo l’apertura non ha cambiato lo stato. A pannello aperto i clic successivi
  hanno tolto e ripristinato la spunta. Ripetere su Mac durante e dopo l’animazione.
- Go 1.26.12, `go vet ./...` riuscito. In `go test ./...` quattro test falliti.
  Con `umask 0022` al posto di `0077` passano `TestDeckStatusLineAddAndRemove`
  e `TestInstallClaude`. Per `TestLiveSessionsFindsAHandStartedClaude` e
  `TestWatchedHandStartedSession` è stato necessario tradurre la chiamata BSD a
  `script` in `script -q -c` e sostituire `/usr/sbin/lsof` con `/usr/bin/lsof`
  tramite `go test -overlay`. Con questi adattamenti temporanei passano i pacchetti
  claude e daemon. I test simulano il processo Claude con sleep.
- Mancano Claude Code e la directory locale delle sessioni di Codex in questo ambiente.
  Restano da verificare su Tauri il focus tra app, il primo clic esterno dopo la riduzione,
  il trascinamento tra monitor, il ricentraggio e il passaggio tra Spaces a schermo intero.

#### Prove precedenti

- `npm run build`, `npm run check` (svelte-check, 0 errori), `npm test` (vitest: ordinamento, timer,
  costo, capacità, pose, copie della pixel art).
- `cargo test --workspace` e `cargo clippy --workspace --all-targets` in `src-tauri/`, compreso
  `AGENTCTL=… cargo test --test mock_daemon` contro `agentctl desk-mock` vero (socket e HTTP:
  tree, focus-target, text, 404, permesso approvato e poi `409`).
- `cargo check --target x86_64-pc-windows-msvc` della crate `desk-client` (il codice del socket
  unix per Windows compila).
- `node scripts/build-sidecar.mjs --all`: agentctl compilato per tutte e sei le triple.
- L'app Tauri vera sotto Xvfb: sidecar avviato, collegamento sul socket, clic su "Approva" (il
  permesso si chiude nel mock), vista compatta con finestra ridimensionata, riavvio del sidecar dopo
  un `kill -9` e riconnessione automatica, adozione di un mock già attivo.
- Screenshot con Playwright della UI servita da Vite e collegata al mock in HTTP
  (`npm run screenshots`), in `docs/screenshots/`.

### Windows 11 in macchina virtuale

Il 19 dicembre, Windows 11 (10.0.26300) x86_64 in UTM, sorgenti di `main` `77534bd`, senza le
funzioni voce. `npm ci`, `npm run sidecar` e `tauri build --debug --no-bundle` finiscono senza
errori. L'app si apre; con «Usa i miei agenti» avvia `agentctl serve` e si collega sul socket unix
(«Collegato»). Claude Code non era installato: la scheda di primo avvio dice che non lo trova.
Al primo avvio il firewall di Windows ha chiesto il permesso per `agentctl`, per il listener di
rete `:7352`.

Con `--network-opt-in` (stesso Windows, solo il daemon, cartelle dati di prova): senza
`deviceAddr` ascolta solo su `127.0.0.1`; con `deviceAddr` in `config.json` apre quella porta;
senza l'opzione prova ad aprire `:7352` su tutte le interfacce. L'app intera con l'opzione non è
stata ricompilata là.

### Windows 11 in macchina virtuale: prove con Claude Code e RSCode (19 dicembre 2026)

**È una macchina virtuale, non il PC di lavoro**, e l'editor è **RSCode, non VS Code**: un esito qui non prova che in VS
Code vada allo stesso modo. Sono le prove di [docs/windows-prove.md](../docs/windows-prove.md), con cartelle e messaggi
sintetici.

| Cosa | Versione |
| --- | --- |
| Windows | 11 Home 10.0.26300, x86_64, in UTM; 1920 × 1200, scala 125% |
| Nidō | `main` `b8b6508`, build di debug senza voce |
| Claude Code (riga di comando) | 2.1.353 |
| Plugin Claude Code | 2.1.353, da Open VSX |
| Editor | RSCode 1.151.0.4 |
| Terminale | Windows Terminal 1.25.3521.0 con PowerShell 5.1 |

La tastiera e parte dei movimenti del puntatore erano simulati da uno script nella macchina virtuale. I due «Approva» li
ha premuti il manutentore.

| # | Esito | Note |
| --- | --- | --- |
| 1 | ok | `npm ci`, sidecar e build finiscono senza errori (circa 7 minuti). |
| 2 | ok | La pillola sta sopra le altre finestre. |
| 3 | ok | «Usa i miei agenti» porta a «Collegato»; Claude Code viene trovato. |
| 4 | ok | Anteprima, copia di riserva, hook scritti. |
| 5 | ok | Il + apre Windows Terminal e la sessione compare. |
| 6 | ok | Con l'altro terminale davanti il messaggio arriva una volta ad `alfa`, nessuna a `beta`. |
| 7 | ok | Chiusa la sessione, la bozza resta, nessuno la riceve e Nidō chiede di scegliere di nuovo. |
| 8 | ok | Solo copia, come previsto; Nidō mostra il comando per riaprire la sessione con l'invio. |
| 9 | ok, con riserva | Il messaggio arriva una volta alla `beta` scelta, con due `beta` aperte. Il profilo si è caricato solo perché il terminale di prova ereditava un criterio permissivo: con quello predefinito (`Restricted`) PowerShell risponde «L'esecuzione di script è disabilitata nel sistema in uso». |
| 10 | non provata | App desktop di Claude non installata. |
| 11 | ok | «Approva» crea il file, «Nega» lo blocca. Una richiesta scaduta in Nidō resta aperta nel terminale. |
| 12 | ok | Scelta la seconda opzione, con un altro terminale davanti: arriva quella. |
| 13 | ok | I conteggi del riepilogo corrispondono alle prove fatte. |
| 14–15 | non provate | Build senza voce. |
| 16 | ok in parte | Nomi giusti su quattro animaletti; al 150% niente è tagliato. Dopo il cambio di scala la pillola chiusa resta circa 50 pixel a destra del centro finché non la si apre. Secondo monitor non provato. |
| 17 | ok, con riserva | Claude lavora, nel terminale e nel plugin, ma a ogni evento mostra un errore dell'hook (`connect ECONNREFUSED 127.0.0.1:7350`). «Esci» dal tray ferma anche il daemon. |
| 18 | in parte | Vedi sotto. |

**Prova 18, plugin in RSCode.**

- **Compare** al primo messaggio, con stato e risposta. `surface` è `unknown`: il plugin si presenta come `claude-vscode`,
  che `surfaceOfEntrypoint` non conosce. Nidō scrive «Claude, ?».
- **Permessi**: approvati e negati da Nidō, e il plugin rispetta la scelta.
- **Invio**: non c'è (`send=false`, `sendBlock="not_run"`), solo copia. Il plugin avvia Claude da sé, senza `agentctl run`,
  e la casella su Windows non è implementata. Il consiglio mostrato parla di «quel terminale», che qui non esiste.
- **Porta in primo piano**: con una finestra di RSCode funziona (due volte su due). Con due finestre, `alfa` e `beta`, ha
  aperto `beta` per la sessione di `alfa`.

Dal rapporto di `desk-diagnose` (non allegato): `surface=unknown tracking=hooks`, catena
`claude.exe < bun.exe < rscode.exe`, senza proprietario della finestra perché `windowOwner` non conosce `rscode`.

**Difetti trovati il 19 dicembre.** L'1, il 2, il 3, il 5 e il 6 sono stati corretti il 20 dicembre ([riprova](#windows-11-in-macchina-virtuale-riprova-con-le-correzioni-20-dicembre-2026)); anche il 4, [più tardi lo stesso giorno](#windows-11-il-rettangolo-bianco-dietro-la-pillola-20-dicembre-2026).

1. «Porta in primo piano» sceglie la prima finestra del processo (`focus/win32.rs`). Windows Terminal e RSCode ne
   tengono più d'una nello stesso processo, quindi può aprirsi quella di un'altra sessione.
2. Se il daemon si riavvia, la lista resta vuota finché una sessione non manda un evento: la ricerca delle sessioni già
   aperte scarta tutto su Windows (`inbox/inbox_windows.go`, `usable` risponde sempre no).
3. L'anteprima di `agentctl uninstall-hooks claude` stampa in chiaro il token degli hook.
4. Quando Nidō perde il fuoco, dietro la pillola e il pannello può comparire un rettangolo bianco.
5. Due sessioni nella stessa cartella, senza titolo, si distinguono solo dalla durata.
6. ~~Il messaggio di rifiuto che Claude riceve dice «Nidō», non «Nidō».~~ Corretto: `DenyMessage` in `broker.go` dice «Nidō».

### Windows 11 in macchina virtuale: riprova con le correzioni (20 dicembre 2026)

Stessa macchina virtuale e stessi programmi, sempre **non il PC di lavoro** e **RSCode, non VS Code**. Build di debug
senza voce da una copia locale con unite le PR #79, #80, #81, #82, #83 e #85, poi entrate in `main` lo stesso giorno. Dopo
la prova nella #80 è cambiata solo una riga di un test.

| PR | Esito | Cosa si è visto |
| --- | --- | --- |
| #79 finestra giusta | ok | Compila su Windows. Con più finestre di Windows Terminal nello stesso processo viene avanti quella chiesta, `alfa` e poi `beta`; in RSCode viene avanti `alfa` con `beta` aperta. Se la scheda della sessione è nascosta, o due sessioni non hanno titolo, non sposta niente e lo scrive. |
| #80 plugin | ok | `surface=editor`, scritto «editor»; il testo dice che si può solo copiare. |
| #81 daemon riavviato | ok | Tornano le sessioni aperte, anche quella del plugin, come `seen` e senza invio. Chiusa `beta`, sparisce solo lei. Claude Code 2.1.353 scrive `sessions/<pid>.json` con `startedAt` anche su Windows. |
| #82 token | ok | L'anteprima di `uninstall-hooks` non contiene il token. |
| #83 criteri PowerShell | ok in parte | `agentctl run claude` parte con `Restricted`. Il + con `Restricted` non è stato provato. |
| #85 finiture | ok | Pillola centrata dal 125% al 150% e ritorno (scarto massimo mezzo pixel). Due `beta` senza titolo: «dalle 12:51» e «dalle 12:52». Il rifiuto dice «Nidō». |

Consegna riprovata: con due `beta` aperte e RSCode davanti, il messaggio arriva una volta a quella scelta e mai all'altra.
Un «Nega» dal plugin funziona anche dopo il riavvio del daemon. Non riprovati: «Approva», il rettangolo bianco e gli
errori degli hook con Nidō chiuso, corretti lo stesso giorno (sezioni più sotto). «Approva» con i nuovi hook non è ancora provato.

## Windows 11: la pillola si apre e si chiude senza spostarsi (19 dicembre 2026)

Aprendo e chiudendo, la finestra si ridimensionava tenendo fermo il bordo sinistro e solo dopo si
spostava: con la scala al 125% la pillola saltava di lato di 137 pixel per 4-20 ms (misurato con
`GetWindowRect`). WebView2 disegna inoltre in ritardo dopo un cambio di larghezza. Ora, come su Linux,
la finestra resta larga quanto il pannello aperto (420 punti) e Windows la ritaglia ai lati
(`SetWindowRgn`): aprendo e chiudendo cambia solo l'altezza. Il ritaglio si rifà se la finestra cambia
misura o scala.

Provato in una macchina virtuale Windows 11 (UTM), build di debug senza voce, scala 125%, con il daemon
vero senza sessioni e con la demo: bordo sinistro e larghezza fissi in ogni apertura e chiusura, centro
invariato, punti subito fuori dalla pillola assegnati alla finestra sotto, ritaglio ricentrato dopo un
ridimensionamento dall'esterno, finestra grande del primo avvio ancora larga 400. Il manutentore ha
poi provato la build nella stessa macchina virtuale e conferma che a occhio lo scatto è sparito.
**Non** provato: altre scale e cambio di scala o di monitor a app
aperta, pillola sbloccata trascinata vicino a un bordo, computer Windows fisico. Su Linux e macOS il
comportamento non cambia nel codice; non ricompilato su Linux.

## Nidō chiuso: niente più errori degli hook in Claude (20 dicembre 2026)

Con Nidō chiuso Claude mostrava a ogni evento un errore come `connect ECONNREFUSED 127.0.0.1:7350`. Per un hook `http` è
sempre così: la [documentazione](https://code.claude.com/docs/en/hooks) non ha un'opzione per tacerlo. Ora gli hook avviano
`agentctl hook claude`, che a daemon spento esce con 0 e non scrive niente. Claude lo avvia senza shell (`args`, da Claude Code
2.1.139; con una versione più vecchia l'installazione si ferma e lo dice).

**Chi ha già gli hook** li vede «da reinstallare» e la scheda di benvenuto torna una volta, anche se era stata chiusa, con
l'anteprima e la copia di riserva. In alternativa: `agentctl install-hooks claude`. I vecchi funzionano fino ad allora;
`uninstall-hooks` toglie entrambi i tipi. Le copie di riserva contengono ancora il vecchio token.

Provato su macOS 26 Intel con Claude Code 2.1.353 vero (`claude -p`, impostazioni temporanee, daemon isolato):

| Caso | Hook http | Hook a comando |
| --- | --- | --- |
| Daemon spento, un turno con un comando | 4 eventi su 5 in errore | nessun errore |
| Daemon spento, permesso | — | nessun errore, Claude lo chiede da sé |
| «Nega» da Nidō | rispettato | rispettato |
| Attesa scaduta (5 s) | — | nessun errore, la richiesta resta in Claude |
| Risposta data altrove | in Nidō sparisce alla fine del turno | uguale |
| Daemon ucciso durante l'attesa | — | nessun errore, la richiesta resta in Claude |

«Approva» è provato solo nei test Go. Costo per evento sullo stesso Mac (mediana di 60): http 0,4 ms; a comando 20 ms a daemon
acceso e 26 ms spento; con una shell in mezzo 27 e 32 ms. Ogni strumento usato da Claude ne paga due.

Provato il 20 dicembre 2026 anche in Windows 11 **in macchina virtuale, non su un PC fisico**, con Claude Code 2.1.353, Windows
Terminal e il plugin in **RSCode, non VS Code** (build di debug senza voce, tastiera e puntatore simulati):

| Caso | Esito |
| --- | --- |
| Costo per evento | mediana 26–29 ms, 35–55 ms a `SessionStart`; uguale a daemon acceso, spento o con il socket rimasto da una chiusura forzata. Con Git Bash in mezzo sarebbero 85–102 ms |
| Passaggio dalla scheda | torna da sola; dopo l'installazione 0 hook `http`, 0 token, nessun doppione, copia di riserva, `hooks status` dice `installed` |
| Nidō chiuso, terminale | nessun errore in 5 eventi, nessuna finestra che lampeggia, il permesso lo chiede Claude |
| Nidō chiuso, plugin in RSCode | nessun errore, il permesso lo chiede il plugin |
| Nidō aperto, «Nega» | rispettato, Claude scrive che è stato negato da Nidō |
| Nidō aperto, attesa scaduta | la richiesta resta nel terminale, niente viene eseguito |
| Nidō aperto, domanda con opzioni | scelta la seconda, arriva quella |
| Nidō aperto, subagente | compare con stato, durata e token |
| `uninstall-hooks claude` | su una copia delle impostazioni, dai vecchi e dai nuovi hook: torna il contenuto di prima, nessun token a schermo |

**Non provati su Windows:** «Approva» (lo preme il manutentore), il plugin con Nidō aperto e i nuovi hook, VS Code, un PC fisico.

## Windows 11: il rettangolo bianco dietro la pillola (20 dicembre 2026)

Nella macchina virtuale, quando Nidō perdeva il fuoco, dietro la pillola e il pannello poteva comparire un rettangolo
bianco. **Causa, misurata:** è la barra del titolo di Windows, grande quanto tutta la finestra. Con `decorations: false`
tao 0.38 la nasconde (risponde a `WM_NCCALCSIZE`) ma lascia `WS_CAPTION` nello stile; a ogni cambio di fuoco
(`WM_NCACTIVATE`) Windows la ridisegna. La superficie sotto la webview è trasparente, quindi quel disegno si vede finché
qualcosa non la ridipinge.

Ora (`never_paint_frame` in `window.rs`):

- la finestra non ha più `WS_CAPTION`, nemmeno quando tao riscrive lo stile. `WS_THICKFRAME` resta: serve a ridimensionare;
- `WM_NCACTIVATE` va avanti con `lParam = -1`, che per la
  [documentazione](https://learn.microsoft.com/en-us/windows/win32/winmsg/wm-ncactivate) vuol dire «non ridisegnare»;
- `WM_NCPAINT`, `0xAE` e `0xAF` finiscono lì (gli ultimi due non sono documentati, li ferma anche Chromium).

I soli messaggi non bastavano: nella finestra grande del primo avvio, che non è ritagliata, la barra si vedeva ancora
sotto i pulsanti. Posizione, misura e ritaglio non cambiano.

Provato il 20 dicembre 2026 in Windows 11 **in macchina virtuale, non su un PC fisico** (1920 × 1200, build di debug senza voce,
puntatore simulato):

| Prova | Prima | Dopo |
| --- | --- | --- |
| Pillola aperta, poi clic su un'altra finestra scura, 10 volte | bianco 10 volte su 10, fino a 21.600 pixel, per un istante | mai |
| Cambio di fuoco con la finestra grande del primo avvio | — | nessuna traccia della barra |
| Otto secondi dopo «Nega» | — | nessun bianco |
| Tema delle app chiaro e scuro, 3 volte ciascuno | — | nessun bianco |
| Scala 150% e ritorno al 125%, 3 volte ciascuna | — | nessun bianco, centro a meno di un pixel |
| Bordo sinistro e larghezza, aprendo e chiudendo | 697–1222 | 697–1222 |
| Finestra grande ridimensionata dal bordo destro | — | funziona |

Non provati: l'istante della chiusura dopo «Nega» e «Approva», trascinare la finestra grande, più monitor, un PC fisico.

## Non verificato

- **Windows 11**: provato solo in macchina virtuale (sopra), mai su un PC fisico. Voce, più monitor, VS Code e
  app desktop di Claude restano da provare, e anche «Approva» con i nuovi hook. macOS Intel è verificato (sopra); macOS Apple Silicon no.
- **Tray su Linux**: nel container non c'è un bus D-Bus. Su macOS il tray funziona.
- **Wayland**: limite noto, lavoro posticipato (vedi «Limiti noti e lavoro posticipato» in
  [docs/PRODUCT.md](../docs/PRODUCT.md)). La pillola non è centrata in alto e il primo piano non è
  garantito: lo decide il compositore.
- **Trasparenza e always-on-top su Windows e Wayland**, più monitor e DPI diversi. Su macOS
  trasparenza, always-on-top e Spaces funzionano; lo schermo intero no (B1).
- **Appunti dal core** (`tauri-plugin-clipboard-manager`, dopo B3): non provati su macOS né su
  Windows; nel container Linux non c'è un server degli appunti da controllare.
- **Sessioni vere su macOS ancora da provare**: Codex; due sessioni nello stesso terminale; due
  conversazioni nell'app Claude; hook globali invece che di progetto; il primo piano nativo (Fase 3).
- **Sidecar orfano**: se l'app viene uccisa (non chiusa) il daemon resta vivo; al riavvio l'app lo
  adotta. La chiusura normale (tray "Esci", fine processo) lo ferma.

## Contratto 1.1

Le richieste fatte con la prima versione dell'app sono nel contratto 1.1
(`docs/desk-protocol.md`):

1. **Capacità della sessione**: `Session.capabilities` (`status`, `answer`, `focus`, `copy`, `send`).
   La UI le mostra così come le dice il daemon (`capabilities()` in `src/lib/desk/derive.ts`), e
   le deduce in modo prudente solo da un daemon 1.0. `send: true` dice **prima** di inviare che
   `text` risponderà `sent`.
2. **§5, `fallback: clipboard`**: ora vuol dire solo "copiato". L'app copia e lo dice; non incolla
   e non preme Invio nella finestra attiva.
3. **Socket del daemon vero**: all'avvio l'app chiede a `agentctl desk-socket` dove ascolterà
   `serve` (`ask_serve_socket` in `src-tauri/src/lib.rs`). Se non risponde, resta il vecchio
   percorso in `<temp>`; il percorso si può sempre impostare a mano.
4. **Risposta completa**: `GET /desk/v1/nodes/{id}/answer`. L'app non la usa ancora: la lettura
   ad alta voce arriverà con l'integrazione della voce.

## Domande: un clic, risposta libera, niente «Copia»

19 dicembre 2026, contratto 1.10. La scheda «Ti aspetta · Domanda» mostra le opzioni come righe cliccabili e, sotto,
il campo per la risposta libera (la voce «Type something else» del dialogo di Claude Code). Un clic risponde subito:
non c'è più la conferma, e non ci sono i pulsanti «Copia». Dove il daemon non può premere, una riga dice di
rispondere nel terminale (o nell'app di Claude). Gli altri pulsanti dei dettagli hanno lo stesso stile leggero e
l'anello di fuoco di [DESIGN-RULES.md](../docs/DESIGN-RULES.md). Le regole di consegna sono in
[desk-protocol.md](../docs/desk-protocol.md#rispondere-a-una-domanda-post-choice-16).

| Prova | Come | Esito |
|---|---|---|
| Come si comporta il dialogo | Claude Code 2.1.353 su macOS in uno pseudo-terminale, tasti mandati a mano | la cifra del campo libero lo apre solo se è vuoto, altrimenti lo invia; un incolla va nel campo da qualunque riga; ctrl+k e ctrl+u lo svuotano (a raffiche brevi); Esc non chiama nessun hook ma scrive il risultato nel transcript |
| Risposta libera, due sessioni | `agentctl serve` di prova (dati e porte a parte, hook solo in quelle sessioni), due `agentctl run claude`, interfaccia vera in Chrome senza schermo | due righe con accenti e «/» arrivano com'è scritto alla sessione scelta; l'altra resta in attesa |
| Bozza già nel campo del terminale | come sopra | arriva solo il testo di Nidō |
| Doppio clic su un'opzione | come sopra | un solo tasto, Claude riceve l'opzione, niente nel prompt |
| Domanda chiusa con Esc nel terminale | come sopra | «Non inviato», il testo resta, nel terminale non compare nulla |
| Risposta data nel terminale mentre si scrive in Nidō | come sopra | la domanda sparisce, il testo resta con «La domanda non c'è più» |

**Non provato:** Windows 11, la finestra Tauri nativa (compreso il fuoco della tastiera sul campo nella pillola),
Linux per la risposta libera, opzioni con anteprima (la CLI provata le rifiuta), risposte di migliaia di caratteri.
**Limiti noti:** dopo Esc nel terminale la scheda resta finché la sessione non riparte; se il cursore nel terminale
è già nel campo libero, la cifra di un'opzione finisce nel testo invece di sceglierla (come prima).

