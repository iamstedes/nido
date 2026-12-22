# Nidō — visione e roadmap di prodotto

**19 dicembre 2026 · Verso la 0.2.** Sul Mac Intel la pillola Pixel si apre e si richiude
senza lo scatto laterale nella prova con il simulatore. Il prossimo passo è ripetere il flusso
con due sessioni vere, mantenendo il controllo del focus e del destinatario.

[Stato delle prove](#stato-delle-prove) · [Milestone](#milestone) · [Prossima verifica](#prossima-verifica)

## A cosa serve

Nidō è un posto comodo dove vedere lo stato delle sessioni Claude Code e rispondere in fretta,
senza spostarsi da una scheda all'altra. Mentre scrivo codice, capisco con uno sguardo chi lavora
e chi mi aspetta. Rispondo da lì a un permesso, a una domanda o con un breve seguito.

È un progetto personale, per sviluppatori: chiunque lo voglia può provarlo. La voce non è il centro
(decisione del 19 dicembre 2026). La **dettatura** resta come scorciatoia facoltativa. La **lettura a
voce** è spenta e in pausa.

> Nidō — Your agents, one glance away.
>
> See them. Hear them. Guide them.

**Da rivedere (19 dicembre 2026):** il motto «See them. Hear them. Guide them.» mette la voce
al centro, e oggi non è più così. Resta qui finché non se ne sceglie uno nuovo.

Sono due proposte di messaggio. L’ipotesi da validare è che stato, subagenti e
permessi nello stesso posto riducano i cambi di contesto. Per valutare il vantaggio rispetto
ad altri prodotti servono prove con utenti e un confronto aggiornato.

**Scenario di riferimento.** Lavoro in VS Code e ho tre sessioni Claude Code aperte, una nel
terminale e una nell'app desktop. Guardo la pillola: il backend aspetta un permesso e il frontend
ha una domanda. Approvo il permesso e scelgo l'opzione senza cambiare finestra. Poi scrivo al backend
«Continua con i test», controllo il destinatario e premo «Invia». Se ho le mani occupate, posso
dettarlo. A fine giornata guardo «Oggi».
Questo scenario guida lo sviluppo. La tabella delle prove distingue i passaggi disponibili.

## Una pillola, cinque stati

| Stato | Cosa vedo e cosa posso fare |
| --- | --- |
| Riposo | Una pillola discreta in alto. Posso sbloccarla, trascinarla e riportarla al centro. |
| Lavoro | Personaggi e indicatori seguono le attività. Al passaggio del mouse cresce solo il personaggio puntato e compare il nome. Un clic apre i suoi dettagli. |
| Attenzione | Vedo progetto, agente, motivo e tempo disponibile. Posso approvare o negare un permesso. Per le domande, l’obiettivo è scegliere una risposta nella pillola; oggi la pillola si apre da sola e mostra la domanda con le opzioni. Dove il daemon lo permette (`capabilities.choose`, una domanda a scelta singola di una sessione avviata con `agentctl run`) un clic sull'opzione risponde subito, senza conferma, e si può scrivere una risposta propria (decisione del 19 dicembre 2026); altrimenti si risponde in Claude. Niente «Copia». L'apertura automatica è del 18 dicembre 2026, non ancora vista su un desktop vero. Quando la pillola si è aperta da sola, un clic sulle risposte o su Approva/Nega viene ignorato nei primi 400 ms e finché il puntatore non si è mosso nel pannello; con la tastiera conta solo il ritardo. Il clic ignorato non è muto: il controllo si scuote per 260 ms e mostra un bordo tratteggiato (solo il bordo con «Riduci movimento»), e uno screen reader legge «Clic ignorato: la richiesta si è appena aperta. Riprova.». Se l'apertura è dell'utente (clic o tastiera), nessun ritardo per ciò che c'era già (decisione del 19 dicembre 2026). Una richiesta che arriva a pannello già aperto aspetta invece 400 ms, con il mouse e con la tastiera. In tutte le viste, un clic del mouse viene ignorato anche nei 400 ms dopo che un altro controllo è comparso sotto il puntatore fermo: basta spostare il puntatore o aspettare, e la tastiera non è toccata. Un secondo clic entro mezzo secondo su «Approva», «Nega» o «Invia» non conta, e Invio tenuto premuto preme un pulsante una volta sola. |
| Interazione | Scrivo un breve seguito, verifico il destinatario e confermo l’invio. In alternativa, la dettatura: vedo quando il microfono ascolta e modifico la trascrizione prima di confermare. |
| Esplorazione | Apro l’elenco, seguo il rapporto tra sessione e subagenti, consulto tempi, token e dettagli. |

**Regole di interazione.** Il passaggio del mouse lascia chiuso il pannello.
Riduci ed Esc conservano la bozza e lasciano in sospeso le richieste. Durante la chiusura
il centro resta fermo e le aree liberate tornano cliccabili. Nessuna azione cambia
destinatario mentre l’utente la sta scegliendo.

**Identità scelta.** Vetro scuro, tipografia professionale e minimale, personaggi Pixel
originali. Un gufo arancione identifica Claude, un uccellino blu Codex e gli accessori dei
pulcini distinguono i ruoli. Movimento breve a molla, indicatori stabili, stato leggibile
anche senza colore o animazioni. Tenere in primo piano chi aspetta e cosa fare.
Spostare nei dettagli le capacità tecniche e mostrare accanto all’azione il limite rilevante,
per esempio «Invio diretto non disponibile per questa sessione».

## Stato delle prove

### In breve (20 dicembre 2026)

Una riga per capacità, una colonna per sistema. **Vero**: provato con Claude Code vero.
**Solo daemon**: Claude vero, ma senza l'app Nidō (Windows: fase 0, 13 dicembre, CLI e app desktop,
[rapporto](phase0/report.md#windows-11-verifica-del-daemon)). **Finto**: solo test, mock o browser.
**No**: non esiste o non funziona. **—**: non provato. **VM**: Windows 11 in macchina virtuale con Claude Code vero, non il
PC di lavoro ([prove](../desktop/README.md#windows-11-in-macchina-virtuale-prove-con-claude-code-e-rscode-19-dicembre-2026)). I dettagli sono nella tabella che segue e nel
[registro desktop](../desktop/README.md).

| Capacità | Linux (X11) | macOS Intel | Windows 11 |
| --- | --- | --- | --- |
| Pillola: apri e chiudi senza scatti | Vero (Xvfb) | Vero (mock) | Vero (macchina virtuale, mock) |
| Sessioni e stato | Vero | Vero | Vero (VM), anche dopo un riavvio del daemon |
| Subagenti | Vero | Vero | Solo daemon |
| Permessi: approva o nega da Nidō | Vero | Vero | Vero (VM, terminale e plugin in RSCode) |
| Domande: leggerle in Nidō | Vero | Vero | Vero (VM) |
| Domande: scegliere un'opzione (`agentctl run`) | Vero | Vero (con la conferma, tolta il 19 dicembre) | Vero (VM) |
| Clic accidentali sulla pillola aperta da sola | Finto (vitest, Chromium) | — | Vero (VM, puntatore simulato) |
| Giro di risposte (più richieste, una alla volta) | Finto (vitest, Chromium con `desk-mock`); mai provato con Claude vero né nella finestra nativa | — | — |
| Domande: risposta scritta (1.10) | — | Vero (interfaccia in Chrome) | — |
| Invio: sessione aperta dal + | Vero | Vero | Vero (VM) |
| Invio: `claude` scritto a mano (`install-shell`) | — | Vero | Vero (VM) con il profilo scritto a mano; con i criteri predefiniti di Windows il profilo non si carica (`agentctl run claude` sì) |
| Invio: sessione già aperta, anche app desktop (casella, 1.8) | — | Vero | Finto (test Go su Linux con un socket al posto della pipe; compilato per Windows). Non provato con la pipe vera: vedi prova 19 di [windows-prove.md](windows-prove.md) |
| Messaggio nel nido: parte a fine turno | Finto (vitest, Chromium con il mock) | — | — |
| Passaggio di consegne: la risposta di una sessione in bozza per un'altra | Finto (vitest, Chromium con il mock) | — | — |
| Pannello semplificato (una cosa per volta, «…», «Dettagli») | Finto (vitest, Chromium con il mock) | — | — |
| Elenco semplificato (una riga per sessione, subagenti dietro un clic) | Finto (vitest, Chromium con il mock) | — | — |
| Impostazioni e «Oggi» semplificati (righe chiuse, eventi principali) | Finto (vitest, `cargo test`, Chromium con il mock) | — | — |
| Prova guidata (cinque prove, riepilogo da copiare) | Finto (vitest, Chromium con il mock); mai usata con Claude vero né nella finestra nativa | — | — |
| Porta in primo piano | No | Non confermato (clic sintetico rifiutato) | Vero (VM): se non è sicuro della finestra non la sposta e lo dice |
| Dettatura | — | Vero (microfono vero) | — |
| Lettura a voce | Spenta | Spenta | Spenta |
| Primo avvio guidato | Hook veri, interfaccia finta | Visto solo «Non ora» | Vero (VM) |
| «Oggi» e cronologia | Daemon vero, interfaccia finta | Vero | Vero (VM) |
| Sessioni cloud (1.9) | — | Vero (manca la fine del turno) | — |
| Avviso versione di Claude Code (1.11) | Finto (test Go e vitest, mock) | — | — |
| Indizio «gira a vuoto» (1.13) | Finto (test Go, anche con un errore Bash registrato da Claude vero; mock in Chromium). Mai visto un ciclo vero | — | — |
| Pannello aperto dall'icona (barra dei menu, tray) | Finto (vitest, Chromium); nel tray solo dalla voce di menu | — | — |
| Tema a scelta (Essenziale, Carta, Tramonto) | Finto (vitest, Chromium; 22 dicembre anche nella finestra vera, XFCE/X11 sotto Xvfb) | — | — |
| **Plugin Claude per VS Code** | — | — | — in VS Code. In RSCode (VM): stato e permessi sì, invio no |
| Codex | Solo rilevamento | — | — |

Il plugin VS Code è tra i tipi di sessione da coprire (decisione del 19 dicembre 2026, [pilot](VOICE-PILOT.md)),
ed è come lavora il manutentore. Il 19 dicembre lo stesso plugin è stato provato in **RSCode** (un editor compatibile,
non VS Code) nella macchina virtuale: la sessione compare, i permessi si approvano e si negano da Nidō, l'invio non c'è,
Nidō la chiama «editor» e «Porta in primo piano» apre la finestra giusta anche se l'editor ne ha due ([riprova del 20
dicembre](../desktop/README.md#windows-11-in-macchina-virtuale-riprova-con-le-correzioni-20-dicembre-2026)). In VS Code non è ancora provato.

### Dettagli

| Area | Evidenza al 18 dicembre | Cosa resta aperto |
| --- | --- | --- |
| Linux | Debian 13 amd64, XFCE/X11 su Xvfb. Build Tauri di debug da `7560a9b` con modifiche locali. Con il mock eliminato lo scatto laterale in tre cicli misurati. Superati focus iniziale, trascinamento, ricentraggio, Esc, clic esterno e sovrapposizione a schermo intero. Il 18 dicembre, su Ubuntu 24.04, `npm run test:linux` passa sulla build Pixel e l'app nativa mostra sessioni Claude vere ([dettagli](../desktop/README.md#finestra-tauri-nativa-su-linux-ubuntu-2404)). Su Wayland (Weston headless) l'app parte ma la posizione la sceglie il compositore. | Installazione del .deb su macchina pulita, schermo reale, più monitor e centratura su Wayland, e la voce. |
| Pillola unica | [#27](https://github.com/iamstedes/nido-archivio/pull/27) e [#28](https://github.com/iamstedes/nido-archivio/pull/28) integrate nel branch desktop. Riduci, Esc e blocco al centro. Su macOS, con un'altra app davanti, un clic apre la pillola ([#53](https://github.com/iamstedes/nido-archivio/pull/53); [prova](../desktop/README.md#correzioni-di-finitura-dellinterfaccia), sessioni finte). | Il resto del focus tra applicazioni, il clic con mouse o trackpad fatto da una persona, trascinamento libero, più monitor e schermo intero. |
| Identità e movimento | [#29](https://github.com/iamstedes/nido-archivio/pull/29), build `9a1fb03` su macOS Intel con `desk-mock`. Verificati clic sul subagente, Riduci ed Esc. Confermata dall’utente la scomparsa dello scatto. Il 19 dicembre, in una macchina virtuale Windows 11 al 125%, corretto lo spostamento laterale della finestra all’apertura e alla chiusura, misurato sulla finestra e confermato a occhio dall’utente ([prova](../desktop/README.md#windows-11-la-pillola-si-apre-e-si-chiude-senza-spostarsi-19-dicembre-2026)). | Al momento della prova la PR è aperta. Ripetere con carico reale, movimento ridotto e Windows 11. |
| Sessioni e permessi | Su Mac Intel, [prove precedenti con Claude Code](../desktop/README.md#verifiche-fatte) in terminale e app desktop, con hook di progetto. Permessi indirizzati alla sessione corretta. Su Linux, il 18 dicembre, con `agentctl serve` vero e sessioni Claude Code vere ([dettagli](../desktop/README.md#claude-code-reale-su-linux)): rilevamento, subagente, avviso di permesso, approvazione e rifiuto dai pulsanti, hook globali, invio diretto con due sessioni, completamento, fine sessione, rimozione dopo la conservazione e un errore `model_not_found`. Il 19 dicembre, su macOS con Claude Code 2.1.353 e il daemon di una build di prova, una **sessione cloud collegata a una cartella del Mac** compare nell'albero tramite gli hook del processo `claude --attach-serve`, con i comandi eseguiti sul Mac; la fine del suo turno non arriva ([dettagli](CLOUD-SESSIONS.md#prove)). Il contratto 1.9 la marca `cloud`, la rimette `idle` 90 s dopo l'ultimo comando e ne blocca focus e invio: provato con test Go e vitest, non ancora con il daemon vero. | Ripetere sulla build Pixel. Codex reale, hook globali e Windows 11 da verificare. Le domande con opzioni si leggono in Nidō (opzioni numerate, [#43](https://github.com/iamstedes/nido-archivio/pull/43)): provato con Claude Code vero su Linux, che manda `kind: question` con titolo e opzioni; in una sessione avviata con `agentctl run` si può anche scegliere l'opzione da Nidō, allora con conferma esplicita, tolta il 19 dicembre insieme a «Copia»: il daemon preme un solo tasto numerico ([#46](https://github.com/iamstedes/nido-archivio/pull/46), contratto 1.6). Provato con Claude Code vero su Linux (2.1.352), con due sessioni che chiedevano insieme: il tasto arriva solo a quella scelta, l'altra resta in attesa, una seconda pressione e una domanda cambiata vengono rifiutate. Moduli con più domande e scelta multipla non si premono (si leggono): la regola è provata con una sessione finta, non con Claude vero. Per le altre sessioni si risolve nello strumento. Su Linux restano da provare la finestra nativa e una sessione già aperta prima degli hook. Il 19 dicembre, su macOS con Claude Code 2.1.353, un daemon di prova e due sessioni che chiedevano insieme, con l'interfaccia in Chrome senza schermo: la risposta libera («Type something else», contratto 1.10) arriva com'è scritta solo alla sessione scelta, anche con una bozza già nel campo del terminale; un doppio clic su un'opzione preme una volta; dopo Esc nel terminale Nidō non scrive nulla e tiene il testo; se si risponde nel terminale mentre si scrive, il testo resta in Nidō. Non visto: la finestra nativa, Windows 11, più di 9 opzioni, opzioni con anteprima (la CLI provata le rifiuta), altre versioni di Claude Code. |
| Clic accidentali | Il 19 dicembre: prove vitest sulla regola (`open-guard.test.ts`) e prova in Chromium con `agentctl desk-mock --question` e Playwright, movimento ridotto: clic subito dopo l'apertura ignorato, con il segno visibile (classe e animazione, senza animazione con movimento ridotto) e la riga `aria-live` letta; clic dopo 400 ms senza movimento del puntatore ignorato; tastiera dopo 400 ms accettata; puntatore mosso nel pannello più attesa accettati, e un doppio clic invia una sola risposta. | **Non provato nella finestra nativa** (Tauri, macOS, Windows, Linux), dove il puntatore e la finestra che si ridimensiona si comportano diversamente. Non provato con un clic vero in arrivo mentre la pillola si apre. Le regole a pannello già aperto (richiesta in arrivo, controllo comparso sotto il puntatore fermo, doppio clic) sono provate con vitest e in Chromium con un daemon finto, il 22 dicembre; Invio tenuto premuto solo in Chromium. |
| Avvio e invio | Il [daemon](desk-protocol.md#invio-diretto-agentctl-run) supporta sessioni gestite tramite `agentctl run`. [#23](https://github.com/iamstedes/nido-archivio/pull/23) (`agentctl open-terminal`) è integrata e il pulsante + apre la sessione da Nidō. Su Linux, con Claude Code vero: la sessione aperta dal + compare dopo circa 1 s con invio diretto disponibile, e un invio risponde `sent` ([dettagli](../desktop/README.md#pulsante--milestone-03-passo-2)). Il 18 dicembre, su macOS 26.7.4 Intel con Claude Code 2.1.346 e la finestra Tauri nativa (build `a2fb175`, hook di progetto), il + apre Terminal.app e la sessione compare dopo circa 12 s con invio diretto; con due sessioni gestite, una bozza confermata con TextEdit in primo piano arriva **una volta** solo a quella scelta; se la sessione sparisce la bozza resta e non va ad altri; per una sessione senza `agentctl run` «Copia» non incolla né invia ([dettagli](../desktop/README.md#macos-26-intel--milestone-04-finestra-nativa-claude-code-vero)). Il secondo terminale è stato aperto da shell con lo stesso comando, non dal pannello. Sullo stesso Mac (Claude Code 2.1.352), per i `claude` scritti a mano: `agentctl install-shell` (anteprima e conferma) li fa passare da `agentctl run`; con tre sessioni vere in Terminal.app il messaggio arriva **una volta** solo alla scelta, anche con TextEdit davanti, dopo un riavvio del daemon e dopo `--resume`; la sessione senza `agentctl run` risponde `fallback` con il motivo (contratto 1.7, `sendBlock`) ([dettagli](../desktop/README.md#macos-26-intel--invio-alle-sessioni-scritte-a-mano)). Dal contratto 1.8 una sessione Claude Code **aperta senza** `agentctl run` riceve il testo nella sua casella (`sendVia: inbox`, macOS): con daemon vero, `sent` solo alla destinazione scelta, anche mentre lavora e nell'app desktop di Claude; comandi `/` e scelta delle opzioni restano alle sessioni di `agentctl run` ([dettagli](../desktop/README.md#invio-a-una-sessione-già-aperta-le-strade-su-macos-26)). | Un `claude` digitato a mano da una persona, il riquadro «perché non si può inviare» nella finestra nativa, iTerm2, bash, PowerShell (il comando non scrive il profilo). La casella delle sessioni (1.8) con la voce, su Windows 11 e su Linux. Windows 11. La seconda sessione aperta dal + (non dalla shell). Una cartella non fidata aperta dal +. «Porta in primo piano» su macOS con un clic vero: con il clic sintetico ha risposto «macOS did not activate Terminale». |
| Voce | Esistono dettatura, sintesi e bozze. Il manutentore ha provato il microfono separatamente. Il 18 dicembre su macOS 26.7.4 Intel, build da `main` `850e244` con whisper in-process e modello `small` (hash fissato verificato): con il **microfono vero** due frasi italiane sono state riconosciute senza errori, la bozza confermata è arrivata **una volta** alla sessione Claude scelta e a nessun'altra, con due candidate ([dettagli](../desktop/README.md#macos-26-intel--dettatura-con-il-microfono-vero)). La sintesi non c'era (Piper non installato): «Leggi» e gli annunci non si sentono. **Dal 19 dicembre la lettura a voce è nascosta** (pulsanti «Leggi», riepilogo letto, annunci, voce Piper): il manutentore ha sentito la voce di sistema e campioni di Supertonic 3 e Piper e non ne accetta nessuna. La dettatura resta. La voce naturale è in pausa: locale, per Windows, macOS e Linux, ed espressiva. Il codice c’è ancora, spento da un interruttore nell’app (`lib/voice/features.ts`) e uno nel core (`voice/engines.rs`). Memoria (19 dicembre, stesso Mac, build release con `small-q5_1`, [dettagli](ram-mac-test.md#esito-del-19-dicembre-2026-mac-intel)): il modello entra in memoria alla dettatura e ne esce dopo 5 minuti; app, daemon e WebKit insieme circa 92 MB all'avvio, 368 MB subito dopo una dettatura, 165–172 MB a riposo dopo un'ora. | Qualità e memoria di `small-q5_1` contro `small` con la voce vera; il picco di memoria durante la trascrizione sul Mac (dal 20 dicembre: su Linux da 680 a 394–562 MB; sul Mac il primo margine, 128, ha fatto ripetere una frase breve, il margine 256 non è ancora provato lì); Apple Silicon. Latenza dal rilascio alla bozza; il cambio di finestra prima dell'«Invia» (non registrato dal log); permesso negato, pressione senza parlare, oltre 30 s, scorciatoia occupata, `base` contro `small`, «approva» a voce; la voce con Windows 11; la lettura a voce, quando si riapre. |
| Backend nostro | Il 22 dicembre, su Linux in un contenitore: il nuovo `agentctl`, senza codice di Agents Deck, passa i test e dà gli stessi risultati del vecchio sulle registrazioni di hook ([dettagli](BACKEND-NOSTRO.md#che-cosa-è-stato-provato)). L’app ora compila il nuovo. | Prove con Claude Code vero, prima su Windows 11 e poi su macOS e Linux. [Telegram](telegram.md) è provato solo con un server finto, [più computer](computers.md) solo tra due servizi sulla stessa macchina. |
| Installazione e token | Build locale e DMG Intel verificati con il mock. Token disponibili per agente. L’interfaccia non mostra più costi in dollari (decisione del 18 dicembre 2026): molti utenti hanno un abbonamento, non pagano a consumo, e una cifra in dollari sarebbe fuorviante. Il daemon continua a inviare `costUsd` e `costExact`; la UI non li usa. Scheda di primo avvio guidato (demo o agenti veri, hook con anteprima e conferma) provata nel browser con il mock e, per l'installazione degli hook, con Claude Code vero su Linux. Cronologia **in memoria** (`GET /desk/v1/history`, contratto 1.5, niente su disco): provata con test Go, daemon vero su Linux e il pannello «Oggi» nel browser con il mock. Riepilogo «Cosa è successo mentre ero via?» composto da regole: provato con vitest e nel browser con il mock (la riga della spesa che c'era è stata tolta il 18 dicembre 2026). | Sulla finestra nativa macOS (18 dicembre, Claude vero) sono visti «Scegli» (conferma esplicita, un solo tasto, Claude risponde con l'opzione scelta) e il pannello «Oggi» con ricerca. Restano da vedere, nella finestra nativa, la scheda di primo avvio (visto solo «Non ora») e il riepilogo con eventi (visto solo lo stato vuoto); su Linux anche «Oggi». Opzioni di una domanda (una per riga), pannelli a tutta altezza e testo del collegamento sono corretti ([prova](../desktop/README.md#correzioni-di-finitura-dellinterfaccia), sessioni finte): da rivedere con Claude vero e su Windows e Linux. Il minuto su una macchina pulita. Il tetto di 500 eventi su una giornata di lavoro vera. Cronologia dopo il riavvio del daemon (per scelta non esiste). Lettura ad alta voce del riepilogo: dal pulsante «Leggi il riepilogo» (solo a richiesta), provata con la voce finta e `cargo test`; da ascoltare con Piper su un Mac. Distribuzione sui tre sistemi. |

## Milestone

Le versioni sono obiettivi proposti. Le fasi del [piano tecnico](PLAN.md) descrivono
il lavoro di implementazione e possono avanzare in parallelo.

| Obiettivo | Quando possiamo considerarlo raggiunto |
| --- | --- |
| 0.2 · Pillola e identità | La pillola Pixel resta stabile e utilizzabile da mouse e tastiera. Il passaggio tra app, la chiusura, il trascinamento e il ritorno al centro funzionano senza rubare il focus né intercettare clic esterni. |
| 0.3 · Primo avvio e sessioni | Su una macchina pulita si arriva alla prima sessione o a una demo in circa un minuto. Il pulsante + permette di scegliere progetto e agente. Claude e Codex mostrano le capacità effettivamente disponibili. |
| 0.4 · Conversazione e storia | Dettatura (facoltativa), invio confermato, risposte alle domande e riepiloghi funzionano con più sessioni. Posso cercare gli eventi di oggi (dall'avvio del daemon: la cronologia non va su disco) e distinguere i dati mancanti. Nessun costo in dollari nell’interfaccia (decisione del 18 dicembre 2026). |
| 1.0 · Distribuzione | Installazione, aggiornamento, diagnosi e ripristino provati su Linux, macOS e Windows 11. Verificati accessibilità, errori, permessi e materiali dimostrativi sulla build distribuita. |

### Ordine di lavoro

- **P0.** Stabilità e focus, primo avvio, sessioni reali, consegna affidabile. Prima prova:
  Windows 11 + plugin VS Code, poi terminale e app desktop (decisione del 19 dicembre 2026).
  Provare subito l’invio gestito.
- **P1.** Consolidare l’identità Pixel, rispondere alle domande e costruire la cronologia.
  La dettatura resta secondaria; la lettura a voce è in pausa. Per «Cosa è successo mentre ero via?» partire
  dagli eventi locali e indicare lavori finiti, blocchi, decisioni in attesa. Nessuna spesa stimata: l’interfaccia non mostra costi.
- **P2.** Aggiornamenti automatici, diagnosi e riparazione di hook o connessione.
  Valutare un companion iPhone per vedere chi aspetta lontano dalla scrivania.
- **P3.** Personalizzazione avanzata degli avatar.

**Primo avvio desiderato.** Installo l’app e un personaggio mi accoglie nella pillola.
Nidō rileva Claude Code e Codex, spiega i permessi e mi propone quali collegare.
Posso scegliere la voce e provare il microfono oppure saltare il passaggio.
Se non ho agenti disponibili, parte una demo su richiesta. Nessuna compilazione,
comando da terminale o configurazione manuale del socket.

**Concentrazione.** Scegliere quali eventi interrompono il lavoro tra permessi, errori
e blocchi, completamenti, tutti o nessuno. In silenzioso le richieste restano consultabili.
Gli annunci vocali automatici restano disattivati all’inizio.

**Collaudo Linux di `7560a9b`.** In Chrome con `desk-mock`, Invio ed Esc aprono e
riducono la pillola mantenendo il focus su «Mostra sessioni». Da riprovare il primo clic
su «Fissa in alto al centro» durante l’apertura. Il [registro desktop](../desktop/README.md#linux-nel-container)
distingue queste prove dai controlli nativi ancora aperti.

### Limiti noti e lavoro posticipato

- **Versioni di Claude Code.** Nidō dipende da parti non documentate di Claude Code e questo cambia spesso.
  Dal contratto 1.11 il daemon dice la versione di ogni sessione (letta dal transcript) e quella installata
  (`claude --version`), e se è tra quelle provate: `2.1.346`, `2.1.352`, `2.1.353`, le sole con una prova
  reale scritta qui o nel [registro desktop](../desktop/README.md). In Impostazioni → Claude Code e nei dettagli
  di una sessione una riga dice che la versione non è provata; nella pillola non compare nulla. Provato con
  test Go (confronto, transcript, eseguibile finto) e vitest, e nel browser con `agentctl desk-mock`; **non con
  il daemon e un Claude Code veri**, e il campo `version` del transcript non è documentato. L'elenco si
  aggiorna a mano quando una nuova versione ha una prova reale.

- **Wayland: posizione e primo piano.** Su Wayland una finestra non sceglie dove stare né se
  restare sopra le altre: lo decide il compositore. Con Weston (headless) l'app parte e mostra le
  sessioni, ma la pillola non è centrata in alto. Su X11 funziona ([prova](../desktop/README.md#finestra-tauri-nativa-su-linux-ubuntu-2404)).
  È un **limite noto** e non blocca lo sviluppo. **Lavoro posticipato**, da riprendere dopo una prova
  su una macchina vera con GNOME o KDE:
  1. provare l'app su GNOME e KDE reali e annotare dove finisce la pillola;
  2. valutare di avviarla come app X11 (XWayland) quando c'è Wayland: costa poco, ma può sfocare con
     la scala frazionaria e non risolve le scorciatoie globali;
  3. valutare `layer-shell` (overlay ancorato in alto al centro): funziona su KDE, sway e Hyprland,
     non su GNOME, e richiede lavoro nativo in Rust.

- **Sessione già aperta prima degli hook** (fatto per Claude, contratto 1.8, `tracking: seen`). Il
  daemon legge l'elenco delle sessioni aperte di Claude Code, che non è documentato: la sessione compare
  subito, con lavora o ferma, titolo e token, e riceve il testo nella casella. Approvazioni, domande e
  subagenti arrivano solo con gli hook. Codex resta escluso.
- **Primo avvio di Claude Code in una cartella nuova** (milestone 0.3, passo 1: fatto per le sessioni
  avviate con `agentctl run`). Claude chiede tema e fiducia, con «No, esci» preselezionato, prima di
  poter eseguire un hook. Ora `agentctl run` si annuncia al daemon (contratto 1.3, `pendingRuns`) e,
  dopo 8 s di silenzio, la pillola dice «Claude non ha ancora risposto: guarda il terminale». Provato
  con Claude Code vero su Linux ([dettagli](../desktop/README.md#sessione-avviata-ma-muta-milestone-03-passo-1)).
  Resta aperto: la finestra nativa, macOS e Windows 11, e il primo avvio guidato che accompagna la
  persona (passo 4 del piano, ora fatto in parte: vedi sotto). Un terminale avviato a mano o l'app desktop di Claude non si annunciano.
- **Capacità prima della sessione** (milestone 0.3, passo 3: fatto per il rilevamento). Impostazioni →
  «Claude Code» e «Codex» dicono cosa si può fare prima di una sessione (contratto 1.4,
  `server.agents`). Per Codex ogni «sì» è «da verificare» finché non c'è una prova con Codex vero. «Non
  trovato» non vuol dire «non installato»: un daemon avviato da un'app può avere un `PATH` più corto
  ([dettagli](../desktop/README.md#strumenti-trovati-e-capacità-prima-della-sessione-milestone-03-passo-3)).
- **Primo avvio guidato** (milestone 0.3, passo 4: fatto in parte). L'app parte sul daemon finto, quindi
  al primo avvio dice «Stai guardando una demo» e offre «Usa i miei agenti». Con un daemon vero che trova
  Claude Code o Codex senza hook globali, propone di installarli: prima «Mostra cosa cambia» (prova a
  vuoto), poi «Installa gli hook», con copia di sicurezza fatta dal daemon. Se non trova nessuno dei due,
  lo dice e offre la demo. Non c'è ancora un passo per il microfono (una riga dice che è facoltativo e
  si imposta dopo) e nessun giro guidato dentro la finestra. Dalla prima prova su Windows 11: chiusa
  la scheda il pannello restava aperto, senza un ritorno visibile alla pillola. Ora l'app torna alla
  pillola da sola, se il pannello l'aveva aperto lei (provato con vitest su un trasporto finto, non
  nella finestra nativa). Provato: daemon vero su una cartella di
  configurazione temporanea, interfaccia in Chromium con il daemon finto; **non** provato: finestra
  Tauri nativa, macchina pulita, macOS, Windows, Codex
  ([dettagli](../desktop/README.md#primo-avvio-guidato-milestone-03-passo-4)).
- **Pulsante «+»** (milestone 0.3, passo 2: fatto in parte). Vista estesa: strumento e cartella, poi
  `agentctl open-terminal`. Provato su Linux con Claude Code vero (terminale xterm in Xvfb): la sessione
  compare dopo 1 s e un invio diretto arriva. Non provato: la finestra Tauri nativa, macOS, Windows 11,
  Codex, la cartella non fidata, e il messaggio con **due** sessioni candidate. Nessun selettore nativo di
  cartelle. Nella demo non apre niente
  ([dettagli](../desktop/README.md#pulsante--milestone-03-passo-2)).
- **Errore dopo la chiusura della sessione** (milestone 0.4). Se la sessione si chiude subito (per
  esempio `claude -p`), l'avviso di errore sparisce con lei. Da decidere con la cronologia degli
  eventi ([piano 0.4](PLAN.md#10-milestone-04--conversazione-e-storia-piano)).
- **Sidecar orfano.** Se l'app viene uccisa, il suo mock resta vivo e il riavvio si collega ai dati
  vecchi. Riguarda soprattutto chi sviluppa. Posticipato.
- **Test Go su Linux.** `go vet ./... && go test ./...` passa su Linux (Debian, util-linux `script`),
  senza `zsh` installato. I due test che usano `script`
  (`TestLiveSessionsFindsAHandStartedClaude`, `TestWatchedHandStartedSession`) usano già la sintassi
  di util-linux su Linux e girano. Del test `TestCompletionFromEachScript` i sotto-casi `zsh` vengono
  saltati se `zsh` non c'è; con `zsh` installato girano, ma non sono stati provati qui. Nessun
  codice di produzione toccato.
- **Più monitor, Windows 11, macOS con la build Pixel, Codex, app desktop di Claude, `.deb` su una
  macchina pulita, focus sulla finestra dell'agente.** Non provati: vedi lo
  [stato delle prove](#stato-delle-prove).

## Prossima verifica

Il primo traguardo è **Windows 11 + plugin Claude per VS Code** (sistema principale del manutentore,
decisione del 19 dicembre 2026). Linux resta per lo sviluppo quotidiano. Ripetere i controlli sulla
stessa revisione in sessioni dedicate, registrando separatamente i risultati di ogni sistema.

1. Su Windows 11 aprire **Impostazioni → «Prova guidata»**: accompagna nelle cinque prove importanti e prepara un
   riepilogo da copiare, senza dati di lavoro, che separa «verificato da Nidō» da «detto da te». Un riepilogo fatto con
   la demo dice «FINTA» e non cambia la tabella qui sopra.
   Per il resto seguire [windows-prove.md](windows-prove.md), a partire dalle prove di base e poi dalla
   prova 18 (VS Code): nome della sessione, permesso approvato da Nidō, invio, «Porta in primo piano».
   Poi terminale e app desktop di Claude, locale e cloud. **Invio nel plugin senza `agentctl run`** (casella
   su Windows, scritta il 21 dicembre 2026 secondo la documentazione di Claude Code, mai provata con la pipe
   vera): prova 19. Se la pipe non accetta la riga di autenticazione o il suo nome non è quello che l'hook
   vede, la sessione resta «solo copia» o risponde `fallback: check`; serve il registro della prova.
2. Su macOS Intel aprire due sessioni Claude Code di prova, una gestita e una già attiva.
   Aprire un subagente, ridurre con bozza o permesso pendente e cliccare subito nell’altra app.
   Verificare anche trascinamento, ricentraggio e schermo intero.
3. Cambiare finestra prima della conferma. Verificare che un solo messaggio arrivi alla
   sessione selezionata. Se la destinazione sparisce o è ambigua, conservare la bozza.
   Copia, focus e incolla non attestano la consegna. L’approvazione di un permesso resta separata.
4. Una prova minima con Codex su Mac è facoltativa. Per il [pilot](VOICE-PILOT.md) serve Claude Code;
   Codex fa parte dell’obiettivo di prodotto e non blocca il pilot.
5. Registrare qui build, sistema, client, tipo di prova e risultato quando cambia lo stato.
   Conservare i dettagli riproducibili nel [registro delle verifiche desktop](../desktop/README.md).
