# Vincoli degli agenti. Cosa Nidō può imparare da Decepticon

La priorità proposta per Nidō è far rispettare i limiti nel punto in cui parte l'azione.
Una capacità mostrata nella pillola descrive lo stato osservato. Il daemon o il core possono
verificare di nuovo il vincolo quando ricevono la richiesta. I due casi da cui partire sono
le sessioni cloud della PR #63 e le approvazioni vocali nel pilot.

## Fonti e perimetro dello studio

Studio statico del repo pubblico `BitterSecurity/Decepticon`, Apache-2.0, a `06c5d4e7`.
Il README distingue la CLI Python distribuita dalla preview Rust. La correzione di scope
della PR #1458 è successiva al tag `v2.0.0`. Per Nidō sono stati letti il checkout `work`
(`e882f7b`), `main` remoto (`77534bd`), i branch pubblicati e le PR aperte al momento dello
studio. Le prove su sessioni reali citate qui provengono dai due repository. Lo studio non
ha eseguito Decepticon né ripetuto le prove di Nidō.
[Licenza](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/LICENSE) ·
[README](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/README.md) ·
[Confronto con il tag](https://github.com/BitterSecurity/Decepticon/compare/v2.0.0...30b09daef5313bb98623d89965c5d8a6335b9aaa)

## Come Decepticon impone i vincoli

- **Regole d'ingaggio.** L'operatore sceglie bersagli ed esclusioni, rivede lo scope
  normalizzato e lo conferma. Il launcher scrive `plan/roe.json`. Il pianificatore Soundwave
  può preparare una bozza separata. Il suo backend filesystem rifiuta scritture e modifiche
  al file confermato. L'importatore dell'operatore, esterno agli strumenti dell'agente,
  richiede conferma e crea soltanto un file mancante. Rifiuta una destinazione già esistente
  o un symlink. Nella variante OpenShell gestita il sandbox riceve una copia leggibile,
  mentre la fonte di autorizzazione rimane sull'host.
  [Flusso](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/engagement-workflow.md#L10-L54) ·
  [Backend filesystem](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/packages/decepticon/decepticon/middleware/filesystem.py#L208-L254) ·
  [Importazione](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/roe-provisioning.md#L13-L45) ·
  [Copia gestita](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/verification/openshell-managed-start-20261105.md#L3-L9)
- **Perimetro e incidente.** OpenShell applica la policy di rete compilata dalle regole
  d'ingaggio. Il runtime ricontrolla l'ammissione prima dell'esecuzione e il middleware
  sospende il lavoro fuori dalle finestre autorizzate al controllo successivo. Il bug della
  #1458 riguardava strumenti Python che effettuavano richieste fuori dal sandbox, attraverso
  un controllo che poteva lasciarle partire con regole mancanti o inutilizzabili. La correzione
  unifica il controllo, rifiuta in assenza di uno scope utilizzabile e verifica ogni
  reindirizzamento. La lezione è cercare tutti i percorsi che producono lo stesso effetto e
  controllare ciascuno nel punto in cui agisce.
  [Enforcement](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/security/roe-machine-enforcement.md#L8-L81) ·
  [PR #1458](https://github.com/BitterSecurity/Decepticon/pull/1458)
- **Sandbox e sessioni.** Il servizio Kali di Compose sta su `sandbox-net`. LiteLLM e
  PostgreSQL sono sulla rete di gestione, mentre LangGraph e Neo4j sono su entrambe. Il
  launcher corrente prepara il gateway OpenShell, provider predefinito nel sorgente. Nel
  servizio Kali condiviso il mount per engagement separa i workspace, mentre processi,
  `/tmp` e storia tmux restano condivisi. Le sessioni tmux mantengono directory e ambiente
  tra chiamate, supportano il lavoro in background e scrivono log in `.sessions/`. Per il
  servizio Kali la guida architetturale indica il trasporto HTTP e l'assenza del mount del
  socket Docker in LangGraph. Il README descrive ancora il trasporto precedente.
  [Architettura](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/architecture.md#L8-L55) ·
  [Launcher](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/clients/launcher/cmd/start.go#L465-L480) ·
  [Isolamento](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/security/sandbox-isolation.md#L14-L65) ·
  [Sessioni e log](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/agent-file-conventions.md#L121-L154)
- **Approvazioni.** La conferma iniziale autorizza lo scope. Il controllo umano sulle
  singole azioni è opzionale e spento di default. Se attivo, intercetta azioni in base alla
  tecnica o al nome dello strumento. Le regole ad alto impatto citate negano allo scadere,
  mentre la regola informativa per Bash consente. Le chiamate senza corrispondenza proseguono.
  La policy documentata usa categorie d'impatto. Una distinzione generale fra azioni
  reversibili e irreversibili non è documentata.
  [Policy di approvazione](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/security/hitl-approval.md#L15-L102)
- **Audit.** Transcript e checkpoint, OPPLAN, artefatti, log tmux e rifiuti del supervisore
  permettono una ricostruzione parziale. Con il controllo umano attivo, i file JSONL
  correlano richieste e decisioni per ID. La guida di enforcement dice che il vecchio
  `audit/roe-decisions.jsonl` è stato rimosso, anche se il threat model lo cita ancora.
  Una catena unica e completa delle decisioni non è documentata.
  [Contratto delle sessioni](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/design/engagement-session-contract.md#L14-L49) ·
  [Registri di approvazione](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/security/hitl-approval.md#L104-L115) ·
  [Rimozione del registro](https://github.com/BitterSecurity/Decepticon/blob/06c5d4e7/docs/security/roe-machine-enforcement.md#L17-L26)

## Cosa regge già in Nidō

- **Permessi.** Approva e Nega sono legati all'ID mostrato. Il broker accetta la prima
  chiusura e rifiuta le risposte tardive. Dopo 45 secondi di default, l'hook riceve una
  risposta vuota e la decisione torna al dialogo nativo. Il journal conserva apertura e
  chiusura per ID, con dettaglio redatto all'apertura e stato alla chiusura. Una chiusura
  `answered_elsewhere` lascia sconosciuto l'esito nativo. Restano gli ultimi 500 eventi in
  RAM fino al riavvio del daemon.
  [Broker](../../backend/internal/desk/broker.go) · [Configurazione](../../backend/internal/desk/config.go) ·
  [Journal](../../backend/internal/desk/journal.go)
- **Invio e scelta.** `agentctl run` indirizza il terminale della sessione selezionata e il
  daemon ricontrolla le attese prima di scrivere. La scelta passa da un endpoint distinto
  e richiede una conferma nella UI. Il daemon ricontrolla domanda e opzioni, accetta solo
  una domanda a risposta singola e rifiuta se c'è un'altra attesa. Fra l'ultimo controllo e
  il tasto resta una finestra di gara. Per le sessioni Claude Code aperte a mano, la casella
  usa un socket per sessione e il daemon rifiuta comandi `/` riconosciuti, invio senza submit,
  attese note e `bypassPermissions` quando noto. Il codice verifica unicità, processo vivo
  e proprietà del socket Unix. Il formato del file che ne indica il percorso è interno a
  Claude. `sent` dalla casella attesta l'accodamento nel transcript. In mancanza di riscontro
  la bozza resta e l'esito va controllato prima di reinviare. Il repo documenta prove della
  casella su macOS. Windows e Codex restano senza quel canale.
  [Invio e scelta](../../backend/internal/desk/runs.go) ·
  [Casella](../desk-protocol.md#invio-nella-casella-della-sessione-18) ·
  [Prove registrate](../../desktop/README.md#la-casella-della-sessione-cross-session-messaging-la-strada-migliore)
- **Voce.** Il testo libero produce una bozza con destinatario. Un'azione distinta, il
  pulsante o un comando come «invia» o «conferma», avvia l'invio. Se il destinatario sparisce
  la bozza resta. Il microfono passa anche dal parser dei comandi. La UI del pilot salva
  `voiceApprovals: false`, il router blocca con il flag spento e il dispatcher verifica di
  nuovo. Il core accetta ancora il flag attivo e, in quel caso, una singola approvazione
  può partire senza un secondo «conferma». Anche il focus ha un comando vocale immediato.
  [Router](../../desktop/crates/deck-voice/src/router.rs) ·
  [Dispatcher](../../desktop/src-tauri/src/voice/mod.rs) ·
  [Impostazioni Tauri](../../desktop/src-tauri/src/voice/commands.rs)
- **Capacità.** Il daemon calcola `send`, `sendVia`, `sendBlock` e `choose` dallo stato
  osservato. Invio e scelta hanno controlli al momento dell'azione. `focus` è più indicativo:
  il PID aiuta a individuare la finestra, risolta poi dall'endpoint. Nella #63 `surface: cloud`
  spegne `focus`, `send` e `choose` fra le capacità riportate. Il diff letto lascia senza
  un rifiuto esplicito per quella superficie gli endpoint corrispondenti.
  [Capacità](../../backend/internal/desk/answer.go) ·
  [Endpoint](../../backend/internal/desk/http.go) · [Diff #63](https://github.com/iamstedes/nido-archivio/pull/63/files)

Il `main` remoto letto incorpora la [#61](https://github.com/iamstedes/nido-archivio/pull/61), che
nasconde la lettura a voce lasciando la dettatura. Le altre PR aperte lette erano la
[#62](https://github.com/iamstedes/nido-archivio/pull/62) per le prove Windows, la
[#64](https://github.com/iamstedes/nido-archivio/pull/64) per caricamento di Whisper e lettura dei
transcript, e la [#65](https://github.com/iamstedes/nido-archivio/pull/65) per l'opt-in del listener
dei dispositivi nel daemon avviato dall'app.

## Priorità proposte e criteri di verifica

1. **Far rispettare le capacità cloud nel daemon.** Il primo caso è la #63. Una sessione
   cloud offerta come «solo copia» deve ricevere un rifiuto esplicito anche se invio, scelta
   o focus vengono richiesti direttamente all'endpoint. Una sessione locale compatibile deve
   conservare le stesse azioni. Costo medio. Un controllo troppo ampio può togliere azioni
   valide a sessioni locali appena rilevate o ancora in classificazione.
2. **Disabilitare le approvazioni vocali nel core del pilot.** Con impostazioni già salvate
   che abilitano il flag, «approva», «nega» e «approva tutto» devono produrre zero richieste
   al broker. «Invia» deve continuare a consegnare la bozza confermata alla sessione scelta.
   Costo basso o medio per coprire configurazione salvata e regressioni sul percorso voce.
   Un blocco applicato all'intero router potrebbe rompere l'invio o gli altri comandi vocali.

Rimandare la cronologia persistente finché c'è un bisogno concreto di ricostruire decisioni
dopo un riavvio. La correlazione in RAM costa poco. Scrivere su disco richiede una scelta
su dati e conservazione, e gli esiti esterni devono poter restare sconosciuti. Scartare sandbox
e regole di rete per sessione: richiederebbero di controllare l'ambiente di agenti che Nidō
deve poter seguire anche quando sono già aperti.
