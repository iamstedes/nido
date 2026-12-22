# Prova del microfono e del push-to-talk (Mac e Windows)

Procedura breve per la prima prova vera della voce in entrata: scorciatoia, microfono, whisper.cpp,
bozza. Nel container di sviluppo tutto questo gira solo con motori finti; qui si prova sul computer
vero. Annotare OS e versione, modello whisper, e per ogni passo «ok», «no» o cosa è successo.

## 1. Build con la voce

Le feature audio sono spente di default. Per la prova servono `voice-audio` (altoparlanti e
microfono) e `voice-download` (scarica il modello al primo uso).

```sh
cd desktop
npm ci && npm run sidecar
npm run tauri build -- --features voice-audio,voice-download
```

whisper.cpp in una di due forme:

- **`whisper-cli` esterno** (più semplice): macOS `brew install whisper-cpp`; Windows lo zip
  `whisper-bin-x64` dalle release di whisper.cpp, con `whisper-cli.exe` nel `PATH` o accanto all'app.
  In alternativa il percorso si mette in `whisperProgram` nelle impostazioni.
- **Nel processo**: aggiungere la feature `voice-whisper-rs`. Compila whisper.cpp, quindi servono
  `cmake` e un compilatore C/C++ (Xcode Command Line Tools su Mac, Visual Studio Build Tools su
  Windows).

Sul Mac il permesso del microfono vale per il **bundle** firmato `.app` (`Info.plist` con
`NSMicrophoneUsageDescription`, entitlement `com.apple.security.device.audio-input`). Con
`npm run tauri dev` la richiesta viene attribuita al terminale: va bene per una prova veloce, ma
il test del permesso si fa sull'app impacchettata.

## 2. Il modello whisper

Il modello si scarica al primo uso in `models/` dentro la cartella dati dell'app, ed è tenuto solo
se lo SHA-256 corrisponde a quello fissato. Per `base` e `small` gli hash sono fissati nel codice
(`WHISPER_SHA256` in `desktop/crates/deck-voice/src/assets.rs`); basta scegliere la dimensione:
`"whisperSize": "small"` (o `"base"`). Per `medium` l'hash non è fissato: il download viene
rifiutato e `voice://status` lo dice (`sttError`), a meno di indicarlo con `"whisperSha256"`.

Senza `whisperSize` l'app scarica la copia quantizzata (`small-q5_1`, o `base-q5_1` su una macchina
piccola), anch'essa con l'hash fissato. Misura del 19 dicembre 2026 (Linux, whisper.cpp nel processo,
4 thread): modello caricato 478 MB per `small`, 195 MB per `small-q5_1` e 70 MB per `base-q5_1`.

Durante una trascrizione whisper.cpp aggiunge memoria di lavoro, soprattutto per l'encoder. Di serie
codifica sempre una finestra di 30 secondi, anche per due parole. Dal 20 dicembre Nidō gli fa codificare
solo la durata dell'audio più circa 5 s di margine (`audio_ctx` con 256 frame di margine, sia nel
processo sia con `whisper-cli`, che riceve `-ac`).

Misure del 20 dicembre 2026, Linux, build release, `small-q5_1`, 4 thread. Picco del processo e tempo
di trascrizione con frasi lette da espeak-ng:

| Audio | 30 s interi | Margine 256 |
| --- | --- | --- |
| «A che punto siamo?» (~1 s) | 680 MB, 3,9 s | 394 MB, 0,8 s |
| frase di 6 s | 680 MB, 3,9 s | 451 MB, 1,5 s |
| frase di 15,6 s | 682 MB, 4,6 s | 562 MB, 2,9 s |

Qualità con voce vera, senza microfono: 35 frasi lette in italiano dal set `dev` di FLEURS (5–20 s) e
10 inizi di frase tagliati a 2–3 s, come un comando breve. Sulle frasi intere le parole sbagliate sono
l'8,3% con 30 s interi, l'8,8% con margine 128 e l'8,5% con 256 e 384. Sugli inizi brevi, con margine
128 due su dieci escono ripetuti («Infine. Infine.») e uno impiega 4 s invece di 0,7; con 256, 384 e
512 nessuna ripetizione. Con 64 frame anche «A che punto siamo?» di espeak-ng diventava «La che punto
siamo?».

Il margine era 128 nella prima versione. Sul Mac Intel (vedi la PR #84), con il microfono vero e
margine 128, «A che punto siamo?» è uscita ripetuta tre volte e in 5,05 s invece di 3,91; nella frase
lunga è sparita parte dell'inizio. Il picco era sceso da 807 a 549 MB e da 814 a 675 MB. Il margine 256
sul Mac non è ancora stato provato.

Provata e scartata la flash attention: toglie altri 120–240 MB ma raddoppia il tempo sulla CPU e cambia
parole nelle frasi lunghe.

La qualità di `small-q5_1` contro `small` con una voce vera non è ancora stata confrontata: le frasi lette da espeak-ng sono uscite simili, ma da quella voce
sintetica non si può giudicare. Per tornare al modello completo: `"whisperSize": "small"`. Chi ha già
`ggml-small.bin` nella cartella dei modelli scarica la copia quantizzata al primo avvio; il vecchio
file resta su disco e si può cancellare.

In alternativa si può scaricare il file a mano, controllarlo con `shasum -a 256 ggml-small.bin`
(Windows: `Get-FileHash ggml-small.bin`) e indicarlo con `"whisperModel": "<percorso>"`.

Con `voice-whisper-rs` il modello entra in memoria solo alla prima pressione del tasto e ne esce dopo
5 minuti senza dettature. Da annotare nella prova: il tempo di `voice: speech model loaded in … ms`
nel log; se la prima frase arriva in ritardo rispetto alle successive; la memoria dell'app (Monitoraggio
Attività o Gestione attività) prima della prima dettatura, subito dopo e dopo 5 minuti di pausa. Sul
Mac la procedura completa, con uno script che misura ogni processo, è in `docs/ram-mac-test.md`.

Le impostazioni sono in `settings.json` nella cartella di configurazione dell'app
(`dev.nido.desktop`: su macOS in `~/Library/Application Support/`, su Windows in
`%APPDATA%\`). Si cambiano ad app chiusa. Confrontare `base` e `small` (VOICE-PILOT): annotare per
entrambi il tempo dal rilascio del tasto alla bozza.

Solo il modello passa dalla rete, una volta. L'audio resta sul computer: nessun servizio esterno.

## 3. Permesso del microfono

**macOS (Intel, macOS 26).**

1. Avviare l'app. La prima pressione della scorciatoia apre la richiesta di sistema con il testo di
   `NSMicrophoneUsageDescription`. Rispondere «Consenti».
2. Se la richiesta non compare: Impostazioni di Sistema → Privacy e sicurezza → Microfono, l'app
   deve esserci ed essere attiva. Per riprovare da zero: `tccutil reset Microphone dev.nido.desktop`.
3. Rifiutare una volta di proposito: la pressione deve dare un errore leggibile nella UI
   (`voice://listening` con `error`), non un'app bloccata.

**Windows 11.**

1. Impostazioni → Privacy e sicurezza → Microfono: «Accesso al microfono» e «Consenti alle app
   desktop di accedere al microfono» attivi.
2. Spegnere il secondo interruttore e premere la scorciatoia: errore leggibile, nessun blocco.
   Riaccenderlo e riavviare l'app.

## 4. Scorciatoia e dettatura

Scorciatoia di default: `CommandOrControl+Shift+Space` (⌘⇧Spazio sul Mac, Ctrl+Maiusc+Spazio su
Windows). Si cambia dalle impostazioni della voce.

Con due sessioni Claude Code aperte, una selezionata nel deck:

1. Le impostazioni della voce mostrano `stt` pronto e la scorciatoia registrata.
2. Tenere premuto, dire «a che punto siamo?», rilasciare: indicatore di ascolto acceso e spento
   subito, poi lo stato della sessione selezionata.
3. Tenere premuto e dettare «scrivi: aggiungi il test del logout»: compare la **bozza modificabile
   con il destinatario visibile**. Non parte niente finché non si invia.
4. Passare a un'altra finestra o scheda, poi «invia» (o il pulsante Invia): il testo arriva **una
   volta** alla sessione della bozza, non a quella in primo piano. Con una sessione che non accetta
   l'invio diretto: copia dichiarata, bozza tenuta, niente incollato.
5. Dire «approva» (approvazioni a voce spente): solo una risposta, nessuna bozza, nessuna
   decisione. «Approva e poi lancia i test» diventa una bozza, non un'approvazione.
6. Premere e rilasciare senza parlare: niente bozza, niente testo inventato.
7. Tenere premuto mentre la trascrizione precedente è in corso: il microfono si riaccende subito e
   la seconda frase non va persa.
8. Tenere premuto oltre 30 secondi: la registrazione si ferma a 30 s.
9. Cambiare la scorciatoia in una già usata da un'altra app: la UI mostra `pttError`.
10. Tenere premuto il tasto a lungo: la ripetizione automatica del tasto non deve riavviare la
    registrazione.

Da annotare: latenza rilascio → bozza, frasi italiane e termini tecnici sbagliati (nomi di repo,
«npm», «refresh token»), e se la scorciatoia funziona con l'app in secondo piano e a schermo intero.
