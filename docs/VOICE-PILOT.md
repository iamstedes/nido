# Pilot di Nidō: stato e risposta rapida

> Il nome del file resta `VOICE-PILOT.md` per non rompere i link. Dal 19 dicembre 2026 la voce non è più il centro del pilot.

Nota di prodotto a complemento del [piano di implementazione](PLAN.md) e del [contratto del daemon](desk-protocol.md). Dice cosa provare per primo, quali sessioni deve coprire il prodotto e quando il pilot è finito. Non sostituisce le decisioni tecniche del piano. Per lo **stato delle prove** non c'è nessun risultato qui: vale la matrice «In breve» di [PRODUCT.md](PRODUCT.md#stato-delle-prove).

## Obiettivo

Nidō è un posto comodo dove vedere lo stato delle sessioni Claude Code e rispondere in fretta, **senza spostarsi da una scheda all'altra**. Rispondere vuol dire:

- approvare o negare un permesso;
- rispondere a una domanda;
- mandare un breve seguito («Continua con i test»).

È un progetto personale, per sviluppatori: chiunque lo voglia può provarlo. Non è un pilot aziendale e non ha vincoli di ufficio o di colleghi.

La voce è un aiuto, non il centro:

- **Dettatura**: resta, come scorciatoia facoltativa per il seguito. Secondaria.
- **Lettura a voce**: spenta dal 19 dicembre 2026, perché nessuna voce provata è stata accettata. In pausa.

Il sistema principale del manutentore è **Windows 11**, e lavora con il plugin Claude per VS Code. Per questo il primo traguardo è Windows 11 + VS Code. macOS e Linux restano supportati.

## Quali sessioni deve coprire il prodotto

Le sessioni sono quelle di **Claude Code**. Codex fa parte dell'obiettivo di prodotto, ma non blocca il pilot.

| Sessione Claude Code | Osservazione (stato) | Risposta a permessi e domande | Invio di un seguito |
| --- | --- | --- | --- |
| Avviata da Nidō (pulsante + o `agentctl run`) | Compare con stato e tempo. | Approvare, negare, leggere la domanda e scegliere un'opzione. | Invio diretto: è la prima strada da provare. |
| Già aperta in un terminale | Va riconosciuta senza riaprirla da Nidō (hook globali, o elenco delle sessioni aperte). | Con gli hook, come sopra. Senza `agentctl run`, scegliere un'opzione non è possibile: si risponde nel terminale. | Verificare l'invio alla **scheda e sessione esatte**, soprattutto su Windows. |
| App desktop di Claude, **locale** o **cloud** | Locale: va riconosciuta. Cloud: compare solo se collegata a una cartella del computer; dove stato o risposta mancano, la UI lo dice. | Con gli hook, per le sessioni che li eseguono. | Locale: verificare se si indirizza la **conversazione esatta**. Cloud: nel contratto l'invio è bloccato. Portare l'app in primo piano e incollare è un ripiego manuale, non una consegna. |
| **Plugin Claude per VS Code** | **Non previsto né provato oggi.** Da scoprire come Nidō lo classifica e come lo chiama. | Da provare: il permesso compare in Nidō e si approva da lì? | Da provare: l'invio arriva alla sessione giusta? «Porta in primo piano» trova la finestra di VS Code giusta? |

Le celle senza una prova scritta restano domande, non promesse. Per cosa è vero oggi, sistema per sistema, vedi la matrice di [PRODUCT.md](PRODUCT.md#stato-delle-prove).

Rilevamento, stato, risposta ai permessi, focus, copia e invio diretto sono capacità **distinte**. La UI deve mostrare quali sono disponibili per ciascuna sessione, e dire il motivo quando una manca.

### Regole di consegna (restano valide)

- Un messaggio confermato arriva **una volta** alla sessione scelta.
- Niente invio alla finestra in primo piano come ripiego automatico.
- Copia, focus e incolla non contano come invio.
- Se la sessione sparisce o il destinatario non è univoco, la bozza resta e si chiede di sceglierla di nuovo.
- Le approvazioni dei permessi restano separate dal testo dettato.

Per provarle con le sessioni esterne: aprire due sessioni nello stesso terminale (o due conversazioni nell'app, o due finestre di VS Code), scegliere un destinatario in Nidō, cambiare finestra o scheda, confermare un breve messaggio innocuo. Passa solo se il messaggio arriva una volta alla sessione prevista e non compare in quella sbagliata.

## Flusso del pilot

1. **Stato.** Con uno sguardo vedo chi lavora, chi ha finito e chi aspetta me. Più sessioni dello stesso progetto restano distinte.
2. **Rispondere.** Se una sessione aspetta, vedo progetto, agente e motivo. Approvo o nego un permesso, scelgo un'opzione o scrivo una risposta, tutto dalla pillola. Le approvazioni non passano mai dal testo dettato.
3. **Seguito.** Scrivo un breve messaggio, controllo il destinatario e premo «Invia». Se l'invio diretto non c'è per quella sessione, la UI lo dice e offre una copia dichiarata come tale.

**Messaggio nel nido.** Mentre la sessione lavora, «Invia quando finisce» tiene il messaggio in Nidō fino a fine turno, per quel solo destinatario. Uno per sessione, da modificare o annullare finché aspetta. Resta solo in memoria: se Nidō si chiude, si perde. Se il turno finisce male, la sessione sparisce o la consegna non è confermata, torna bozza con il motivo e non riparte da solo. A fine turno Nidō non scrive mai negli appunti.

**Scorciatoia facoltativa: la dettatura.** Al posto di scrivere, tengo premuta la scorciatoia e parlo. Nidō mostra una trascrizione modificabile con il destinatario ben visibile, e non invia finché non lo confermo. Audio e trascrizione restano sul computer. Gli annunci vocali automatici restano spenti.

## Ordine delle prove

1. **Windows 11 + plugin VS Code, per primo.** Segui [docs/windows-prove.md](windows-prove.md); la prova 18 riguarda proprio VS Code. Prima si fermano le prove di base (compilazione, collegamento al daemon, hook), poi la sessione in VS Code: nome, permesso, invio, focus. Con due finestre di VS Code aperte, come per le altre sessioni esterne.
2. **Windows 11 con terminale e app desktop di Claude**, locale e poi cloud. È il resto di `windows-prove.md`.
3. **macOS e Linux**, per non perdere quello che già funziona. Stessa revisione, risultati registrati a parte. Una verifica minima con Codex è facoltativa.

I risultati di ogni giro vanno nella matrice di [PRODUCT.md](PRODUCT.md#stato-delle-prove) e, con i dettagli riproducibili, nel [registro desktop](../desktop/README.md).

## Criteri di uscita

Il pilot è finito quando tutte queste cose sono vere:

- Il manutentore usa Nidō per **una settimana di lavoro vera** su Windows 11 con il plugin VS Code, senza tornare indietro.
- Una **risposta a un permesso** arriva alla sessione giusta **senza cambiare finestra**.
- Nessun messaggio arriva alla sessione sbagliata, né due volte, in tutta la settimana. Una sola eccezione fa ripartire il conteggio.
- Per ciascuno dei quattro tipi di sessione la UI dice onestamente cosa si può fare e cosa no.
- La stessa prova di base è stata ripetuta su macOS e su Linux, senza peggiorare.

Sono criteri di uscita, non risultati: nessuno è provato oggi.

## Cosa resta fuori

- **Lettura a voce** e annunci vocali: in pausa dal 19 dicembre 2026.
- **Parola di attivazione** e approvazioni a voce.
- **Firma del codice.** Niente certificati (né Apple Developer ID né Windows). Per ora build **non firmate**, pensate per sviluppatori, con le istruzioni per superare Gatekeeper e SmartScreen.
- **Aggiornamenti automatici.**
- Display fisico e un companion per iPhone.

## Scelte tecniche che restano

- **Desktop:** Tauri 2, Svelte/TypeScript e il backend Go. Nessuna riscrittura. Il [plugin Global Shortcut](https://v2.tauri.app/plugin/global-shortcut/) espone pressione e rilascio, utili per tenere premuto e parlare.
- **Dettatura:** [whisper.cpp](https://github.com/ggml-org/whisper.cpp) in locale. Italiano, nomi di repo e termini tecnici inglesi si confrontano tra `base` e `small`.
- **Lettura:** il codice c'è ancora, spento da un interruttore (vedi [PRODUCT.md](PRODUCT.md#stato-delle-prove)). Se si riapre, prima di distribuire una build vanno verificate versione, [licenze del motore e della voce](https://github.com/OHF-Voice/piper1-gpl/blob/main/docs/LICENSING.md) e hash dei modelli. Nessun servizio vocale esterno.
- **Anteprima e risposta intera.** Il campo `lastMessage` è un'anteprima troncata a 1.000 caratteri, non la risposta intera. Se la lettura si riapre, la risposta intera richiede una fonte verificata; un'anteprima va chiamata anteprima.

## Stime

Le stime in giorni e settimane della versione precedente di questo documento sono **superate**: erano costruite sul pilot aziendale con Mac e Windows, non sono state misurate e sono state tolte. Non c'è una nuova stima. L'invio a VS Code va stimato dopo la prima prova su Windows 11.
