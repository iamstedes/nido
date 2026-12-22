# deck-voice

La voce di Nidō. Su richiesta dice a che punto è una sessione e legge l'ultima
risposta di un agente. Prepara come bozza il testo dettato e lo manda solo quando glielo dici. Se
la accendi, annuncia anche gli eventi del daemon (Fase 4). La parte in entrata è il prototipo della
Fase 5. È una crate Rust autonoma: ha un `[workspace]` vuoto nel proprio `Cargo.toml` e la sessione
di integrazione la collegherà all'app Tauri.

Il perimetro del pilot è in [`docs/VOICE-PILOT.md`](../../../docs/VOICE-PILOT.md) e questa crate lo
segue:

- gli annunci automatici sono spenti di default;
- stato e lettura dell'ultima risposta sono due azioni distinte;
- il testo dettato diventa una bozza modificabile, con destinatario e invio esplicito;
- le approvazioni a voce sono post-pilot: c'è un'opzione, spenta di default.

Il contratto con il daemon è in [`docs/desk-protocol.md`](../../../docs/desk-protocol.md); i tipi che
servono alla voce sono in `src/types.rs`.

## Cosa fa

**Annunci automatici (spenti di default).** Con `QueueConfig.auto_announce` a `false` (il
default) gli eventi `journal` servono solo a tenere traccia dei permessi aperti e chiusi, e la voce
dice soltanto quello che l'utente chiede. Quando l'utente li accende esplicitamente
(`QueueConfig::announcing()`, impostazioni dell'app), gli eventi diventano frasi in italiano:

| Evento | Frase (default) |
|---|---|
| `needs_you` (permesso) | "Il programmatore di checkout api chiede il permesso di eseguire enne pi emme test." |
| `needs_you` (domanda, input, errore) | "L'agente principale di checkout api ti fa una domanda." … |
| `task_done` | "Il task principale di checkout api è finito, in un minuto e cinque secondi. Costo: quindici centesimi." |
| `subagent_done` | "L'esploratore ha finito: mappa i percorsi di retry dei pagamenti." |
| più `subagent_done` vicini | "Tre subagenti di checkout api hanno finito." |
| `subagent_started`, `session_ended` | spenti per default, si accendono dalla configurazione |

Regole della coda (`src/queue.rs`):

- un annuncio alla volta, con almeno 300 ms di silenzio tra due;
- priorità `needs_you` > `task_done` > `subagent_done`; le risposte ai comandi vocali passano prima di tutto;
- i `subagent_done` aspettano 700 ms e vengono fusi con gli altri in coda, anche con quelli arrivati
  mentre la voce parlava;
- `permission_closed` (o un evento `permission` non più `open`) toglie dalla coda gli annunci di
  quella richiesta e interrompe quello in corso, se riguarda lei; un `needs_you` arrivato dopo la
  chiusura viene ignorato;
- al massimo 12 annunci al minuto (`needs_you` escluso); quello che aspetta troppo viene scartato
  (`subagent_done` dopo 20 s, `task_done` dopo 60 s, `needs_you` dopo 2 minuti);
- **silenzioso**: non annuncia niente; **muto** (per un tempo o fino a nuovo ordine): interrompe e
  scarta, ma risponde ai comandi vocali;
- "ripeti" ripete l'annuncio in corso o l'ultimo;
- eventi e motivi di `needs_you` da annunciare, costo sì/no, tempi e limiti sono in `QueueConfig`
  (serde: si carica da TOML o JSON).

**Eventi `speaking`.** `VoiceService` (`src/service.rs`) chiama un callback con
`VoiceEvent::Speaking(SpeakingEvent { node_id, state })` all'inizio e alla fine di ogni annuncio,
per ogni nodo che "parla" (più nodi per una raffica fusa). `SpeakingEvent` si serializza già come
`{"nodeId": "...", "state": "start" | "end"}`: l'app lo inoltra come evento Tauri `voice://speaking`.

**Frasi.** Sono in [`voice/it.toml`](voice/it.toml) (incluso nel binario): ruoli, frasi per evento,
azioni per strumento (`Bash` → "eseguire {comando}", `Edit` → "modificare {file}"…), risposte ai
comandi e un lessico di pronuncia. Un file dell'utente con le stesse tabelle sovrascrive solo le chiavi
che contiene (`Templates::italian_with_overrides`); un segnaposto sconosciuto è un errore.

**Pronuncia.** Prima di essere letti, titoli, cartelle e comandi passano da `src/pronounce.rs`:
`npm` → "enne pi emme", `src/auth/session.test.ts` → "session punto test punto ti esse",
`refreshToken` → "refresh Token", `checkout-api` → "checkout api", flag e URL accorciati, numeri in
lettere. Numeri, durate e costi in italiano sono in `src/italian.rs` ("ventitré", "un'ora e tre
minuti", "un dollaro e quarantanove").

**Comandi vocali.** `commands::parse` trasforma una trascrizione in un `Command`:

| Detto | Comando |
|---|---|
| "a che punto siamo?", "a che punto siamo con il checkout?", "come va il login?", "stato" | `Status { query }` |
| "leggi l'ultima risposta", "leggimi la risposta", "cosa ha risposto?" | `ReadLast` |
| "stop", "fermati", "basta così" | `Stop` |
| "scrivi: …", "digli che …", qualsiasi altra frase | `Text` (diventa una bozza) |
| "invia", "invialo", "manda il messaggio" | `Send` (invia la bozza) |
| "conferma", "sì" / "annulla", "no", "lascia stare" | `Confirm` / `Cancel` |
| "porta in primo piano", "mostrami la finestra", "focus" | `Focus` |
| "silenzio", "zitto", "silenzio per cinque minuti", "per mezz'ora" | `Silence { duration }` |
| "riattiva la voce", "puoi parlare" | `Unmute` |
| "ripeti", "come?", "cosa hai detto?" | `Repeat` |
| *post-pilot:* "approva", "consenti", "procedi" | `Approve` |
| *post-pilot:* "nega", "rifiuta", "nega perché i test sono lenti" | `Deny { message }` |
| *post-pilot:* "approva tutto", "approvali tutti" | `ApproveAll` (chiede conferma) |

Un comando deve essere tutta la frase, a parte riempitivi e cortesie: "approva e poi lancia i test"
è testo libero, non un'approvazione. Il parser tollera maiuscole, accenti, punteggiatura, riempitivi
("ehm", "allora", "per favore"), una o due lettere sbagliate nelle parole lunghe ("aprova") e le frasi
che whisper inventa sul silenzio ("Sottotitoli creati dalla comunità Amara.org"), che danno `None`.
"Sì" e "no" da soli valgono solo come conferma o annullamento, mai come approvazione.

`router::Router` trasforma il comando in azioni per l'app.

- **Stato** (`Action::Status`). Se c'è una ricerca, risponde per le sessioni la cui cartella o il
  cui titolo la contiene; altrimenti per il nodo selezionato. Se più sessioni corrispondono, anche
  dello stesso progetto, chiede quale con `Action::ChooseSession` e "Ci sono due sessioni: …
  Quale intendi?". Gli stati possibili sono: al lavoro, aspetta te, ha finito, fermo, non
  disponibile.
- **Lettura dell'ultima risposta** (`Action::ReadAnswer`, poi `Router::readback` →
  `Action::Readback`). È un'azione separata dallo stato e si ferma con "stop". Senza il daemon 1.1 la
  fonte è `Node.lastMessage`, un'anteprima di al massimo 1000 caratteri:
  la voce lo dice ("Ho solo un'anteprima dell'ultima risposta di …") e `preview: true` lo segnala
  all'app. Il codice non viene letto ("qui c'è del codice, non lo leggo") e i segni di Markdown
  vengono tolti. `ReadSource::Final` è pronto per la risposta intera, che dal contratto 1.1 si
  chiede con `GET /desk/v1/nodes/{id}/answer` (`plain` è il testo da leggere, `complete` dice se è
  intera). L'app la collega in `desktop/src-tauri/src/voice/`, e `Input::Readback` segna la frase
  perché l'app emetta `voice://readback`.
- **Dettatura** (`Action::Draft`). Il testo dettato diventa una bozza con il destinatario, cioè il
  nodo selezionato in quel momento, e l'app la mostra modificabile (`edit_draft`,
  `retarget_draft`, `discard_draft`). L'invio (`Action::SendText`) parte solo con "invia" o
  "conferma", oppure con il pulsante dell'app (`send_draft`), e va sempre al destinatario della
  bozza, anche se nel frattempo è stato selezionato un altro nodo. Se il destinatario non è stato
  scelto o non c'è più nell'albero, la bozza resta e la voce chiede di selezionarlo di nuovo. Il
  testo non va mai alla finestra in primo piano. "Inviato." lo dice l'app, e solo quando il daemon
  conferma `sent`: il ripiego `fallback: clipboard` è una copia dichiarata, non una consegna.
- **Approvazioni a voce** (post-pilot). Sono spente di default (`RouterConfig.voice_approvals`):
  "approva", "nega" e "approva tutto" ricevono solo "Le approvazioni a voce non sono attive:
  rispondi dal deck." Con l'opzione accesa producono `Decide` con `Decision { by: "voice" }` sul
  permesso aperto del nodo selezionato; se non c'è un nodo selezionato e c'è un solo permesso
  aperto, si usa quello. "Approva tutto" aspetta "conferma" per 15 s e approva solo le richieste
  ancora aperte. Dettare testo non approva mai niente.
- **Altre azioni**: `Focus`, `Mute`/`Unmute`/`Repeat`/`StopSpeaking` per il servizio, e `Say` con
  la risposta da dire.

## Motori

| | Trait | Implementazioni |
|---|---|---|
| Sintesi | `tts::TtsEngine` (`synth(text) -> Pcm`) | `PiperTts`: il programma `piper` lanciato per frase (`--model … --config … --output_raw`, testo su stdin, PCM 16 bit su stdout), con timeout e senza finestra di console su Windows; `SilentTts`: silenzio lungo quanto la frase (test, macchine senza Piper) |
| Uscita audio | `audio::AudioSink` | `RodioSink` (feature `playback`); `TimedSink`: non suona, ma dura quanto l'audio |
| Riconoscimento | `stt::SttEngine` (`transcribe(&Pcm) -> String`) | `WhisperCli`: `whisper-cli -m <modello> -l it -nt -np --prompt <comandi> -f <wav>` su un WAV temporaneo a 16 kHz; `WhisperRs` (feature `whisper-rs`): whisper.cpp nel processo, modello caricato una volta; `FixedStt` per i test |
| Microfono | — | `capture::PushToTalk` (feature `capture`, cpal): `start()` a tasto premuto, `stop() -> Pcm` al rilascio, al massimo 30 s |

Cambiare motore vuol dire scrivere un'altra implementazione del trait. `vad::Vad` taglia il silenzio
prima e dopo la registrazione e scarta quelle senza voce, così whisper non trascrive il silenzio.
`stt::ModelSize::recommend(cpu, memoria, gpu)` sceglie `base`, `small` o `medium`.

**Voci e modelli** si scaricano al primo uso (`assets::ensure`, `ensure_voice`), in un file `.part`
rinominato solo se lo SHA-256 torna; accanto al file resta `<file>.sha256`, controllato a ogni avvio.
Con un hash fissato nella configurazione il file deve corrispondere; senza, la policy `RequirePinned`
(default) rifiuta il download e `TrustOnFirstUse` tiene quello che arriva la prima volta. Il download
HTTPS è nella feature `download` (ureq + rustls, rispetta `HTTPS_PROXY`); dove salvare i file lo
decide l'app (la cartella dati di Tauri). `assets::ITALIAN_VOICES` elenca le voci in ordine di
preferenza: `it_IT-serena-high`, `it_IT-paola-medium`, `it_IT-riccardo-x_low`.

## Feature

| Feature | Cosa aggiunge | Serve per compilare |
|---|---|---|
| (nessuna) | tutto tranne audio, microfono, download e whisper-rs | — |
| `playback` | `audio::RodioSink` | su Linux gli header ALSA (`libasound2-dev`) |
| `capture` | `capture::PushToTalk` | idem |
| `download` | `assets::HttpFetcher` | — |
| `whisper-rs` | `stt::WhisperRs` | `cmake` e `clang` (compila whisper.cpp) |

## Provarla

```sh
cargo test                       # nessuna scheda audio, microfono, rete o modello
cargo clippy --all-targets --all-features

# in un altro terminale, il daemon finto
cd backend && go build -o agentctl ./cmd/nido/agentctl && ./agentctl desk-mock --speed 4

cargo run --example demo                         # stampa le frasi con i tempi
cargo run --example demo -- --annunci            # con gli annunci automatici
cargo run --example demo -- --approvazioni       # con le approvazioni a voce (post-pilot)
cargo run --example demo -- --socket <percorso del socket del mock>
cargo run --features playback --example demo -- --piper piper --voice it_IT-paola-medium.onnx
```

Il demo si collega a `/desk/v1/events` (TCP o socket unix, con riconnessione e `Last-Event-ID`),
e stampa ogni evento, la frase detta, gli eventi `voice://speaking` e la latenza dall'arrivo
dell'evento. Le righe scritte su stdin fanno da trascrizioni:

- "a che punto siamo?" e "leggi l'ultima risposta" leggono lo stato e l'anteprima dall'albero;
- una frase libera stampa la BOZZA con il destinatario, e "invia" la manda a `/nodes/{id}/text`
  (il demo dice se il daemon l'ha inviata o se è solo una copia negli appunti);
- "primo piano" chiede il focus-target;
- con `--approvazioni`, "approva" manda `POST /desk/v1/permissions/{id}` con
  `{"decision":"allow","by":"voice"}`.

Il nodo "selezionato" è quello dell'ultimo `needs_you`, oppure quello scelto con `:sel <nodeId>`.
Senza `--voice` (o `DECK_VOICE_PIPER_MODEL`), o se Piper non parte, usa `SilentTts`.

## Integrazione nell'app

Fatta in `desktop/src-tauri/src/voice/` (eventi e comandi in `docs/desk-voice-app.md`). Lo schema:

1. Il client SSE dell'app passa `journal` e `permission` a `VoiceHandle::journal` / `::permission`
   (`sse::Parser` e `sse::decode` si possono riusare).
2. Il callback di `VoiceService::start` inoltra `VoiceEvent::Speaking` come `voice://speaking`.
3. Impostazioni → `Input::SetConfig` (gli annunci automatici si accendono con
   `auto_announce: true`, una scelta esplicita dell'utente), `SetSilent`, `SetVolume`;
   approvazioni a voce → `Router::set_config`. Muto dalla tray → `Input::Mute`.
4. Push-to-talk: scorciatoia globale → `PushToTalk::start/stop` → `Vad::trim` → `SttEngine` →
   `commands::parse` → `Router::route`, con il nodo selezionato, i nodi del `tree`
   (`sse::DeskEvent::Tree { nodes, .. }` oppure `readout::nodes_from_tree`) e `Tree.permissions`.
5. Smistamento delle azioni:
   - `Draft` mostra l'anteprima modificabile con il destinatario e un pulsante Invia
     (`Router::send_draft`); `DraftDiscarded` la nasconde;
   - `SendText` va al daemon: l'app dice "Inviato." solo con `status: "sent"`, mentre `fallback`
     va mostrato come copia;
   - `Status`, `Readback` e `Say` vanno a `VoiceHandle::send(Input::Reply { text, node_id })`;
     `StopSpeaking` va a `Input::Skip`;
   - `Focus` e `Decide` vanno al daemon (`Decide` solo con le approvazioni a voce accese).

## Cosa resta da verificare

- **Risposta finale completa.** Collegata: l'app chiede `GET /desk/v1/nodes/{id}/answer` (contratto
  1.1) e la legge con `ReadSource::Final` (`Router::readback`, `readout::readback_for`); se il
  daemon dà solo un'anteprima o un testo tagliato, la voce lo dice. Il daemon vero va provato con
  una sessione Claude reale.
- **Consegna al destinatario giusto.** Il router manda il testo solo al nodo della bozza, ma che
  arrivi una volta alla sessione prevista (due sessioni aperte, cambio di finestra) va provato
  sull'app e sul daemon veri.

- **H10, la voce `it_IT-serena-high`.** Non l'ho potuta controllare: dal container la rete non
  raggiunge il catalogo delle voci Piper. Nel catalogo che conosco ci sono `it_IT-paola-medium` e
  `it_IT-riccardo-x_low`; non sono sicuro che `serena` esista. La voce è configurabile
  (`PiperConfig.model`, `assets::piper_voice(id)`) e la lista di preferenza prova `serena-high`,
  poi `paola-medium`. Da fare: guardare `voices.json` di rhasspy/piper-voices, scegliere la voce
  e **fissare gli SHA-256** dei suoi `.onnx` e `.onnx.json` (il catalogo dà solo MD5).
- **SHA-256 dei modelli whisper** (`ggml-base/small/medium.bin`): da fissare allo stesso modo.
- **Piper vero**: protocollo provato con un finto `piper` (script di shell). Da provare con il
  binario reale su Windows e macOS: i nomi dei flag (`--output_raw`, `--length_scale`) sono quelli
  di Piper in C++; un'altra build si adatta con `extra_args`. Latenza: Piper carica la voce a ogni
  frase; se sui due PC si superano gli 1,5 s del criterio della Fase 4, il passo successivo è un
  processo Piper persistente.
- **whisper**: `WhisperRs` compila (whisper.cpp incluso) ma non è stato eseguito con un modello;
  `WhisperCli` è provato con un finto `whisper-cli`. Precisione dei comandi e tempi (criteri della
  Fase 5) sono da misurare sui due PC.
- **Audio e microfono reali**: `RodioSink` e `PushToTalk` compilano su Linux, ma il container non ha
  né scheda audio né microfono. Su macOS servono `NSMicrophoneUsageDescription` e l'entitlement del
  microfono nell'app.
- **Windows e macOS**: nessuna build provata; il codice specifico è solo `CREATE_NO_WINDOW` per i
  processi esterni e la ricerca di `piper.exe`/`whisper-cli.exe`.
