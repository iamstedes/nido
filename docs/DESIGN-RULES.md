# Nidō — regole di finitura

> **Stato: approvata dal responsabile del prodotto il 18 dicembre 2026**, così com'è. Le sei regole
> valgono come principi. Le voci **da decidere** non elencate sotto restano aperte: finché non sono decise,
> nessun numero è obbligatorio e una modifica non può citarle per giustificarsi. I valori nelle
> tabelle sono quelli che il codice usa oggi (con il file di origine), non valori di arrivo.
> Nessun numero qui è nuovo. Non ho verificato nulla di questo documento su un desktop vero.
>
> **Decise il 18 dicembre 2026** dal responsabile: le durate (sezione 2), il colore dello stato
> «altro» e l'anello di focus (sezione 3). Sono decisioni di documento: **il codice dell'app non è
> ancora allineato** e conserva i valori in uso elencati nelle tabelle. Allinearlo è un lavoro a
> parte, non fatto qui.
>
> **Decise il 18 dicembre 2026, dalle note scritte a mano del responsabile**, e **già nel codice**
> (PR #47, non ancora visto su un desktop vero): i colori di «Consenti»/«Nega» (sezione 3), la lista
> di cosa si toglie dalla pillola (sezione 6), la barra di scadenza sul bordo e l'apertura per una
> domanda (sezione 4). Dove una tabella dice «oggi nel codice», ora descrive quel codice.

Servono a una cosa: confrontare con qualcosa di scritto i riferimenti di design
(vedi la sezione «Design references» di [AGENTS.md](../AGENTS.md)) e le modifiche future alla
pillola. Il prodotto e le sue interazioni restano in [PRODUCT.md](PRODUCT.md).

Legenda, la stessa di [PLAN.md](PLAN.md): **[V-codice]** letto nel codice del repo (file indicato).
**[Non verificato]** non l'ho misurato né provato su un desktop vero. Nessuna riga di questo
documento è stata verificata guardando la pillola in esecuzione.

## 1. Molle invece di curve

**Regola proposta.** Il movimento di apertura e di risposta al tocco è breve e a molla, non una
curva a durata fissa. È già l'intento dichiarato in PRODUCT.md («movimento breve a molla»).

**Oggi nel codice.**
- Nessuna molla vera. Non c'è una funzione `spring` né una libreria di molle. [V-codice]
- Apertura e chiusura della pillola: `cubicOut` di Svelte, 310 ms, con scorrimento da −10 px a 0 e
  opacità da 0 a 1 (`reveal` in `desktop/src/components/Pill.svelte`).
- L'unica curva con rimbalzo è l'ingrandimento del personaggio puntato:
  `cubic-bezier(.2,1.42,.4,1)`, 250 ms, `translateY(-1px) scale(1.25)`
  (`PillStrip.svelte`). Il valore 1,42 supera 1: è un'imitazione di molla, non una molla.
- Tutto il resto usa `ease-out`, `ease-in-out`, `linear` o l'easing predefinito del browser.
- I personaggi non usano curve: cambiano fotogramma a scatti (vedi regola 6).

**Da decidere.**
- Se una molla vera (rigidità, smorzamento) sostituisce `cubicOut` e il bezier con rimbalzo, o se
  le curve restano.
- Se le molle si usano anche nei pulsanti dei permessi.
- Come una molla si interrompe a metà: PRODUCT.md chiede che la chiusura lasci il centro fermo; la
  funzione `reveal` oggi si inverte sul posto, da mantenere.

## 2. Durate coerenti

**Regola proposta.** Poche durate, scelte per ruolo (reazione al tocco, cambio di stato,
apertura del pannello), non una per componente.

**Oggi nel codice** [V-codice]:

| Dove | Durata | Easing | Cosa |
| --- | --- | --- | --- |
| `Pill.svelte` `reveal` | 310 ms | `cubicOut` | apertura e chiusura del pannello |
| `Pill.svelte` timer | 360 ms | — | ritardo prima di richiudere dopo il mouse |
| `Pill.svelte` timer | 370 ms | — | rilascio dell'area cliccabile nativa se l'uscita si interrompe (0 con «Riduci movimento») |
| `Pill.svelte` `.island` | 180 ms · 200 ms | `ease-out` · predefinito | spaziatura · colore del bordo |
| `Pill.svelte` `.hint` | 110 ms | `ease-out` | comparsa del nome sotto la pillola |
| `Pill.svelte` colori | 260 ms | `ease-out` | colore di `.node`, `.dot`, `.line` |
| `PillStrip.svelte` | 180 ms · 250 ms · 240 ms | `ease-out` · bezier · predefinito | ritorno · ingrandimento · larghezza e colore del segno di stato |
| `PermissionActions.svelte` | 180 ms · 150 ms | `ease-out` | colore e opacità · scala a −4% alla pressione |
| `PermissionActions.svelte` barra | 0,5 s | `linear` | scadenza della richiesta, nella riga (elenco, dettagli) |
| `Pill.svelte` `.expiry` | 0,5 s | `linear` | scadenza della richiesta, sul bordo inferiore della pillola (pannello rapido) |
| `PillStrip.svelte` chevron | 150 ms | — | rotazione di 180° quando il pannello è aperto |

Sono otto durate diverse per la reazione (110, 150, 180, 200, 240, 250, 260, 310 ms).

**Deciso (18 dicembre 2026).** Tre durate, scelte per ruolo. Sono tutte già presenti nel codice:

| Ruolo | Durata | Cosa ci rientra (valore in uso oggi → valore deciso) |
| --- | --- | --- |
| Reazione al tocco | **150 ms** | pressione dei pulsanti dei permessi (150 ms, già così); colore e opacità dei pulsanti (180 → 150); comparsa del nome (110 → 150); ritorno del personaggio dopo l'ingrandimento (180 → 150); spaziatura della pillola (180 → 150) |
| Cambio di stato | **260 ms** | colore di `.node`, `.dot` e `.line` (260, già così); colore del bordo della pillola (200 → 260); larghezza e colore del segno di stato nella striscia (240 → 260) |
| Apertura e chiusura del pannello | **310 ms** | `reveal` (310 ms, già così) |

Cosa la regola **non** copre:
- **L'ingrandimento del personaggio (250 ms con `cubic-bezier(.2,1.42,.4,1)`)** resta com'è finché
  non si decidono molle e curve (sezione 1, ancora aperta).
- **I timer** (360 e 370 ms in `Pill.svelte`): sono attese, non transizioni.
- **Le barre di scadenza** dei permessi (0,5 s lineare, nella riga e sul bordo): sono un conto alla rovescia.
- **I cicli continui** (respiro, lampeggi, fotogrammi dei personaggi): sono nella sezione 6.

**Ancora da decidere.** Le curve di queste durate (`ease-out` o altro) e se una molla le sostituisce.

## 3. Un colore significativo per stato

**Regola proposta.** Il colore dice lo stato e non decora. Ogni stato ha un colore e lo stato
resta leggibile anche senza colore (PRODUCT.md: «stato leggibile anche senza colore o animazioni»).

**Temi (22 dicembre 2026).** Il responsabile ha scelto il tema nero come base e altri temi a scelta
dell'utente, in Impostazioni → Tema. I colori stanno in `desktop/src/themes.css`, un blocco per tema;
i componenti usano solo i token. `theme.test.ts` controlla che ogni tema li abbia tutti e che i testi
si leggano (contrasto 4,5:1; 3:1 per segni e anello di focus).

| Stato | Token | Essenziale (base) | Carta | Tramonto | Forma, per leggerlo senza colore |
| --- | --- | --- | --- | --- | --- |
| In lavoro | `--ok` | `#ffffff` | `#15803d` | `#6ff0c0` | segno largo 11 px nella striscia |
| Serve l'utente | `--orange` | `#ff7a1a` | `#b93c0a` | `#ffc53d` | segno largo 15 px, bordo e respiro della pillola |
| Completato | `--done` | `#8f8f8f` | `#443a2c` | `#ffffff` | segno di 4 px |
| Altro / a riposo | `--muted` | `#8f8f8f` | `#6f6350` | `#c9bef5` | segno di 4 px |
| Errore (testi) | `--err` | `#ff8a8a` | `#b91c1c` | `#ffc0ca` | solo testo |

In Essenziale «completato» e «a riposo» hanno lo stesso grigio: li distinguono il testo e la posa.
In Tramonto «Approva» è giallo come «serve l'utente»: scelta del tema, il pulsante resta riconoscibile
da icona ed etichetta.

Incoerenze trovate:
- Lo stato «altro» ha due colori diversi: `--muted` in `PillStrip.svelte`, `--rule` in
  `AgentNode.svelte`.
- (Risolta il 18 dicembre 2026: «Consenti» era blu fisso `#0063d8` e «Nega» grigio `#35353a`, fuori
  dai token. Vedi «Deciso» sotto.)
- L'arancione indica anche Claude (`.harness.claude` in `SessionCard.svelte` e `SilentRun.svelte`)
  oltre a «serve l'utente». PRODUCT.md dice che il gufo arancione identifica Claude.
- L'anello di focus è `#a6d9ff` fisso in due posti (`Pill.svelte`, `PermissionActions.svelte`);
  l'elenco usa invece `1px solid var(--edge)` (`AgentNode.svelte`).

**Deciso (18 dicembre 2026).**
- **Stato «altro / a riposo»: `--muted` dappertutto.** Oggi l'elenco usa `--rule`
  (`#3B3A36`), che è il colore dei bordi.
- **Un solo anello di focus: 2 px `--focus`** (era `#a6d9ff`), quello già usato in `Pill.svelte` e
  `PermissionActions.svelte`. L'elenco (`AgentNode.svelte`) oggi usa `1px solid var(--edge)`.
- **«Consenti» pieno `--main`, testo `--on-main`; «Nega» trasparente con bordo `--edge`.** Solo token della
  pillola: il verde è «in lavoro» e l'arancione è «serve l'utente», quindi nessuno dei due sul
  pulsante di conferma. Restano le icone ✓ e ✕ e le etichette, così non si distinguono solo per
  colore. Nel codice: `PermissionActions.svelte`.

**Ancora da decidere.**
- Se l'arancione può indicare sia Claude sia «serve l'utente», o se uno dei due cambia.

## 4. Niente che si sposti mentre l'utente guarda

**Regola proposta.** Quello che l'utente sta guardando o sta per toccare non cambia posto né
destinatario. Regole di interazione già in PRODUCT.md: il passaggio del mouse lascia chiuso il
pannello; durante la chiusura il centro resta fermo; nessuna azione cambia destinatario mentre
l'utente sceglie.

**Oggi nel codice** [V-codice]:
- La finestra è sempre in alto al centro per impostazione (`nido.centered`, vale «sì» se non
  impostato; dal 18 dicembre 2026 si cambia solo dalle impostazioni, non più da una riga nella pillola). La dimensione cambia con `transport.fit(altezza, larghezza, blocco)`, raggruppata in
  un `requestAnimationFrame` (`Pill.svelte`).
- L'avatar puntato cresce di 25% e sale di 1 px; gli altri restano fermi. Ha `pointer-events: none`
  (`PillStrip.svelte`).
- La finestra Tauri è senza bordi, trasparente, sempre in primo piano e con `focus: false`
  (`desktop/src-tauri/tauri.conf.json`): non prende il focus all'avvio. Se prenda il focus in
  altri momenti non l'ho verificato.
- Il nome sotto la pillola compare con −3 px → 0 in 110 ms (`.hint`).
- Il pannello rapido si apre da solo per un permesso in attesa e, dal 18 dicembre 2026, per una
  domanda dell'agente (`attention.kind: question`), quando nessun permesso aspetta. Non si apre per un
  `input` libero (il prompt di una sessione ferma lo aprirebbe di continuo), né per un
  completamento: questo pulsa soltanto (sezione 6). Nidō mostra la domanda e le opzioni come righe
  leggere; dove il daemon lo permette (`capabilities.choose`) un clic risponde subito e l'ultima riga
  accetta una risposta scritta (`chooseText`), altrimenti si risponde in Claude (`Question.svelte`,
  deciso il 19 dicembre 2026). Esc la chiude; una domanda nuova la riapre.

**Da decidere.**
- Quanto può spostarsi un elemento mentre l'utente guarda: oggi il codice mostra −10 px, −3 px e
  −1 px, ma nessuna soglia scritta.
- Se la finestra si può ridimensionare mentre il puntatore è sopra la pillola.
- Il comportamento sugli altri sistemi: **[Non verificato]** su macOS e Windows; il riferimento
  del repo è Linux/X11.

## 5. Ombra e vetro giusti

**Regola proposta.** Il vetro e l'ombra stanno solo sulla superficie principale (la pillola);
dentro, i pannelli sono piatti. Con trasparenza o movimento ridotti, il vetro si spegne.

**Oggi nel codice** [V-codice, `Pill.svelte`, classe `.island`]:
- Sfondo `--island` (pieno in Essenziale e Carta, sfumato in Tramonto), sfocatura `blur(20px) saturate(145%)`, raggio 24 px.
- Bordo 1 px `--island-edge`; con il puntatore vicino `--island-near`.
- Ombra `inset 0 1px 0 #ffffff17, 0 5px 18px var(--shadow)`.
- La finestra ha `shadow: false`: l'ombra di sistema è spenta, resta solo quella in CSS.
- Con `prefers-reduced-transparency` o `prefers-contrast: more` lo sfondo diventa `--island-solid` e
  la sfocatura sparisce.
- Pannelli interni: bordi `1px solid var(--rule)`, nessuna ombra. Eccezioni: i pulsanti
  «Consenti»/«Nega» (`inset 0 1px 0 #ffffff17, 0 2px 5px #0002`) e l'indicatore in `CompactView.svelte`.
- Raggi in uso: 24 px (pillola), 14 px (pulsanti dei comandi), 12 px (striscia e nome), 999 px
  («Consenti»/«Nega»), 6 px (`Welcome.svelte`), angoli vivi nelle schede.

**Osservazione, non misurata.** Con lo sfondo al 96% di opacità la sfocatura dietro la pillola
si vede poco. **[Non verificato]** su un desktop vero.

**Da decidere.**
- Se il vetro deve lasciar intravedere lo sfondo (e quindi l'opacità cala) o è una finitura.
- Un solo insieme di raggi.
- Se i pulsanti dei permessi tengono un'ombra propria.
- Il risultato di sfocatura e trasparenza su macOS e Windows: **[Non verificato]**; il codice è
  lo stesso, ma non l'ho visto sui due sistemi.

## 6. Tutto il resto tolto

**Regola proposta.** Ogni elemento della pillola deve dire qualcosa o permettere un gesto. Il
movimento decorativo si ferma con «Riduci movimento». Un'animazione continua serve solo a
dire che serve l'utente o che qualcosa sta succedendo.

**Oggi nel codice** [V-codice]:
- Animazioni continue: respiro del bordo mentre si aspetta l'utente (1,8 s, opacità 0,25–0,95,
  `Pill.svelte`); lampeggio del punto di attenzione (1 s, `steps(2)`, `CompactView.svelte`);
  lampeggio del microfono in ascolto (1 s, `steps(2)`, `PttButton.svelte`); fumetto e movimento
  del personaggio che parla (0,3 s e 0,45 s a scatti, `avatar.css`).
- I personaggi cambiano fotogramma a scatti: `frameMs = 80` (12,5 fotogrammi al secondo)
  (`desktop/src/lib/pixel/avatar.ts`). Dimensioni: 32 px nella striscia, 40 px nelle schede,
  60 px nei dettagli.
- «Riduci movimento» (`prefers-reduced-motion`) è gestito: nella pillola `animation` e `transition`
  vanno a zero per tutto `.shell`; l'avatar mostra il primo fotogramma e non parte il timer
  (`Avatar.svelte`); i pulsanti dei permessi non si ingrandiscono alla pressione; la durata di
  `reveal` è 0. Vale anche per le pulsazioni sotto: senza movimento restano solo le larghezze del
  segno di stato (4, 11 e 15 px).
- Pulsazioni per le notifiche (dal 18 dicembre 2026, `PillStrip.svelte`, `lib/desk/pulse.ts`): un nodo
  che passa a «completato» o «in pausa» pulsa due volte (700 ms ciascuna) sul suo segno e poi si
  ferma, **senza aprire la pillola**; un nodo che «serve l'utente» fa respirare il suo segno (1,8 s),
  in più del respiro del bordo; un nodo «in lavoro» non pulsa. Non pulsa nulla al primo
  caricamento. La pulsazione dice un evento, non uno stato.
- Sono presenti: il nome sotto la pillola, il segno di stato, il pulsante di ascolto, il chevron
  (che apre e chiude). La riga «Fissa in alto al centro» + «Riduci» è stata tolta.

**Deciso (18 dicembre 2026).** Cosa si toglie dalla pillola e dalle schede, e il criterio: se non
dice qualcosa che serve a decidere o a fare un gesto, va via.
- Tolti: la riga «Fissa in alto al centro» / «Riduci» (la voce passa alle impostazioni); ogni cifra
  in dollari (molti utenti non pagano a consumo, la stima era fuorviante); la tabella «Cosa può fare
  il deck», le chip di capacità e la frase «questa sessione non riceve testo dal deck» nelle schede e
  nei dettagli (la tabella resta nelle impostazioni, `AgentsPanel`).
- Non si perde l'onestà sull'invio: senza invio diretto il pulsante dice «Copia negli appunti», mai
  «Invia», e dopo il clic resta il messaggio «Copiato… incollalo tu. La bozza resta qui.».
- Si aggiunge, come contenuto: l'ultima risposta resa in markdown nei dettagli (anteprima solo se
  lo è). Niente cronologia di sessione.

**Deciso (22 dicembre 2026).** Il pannello di una sessione (`Inspector.svelte`) mostra una cosa da fare per
volta; il resto è a un clic.
- Sotto il titolo una riga sola: cartella, stato e da quanto dura (in minuti).
- Quando la sessione ti aspetta: solo la richiesta e le sue risposte, senza riquadro arancione (lo stato e il
  bordo della finestra lo dicono già). Il campo per scrivere sparisce, tranne se ci stai scrivendo o c'è una
  bozza dettata; un'altra bozza lascia la riga «Hai una bozza» con «Apri».
- Quando lavora: cosa sta facendo e il campo per scrivere. Quando ha finito: la risposta e il campo.
- «…»: porta in primo piano, passa a, quando finisce, dimmi lo stato.
- «Dettagli», chiuso: tipo, durata, modello, destinatario per intero, token, nota sulla versione.
- Restano sempre in vista: comando e cartella di un permesso, esito di un invio, messaggio in attesa, indizio
  «gira a vuoto», «anteprima», e il nome intero del destinatario se due sessioni aperte hanno la stessa cartella.

**Deciso (22 dicembre 2026).** L'elenco delle sessioni (`SessionCard.svelte`, `AgentNode.svelte`) segue lo stesso criterio.
- Una riga per sessione: nome, cartella, stato e da quanto dura. Tutte in vista, anche quelle in pausa.
- Chi ti aspetta mostra la richiesta: per un permesso cosa vuole fare, comando, cartella, pulsanti; per una domanda
  il testo, e le opzioni si aprono con «Rispondi». Resta il filo arancione a sinistra, senza sfondo.
- I subagenti che non ti aspettano stanno dietro una riga («Altri 2 subagenti, al lavoro»).
- La riga dice anche «forse gira a vuoto» e «hai una bozza»; il messaggio in attesa resta intero sotto la sua sessione.
- Tolti: l'etichetta Claude/Codex (la dicono il gufo e l'uccellino, e il suggerimento del mouse), i riquadri, il
  ruolo, lo strumento in uso e i secondi, che stanno nel pannello della sessione.
- Senza sessioni: cosa fare e il pulsante «Nuova sessione».

**Deciso (22 dicembre 2026).** Impostazioni (`SettingsPanel.svelte`, `Section.svelte`) e «Oggi» (`Today.svelte`,
`Summary.svelte`) seguono lo stesso criterio.
- Impostazioni: in vista le due scelte di tutti i giorni, posizione e notifiche. Il resto sta in righe chiuse che
  dicono com'è adesso: Claude Code, Codex, Dettatura, Daemon e collegamento, Prova guidata.
- Quello che non va resta scritto sotto la riga chiusa: hook da sistemare, versione non provata, scorciatoia o
  dettatura non attive, daemon fermo.
- Le notifiche si salvano al clic. Notifiche e modelli della voce non ricollegano il daemon; «Salva e ricollega» sì.
- «Oggi»: un solo periodo per tutto. Prima chi ti aspetta ancora, errori e lavori finiti; gli altri conteggi in
  «Altro». Poi gli ultimi 8 eventi principali; un permesso e il suo esito sono una riga sola.
- «Tutti, con ricerca» apre l'elenco completo con i filtri. Resta scritto da quando parte la lista.

**Da decidere.**
- Quanti elementi con animazione continua possono essere visibili insieme (oggi: respiro del
  bordo, respiro del segno, punto di attenzione, microfono e personaggi in parallelo).
- Il controllo di «Riduci movimento» sul desktop vero: **[Non verificato]**; è confermato solo
  leggendo il codice.

## Come usare questo documento

- Una modifica alla pillola indica quale regola tocca e se cambia un valore della tabella.
- Una voce **da decidere** si chiude con una modifica di questo documento approvata dal responsabile,
  non dentro un'altra PR.
- Se un riferimento di design contraddice una regola (dopo l'approvazione), il documento di quel
  riferimento lo segnala.
- Questo documento non sostituisce [PRODUCT.md](PRODUCT.md) né
  [desk-protocol.md](desk-protocol.md): non cambia contratto, voce o permessi.
