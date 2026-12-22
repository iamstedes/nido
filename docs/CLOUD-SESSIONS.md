# Proposta · Sessioni cloud di Claude Code in Nidō

**19 dicembre 2026 · Proposta, non approvata.** Nulla di quanto segue è implementato.
Le parti sulla documentazione di Claude Code sono state lette il 19/12/2026 su
code.claude.com. Sul Mac l'opzione B ha dato esito negativo; una sessione cloud collegata al Mac invece
compare (vedi [Prove](#prove) e l'opzione F).

## Il problema

Sul Mac, Nidō non mostra le sessioni Claude Code che girano nel cloud: quelle aperte su
claude.ai/code, dall'app Claude o con `claude --cloud`. Per chi divide il lavoro tra sessioni
locali e sessioni cloud, la pillola dà un quadro incompleto: una sessione cloud può aspettare
una risposta senza che Nidō lo segnali.

## Cosa vede Nidō oggi (letto nel codice)

Nidō trova una sessione Claude Code in tre modi, tutti locali:

| Fonte | Dove | Cosa richiede |
| --- | --- | --- |
| Hook di Claude Code | `backend/internal/desk/tree.go`, `hookchain.go` | un processo `claude` sulla macchina che invia gli eventi al daemon in loopback |
| File delle sessioni aperte | `backend/internal/desk/inbox/inbox.go` (`scan`) | `<config>/sessions/<pid>.json`, con il processo vivo e il socket dei messaggi dell'utente |
| `claude agents --json` | `backend/internal/claude/live.go` (`ActiveSessions`) | il CLI locale; Nidō legge solo le voci `interactive` e `background` che hanno un `sessionId` e una cartella |

Una sessione cloud gira in un container sui server Anthropic. Sul Mac non ha né processo,
né file in `sessions/`, né socket, e i suoi hook girano nel container. Per questo nessuna delle
tre fonti la vede. `docs/roadmap.md` riporta già questo limite.

## Cosa offre Claude Code (dalla documentazione, da verificare)

- **Elenco.** Nessun comando o API pubblica documentata elenca le sessioni cloud con il loro
  stato. Il selettore di `claude --teleport` (senza id) e di `/teleport` le mostra, ma solo in
  modo interattivo. La documentazione non dice se `claude agents --json` include le sessioni
  cloud.
- **Teleport.** `claude --teleport` riprende una sessione cloud nel terminale locale, come
  copia: il lavoro successivo resta locale. Richiede la stessa checkout del repository, uno stato
  git pulito, il branch della sessione già pushato e il login claude.ai (non una API key).
- **Invio.** `claude -p --cloud <session-id> "…"` accoda un messaggio in una sessione cloud
  esistente (`--remote` è un alias deprecato).
- **Hook nel cloud.** Gli hook di `.claude/settings.json` del repository girano nel container,
  per le sessioni con un solo repository. La rete in uscita dipende dall'ambiente (nessuna,
  limitata o completa) e passa da un proxy.
- **Remote Control** va nella direzione opposta: porta una sessione del Mac su claude.ai o
  sull'app Claude. Non serve a questo problema.

## Opzioni

### A · Teleport, senza codice

Chi vuole seguire una sessione cloud con Nidō la riprende con `claude --teleport`. Da lì è una
sessione da terminale e Nidō la vede come le altre.

- Pro: nessun lavoro, nessuna credenziale nuova.
- Contro: la sessione smette di essere cloud; la sessione originale continua per conto suo e
  Nidō non la vede. È un aggiramento, non la soluzione.

### B · Leggere l'elenco dal CLI locale (consigliata come primo passo)

Se una versione di Claude Code espone le sessioni cloud in un output leggibile da un programma
(per esempio nuove voci in `claude agents --json`), Nidō le aggiunge come schede **in sola
lettura**: nome, cartella o repository, stato se c'è, e un'azione «Apri» che porta alla sessione
nell'app Claude o su claude.ai.

- Pro: il login resta del CLI; il daemon non tiene token e non apre connessioni nuove; segue
  lo schema già usato per le sessioni in background.
- Contro: dipende da un output che oggi non risulta documentato. Se manca, l'opzione non
  esiste finché Claude Code non lo aggiunge.

### C · Inviare con `claude -p --cloud` (dopo B)

L'invio diretto diventa una capacità separata, solo per una sessione cloud scelta nell'elenco
di B, con il suo id esatto:

- la dettatura resta com'è: trascrizione modificabile, sessione indicata, invio esplicito;
- Nidō esegue `claude -p --cloud <id>` e mostra «inviato» solo se il comando termina senza
  errori; un'uscita con errore lascia la bozza e chiede di riscegliere la sessione;
- nessun ripiego sulla finestra in primo piano o sugli appunti;
- le approvazioni dei tool restano fuori: dal cloud Nidō non le riceve.

Da verificare: che il messaggio arrivi una volta sola, e cosa succede se la sessione è
terminata o archiviata.

### F · Sessioni cloud collegate al Mac (primo passo nel contratto 1.9)

Quando una sessione cloud si collega a una cartella del Mac, l'app Claude avvia lì un processo
`claude --attach-serve`, e gli hook di quel processo raggiungono Nidō come quelli di una sessione
locale. Non servono né rete né credenziali nuove. Il contratto 1.9 (`docs/desk-protocol.md`, «Sessioni cloud») fa questo:

- **superficie:** il daemon riconosce l'id `served:` e marca la sessione `surface: "cloud"`.
  L'app scrive «cloud» accanto alla cartella;
- **stato:** la sessione è `working` mentre un comando gira sul Mac. Torna `idle` 90 s dopo
  l'ultimo evento, se non c'è un comando in corso, e torna `working` al comando successivo.
  `idle` qui vuol dire «non lavora su questo computer», non «ha finito»;
- **capacità:** focus, invio e scelta sono spenti (`sendBlock: "cloud"`). Nidō spiega che si
  può solo copiare il testo e incollarlo nell'app Claude o su claude.ai.

- **nome:** senza titolo, l'app la chiama «sessione cloud» (nella pillola «<cartella> · sessione
  cloud») invece di «main».

Provato con test Go e vitest, non ancora con il daemon vero sul Mac. Restano aperti:

- **titolo vero, token, costo e attesa di una risposta:** sul Mac non ci sono (vedi Prove). Li ha
  solo claude.ai, quindi arrivano soltanto con l'opzione E, che richiede il tuo login nel daemon e
  oggi è scartata. Va deciso se riaprirla;
- **prova vera:** ripetere con il daemon di questo branch sul Mac e su Windows 11. La voce
  `interactive` che `claude agents --json` mostra per lo stesso processo non è comparsa
  nell'albero (il suo file di sessione non ha un socket).

Copre solo le sessioni che la persona collega al Mac, non tutte le sessioni cloud.

### D · Hook nel container che chiamano il Mac (scartata)

Il container dovrebbe raggiungere il Mac dall'esterno: serve una porta aperta o un relay, e
il proxy del cloud lo blocca per gli host non in lista. Sarebbe anche contro il modello di
sicurezza (`docs/protocol.md`): niente in rete senza TLS 1.3 e certificato del dispositivo.

### E · API di claude.ai con il login dell'utente (scartata)

Non è documentata, quindi può cambiare senza avviso. Il daemon dovrebbe tenere o leggere un
token dell'account e aprire connessioni verso Internet. Non vale la pena per un pilota.

## Prove

| Data | OS | Claude Code | Prova | Esito |
| --- | --- | --- | --- | --- |
| 19/12/2026 | macOS | 2.1.353 | `claude agents --json` con una sessione cloud attiva | **Non compare.** L'elenco ha solo due voci `interactive` con un `pid` locale; i campi sono `cwd`, `kind`, `name`, `pid`, `sessionId`, `startedAt`, `status`. |
| 19/12/2026 | macOS | 2.1.353 | `claude agents --help` | `--json` elenca le sessioni attive «interactive and background»; `--all` aggiunge solo le sessioni in background concluse. Nessuna opzione per il cloud. |

| 19/12/2026 | macOS | 2.1.353 | Sessione cloud collegata a una cartella del Mac (Remote Control, «usa il mio computer») | **Nidō la vede.** L'app Claude avvia sul Mac `claude --attach-serve cse_…`, un processo per ogni sessione collegata. I suoi hook arrivano al daemon: nell'albero compare un nodo `claude:served:session_…` (l'id della sessione cloud), in stato `working`, con l'attività del comando che la sessione esegue sul Mac. Titolo vuoto, token e costo a zero. In `claude agents --json` lo stesso processo compare come `interactive`, con un `pid` locale e `status` a `null`. |
| 19/12/2026 | macOS | 2.1.353 | Dati locali di una sessione cloud collegata: `~/.claude` e i file JSON di `~/Library/Application Support/Claude` | **Niente titolo, token né stato d'attesa.** Per il processo `--attach-serve` non c'è una trascrizione (solo `session-env` e `file-history`); il file di sessione ha un nome generato (`<cartella>-<n>`); nessun JSON dell'app contiene l'id della sessione cloud. IndexedDB e Local Storage dell'app non sono stati aperti (formato interno). Nel payload degli hook globali che il daemon riceve non c'è un titolo e la trascrizione non si legge: titolo vuoto, token a zero. |
| 19/12/2026 | macOS | 2.1.353 | Hook di progetto (`settings.local.json`) per catturare il payload | **Non riuscita.** Una sessione cloud non può modificare le impostazioni di Claude Code sul Mac. Un hook di progetto va accettato con `claude apply-project-settings`, e vale solo dopo aver ricollegato la cartella. Gira in una sandbox che non può scrivere né in `/tmp` né nella cartella del progetto, e la sua uscita non torna alla sessione. Per le sessioni cloud gira solo `PreToolUse`, non `PostToolUse`. |

Con questa versione l'opzione B non è percorribile per le sessioni cloud che non sono collegate
al Mac. Quelle collegate a una cartella del Mac arrivano già, tramite hook (opzione F).
Non provati: il teleport, l'invio con `--cloud`, Windows. Non verificato: se lo stato torna a
`idle` a fine turno, se vengono anche i comandi che la sessione esegue nel container, e perché
l'id della sessione ha il prefisso `served:` (sembra venire dal payload dell'hook: il codice di
Nidō non lo aggiunge).

## Proposta

1. **Verifica sul Mac (S).** Con due sessioni cloud attive, una al lavoro e una ferma:
   - salvare l'output di `claude agents --json` (senza dati reali nel repository) e vedere se
     compaiono, con quale `kind` e quali campi;
   - provare `claude --teleport` su una delle due;
   - provare `claude -p --cloud <id> "messaggio di prova"` e vedere se arriva una volta sola.
   Annotare la versione di Claude Code. Ripetere su Windows 11.
2. **Se compaiono: schede cloud in sola lettura (M).** Contratto e codice nello stesso cambio,
   con un unico responsabile: un campo che distingue `local` da `cloud` in
   `backend/internal/desk/api/`, `desktop/contract/` e `docs/desk-protocol.md`, il mock di
   `agentctl desk-mock` e la UI. Nella pillola una sessione cloud ha un segno proprio e non
   promette azioni che non ha (focus del terminale, approvazioni, lettura della risposta).
3. **Poi: invio con `--cloud` (M),** come in C, con le prove della sezione Verifica di
   `AGENTS.md`: due sessioni candidate, cambio della finestra in primo piano, un solo arrivo.
4. **Se non compaiono (è il caso con 2.1.353):** documentare il teleport (A) nella guida utente e riaprire la
   questione quando Claude Code esporrà un elenco leggibile.

## Domande per te

- Le sessioni cloud contano per il pilota aziendale, o bastano dopo la 0.4?
- Ti va bene una scheda in sola lettura con «Apri», senza invio, come primo passo?
- L'invio con `claude -p --cloud` va bene come capacità separata, o lo vuoi solo dopo una
  prova sul Mac e su Windows?
