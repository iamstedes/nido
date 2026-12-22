# Nidō: contesto per Impeccable

Questo file serve solo a Impeccable (vedi [docs/design-references/impeccable.md](../../docs/design-references/impeccable.md)).
Non sostituisce [docs/PRODUCT.md](../../docs/PRODUCT.md), che resta la fonte per visione, milestone e
stato delle prove. Se i due non concordano, vale `docs/PRODUCT.md`. Qui non c'è nessuna notizia
sullo stato del lavoro, così non invecchia.

## Platform

web

(L'interfaccia è una pagina Svelte dentro una finestra Tauri 2 su Linux, Windows 11 e macOS. Non è
un'app nativa iOS o Android.)

## Users

Chi lavora ogni giorno con più agenti AI di programmazione (Claude Code, Codex) e vuole capire con
uno sguardo chi lavora e chi aspetta una risposta, senza cercare la finestra giusta.

## Goals

- Vedere a colpo d'occhio le sessioni, i subagenti, i costi e i permessi in attesa.
- Approvare o negare un permesso, o rispondere a una domanda, dalla pillola.
- Dettare un'indicazione a voce, controllare il testo e il destinatario, e confermare l'invio.

## What the interface is

Una pillola scura e discreta in alto al centro dello schermo, sempre in primo piano e su una finestra
trasparente. Si apre in un pannello con elenco, dettagli e bozza vocale. Il suo contenuto principale
sono i personaggi Pixel e piccoli indicatori di stato. Non è un sito web e non ha
pagine di marketing.

## Constraints

- Durante la chiusura il centro della pillola resta fermo.
- Il passaggio del mouse lascia chiuso il pannello. «Riduci» ed Esc conservano la bozza.
- Nessuna azione cambia destinatario mentre l'utente lo sta scegliendo.
- Un invio avviene solo dopo una conferma esplicita; i permessi restano separati dal testo dettato.
- Audio e trascrizione restano in locale. Nessun annuncio parlato automatico di default.
- Lo stato deve essere leggibile anche senza colore e senza animazioni, e l'interfaccia rispetta
  «Riduci movimento» e «Riduci trasparenza».
- Accanto a un'azione si mostra il limite che la riguarda, per esempio «Invio diretto non
  disponibile per questa sessione».
- Per le regole di finitura (molle, durate, colore per stato, vetro) vale
  [docs/DESIGN-RULES.md](../../docs/DESIGN-RULES.md). Le sue voci «da decidere» sono ancora aperte.

## Brand commitments

- Vetro scuro, tipografia professionale e minimale (Inter e Share Tech Mono).
- Personaggi Pixel originali: un gufo arancione identifica Claude, un uccellino blu Codex, e gli
  accessori dei pulcini distinguono i ruoli.
- Il testo dell'interfaccia è in italiano e dice, dal lato dell'utente, che cosa fa una cosa.

## Terminology

- **Pillola**: la finestra compatta in alto al centro.
- **Sessione**: un agente aperto da Nidō, in un terminale o nell'app desktop di Claude.
- **Bozza**: il testo dettato, modificabile, prima dell'invio.
- **Invio diretto**: la consegna del testo alla sessione scelta, distinta da copiare negli appunti o
  portare in primo piano la finestra.
