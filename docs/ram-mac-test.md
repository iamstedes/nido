# Prova della memoria sul Mac

Procedura per misurare quanta RAM usa Nidō su un Mac vero e per confrontare la qualità della
dettatura tra il modello whisper completo (`small`) e quello quantizzato (`small-q5_1`), oggi
predefinito. Su Linux (PR #64): modello caricato 478 MB (`small`) e 195 MB (`small-q5_1`), daemon a
riposo 20 MB. Su un Mac Intel la sezione 2 è stata eseguita il 19 dicembre 2026: l'esito è in fondo.

Annotare: modello del Mac, processore (Intel o Apple), versione di macOS, commit della build.

## 1. Build

Dal ramo della PR, con whisper.cpp dentro l'app e il download del modello:

```sh
cd desktop
npm ci && npm run sidecar
npm run tauri build -- --bundles app --features voice-audio,voice-whisper-rs,voice-download
```

È una build **release**: la RAM di una build `--debug` non è quella che avranno le persone. Servono
`cmake` e i Command Line Tools di Xcode (vedi `docs/voice-mic-test.md`). L'app è in
`src-tauri/target/release/bundle/macos/`.

Prima di avviarla:

- nelle impostazioni (`~/Library/Application Support/dev.nido.desktop/settings.json`, ad app
  chiusa) `"daemonMode": "serve"`, così gira il daemon vero e non quello finto della demo; in
  alternativa «Usa i miei agenti» dalla scheda di primo avvio;
- `"whisperSize"` assente o `""`: l'app scarica `ggml-small-q5_1.bin` (190 MB) al primo avvio;
- due sessioni Claude Code aperte, come nella prova della dettatura.

## 2. Memoria in cinque momenti

Lo script `desktop/scripts/mem-mac.sh` stampa la memoria di ogni processo di Nidō: l'app, il daemon
(`agentctl`), i processi WebKit della finestra ed eventualmente `whisper-cli`. Riporta due numeri:
RSS e «footprint», che è il valore della colonna «Memoria» di Monitoraggio Attività. Ogni misura si
aggiunge a `mem-mac.log` nella cartella da cui lo si lancia.

I processi WebKit di Nidō non portano il suo nome: lo script li riconosce perché nascono dopo la
baseline. Per questo, **prima della baseline, chiudere Safari, Mail e le altre app che mostrano
pagine web**, e non aprirle durante la prova.

| Passo | Cosa fare | Comando |
|---|---|---|
| 0 | Nidō chiuso, altre app web chiuse | `scripts/mem-mac.sh baseline` |
| 1 | Avviare Nidō, aspettare che il modello sia scaricato e la voce pronta (circa 1 minuto dopo) | `scripts/mem-mac.sh avvio` |
| 2 | Aprire l'elenco delle sessioni e l'ispettore di una, poi tornare alla pillola | `scripts/mem-mac.sh pannelli` |
| 3 | Dettare una frase (tenere premuto ⌘⇧Spazio, parlare, rilasciare), attendere la bozza, scartarla | `scripts/mem-mac.sh dopo-dettatura` |
| 4 | Non dettare per 6 minuti | `scripts/mem-mac.sh dopo-pausa` |
| 5 | Lasciare Nidō aperto un'ora di lavoro normale con le sessioni vere | `scripts/mem-mac.sh dopo-un-ora` |

Cosa ci si aspetta:

- al passo 1 l'app **non** contiene il modello: la sua memoria è quella della sola interfaccia;
- al passo 3 l'app cresce di circa 200 MB (modello `small-q5_1` caricato) più quello che resta dello
  stato di calcolo;
- al passo 4 torna vicino al passo 1;
- il daemon resta intorno a 20–30 MB in tutti i passi; se cresce molto dopo un'ora, annotarlo.

Il log dell'app è in `~/Library/Logs/dev.nido.desktop/`; la riga utile è
`voice: speech model loaded in … ms`. Il rilascio dopo la pausa (`deck-voice: speech model released
after 300s unused`) va su stderr e non nel file: si vede solo avviando l'app dal Terminale. Il
passo 4 lo verifica comunque, perché la memoria deve scendere.

Lo script non è stato provato su un Mac, ma solo su Linux con processi finti. In particolare non è
verificato il formato di `footprint`: se la colonna mostra `-`, leggere la colonna «Memoria» di
Monitoraggio Attività per gli stessi PID e annotarla a mano.

## 3. Qualità: `small-q5_1` contro `small`

Le stesse frasi con i due modelli, dette dalla stessa persona nello stesso posto. Per ogni frase,
annotare il testo della bozza così com'è e il tempo dal rilascio del tasto alla bozza.

1. «A che punto siamo?»
2. «Scrivi: aggiungi il test del logout.»
3. «Rinomina la funzione e aggiorna i test che la usano.»
4. «Controlla che npm run build passi anche senza il refresh token.»
5. «Apri la pull request su main e chiedi la revisione.»

Primo giro con il modello predefinito (`small-q5_1`). Poi chiudere Nidō, mettere `"whisperSize":
"small"` nelle impostazioni, riavviare (scarica `ggml-small.bin`, 488 MB, se non c'è già) e ripetere
le cinque frasi. Ripetere anche il passo 3 della sezione 2 con `small`, per avere la differenza di
memoria sullo stesso Mac.

Esito da riportare: quante frasi sono identiche tra i due modelli, quali parole sbaglia solo
`small-q5_1`, la differenza di tempo. Se `small-q5_1` sbaglia frasi che `small` riconosce, il
modello predefinito va riportato a `small` (una riga in `default_size`,
`desktop/src-tauri/src/voice/engines.rs`).

## Esito del 19 dicembre 2026 (Mac Intel)

MacBook Pro 16,1, Intel i7-9750H, 16 GB, macOS 26.7.4. Build release di `de09594`,
`daemonMode: serve`, modello predefinito `small-q5_1`. Eseguita la sezione 2; la sezione 3 no.
Footprint in MB (colonna «Memoria» di Monitoraggio Attività), dallo script:

| Momento | App | Daemon | WebKit (GPU + Networking + WebContent) | Totale |
|---|---|---|---|---|
| Avvio | 34 | 12 | 46 | circa 92 |
| Dopo i pannelli | 35 | 37 | 76 | circa 148 |
| Dopo la dettatura | 232 | 36 | 100 | circa 368 |
| Dopo 6 minuti di pausa | 46 | 34 | 84 | circa 165 |
| Dopo un'ora | 51 | 35 | 78–85 | circa 165–172 |

- Il modello si carica alla dettatura (242–281 ms) e si libera dopo 300 s senza usi: tre
  caricamenti e tre rilasci nella prova. L'app passa da 35 a 232 MB e torna a 46 MB.
- Il daemon sale da 12 a 34–37 MB dopo l'uso dei pannelli e resta lì per un'ora.
- Prima della misura «dopo la dettatura» sono state fatte altre azioni nell'interfaccia: la crescita
  di WebKit non va attribuita solo alla dettatura.
- «A che punto siamo?» è stata trascritta correttamente.
- Lo script funziona su macOS, colonna footprint compresa.

Non misurato o incerto: il confronto con `small` (qualità e memoria: i 478 contro 195 MB restano
misure Linux); il picco durante la trascrizione (whisper.cpp dichiara circa 524 MB di buffer di lavoro
oltre al modello; dal 20 dicembre l'encoder lavora solo sulla durata dell'audio più un margine e su Linux il
picco scende da 680 a 394–562 MB, vedi [voice-mic-test.md](voice-mic-test.md)); Apple Silicon. Dopo un'ora compare un secondo processo WebKit Networking da 7 MB che
potrebbe essere di un'altra app, da qui l'intervallo. In due misure c'è un processo in più sotto
`Nidō.app` da meno di 1 MB, di origine non accertata (forse un comando di `agentctl` lanciato
dall'app).

## 4. Dove riportare i risultati

Le righe di `mem-mac.log` e le frasi della sezione 3 nella PR o nelle prove del
`desktop/README.md`, tenendo separati Mac Intel e Apple Silicon. Togliere dal log percorsi e nomi
personali prima di incollarlo.
