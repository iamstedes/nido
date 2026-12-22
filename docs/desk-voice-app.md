# Voce nell'app: interfaccia tra core Tauri e UI

Specifica di lavoro per collegare la crate `desktop/crates/deck-voice` all'app. La divide in due:
il **core** (Rust, `desktop/src-tauri/src/voice/`) e la **UI** (Svelte, `desktop/src/`). Chi cambia
un nome o un campo qui lo concorda con l'altra parte e aggiorna questo file nella stessa PR.

Regole di prodotto (da `docs/VOICE-PILOT.md` e `AGENTS.md`):

- annunci automatici **spenti** di default; approvazioni a voce spente (post-pilot);
- la dettatura diventa una **bozza** modificabile con il destinatario visibile; si invia solo con
  un'azione esplicita. Se il destinatario sparisce o non è univoco, la bozza resta e si chiede di
  sceglierlo di nuovo. Mai invio o incolla nella finestra attiva;
- stato e lettura della risposta sono azioni separate; la lettura usa
  `GET /desk/v1/nodes/{id}/answer` (contratto 1.1) e dice se è solo un'anteprima;
- audio e trascrizione restano sul computer.

## Eventi (core → UI)

| Evento | Payload | Quando |
|---|---|---|
| `voice://speaking` | `{ nodeId: string \| null, state: "start" \| "end" }` | inizio e fine di ogni frase detta (annuncio, risposta, lettura); `nodeId` è l'agente di cui si parla, per l'animazione; `null` per una frase senza agente (risposta a un comando, annuncio di progetto): nessuna animazione di nodo |
| `voice://draft` | `{ text, nodeId \| null, target \| null, needsTarget: bool }` oppure `null` | la bozza cambia **dal core**: dettata, destinatario perso (dal `tree` o da un `404`), `null` dopo un invio `sent` o uno scarto a voce. Dopo `fallback` la bozza resta. **Nessun eco** dei cambi fatti dalla UI (`voice_edit_draft`, `voice_retarget_draft`, `voice_discard_draft`), tranne quando il core sposta il destinatario: un subagente diventa l'agente principale della sessione, e la bozza arriva con `nodeId` e `target` del root |
| `voice://listening` | `{ state: "start" \| "end" \| "error", message?: string }` | microfono acceso e spento, subito alla pressione e al rilascio; la trascrizione segue a parte (una alla volta, in ordine), e un suo errore arriva dopo come `error` (`message` in italiano, da mostrare) |
| `voice://readback` | `{ nodeId, state: "start" \| "end" \| "stopped", preview: bool }` | lettura di una risposta; `stopped` se interrotta (`voice_stop`, "stop", push-to-talk) |
| `voice://status` | `VoiceStatus` (sotto) | all'avvio, quando cambiano i motori e dopo `voice_settings` |
| `voice://choose` | `{ nodeIds: string[] }` | "a che punto siamo con X?" corrisponde a più sessioni: la UI le evidenzia e fa scegliere (poi `voice_select`) |
| `voice://sent` | `{ nodeId, result: TextResult \| null, error: { status, message } \| null }` | solo per gli invii **detti a voce** ("invia", "conferma"), che non passano da un comando. `result` è come quello di `voice_send_draft` (con `copied`/`copyError`, sotto) |

`target` è l'etichetta del destinatario composta dal core (`cartella · titolo (Claude|Codex)`)
quando il nodo è nel `tree`; con `null` la UI la compone da sé. `needsTarget` è vero se manca il
destinatario o non è più nel `tree`.

`VoiceStatus`:

```ts
{ tts: "ready" | "missing" | "off", stt: "ready" | "missing" | "off",
  announcements: boolean, voiceApprovals: boolean,
  ptt: string,          // la scorciatoia registrata ora, "" se nessuna
  pttError?: string,    // perché non è registrata (non valida, già occupata)
  sttError?: string }   // perché stt non è pronto (modello, SHA-256, microfono) o cosa sta facendo (download)
```

`off`: la build non ha la feature audio (`voice-playback` per `tts`, `voice-capture` per `stt`).
`missing`: la feature c'è ma manca il modello, il programma (`piper`, `whisper-cli`) o il dispositivo.
Con `stt` diverso da `ready` la UI disabilita il pulsante push-to-talk e dice perché. Con `tts`
diverso da `ready` la voce gira con un motore muto e **non** emette `speaking` né `readback`:
niente "Sto parlando" per una frase che nessuno sente. `voice_status` restituisce comunque la frase.

La bozza vocale e la bozza scritta sono **la stessa**: la UI la tiene nello store (`draft`,
`store.svelte.ts`) e il core la sincronizza con `voice://draft` e con i comandi qui sotto.

## Comandi (UI → core)

Gli errori sono `{ status, message }` come per gli altri comandi (`status` 0 se locale).

| Comando | Argomenti | Ritorno | Effetto |
|---|---|---|---|
| `voice_snapshot` | — | `{ status: VoiceStatus, draft: VoiceDraft \| null, ptt: string }` | ciò che è arrivato prima dei listener |
| `voice_settings` | `{ settings: { announcements, voiceApprovals, ptt } }` | — | salva (in `settings.rs`) e applica; `ptt` è la scorciatoia globale (premuta/rilasciata), `""` per nessuna. Errore se non valida o occupata. **Solo** questo comando cambia questi tre campi: `save_settings` li ignora |
| `voice_select` | `{ nodeId \| null }` | — | il nodo selezionato nel deck: dettatura, "a che punto siamo" e "leggi" dalla scorciatoia riguardano lui |
| `voice_ptt` | `{ down: bool }` | — | push-to-talk da un pulsante della UI, come la scorciatoia |
| `voice_edit_draft` | `{ text, nodeId }` | — | testo modificato a mano. Senza bozza ne crea una per `nodeId`; con una bozza per un altro destinatario → `409` (cambiarlo è solo `voice_retarget_draft`). `text` vuoto scarta |
| `voice_retarget_draft` | `{ nodeId \| null }` | — | scelta esplicita di un nuovo destinatario |
| `voice_send_draft` | — | `TextResult` + `copied?`, `copyError?` | invio esplicito: **un** `POST …/text` al destinatario della bozza, mai ritentato da solo. `sent` cancella la bozza; `fallback: clipboard` la tiene. Con la copia nel core (`Voice::set_copy`) il core copia il testo e aggiunge `copied: bool` e, se fallisce, `copyError: string`; la voce dice «copiato» solo con `copied: true`. Senza `copied` la copia la fa la UI, e la voce dice solo che non ha potuto inviarlo. Nessuna bozza, testo vuoto o `needsTarget` → `409` senza richiesta; nodo sconosciuto al daemon → `404` e `voice://draft` con `needsTarget`; daemon irraggiungibile o timeout → errore, la bozza resta |
| `voice_discard_draft` | — | — | scarta |
| `voice_read_answer` | `{ nodeId }` | `{ preview: bool }` | legge la risposta: `GET …/answer`, `plain`; intera solo con `complete` e `source` `hook`/`transcript`, altrimenti la dice anteprima. Senza `…/answer` (daemon 1.0) legge `lastMessage` come anteprima |
| `voice_stop` | — | — | ferma ciò che sta dicendo |
| `voice_status` | `{ nodeId \| null }` | `string` (la frase detta) | dice lo stato della sessione selezionata, o del progetto |

## Motori e impostazioni

Feature di `desktop/src-tauri` (spente di default): `voice-playback` (Piper + altoparlanti),
`voice-capture` (microfono), `voice-whisper-rs` (whisper.cpp nel processo), `voice-download`;
`voice-audio` = playback + capture, quella di una build per il pilot. `piper` e `whisper-cli` sono
programmi esterni cercati accanto all'app e nel `PATH`.

Con `voice-whisper-rs` il modello whisper non si carica all'avvio. Si carica alla prima pressione del
tasto per dettare, mentre si parla, e si libera dopo 5 minuti senza dettature (`LAZY_IDLE` in
`crates/deck-voice/src/stt.rs`). `ggml-small.bin` occupa centinaia di MB di RAM: tenerlo sempre
caricato pesava anche quando nessuno dettava. Il costo è un caricamento alla prima dettatura dopo
una pausa, che nel log appare come `voice: speech model loaded in … ms`. Se il modello non si carica
e `whisper-cli` è installato, la trascrizione passa a `whisper-cli`.

In `Settings` (`settings.rs`, modificabili con `save_settings`): `piperModel`, `piperProgram`,
`whisperModel`, `whisperProgram` (`""` = nessuno / cerca nel `PATH`), `whisperSize` (`base`,
`small`, `medium`, `base-q5_1`, `small-q5_1`; `""` = la copia quantizzata della dimensione scelta per
la macchina) e `whisperSha256` (lo SHA-256 da esigere per il
modello scaricato). Con `whisperModel` vuoto e la feature `voice-download` il modello si scarica al
primo uso nella cartella dati dell'app, ed è tenuto solo se lo SHA-256 corrisponde (fissato nel
codice per `base`, `small` e le loro copie `-q5_1`, o in `whisperSha256`); senza hash il download è rifiutato. Lingua sempre `it`. Prova su
computer veri: `docs/voice-mic-test.md`. Cambiarli riavvia i motori
della voce, tenendo bozza e impostazioni. `announcements` (default `false`), `voiceApprovals`
(default `false`) e `ptt` (default `CommandOrControl+Shift+Space`) li cambia solo `voice_settings`.

## Verifica

Senza audio né modelli (container Linux) il core gira con motori finti: i test passano dal mock
(`agentctl desk-mock`) e controllano eventi e comandi. Microfono, Piper, whisper.cpp e scorciatoia
globale vanno provati su Mac e Windows veri, e il rapporto dice cosa è stato provato davvero.
