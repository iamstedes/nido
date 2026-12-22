# Riferimento di design: Awesome Design MD (Linear)

> **Stato: documento da leggere quando si decide, non una skill da invocare.** Nel repo non c'è
> nessuna copia dei file di Linear o di Apple: qui c'è solo un riassunto e i link. Copiarli
> richiede l'OK esplicito del responsabile (vedi «Se si vuole una copia nel repo»). Le regole di
> finitura di Nidō stanno in [DESIGN-RULES.md](../DESIGN-RULES.md), approvata il 18 dicembre 2026; le voci «da decidere» restano aperte.

## Fonte e licenza

| | |
| --- | --- |
| Repo | <https://github.com/VoltAgent/awesome-design-md> |
| Commit letto | `f263c872e7ca1d41581cfee762df0017ce9018cc` |
| Letto il | 18 dicembre 2026 |
| File principale | [`design-md/linear.app/DESIGN.md`](https://github.com/VoltAgent/awesome-design-md/blob/f263c872e7ca1d41581cfee762df0017ce9018cc/design-md/linear.app/DESIGN.md), 548 righe, **letto per intero** |
| File da non usare | [`design-md/apple/DESIGN.md`](https://github.com/VoltAgent/awesome-design-md/blob/f263c872e7ca1d41581cfee762df0017ce9018cc/design-md/apple/DESIGN.md), 562 righe, **letto in parte**: descrizione, panoramica, sezione «Elevation & Depth», indice |
| Raccolta | 134 cartelle in `design-md/` (contate) |
| Licenza | MIT, «Copyright (c) 2026 VoltAgent» (file `LICENSE`, stesso commit) |

**Cosa copre la licenza, e cosa no.** La MIT è quella della raccolta di VoltAgent. Nel README, in
CONTRIBUTING e in LICENSE non ho trovato nessuna dichiarazione su marchi, grafica o
rapporto con i siti analizzati (ricerca di «trademark», «affiliat», «brand», «legal»). Quindi la
licenza **non dà alcun diritto** sul marchio, sul logo, sui caratteri o sulle immagini di
Linear o di Apple. I file descrivono lo stile di prodotti di terzi: usarli come riferimento di
metodo va bene, imitarli fino a farsi scambiare per loro no.

## Cos'è

Un file markdown, `DESIGN.md`, per sito analizzato: in testa token (colori, tipografia, raggi,
spaziature, componenti, con `version: alpha`), poi testo su panoramica, colori, tipografia,
layout, elevazione, forme, componenti, cosa fare e cosa non fare, comportamento a varie larghezze.
Sono analisi di pagine pubbliche, non specifiche ufficiali delle aziende.

Il README della raccolta consiglia di **metterlo nella radice del progetto** perché un agente lo
legga. Per Nidō **no**: un `DESIGN.md` nella radice o in `docs/` verrebbe letto come contesto di
design del progetto, per esempio da Impeccable, che lo usa per controllare caratteri, colori,
raggi e corpi del testo (vedi [impeccable.md](impeccable.md)). Per lo stesso motivo questo
documento non si chiama `DESIGN.md`.

## Perché Linear, e cosa è davvero

Riferimento principale per **pulizia e sobrietà** di una finestra scura e discreta, per questi
motivi, tutti dal file letto:

- tema scuro, superfici a gradini (`canvas`, `surface-1` … `surface-4`) con bordi da 1 px
  (`hairline`): la gerarchia sta nei gradini e nei bordi, non nelle ombre («resists drop shadows
  on dark almost entirely»);
- **un solo accento** usato con parsimonia (marchio, azione principale, anello di focus, link);
- un filo chiaro sul bordo superiore dei pannelli «sollevati»;
- Inter indicata come sostituto libero del carattere proprietario;
- griglia da 4 px e una scala di raggi con pochi gradini.

**Attenzione: descrive il sito di marketing di Linear, non la sua app.** Le pagine analizzate sono
home, `/intake`, `/pricing`, `/contact/sales`, `/build`. Il file stesso ammette, tra i limiti,
che la palette ricca dell'app (priorità, etichette) non è documentata, e che mancano gli stati
di errore dei campi. La «sobrietà dell'app» di Linear non è in questo file. Non descrive nemmeno
movimento o transizioni (nessuna occorrenza di «animation», «transition», «motion», «duration»,
«easing» o «spring»).

## Cosa prendiamo e cosa no

| Idea nel file | In Nidō | Dove cade in DESIGN-RULES |
| --- | --- | --- |
| Gerarchia con gradini di superficie e bordi da 1 px, non ombre | **Da considerare** per i pannelli interni. Nidō già li fa piatti con `1px solid var(--rule)` | 5 · Ombra e vetro |
| Un solo accento, scarso | **Da discutere.** Nidō ha l'arancione e un blu fisso per «Consenti» | 3 · Colore per stato |
| Un solo anello di focus (2 px, tinta dell'accento al 50%) | **Da considerare.** Nidō ne ha due diversi | 3 |
| Filo chiaro sul bordo superiore dei pannelli | Già presente: `inset 0 1px 0 #ffffff17` in `.island` | 5 |
| Scala di raggi con pochi gradini (4, 6, 8, 12, 16; 24 «raro») | **Da considerare.** Nidō ha 24, 14, 12, 999 e 6 px | 5 |
| Colori di Linear (lavanda `#5e6ad2`, sfondo `#010102`) | **No.** Sono il suo marchio; Nidō ha i suoi (`app.css`) | — |
| Caratteri di Linear | **No.** Sono proprietari; Nidō usa Inter e Share Tech Mono, già con licenza OFL | — |
| «Nessun secondo colore con significato» | **No, come regola.** Nidō ha bisogno di colori di stato (in lavoro, serve l'utente, errore). Il file ne ha uno solo (il verde di successo), e dice che l'app ne usa di più senza descriverli | 3 |
| «Niente ombre» | **Da decidere.** La pillola è una finestra trasparente e senza ombra di sistema: oggi l'ombra è in CSS | 5 |
| «Non arrotondare i pulsanti a pillola» | **Da decidere.** «Consenti» e «Nega» sono a pillola (999 px) | 5 |
| Layout, schermate di prodotto, prezzi, hero, margini ampi, bersagli di tocco da 40–44 px | **No.** Sono scelte di una pagina di marketing | — |

Non sono valori da copiare: il file dice come ragiona Linear, e Nidō deve decidere i suoi
in DESIGN-RULES.

## Perché non Apple

`design-md/apple/DESIGN.md` descrive un sito di marketing **fotografico**: sezioni a tutta
larghezza che alternano sfondi chiari e scuri, e la foto del prodotto come protagonista. La
descrizione del file dice «no shadows on chrome, only the one signature drop-shadow under product
imagery», e la sezione sull'elevazione conferma: **una sola ombra in tutto il sistema, applicata alle
foto**, mai a schede o pulsanti. Il solo sfondo sfocato è sulle barre fisse del sito, su un fondo
chiaro all'80%. Non c'è una pillola scura di vetro che fluttua sopra un desktop.

Per i **materiali** (vetro, sfocatura, profondità, movimento ridotto) il riferimento è la skill
`apple-design`, descritta in [apple-design.md](apple-design.md).

## Quando leggerlo

- Quando si decidono raggi, superfici dei pannelli interni, bordi, anello di focus o uso
  dell'accento, e serve un'idea sobria di confronto.
- Una volta, per orientarsi, prima di approvare le regole di DESIGN-RULES che toccano quei punti.

## Quando NON usarlo

- Per **movimento e transizioni**: il file non ne parla.
- Per **vetro e sfocatura**: non c'è una superficie come la pillola. Vedi apple-design.
- Per i **personaggi Pixel**, la voce, i permessi o la logica: fuori dal suo campo.
- Come **modello da riprodurre**: non copiare colori, caratteri, proporzioni o impaginazione di
  Linear. Nidō ha una sua identità (PRODUCT.md: vetro scuro, personaggi Pixel, gufo arancione).
- Come file da mettere nella radice o in `docs/` col nome `DESIGN.md`.

## Dove non è d'accordo con le regole di Nidō

DESIGN-RULES è approvata (18 dicembre 2026) e questi punti toccano voci **da decidere**: non sono
violazioni, sono differenze da risolvere lì.

1. **Accento.** Il file vieta un secondo accento cromatico (cita arancione, rosa e verde). Nidō ha
   l'arancione dello stato «serve l'utente» e del gufo Claude, più il blu fisso di «Consenti».
   Coincide con le incoerenze già annotate al punto 3 di DESIGN-RULES.
2. **Ombra.** Il file preferisce non avere ombre; la pillola ne ha una (`0 5px 18px #040a1838`).
   Punto 5.
3. **Raggi e pulsanti.** Il file tiene i pulsanti a 8 px e dice «don't pill-round CTAs»; Nidō ha
   pulsanti a pillola. Punto 5.
4. **Nero.** Il file dice di non usare `#000000` come sfondo; Nidō usa `#040508` per la pillola e
   `#0A0A0A` per il terminale (`--term`): non è in contrasto.

## Se si vuole una copia nel repo

**Non fatta.** Serve l'OK esplicito del responsabile, per questo: il file descrive lo stile di un
prodotto di terzi. Se arrivasse, la proposta è un file in `docs/design-references/` con un nome che
non sia `DESIGN.md` (per le ragioni sopra), la licenza MIT della raccolta accanto, e una nota che
dica che marchio e grafica non sono coperti. Il file originale resta linkato al commit letto.

## Verificato e non verificato

| | |
| --- | --- |
| Verificato | repo, licenza e commit; esistenza e percorso dei due file; numero di cartelle (134); `linear.app/DESIGN.md` letto per intero; gli estratti citati di `apple/DESIGN.md`; assenza di dichiarazioni su marchi nei tre file di licenza e README; i valori di Nidō citati (letti in `desktop/src/`) |
| Non verificato | il file `apple/DESIGN.md` riga per riga; il sito `getdesign.md`, a cui il README della cartella di Linear dice di aver spostato i dettagli; se i file riflettono il sito di Linear di oggi; il comando di controllo `npx @google/design.md lint` citato nel file; qualunque effetto di questi riferimenti sulla pillola in esecuzione |
