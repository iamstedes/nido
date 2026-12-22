# Riferimento di design: Impeccable

> **Stato: riferimento per la passata finale prima di un rilascio. Non fa parte del lavoro di
> ogni giorno.** Nidō non installa Impeccable per nessuno. Le regole di finitura di Nidō stanno in
> [DESIGN-RULES.md](../DESIGN-RULES.md) (approvata il 18 dicembre 2026; le voci «da decidere» restano aperte).

## Fonte e licenza

| | |
| --- | --- |
| Repo | <https://github.com/pbakaus/impeccable> |
| Commit letto | `e27f603ee6259fd7a7bc1429b9006a1bb3f16bca` (README letto per le parti su comandi, rilevatore e installazione, non riga per riga) |
| CLI provato | `impeccable` 4.13.16, da `npx` |
| Documentazione | pagine su `impeccable.style/docs`: *Automatic design checks*, *Run a detector scan*, *Context files*, *Configuration & ignores* |
| Letto e provato il | 18 dicembre 2026 |
| Licenza | Apache-2.0 (file `LICENSE` del repo, stesso commit) |

Nessun file di Impeccable è copiato nel repo. Con Apache-2.0, se un giorno si copiasse codice o
testo, vanno mantenuti licenza e avvisi.

## Cos'è

Un insieme di comandi per agenti (`/impeccable …`, in Codex `$impeccable …`) per rivedere e
rifinire interfacce web, più un rilevatore da terminale (`impeccable detect`) con regole fisse,
senza modello e senza chiave API. Secondo il README: 24 comandi e 63 regole.

I comandi che servono a Nidō sono quelli di revisione e di chiusura:

| Comando | Cosa fa (dal README) |
| --- | --- |
| `/impeccable critique <bersaglio>` | revisione di usabilità con punteggio, con le cose da sistemare in ordine |
| `/impeccable audit <bersaglio>` | rapporto tecnico su accessibilità, prestazioni, temi e adattamento, con livelli da P0 (blocca) a P3 (rifinitura) |
| `/impeccable polish <bersaglio>` | ultimo passaggio prima del rilascio |
| `npx impeccable detect <percorso o URL>` | solo il rilevatore, **funziona senza agente** |

Il README consiglia bersagli stretti: un singolo componente rivisto da vicino rende più di una
pagina intera.

## A cosa serve in Nidō

Come ultimo controllo prima di un rilascio, su due cose: un secondo parere sulla pillola (`critique`,
`audit`, `polish`) e la scansione di segnali noti (`detect`). Non decide niente: segnala. Cosa
si cambia lo stabilisce DESIGN-RULES.

## Quando usarlo

- Una volta, a fine lavoro, prima di un rilascio, su un componente alla volta (per esempio
  `desktop/src/components/Pill.svelte`).
- `detect` quando basta un controllo meccanico e non serve un agente.

## Quando NON usarlo

- **Nel lavoro quotidiano.** Per questo l'hook automatico resta spento (sotto).
- **`init` e `document`.** Scrivono `PRODUCT.md` e `DESIGN.md` (vedi «Contesto di prodotto»).
- **I comandi che cambiano lo stile** (`bolder`, `colorize`, `overdrive`, `delight`, `typeset`…)
  e **`live`**. Cambiano l'identità e il codice; `live` modifica il sorgente e riscrive le accettate.
  L'identità di Nidō sta in PRODUCT.md e in DESIGN-RULES, non in una mano di un'altra skill.
- **I personaggi Pixel, la voce, i permessi e i controlli nativi.** Fuori dal suo campo.

## Come lanciarlo, quando serve

Comandi verificati sul README, sulla guida `--help` e provati il 18 dicembre 2026 (sezione
«Cosa ho provato» per i risultati).

```bash
# Solo rilevatore: nessun agente, nessuna installazione nel repo
npx impeccable detect desktop/src/              # sorgenti
npx impeccable detect desktop/src/components/Pill.svelte   # un file
npx impeccable detect --viewport 400x600 http://localhost:5173   # pagina renderizzata

# Con un agente, dopo un'installazione scelta dal responsabile
/impeccable critique <un componente>
/impeccable audit <un componente>
/impeccable polish <un componente>
```

- Il dev server di Nidō è quello di Vite: `npm run dev` da `desktop/`, porta 5173 di default.
- Per la pagina renderizzata il rilevatore usa Chrome o Edge installati. Nel contenitore Linux in cui l'ho provato ho indicato
  il Chromium installato con `CHROME_PATH`; senza non l'ho provato.
- Codici di uscita: `0` nessun problema primario, `2` ci sono segnalazioni, `1` un bersaglio non è
  stato analizzato. `--json` per l'uso in script, `--quiet` per il solo conteggio, `--no-advisory`
  per nascondere gli avvisi.
- `--viewport` esiste (documentato); la finestra di Nidō nasce 400 × 600, il rilevatore usa
  1280 × 800 se non si dice altro. Con `400x600` **non l'ho provato**.

## L'hook automatico: come dire di no

Il README dice del suo installatore: «Accept the hook. Say yes». **Per Nidō la risposta è no.** L'hook
analizza ogni file di interfaccia a ogni modifica dell'agente (documentazione ufficiale: ganci
`PostToolUse` e `Stop`; nelle installazioni di progetto vanno in `.claude/settings.local.json`).

| Situazione | Cosa fare |
| --- | --- |
| Prima installazione | `npx impeccable install --no-hooks` |
| Aggiornamento | `npx impeccable update --no-hooks` |
| Già installato con l'hook | `/impeccable hooks status`, poi `/impeccable hooks off` |
| Un solo processo | variabile d'ambiente `IMPECCABLE_HOOK_DISABLED` (la documentazione dice che prevale sulla configurazione) |

- Spegnere l'hook **non** spegne `detect` a mano, che resta disponibile.
- **Installazione come plugin** (`/plugin marketplace add pbakaus/impeccable`, dal README): la
  documentazione dice che i plugin «possono portare i propri hook». Se l'hook parta davvero o no con
  quella via **non l'ho verificato**. Dopo un'installazione, controllare con `/hooks` in Claude Code.
- **Cosa scrive l'installatore nel repo** (cartelle delle skill, `.impeccable/…`, impostazioni di
  Claude Code) **non l'ho verificato**: non l'ho eseguito. Scegliere il tipo di installazione
  (progetto o globale) e guardare `git status` prima di fare commit.
- Telemetria: `npx impeccable telemetry status` mi ha risposto «not set yet. Nothing is sent until
  you answer … or run telemetry on/off». Per spegnerla in anticipo: `npx impeccable telemetry off`.
  La pagina sulla privacy **non l'ho letta**.

## Contesto di prodotto: `PRODUCT.md`

**Non lanciare `/impeccable init` e non creare `PRODUCT.md` nella radice.**

Prima di aggiungere `.agents/context/PRODUCT.md`, provato in una cartella temporanea con una
copia di `docs/PRODUCT.md`: `npx impeccable context` ha scelto `docs/PRODUCT.md` come contesto di prodotto (`"productPath":"docs/PRODUCT.md"`). La
documentazione elenca dove cerca, nell'ordine: radice, `.agents/context/`, `docs/`; usa la prima
cartella che contiene un contesto. Quindi:

- Senza il file nuovo, Impeccable leggerebbe la roadmap di Nidō come se fosse il suo `PRODUCT.md`. Non è nel formato
  che si aspetta (pubblico, obiettivi, `## Platform`) e senza `## Platform` assume «web».
- `/impeccable init` **scrive** quel file. Non so se aggiornerebbe `docs/PRODUCT.md` o ne creerebbe
  uno nuovo nella radice (che avrebbe la precedenza). In nessuno dei due casi va fatto.
- Un `DESIGN.md` nella radice o in `docs/` sarebbe usato dal rilevatore per controllare caratteri,
  colori, raggi e corpi del testo. Per questo `docs/DESIGN-RULES.md` ha un nome diverso e la nota
  su Awesome Design MD non si chiamerà `DESIGN.md`.

**Deciso dal responsabile il 18 dicembre 2026:** il contesto per Impeccable sta in
[`.agents/context/PRODUCT.md`](../../.agents/context/PRODUCT.md), un file corto (pubblico, obiettivi,
cos'è l'interfaccia, vincoli, impegni di marchio, termini, e `## Platform` con valore `web`: la
documentazione elenca solo `web`, `ios`, `android`, `adaptive`, e l'interfaccia è una pagina in
una finestra Tauri). Viene prima di `docs/` nell'ordine di ricerca, quindi `docs/PRODUCT.md` non
viene più usato da Impeccable.

- Il file deriva da `docs/PRODUCT.md`, `AGENTS.md` e DESIGN-RULES e dice di non avere notizie sullo
  stato del lavoro, così non invecchia. Se non concorda con `docs/PRODUCT.md`, vale quest'ultimo.
- **Provato** in una cartella temporanea con una copia di entrambi i file: `npx impeccable context`
  ora risolve `".agents/context/PRODUCT.md"` con `"platform":"web"`.
- Il file lo legge solo Impeccable. Non l'ho aggiunto ad altro e non lo uso come fonte di prodotto.
- Per il resto resta valido il divieto di `init` (potrebbe riscriverlo o crearne uno nella radice,
  che avrebbe la precedenza) e di `document`.

## Limiti

- **È pensato per pagine web.** Una finestra Tauri è una pagina dentro una finestra nativa.
- **I file `.svelte` ricevono solo regole a espressioni regolari.** L'avviso della scansione dice
  che i risultati sono «an undercount, not a clean bill of health». La documentazione propone di
  trattare `.svelte` come HTML con `detector.extensions` in `.impeccable/config.json`: non l'ho
  fatto, perché scrive nel repo.
- **Alcuni controlli girano solo sulla pagina renderizzata:** contrasto e testi piccoli. Per questo
  si punta al dev server (`http://localhost:5173`).
- **Cosa una scansione del dev server non copre in una finestra nativa** (dal confronto con quello
  che Nidō è; nessuno l'ho misurato):
  - la finestra stessa: trasparente, sempre in primo piano, senza bordi, con la regione di
    trascinamento (`desktop/src-tauri/tauri.conf.json`);
  - il vetro sopra lo sfondo reale del desktop: nel browser la pagina non sta sopra niente, quindi
    contrasto e leggibilità sul vetro non si possono giudicare;
  - il motore di rendering: il rilevatore usa Chrome o Edge; Nidō gira su WebKitGTK, WKWebView o
    WebView2, secondo il sistema;
  - il ridimensionamento della finestra (`fit`) e il comportamento su Linux/X11, macOS e Windows;
  - gli stati che richiedono un'azione (pannello aperto, permesso, bozza vocale, passaggio del
    mouse): la scansione guarda la pagina caricata. Non so se può guidarla.
- **Le regole sono generiche** (caratteri troppo comuni, gradienti, schede dentro schede). Sono
  segnali, non verdetti.
- `critique`, `audit` e `polish` sono comandi per l'agente: i loro giudizi non li ho provati.

## Cosa ho provato

Una **copia** di `desktop/src/` e di `desktop/` in una cartella temporanea fuori dal repo, il 18
dicembre 2026, con `impeccable` 4.13.16. Il repo non è stato modificato; la cartella di lavoro,
dopo la scansione dei sorgenti, conteneva solo `src/` (controllato con `ls -a`).

| Scansione | Risultato |
| --- | --- |
| `detect src/` (52 file, solo espressioni regolari) | 1 segnalazione: `overused-font`, riga 4 di `app.css` (Inter). 1 avviso: `bounce-easing`, `PillStrip.svelte` riga 69 (`cubic-bezier(.2, 1.42, .4, 1)`). |
| `detect http://127.0.0.1:5173` (dev server di Vite, Chromium con `CHROME_PATH`, 1280 × 800) | 1 segnalazione: `tiny-text`, «11px body text». Codice di uscita 2. |

Come leggerle:
- **Inter** è il carattere dell'interfaccia di Nidō, fornito con licenza OFL
  (`desktop/src/assets/fonts/`). È una scelta già presente. Se si tiene, la documentazione indica
  `npx impeccable ignores add-value overused-font Inter --reason "…"`; **scrive in
  `.impeccable/config.json`** (condiviso) o con `--local` in `config.local.json`. Non l'ho eseguito.
- **L'avviso sul rimbalzo** coincide con il punto 1 di DESIGN-RULES (l'unica curva con
  superamento di 1). Nessuna correzione in questa PR.
- **11 px**: Nidō usa corpi di 11–14 px. DESIGN-RULES non ha una regola sui testi piccoli: da
  decidere se serve.
- Su questa pagina non so quali stati della pillola erano visibili: non ho guardato lo schermo
  del browser, solo l'uscita del rilevatore.

## Dove non è d'accordo con le regole di Nidō

DESIGN-RULES è approvata (18 dicembre 2026) e questi punti toccano voci **da decidere**: non sono
violazioni, sono differenze da risolvere lì.

1. `tiny-text` suggerisce almeno 14 px; Nidō usa 11–14 px. DESIGN-RULES non decide.
2. `bounce-easing` consiglia curve esponenziali; PRODUCT.md dice «movimento breve a molla». Né
   curva esponenziale né molla è deciso in DESIGN-RULES (punto 1).
3. `overused-font` segnala Inter; Nidō la usa per scelta.

## Verificato e non verificato

| | |
| --- | --- |
| Verificato | repo, licenza e commit; comandi `detect`, `--viewport`, `--json`, codici di uscita, `--no-hooks`, `hooks off`, ordine di ricerca di `PRODUCT.md` (sulle pagine della documentazione e con `context` in una cartella temporanea, con e senza `.agents/context/PRODUCT.md`); i due risultati della tabella (eseguiti) |
| Non verificato | l'installazione (cosa scrive, con o senza `--no-hooks`); l'hook del plugin; `critique`, `audit`, `polish` su Nidō; `--viewport 400x600`; la scansione con Chrome o Edge su macOS e Windows; la privacy; cosa farebbe `init`; qualunque comportamento sulla finestra Tauri vera |
