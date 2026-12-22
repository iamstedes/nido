# Riferimento di design: apple-design

> **Stato: riferimento da leggere, non regola.** Nidō non copia la skill nel repo e non la
> installa per nessuno. Le regole di finitura di Nidō stanno in [DESIGN-RULES.md](../DESIGN-RULES.md)
> (approvata il 18 dicembre 2026; le voci «da decidere» restano aperte).

## Fonte e licenza

| | |
| --- | --- |
| Repo | <https://github.com/emilkowalski/skills> |
| File | `skills/apple-design/SKILL.md` (un solo file, 291 righe, 17 sezioni) |
| Commit letto | `82d613b20ae1ef6e8c1951232d8f8edabf784f95` |
| Letto il | 18 dicembre 2026, per intero |
| Licenza | MIT, «Copyright (c) 2026 Emil Kowalski» (file `LICENSE` del repo, stesso commit) |

La licenza copre il testo della skill. Se un giorno il file si copia nel repo, va copiato con la
licenza accanto. Per ora non si copia.

## Cos'è

Una skill per agenti (Claude Code e simili) che raccoglie, per il web, i principi di interfaccia e
di movimento «fluido» di Apple. Il file dichiara come fonti i talk WWDC: *Designing Fluid
Interfaces* (2018), *The Details of UI Typography* (2020), *Designing Audio-Haptic Experiences* e
*Principles of Great Design* (indicato dal file come WWDC 2026). **Non ho verificato i talk**: ho
letto solo come li riassume la skill.

Dal file letto: non scarica né cita le pagine delle Human Interface Guidelines. Il solo link
esterno è alla pagina di esempi dell'autore. Le sezioni sono: risposta immediata, manipolazione
diretta, interrompibilità, molle, passaggio di velocità, proiezione della quantità di moto,
coerenza spaziale, indizio nella direzione del gesto, bordi elastici, dettagli dei gesti,
fluidità dei fotogrammi, materiali e profondità, feedback multimodale, movimento ridotto,
tipografia, otto principi di progetto, processo.

Il testo è scritto per pagine web e usa la libreria Motion (`motion`, `framer-motion`) negli
esempi. **Nidō non dipende da quella libreria**: `desktop/package.json` ha Svelte 5 e le API di
Tauri, non Motion. Gli esempi vanno tradotti, e non aggiungo dipendenze in questa PR.

## A cosa serve in Nidō

Serve per decidere, a mano, tre cose sulla pillola: il movimento, il vetro, il movimento ridotto.

| Sezione della skill | Dove tocca Nidō | Regola in DESIGN-RULES |
| --- | --- | --- |
| §4 Molle (smorzamento 1,0 di base; rimbalzo solo se il gesto aveva slancio) | apertura e chiusura della pillola (`reveal` in `Pill.svelte`), ingrandimento del personaggio (`PillStrip.svelte`) | 1 · Molle invece di curve; 2 · Durate |
| §3 Interrompibilità (partire dal valore a schermo; mai bloccare l'input) | `reveal` si inverte sul posto; PRODUCT.md chiede che la chiusura lasci il centro fermo | 4 · Niente che si sposti |
| §7 Coerenza spaziale (uscire dalla stessa strada da cui si è entrati; origine ancorata) | il pannello nasce in alto al centro (`transform-origin: top center`) | 4 |
| §12 Materiali e profondità (vetro come livello, mai due vetri chiari impilati, il materiale «si materializza») | `.island` in `Pill.svelte`: sfocatura, sfondo, ombra | 5 · Ombra e vetro |
| §14 Movimento, trasparenza e contrasto ridotti | `prefers-reduced-motion`, `prefers-reduced-transparency`, `prefers-contrast` già gestiti in `Pill.svelte` | 5 e 6 |
| §13 Feedback e §16 «Simplicity», «Craft» | uso generale per giudicare cosa togliere | 6 · Tutto il resto tolto |

## Quando usarlo

- Quando si decide **come** si muove o si rende una superficie della pillola: apertura, chiusura,
  ingrandimento, pannelli, vetro.
- Quando si rivede una modifica al vetro o al movimento ridotto.
- Come lista di domande da farsi, prima di scegliere un numero. La skill dà anche valori (per
  esempio rispondenza 0,3–0,4 s, smorzamento 1,0), ma **sono valori di Apple per i gesti
  sul tocco**: per Nidō vanno decisi in DESIGN-RULES, non copiati da qui.

## Quando NON usarlo

- **Gesti, trascinamento, slancio, bordi elastici** (§2, §5, §6, §9, §10). La pillola si usa con
  il mouse e la finestra si sposta con la regione di trascinamento di Tauri
  (`data-tauri-drag-region`, solo quando non è bloccata al centro). Non c'è un gesto da inseguire a 1:1.
- **I personaggi Pixel.** Cambiano fotogramma a scatti (`frameMs = 80`), per scelta. Le molle e la
  fluidità della skill non si applicano. Per le pose vale Pixelcore (vedi `AGENTS.md`).
- **Tipografia** (§15). Nidō usa Inter e Share Tech Mono con corpi fissi in pixel; la skill
  chiede unità `rem` e il font di sistema. È una scelta di prodotto, non un errore.
- **Principi di prodotto** (§16). Le regole di interazione di Nidō stanno in
  [PRODUCT.md](../PRODUCT.md) (per esempio: «nessuna azione cambia destinatario mentre l'utente la
  sta scegliendo»). Se la skill dice altro, vale PRODUCT.md.
- **Voce, sessioni, permessi.** Non c'entra niente: non va usata per decidere su quelli.
- Nelle sessioni su daemon, protocollo o voce non serve: la skill parte da sola solo se la
  richiesta combacia con la sua descrizione, ma conviene non invocarla lì.

## Dove non è d'accordo con le regole di Nidō

DESIGN-RULES è approvata (18 dicembre 2026) ma i punti toccati qui sono tutti voci **da decidere**: finché
non sono decise, questi non sono violazioni, sono differenze da risolvere lì. Nessuno è stato visto su un desktop vero; vengono dal confronto fra i due testi.

1. **Rimbalzo senza gesto.** La skill: rimbalzo solo dopo un gesto con slancio, «un menu che appare
   con dissolvenza che rimbalza sembra sbagliato». Nidō: l'ingrandimento del personaggio al
   passaggio del mouse usa `cubic-bezier(.2,1.42,.4,1)` (supera 1) senza alcun gesto di slancio.
   Tocca la regola 1.
2. **Movimento ridotto.** La skill: sostituire con dissolvenze brevi, «non vuol dire nessun
   feedback». Nidō: con `prefers-reduced-motion` ogni animazione e transizione della pillola va a
   zero e `reveal` dura 0 ms. Tocca la regola 6.
3. **Oscillazioni lente.** La skill: evitare oscillazioni lente e ripetute vicino a 0,2 Hz. Nidō:
   `breathe` dura 1,8 s con `alternate`, quindi un ciclo di 3,6 s (circa 0,28 Hz). È vicino alla
   soglia. Tocca la regola 6.
4. **Il vetro «si materializza».** La skill: animare insieme sfocatura e scala. Nidō: `reveal`
   anima opacità e scorrimento di 10 px, non la sfocatura. Non è una contraddizione: è una
   differenza da decidere nella regola 5.

## Come installarla, se si vuole

**In questa PR non è installato niente.** Le strade sono tre; la scelta è del responsabile.
Il comando di una sola skill è copiato dalla guida `--help` del CLI (`skills`), non l'ho eseguito.
Il README del repo di origine descrive le altre due.

| Strada | Comando | Vantaggi | Svantaggi |
| --- | --- | --- | --- |
| **A. Solo apple-design, copiata** (consigliata) | `npx skills@latest add emilkowalski/skills --skill apple-design --agent claude-code --copy` | una sola skill di 23; il file resta una copia ferma al momento dell'installazione; stesso schema di Pixelcore in `AGENTS.md` | nessun aggiornamento automatico; il file rimanda a `../animation-performance/SKILL.md`, che non viene copiato |
| **B. Tutto il repo o il plugin** | `npx skills@latest add emilkowalski/skills`, oppure in Claude Code `/plugin marketplace add emilkowalski/skills` e `/plugin install emil@emilkowalski` | aggiornamenti, e la skill `animation-performance` raggiungibile | 23 skill, molte fuori tema (React Native, la libreria di toast Sonner, `mobile-native`); con il plugin i nomi diventano `/emil:...` |
| **C. Leggerla senza installarla** | aprire `SKILL.md` al commit sopra, oppure `npx skills use emilkowalski/skills@apple-design` | niente da installare | non parte da sola quando serve |

Da sapere prima di scegliere A o B:
- Il CLI, di base, installa nel progetto e può scrivere un file di blocco (`skills-lock.json`) e
  mandare un evento di telemetria. Le opzioni `--no-lockfile`, `--no-telemetry` e `--gitignore`
  esistono (da `--help`). **Non ho verificato quali file crea davvero** perché non l'ho eseguito.
- Se installata, la skill parte da sola quando una richiesta combacia con la sua descrizione (gesti,
  molle, vetro, movimento ridotto). Il file non dice come invocarla a mano: il README dice
  solo che le skill del plugin hanno il prefisso `/emil:`. `/apple-design` da solo **non è verificato**.
- Senza richiesta, la skill risponde con una sola frase di benvenuto (§ «Initial Response»).
- **Non usare varianti che scarichino le pagine HIG di Apple.** Questa non lo fa.

## Verificato e non verificato

| | |
| --- | --- |
| Verificato | repo, licenza, commit e percorso del file (clonato e letto l'18 dicembre 2026); le 23 skill del repo (`--list`, senza installare); le opzioni del CLI (`--help`); le sezioni della skill (lette per intero); i valori di Nidō citati (letti in `desktop/src/`) |
| Non verificato | i talk WWDC; l'effetto di installare la skill in un progetto reale; l'invocazione `/apple-design`; cosa scrive il CLI nel repo; qualunque effetto della skill sulla pillola in esecuzione |
