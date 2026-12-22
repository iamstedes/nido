# Più computer in Nidō

Puoi vedere in un Nidō solo le sessioni di più computer tuoi: approvare o negare permessi, leggere le
risposte e scrivere. È spento finché non lo accendi tu, e serve il nuovo `agentctl`
([BACKEND-NOSTRO.md](BACKEND-NOSTRO.md)) su entrambi.

## Collegarli

Nidō deve essere acceso su tutti e due, sulla stessa rete (o sulla stessa VPN).

1. Sul computer **da vedere**: `agentctl computers share`. Leggi, rispondi `s` e copia il codice.
2. Sul computer **da cui guardi**: `agentctl computers add`, e incolla il codice.

Il codice vale una volta sola, per dieci minuti. Per vedersi a vicenda si ripete nell'altro verso.

| Comando | Che cosa fa |
| --- | --- |
| `agentctl computers` | elenca i computer collegati e dice se rispondono |
| `agentctl computers share [indirizzo]` | fa vedere questo computer; di partenza ascolta su `:7353`, oppure per esempio `192.0.2.10:7353` |
| `agentctl computers invite` | un codice per un altro computer |
| `agentctl computers revoke <nome>` | toglie l'accesso a un computer, entro pochi secondi |
| `agentctl computers stop` | chiude la porta: nessuno vede più questo computer |
| `agentctl computers remove <nome>` | smette di mostrare qui un altro computer |

## Che cosa cambia nell'app

- Le sessioni lontane stanno nello stesso elenco, con il nome del computer accanto alla cartella:
  «checkout-api · portatile». Compaiono anche negli avvisi di [Telegram](telegram.md).
- Permessi, domande, testi e lettura della risposta passano al computer giusto. Se non risponde, Nidō lo
  dice e non riprova da solo: il messaggio potrebbe essere arrivato.
- Non si può portare davanti la finestra di una sessione lontana, né aprirne una nuova là.
- Se il collegamento cade, le richieste di permesso spariscono subito e le sessioni dopo dieci secondi.
  Nidō riprova da solo. La sessione lontana continua e chiede il permesso sul suo computer.

## Sicurezza

- Senza `share` non si apre nessuna porta.
- Il collegamento usa TLS 1.3 nei due versi. Ogni computer riconosce l'altro dall'impronta del suo
  certificato, che viaggia nel codice: non ci sono server nel mezzo né autorità esterne.
- Chi non è abbinato non può nemmeno collegarsi. Mentre un codice è valido può solo provare ad
  abbinarsi, e il codice contiene 128 bit casuali.
- Un computer abbinato **vede le sessioni, approva permessi e scrive alle sessioni**: abbina solo computer
  tuoi. Non può cambiare gli hook o le impostazioni, avviare sessioni, né vedere i computer collegati a questo.
- Chiave e abbinamenti stanno in `computers/`, nella cartella dei dati di Nidō, leggibili solo da te.
- Non aprire la porta sul router. Fuori casa usa una VPN.

Un domani un orologio o un telefono potrebbero abbinarsi allo stesso modo, con una chiave loro.

## Che cosa è stato provato

Il 22 dicembre 2026, su Linux: test automatici con servizi veri e TLS vero sulla stessa macchina
(permessi, testo passato all'altro servizio, caduta e ritorno, revoca, codici scaduti o già usati, estranei respinti) e
due `agentctl` separati collegati dai comandi. Con l'app vera su Xvfb, un permesso chiesto al secondo servizio
(da un hook finto) è comparso nella pillola e «Approva» è arrivato all'hook.

**Non provato:** due computer veri, una rete vera, il firewall, Windows e macOS (solo compilati), Claude Code vero.
