# Prove di Nidō su Windows 11

Cosa c'è già: il daemon con Claude Code vero su un Windows 11 vero (fase 0, 13 dicembre: hook, permessi, domande,
subagenti, [rapporto](phase0/report.md#windows-11-verifica-del-daemon)) e l'app compilata e avviata in una macchina
virtuale senza Claude Code (19 dicembre, [registro](../desktop/README.md#windows-11-in-macchina-virtuale)).
L'app intera con Claude Code vero è stata provata solo in una macchina virtuale, con RSCode al posto di VS Code
([risultati](../desktop/README.md#windows-11-in-macchina-virtuale-prove-con-claude-code-e-rscode-19-dicembre-2026)).
**Sul PC di lavoro e con VS Code non è ancora stata provata.** Questa è la lista delle prove, in
ordine: se una delle prime tre fallisce, fermati lì e segna l'errore. Usa una cartella di prova senza dati di
lavoro (per esempio `C:\nido-prova\alfa` e `C:\nido-prova\beta`).

## 0. Cosa serve sul PC

In PowerShell (salta quello che hai già):

```powershell
winget install Git.Git
winget install GoLang.Go
winget install OpenJS.NodeJS.LTS
winget install Rustlang.Rustup
winget install Microsoft.VisualStudio.2022.BuildTools
winget install Kitware.CMake
winget install LLVM.LLVM
```

Nel programma di installazione dei Build Tools scegli **«Sviluppo di applicazioni desktop con C++»**. CMake e LLVM
servono solo per la dettatura. WebView2 in Windows 11 c'è già. Chiudi e riapri PowerShell alla fine.

## 1. Compilare

```powershell
git clone https://github.com/iamstedes/nido.git
cd nido\desktop
npm ci
npm run sidecar
npm run tauri build -- --debug --no-bundle --features voice-audio,voice-whisper-rs,voice-download
```

`voice-download` scarica il modello di whisper al primo uso (circa 490 MB per `small`) e lo tiene solo se
l'hash è quello fissato nel codice. L'app è `src-tauri\target\debug\nido.exe`, con `agentctl.exe`
accanto.

### Installer

`npm run tauri build -- --bundles nsis` (con le stesse `--features` se vuoi la dettatura) crea
`src-tauri\target\release\bundle\nsis\Nido_<versione>_x64-setup.exe`: per utente, senza amministratore, **non
firmato**, in italiano o in inglese secondo la lingua di Windows. Nome, icona e immagini stanno in
`desktop/src-tauri/tauri.windows.conf.json` e `desktop/src-tauri/installer/`. La cartella è `Nido`, senza «ō»,
perché il percorso finisce negli hook di Claude e un percorso con quel carattere non è provato.

La disinstallazione **non toglie gli hook**: prima lancia
`& "$env:LOCALAPPDATA\Nido\agentctl.exe" uninstall-hooks claude`.

**Provato il 21 dicembre 2026:** installer creato su Linux con `cargo-xwin`; le prime due pagine viste in Wine, in
italiano e in inglese. L'installazione completa, la disinstallazione e l'app **non sono provate su Windows**.
Per la dettatura, da Linux servono Clang 19 o successivo e il runtime C++ statico per tutto (`+crt-static`,
`build.windows.staticVCRuntime: false` e whisper.cpp con `/MT`).

## Prova guidata: le cinque prove importanti

Dentro Nidō: **Impostazioni → «Prova guidata» → «Comincia»**. Non parte mai da sola. Mostra una prova per volta e
copre le righe 5–6, 11, 12, 18 e 19 della tabella qui sotto, nella parte che riguarda queste azioni:

1. apri una sessione e Nidō la vede (per il primo giro: plugin Claude di VS Code);
2. rispondi da Nidō a un permesso;
3. rispondi a una domanda a scelta;
4. manda un messaggio con due sessioni aperte, cambiando finestra;
5. «Porta in primo piano».

La guida osserva e basta: invii, approvi e rispondi tu, con i soliti pulsanti. Puoi saltare una prova, uscire e
riprendere dalle impostazioni, anche dopo aver chiuso Nidō.

- **«Verificato da Nidō»** è solo ciò che dicono gli eventi: la sessione è comparsa, il permesso è stato deciso da
  qui, la domanda si è chiusa, il daemon dà il messaggio per consegnato.
- **«Detto da te»** è il resto: quante volte è arrivato il messaggio, se l'altra sessione l'ha ricevuto, quale
  finestra è venuta avanti. Un messaggio partito non basta mai per dire «riuscita».
- **«Non possibile qui»** è un limite che Nidō conosce. Nel plugin di VS Code è atteso per la domanda (si legge, si
  risponde in Claude) e, se la casella non funziona, per l'invio (solo copia).

Alla fine premi **«Copia il riepilogo»** e incollalo dove tieni gli esiti. Contiene sistema, versioni di Nidō e di
Claude Code, stato degli hook, tipo di sessione, esito e motivo di ogni prova. Non contiene testi, comandi, titoli,
cartelle, percorsi, nomi o identificativi, e Nidō non lo spedisce. Con la demo c'è scritto «FINTA»: non vale come prova.
Se il daemon è compilato con `npm run sidecar`, la sua versione è «dev»: aggiungi tu il commit.

**Stato: la guida è provata solo con vitest e in Chromium con `agentctl desk-mock`, non con Claude Code vero né su
Windows.** Le altre righe della tabella si compilano ancora a mano.

## Prove

Segna **ok**, **no** o **non provata**, e per i «no» copia il messaggio di errore. Non copiare il token degli hook.

| # | Prova | Atteso | Esito e note |
|---|---|---|---|
| 1 | La compilazione finisce | nessun errore | |
| 2 | L'app si apre e la pillola si vede | pillola sopra le altre finestre | |
| 3 | Al primo avvio premi «Usa i miei agenti» | l'app si collega al daemon vero (è il punto più a rischio: il collegamento usa un socket unix mai provato su Windows) | |
| 4 | «Mostra cosa cambia», poi «Installa gli hook di Claude Code». Valgono per **tutte** le sessioni Claude del PC | «Fatto: hook scritti in …» | |
| 5 | Pulsante **+** sulla cartella `alfa` | si apre Windows Terminal con Claude, e la sessione compare in Nidō | |
| 6 | Seconda sessione su `beta`. Scrivi un messaggio per `alfa`, passa a un'altra finestra, premi «Invia» | arriva **una volta** ad `alfa`, niente a `beta` | |
| 7 | Scrivi per `beta`, chiudi la sua sessione, premi «Invia» | la bozza resta, nessuno riceve il testo | |
| 8 | Apri `claude` a mano in un terminale e mandagli un messaggio da Nidō | senza la prova 19 **solo copia**; con gli hook installati e la prova 19, invio diretto | |
| 9 | Aggiungi a `$PROFILE` la funzione qui sotto, apri un terminale nuovo, scrivi `claude`, invia da Nidō | invio diretto | |
| 10 | Sessione nell'app desktop di Claude | compare al primo messaggio; segna se l'invio c'è | |
| 11 | Fai chiedere a Claude un permesso | compare anche in Nidō e il tuo clic vale | |
| 12 | Fai fare a Claude una domanda a scelta singola e usa «Scegli» | la risposta arriva giusta | |
| 13 | «Oggi» e «Cosa è successo mentre ero via?» dopo un paio di lavori | gli eventi ci sono e si leggono bene | |
| 14 | Dettatura: tieni premuta la scorciatoia con un'altra finestra davanti, di' una frase con un termine inglese | bozza giusta, inviata solo se premi «Invia» | |
| 15 | Premi e rilascia senza parlare | nessuna bozza | |
| 16 | Finestra: passa il puntatore sugli animaletti; scala dello schermo al 150%; secondo monitor se c'è | nome sull'animaletto giusto, niente finestre tagliate | |
| 17 | Chiudi il daemon e usa Claude | Claude lavora normalmente | |
| 18 | Sessione nel plugin Claude di VS Code: fai lavorare Claude, poi fagli chiedere un permesso | compare in Nidō; segna come si chiama la sessione, se il permesso si approva da Nidō, se l'invio c'è e se «Porta in primo piano» apre la finestra di VS Code giusta. Con la sessione ancora aperta lancia `agentctl.exe desk-diagnose --out nido-diagnosi.txt` e allega il file | |
| 19 | **Casella su Windows** (invio senza `agentctl run`). Hook installati (prova 4). Apri **dopo** gli hook una sessione nel plugin Claude di RSCode/VS Code (poi, in prove separate, `claude` a mano e l'app desktop). Fai fare a Claude un primo lavoro, così gira un hook. Da Nidō invia «prova casella uno» alla sessione. Poi con due sessioni aperte, passa a un'altra finestra e invia ancora. Poi riprendi la sessione (`claude --resume`) e invia ancora. Con `claude --version` ≥ 2.1.234 | la sessione mostra «invia» (`desk-diagnose`: `sendVia: inbox`); il messaggio arriva **una volta** alla sessione scelta e a nessun'altra; Claude lo legge come messaggio di un'altra sessione; dopo la ripresa l'invio funziona solo dopo il suo primo hook. Segna: il percorso della pipe in `/status` («Peer address», senza token), se compare `fallback: check`, se `sessions/<pid>.json` ha `messagingSocketPath`. **Mai copiare il token.** | |

Funzione per la prova 9 (`notepad $PROFILE`; `agentctl` deve essere nel `PATH`, altrimenti scrivi il percorso
completo):

```powershell
function claude { agentctl run claude @args }
```

Con i criteri predefiniti di Windows (`Get-ExecutionPolicy` dice `Restricted`) il profilo **non si carica** e
PowerShell lo dice all'apertura del terminale. Scrivilo nell’esito della prova 9, senza cambiare il criterio;
si può comunque inviare aprendo la sessione dal **+** (prova 5) o scrivendo `agentctl run claude`. Allargare
il criterio è una scelta di chi usa il PC
([dettagli](desk-protocol.md#invio-diretto-agentctl-run)).

## Alla fine

Con la sessione VS Code ancora aperta, lancia `agentctl.exe desk-diagnose --out nido-diagnosi.txt` e allega il file: dice come Nidō vede le sessioni (hook, processi, capacità, ultimi eventi). È di sola lettura e non contiene prompt, risposte, titoli delle sessioni né il token degli hook; dai un'occhiata prima di inviarlo.

Se non vuoi tenere Nidō su quel PC, togli gli hook (`agentctl.exe uninstall-hooks claude`) e la riga aggiunta a `$PROFILE`.

Con gli esiti, scrivi anche la versione di Windows, di Claude Code (`claude --version`) e quale terminale hai usato.
