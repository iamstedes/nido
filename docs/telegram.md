# Nidō su Telegram

Con Telegram ricevi sul telefono gli avvisi delle sessioni e rispondi da lì. È spento finché non lo
colleghi tu. Funziona mentre Nidō è acceso sul computer, e solo con il nuovo `agentctl`
([BACKEND-NOSTRO.md](BACKEND-NOSTRO.md)).

## Collegarlo

Sul computer:

```sh
agentctl telegram setup    # chiede il token del bot e mostra un codice
agentctl telegram status
agentctl telegram off      # scollega e cancella il token da questo computer
```

`setup` spiega i passi: crei un bot tuo con @BotFather, incolli il token, apri il collegamento con il
codice e confermi sul computer che sei tu. Il codice vale cinque minuti e una volta sola.

## Che cosa fa

| Quando | Che cosa arriva | Che cosa puoi fare |
| --- | --- | --- |
| Una sessione chiede un permesso | cartella, strumento, comando | **Approva** o **Nega** |
| Una sessione fa una domanda | domanda e opzioni | scegliere un numero o rispondere a parole, se la sessione lo permette |
| Una sessione ha finito, ha un errore o aspetta | un avviso | leggere l'ultima risposta, scrivere alla sessione |

- Per scrivere a una sessione **rispondi a un suo messaggio**. `/sessioni` le elenca. Un testo che non
  risponde a niente non viene mandato.
- «Consegnato» compare solo se il servizio conferma. Si può scrivere solo alle sessioni a cui può
  scrivere anche l'app; per le altre, Nidō dice perché.
- `/pausa` ferma gli avvisi, permessi compresi; `/riprendi` li riaccende.
- Un permesso aspetta 45 secondi, poi si risponde sul computer. Per avere più tempo, in `config.json`:
  `{"desk": {"permissionWaitSeconds": 80}}`. Oltre i 90 secondi Claude Code smette comunque di aspettare.

## Sicurezza

- Nidō chiama Telegram; nessuno può chiamare Nidō. Non si apre nessuna porta.
- Si ascolta **una sola persona, in una sola chat privata**. Tutto il resto viene ignorato.
- Un permesso si approva solo con il bottone di quella richiesta. Se il comando è troppo lungo per
  vederlo tutto, si può solo negare.
- Un messaggio arrivato con più di due minuti di ritardo non viene mandato alla sessione. Dopo un
  riavvio i vecchi bottoni non fanno più niente.
- Se Nidō si interrompe mentre lavora un messaggio, il messaggio può perdersi ma non arriva due volte.
- Cartella, titolo, comandi e domande **passano dai server di Telegram**, e le chat con i bot non sono
  cifrate da un capo all'altro. Il testo delle risposte parte solo se lo chiedi. Chiavi e token
  riconosciuti sono nascosti, ma il filtro non può riconoscerli tutti.
- Chi ha in mano il tuo Telegram può approvare permessi. Usa il blocco del telefono e la verifica in due
  passaggi di Telegram.
- Il token sta in `nido-telegram.json`, nella cartella dei dati di Nidō, leggibile solo da te. Se lo perdi,
  annullalo con `/revoke` a @BotFather.

## Che cosa è stato provato

Il 22 dicembre 2026, su Linux: test automatici con un Telegram finto e il servizio vero (approvare,
negare, leggere la risposta) e con un servizio finto (testo alla sessione giusta una volta sola, domande,
estranei ignorati, pausa, scollegamento). Campi e limiti sono stati controllati sulla documentazione
ufficiale.

**Non provato:** un bot vero, un telefono vero, Claude Code vero, Windows e macOS (solo compilati).
