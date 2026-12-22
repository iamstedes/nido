# Un backend tutto di Nidō

Stato: 22 dicembre 2026. Questo documento dice da dove viene il codice del backend, perché resta in
Go, come lo si riscrive e che cosa rimane di altri. Non è un parere legale.

> **Questo è il repo nuovo.** Il documento è stato scritto nel repo precedente, privato, ora `nido-archivio`. Il
> vecchio backend, `scripts/repo-pulito/`, `NIDO_OLD_BACKEND` e le altre cartelle che nomina stanno là, non qui.
> «Questo repo», più sotto, è l'archivio.

## In breve

- Il backend è partito da `brushknight/agents-deck` (commit `7a3fd0e`), dove non è stata trovata una
  licenza. Senza licenza, di norma, quel codice non si può ridistribuire.
- L'app desktop ne usa una parte piccola. Le nostre 10.500 righe in `backend/internal/desk/` (test
  esclusi) si appoggiano a pochi pacchetti di Agents Deck: sono quelli da sostituire.
- **Scelta: restare in Go.** Rust consumerebbe meno, ma la differenza non si nota e costerebbe la
  conversione di codice già provato con Claude Code vero.
- Il nuovo programma è scritto e sta in `backend/cmd/nido/agentctl`, accanto al vecchio. Da questa PR l'app
  compila quello nuovo; `NIDO_OLD_BACKEND=1 npm run sidecar` compila ancora il vecchio. Non si cancella niente.
- Il traguardo è un **repo nuovo, con una storia nuova**, dove entra solo roba nostra o di terzi con
  una licenza chiara. Questo repo resta privato, come archivio.

## Decisioni del proprietario

Riferite il 22 dicembre 2026.

- Si riscrive. Non si chiede una licenza all'autore di Agents Deck.
- Si riparte da un repo pulito, da creare solo quando la riscrittura è pronta e con un sì esplicito.
- **Restano, riscritti da zero:** Telegram e più computer.
- **Barra dei menu:** niente app separata. Basta un pannello che si apre dall'icona di Nidō, dentro l'app
  desktop. La vecchia app Flutter non entra nel repo nuovo.
- **Non entrano nel repo nuovo:** schede, firmware e Deck Link, dashboard web, vecchia installazione e
  vecchi aggiornamenti, altri terminali (tmux, iTerm2, Orca, herdr, cmux: il proprietario non li usa).
  Qui non si cancella niente.
- **Colori:** tema nero «Essenziale» come base, altri temi a scelta nelle impostazioni. Si fa nella PR #104.
- **Più avanti, forse:** un'app per Apple Watch. Non si costruisce ora, ma l'accesso da altri
  dispositivi va disegnato in modo da poterla servire.

## Inventario

Come si è controllato: `git ls-tree -r 7a3fd0e` per i file importati, la storia di ogni file, gli
import, e un confronto riga per riga tra i nostri file e quelli importati.

| Parte | Da dove viene | Serve all'app desktop | Che cosa se ne fa |
| --- | --- | --- | --- |
| `internal/desk/**` | nostro | sì | si tiene; si riscrivono i pochi punti simili (sotto) |
| `cmd/agentctl/desk*.go`, `launch_streams_*.go` | nostro | sì | si tiene; ora è `internal/desk/cli` |
| `internal/pricing/openai.go` | nostro, su tipi di Agents Deck | sì (prezzi Codex) | la tabella è ora in `internal/desk/rates` |
| `internal/claude/settingsdoc.go`, `internal/daemon/desk.go` | nostri, ma sono ponti verso codice di Agents Deck | solo nel vecchio programma | non entrano nel nuovo |
| `internal/{paths,proc,redact,claude,codex,model,pricing,store}` | Agents Deck | sì, in parte | **riscritti**: vedi "Fonti" |
| `cmd/agentctl/main.go`, `internal/{daemon,server}` | Agents Deck | solo `serve`, socket e token | **riscritti** in piccolo |
| `internal/{link,admin,telegram,node,ble,serial,firmware,flash,devices,pets,tmux,iterm2,orca,herdr,cmux…}` | Agents Deck | no | fuori dal nuovo programma |
| `clients/`, `firmware/`, `proto/`, dashboard web | Agents Deck, con poche modifiche nostre | no | non toccati; vedi le decisioni qui sopra |

L'app chiama di `agentctl` solo `serve`, `desk-mock`, `desk-socket` e `open-terminal`, più
`/desk/v1/*` e `/hooks/v1/install`. Non usa `/v1`.

**Punti simili nei nostri file.** Il confronto non ha trovato blocchi copiati lunghi. Le sequenze di
righe uguali più lunghe erano di 3–6 righe: le funzioni che scrivono JSON in `http.go` e
`mock/http.go`, l'elenco dei processi in `procs_windows.go`, l'inizio di `event.go`, qualche aiuto in
`tree.go`, `install.go` e nei test. Sono stati riscritti. Rifatto il
confronto, la sequenza più lunga è di 5 righe (attributi di un hook in un test); le altre sono nomi del
contratto `/desk/v1`, campi del JSON di Claude Code o forme comuni di Go.

## Go o Rust

Misure fatte su Linux amd64, in un contenitore, il 22 dicembre 2026, con le prime due colonne
rimisurate insieme alla fine. Il "prototipo Rust" risponde su
un socket e basta: non fa il lavoro vero, quindi è il **minimo** a cui Rust potrebbe arrivare.

| Misura | `agentctl` vecchio (Go) | `agentctl` nuovo (Go) | Prototipo Rust |
| --- | --- | --- | --- |
| Dimensione del programma | 17,9 MB | 8,5 MB | 0,9 MB |
| Dall'avvio alla prima risposta | 30 ms | 21 ms | 8 ms |
| Memoria a riposo (RSS) | 19,5 MB | 10,2 MB | 3,3 MB |
| CPU a riposo | circa 0,3% di un core | circa 0,2% | circa 0,1% |
| Hook `PreToolUse`, mediana / 95° | 4,9 / 5,7 ms | 3,2 / 4,4 ms | 1,6 / 2,1 ms |
| Hook `SessionStart`, mediana / 95° | 10,3 / 12,5 ms | 3,9 / 4,7 ms | 2,2 / 2,6 ms |
| Hook con servizio spento, mediana / 95° | 4,1 / 5,0 ms | 2,8 / 3,9 ms | 1,4 / 1,8 ms |

Windows e macOS non sono stati misurati.

| Che cosa conta | Go | Rust |
| --- | --- | --- |
| Socket, pipe e pseudo-terminale su Windows, macOS, Linux | già scritti da noi e provati | da riscrivere, ConPTY compreso |
| Compilare per sei sistemi da un solo computer | sì, senza compilatore C | serve una macchina o strumenti per sistema |
| Daemon dentro l'app | no, processo a parte | possibile; ma gli hook e `agentctl run` devono funzionare anche ad app chiusa, quindi un programma a parte serve comunque |
| Lavoro (stima) | sostituire i pacchetti di Agents Deck | lo stesso, più circa 10.500 righe di codice e 8.500 di test da convertire |
| Rischio | basso: la logica provata resta quella | alto: permessi, invio e riconoscimento sessioni da riprovare tutti su Windows, macOS e Linux |

Altri linguaggi: C# e Node portano con sé un ambiente di esecuzione più pesante; Zig e C++ non danno
qui niente più di Rust. Non sono stati provati.

**Raccomandazione: Go.** Uno o due millisecondi per hook e circa 7 MB non si notano accanto a Claude
Code. Buona parte del peso del vecchio programma non era Go: erano le parti di Agents Deck che Nidō non
usa. Tolte quelle, dimensione e memoria si sono dimezzate.

## Come si riscrive

Tradurre o rinominare non basta: resterebbe un'opera derivata. Perciò:

- ogni parte nuova nasce dal comportamento richiesto (contratto `/desk/v1`, nostri test e documenti,
  documentazione ufficiale, formati osservati con dati inventati);
- il file originale non si tiene aperto mentre si scrive il sostituto; per l'inventario si sono
  guardati provenienza, import e firme usate;
- il vecchio programma si può **eseguire** per confrontare i risultati, non leggere;
- un test fallisce se il nuovo programma importa, anche indirettamente, un pacchetto di Agents Deck.

Un limite da dire chiaramente: chi scrive ha visto nomi, firme e documenti del vecchio codice, e i
nostri file lo usavano già. Non è una "camera pulita" con due squadre separate.

### Fonti di ogni parte

Percorsi dentro `backend/internal/desk/`, salvo l'ultimo.

| Parte nuova | Che cosa fa | Da dove nasce |
| --- | --- | --- |
| `home` | cartella dei dati, socket, `config.json` | percorsi che l'app e gli utenti usano già, documenti nostri |
| `secrets` | nasconde chiavi e token nei testi | formati pubblici delle chiavi; confronto dei risultati eseguendo la vecchia funzione |
| `jsondoc` | cambia un file di impostazioni senza toccare il resto | specifica JSON, nostri test di installazione degli hook |
| `procs` | elenco dei processi, programmi senza finestra | documentazione di Linux `/proc`, `ps`, API Win32 |
| `wording` | testi delle richieste di permesso | contratto `/desk/v1`, documentazione degli hook di Claude Code (campi di `tool_input`) |
| `rates` | prezzi e costi | pagina ufficiale dei prezzi Claude del 22 dicembre 2026; tabella OpenAI già nostra, **non** riverificata (sito non raggiungibile) |
| `claudelog`, `codexlog` | token, modello, titolo e fine turno dai registri | `docs/phase0/report.md`, registrazioni anonimizzate nostre, righe inventate |
| `webio` | risposte JSON e flusso di eventi | `docs/desk-protocol.md`, specifica SSE |
| `service` | il servizio: socket, istanza unica, vecchi hook http | `docs/desk-protocol.md`, `sidecar.rs`, comportamento del vecchio programma eseguito |
| `cli` | comandi | nostri `cmd/agentctl/desk*.go`, spostati |
| `telegram`, `cli/telegram.go` | avvisi e risposte su Telegram | [documentazione ufficiale dei bot](https://core.telegram.org/bots/api), contratto `/desk/v1`; il vecchio codice Telegram non è stato aperto |
| `client`, `computers`, `cli/computers.go` | più computer | contratto `/desk/v1`, documentazione della libreria standard di Go (`crypto/tls`); il vecchio codice (`node`, `devices`, `server`) non è stato aperto |
| `backend/cmd/nido/agentctl` | il programma | comandi usati dall'app e dagli hook |

### Sicurezza del nuovo servizio

- Ascolta solo su un socket del computer, chiuso agli altri utenti (su Windows vale la protezione della
  cartella dell'utente). Apre una porta di rete solo dopo `agentctl computers share`, e risponde solo ai
  computer abbinati ([sicurezza](computers.md#sicurezza)). `--network-opt-in` è accettato e non fa niente.
- Se esiste già il token degli hook http di un vecchio Nidō, ascolta anche su `127.0.0.1` solo per
  quegli hook, con token e controllo di `Host` e `Origin`. Senza token non ascolta.
- Chiama Telegram solo dopo l'abbinamento di una chat ([sicurezza](telegram.md#sicurezza)).
- I permessi restano come prima: senza una risposta dell'utente decide Claude Code.

### Tappe

1. **Fatta.** Pacchetti di base e lettura dei registri di Claude Code e Codex, con i loro test.
2. **Fatta.** `internal/desk` usa solo i nuovi pacchetti; riscritti i punti simili.
3. **Fatta.** Nuovo servizio e nuovo programma, con il test di confine (`boundary_test.go`).
4. **Fatta in parte.** Prove su Linux e misure (sotto). Mancano le prove con Claude Code vero.
5. **Fatta.** L'app compila il nuovo programma. Il proprietario ha chiesto il 22 dicembre di completare il lavoro
   senza aspettare le prove su Windows 11, che restano da fare prima di fidarsi.
6. **Scritta, da provare con un bot vero.** [Telegram](telegram.md): spento finché l'utente non lo accende;
   un permesso si approva solo dalla chat abbinata.
7. **Scritta, da provare tra due computer veri.** [Più computer](computers.md): spento di partenza, abbinati uno
   per uno, collegamento autenticato e cifrato.
8. **Fatta** nella PR #104: pannello aperto dall'icona di Nidō.
9. **Preparata.** Repo nuovo: `scripts/repo-pulito/esporta.py` crea la copia ([come](#creare-il-repo-nuovo)).
   Deciso dal proprietario il 22 dicembre: il repo nuovo si chiama `nido`, privato, e questo diventa
   `nido-archivio`. Si fa dopo aver unito questa PR e quando nessun altro lavoro usa questo repo.

## Che cosa entra nel repo nuovo

Entra solo ciò che è in questo elenco. "Nostro" vuol dire che il file non c'era nel commit importato e
che il confronto riga per riga con tutti i file importati non ha trovato parti copiate, salvo dove è scritto.
Il confronto trova le copie, non le parafrasi.

| Che cosa | Provenienza | Prima di copiarlo |
| --- | --- | --- |
| `backend/internal/desk/` | nostro | niente: copiato da solo compila e passa i test |
| `backend/cmd/nido/` | nostro | niente |
| `backend/go.mod` | da scrivere nuovo | nessuna dipendenza esterna; nuovo percorso del modulo |
| `desktop/`, tranne le righe sotto | nostro | controllare il README quando si copia |
| `desktop/src/app.css`, `desktop/src/themes.css` | nostri: la tavolozza di Agents Deck è stata sostituita dai tre temi (PR #104) | niente |
| `desktop/src/lib/pixel/avatar.ts` | nostro: la scelta delle pose è riscritta e `poses.ts` non c'è più (PR #111) | niente |
| i quattro font in `desktop/` | terzi, licenza OFL | portare anche il testo della licenza |
| icone in `desktop/src-tauri/icons/` | ridisegnate per Nidō | niente |
| `docs/`: PRODUCT, PLAN, VOICE-PILOT, DESIGN-RULES, CLOUD-SESSIONS, BACKEND-NOSTRO, desk-protocol, desk-backend, desk-voice-app, telegram, computers, github-claude, ram-mac-test, voice-mic-test, windows-prove, `phase0/` | nostri | togliere i rimandi a ciò che non entra |
| `docs/design-references/` | nostri; citano progetti con licenza MIT e Apache-2.0 | `icone-prima-dopo/`: le immagini "prima" mostrano le vecchie icone, non entrano. `decepticon-vincoli.md` è uno studio nostro, utile ma non necessario |
| `.github/workflows/`: `desktop.yml`, `desktop-release.yml`, `claude.yml`; `.github/scripts/desktop_release.py` e il suo test; di `docs/releasing.md` solo la parte sull'app | nostri | lo fa lo strumento |
| `.agents/` | nostro | niente |
| `README.md`, `LICENSE`, `THIRD-PARTY-LICENSES.md` | nostri, dalla PR #104; il confronto non trova parti originali | lo strumento toglie le righe su ciò che non entra |
| `AGENTS.md`, `REPO-MAP.md`, `.gitignore`, modello delle PR | in tutto o in parte di Agents Deck, o pieni di rimandi a ciò che non entra | scritti nuovi, in `scripts/repo-pulito/file/`. `ci.yml` non serve: basta `desktop.yml` |

Tutto il resto non entra. In particolare:

- `backend/` fuori dalle due cartelle sopra, `clients/`, `firmware/`, `proto/`, `packaging/`,
  `docs/images/` e i documenti su schede, telefono, link e rilasci: vengono da Agents Deck.
  Lo dice anche il loro `packaging/linux/copyright`: «License: none-yet».
- `DECK.md` è il README originale di Agents Deck con il nome cambiato: 337 righe uguali su 337.
- `install.sh` e `backend/internal/update/release.pub` contengono la **chiave pubblica con cui Agents
  Deck firma i suoi aggiornamenti**. Nel repo nuovo non deve esserci: un programma che la usa si fida
  degli aggiornamenti di altri.

### Creare il repo nuovo

```sh
python3 scripts/repo-pulito/esporta.py ../nido-pulito --repo iamstedes/nido
```

Copia i file dell'elenco, cambia il percorso del modulo Go e mette i file scritti nuovi. Si ferma con un
errore se trova un file importato, otto righe di fila uguali a uno di quelli, un link rotto o un rimando al
vecchio programma. Non crea repo e non manda niente in rete. Poi, dentro la cartella: test del backend, dell'app e
della parte Rust, `git init` e un primo commit senza la storia di qui.

## Che cosa è stato provato

| Sistema | Provato | Non provato |
| --- | --- | --- |
| Linux (contenitore) | test di tutto il backend; test del client Rust contro il mock del nuovo programma; nuovo programma copiato da solo in un'altra cartella: compila e passa i test; le 216 registrazioni di hook in `testdata/` mandate al vecchio e al nuovo servizio; copia per il repo nuovo: compila e passa i test di backend e interfaccia; app vera su Xvfb con XFCE e il nuovo servizio, avviato da lei: un permesso di un hook finto, arrivato da un secondo servizio abbinato, compare e si approva con un clic | Claude Code e Codex veri |
| Windows 11 | solo compilazione e controllo statico | tutto il resto; da provare per primi l'elenco dei processi e l'istanza unica, che sono nuovi |
| macOS | solo compilazione e controllo statico | tutto il resto |

Nel confronto sulle registrazioni l'albero delle sessioni, i token, le risposte agli hook e lo storico
sono risultati uguali dopo ogni evento, senza contare orari e identificativi. Cambiano due testi,
riscritti apposta: la domanda per creare un file e la frase durante la compattazione.

### Prova su Windows 11

In PowerShell, con gli strumenti di [windows-prove.md](windows-prove.md#0-cosa-serve-sul-pc) (CMake e LLVM non
servono: qui non c'è la dettatura). Fermati al primo passo che non dà il risultato atteso e copia
l'errore.

**A. Preparare**

| # | Che cosa fai | Che cosa devi vedere |
| --- | --- | --- |
| 1 | Chiudi Nidō dalla sua icona («Esci») e chiudi le sessioni Claude Code | la pillola sparisce |
| 2 | Dalla cartella del repo: `git fetch origin`, `git switch main`, `git pull` | nessun errore |
| 3 | `cd desktop`, poi `npm ci` | nessun errore |
| 4 | `npm run sidecar` | una riga con `./cmd/nido/agentctl`. Se c'è `./cmd/agentctl`, è il vecchio |
| 5 | `npm run tauri build -- --debug --no-bundle` | finisce senza errori |
| 6 | `$a = ".\src-tauri\target\debug\agentctl.exe"; & $a help` | la prima riga è «agentctl: Nidō on this computer» |
| 7 | `& $a status` | «the service is not running». Se dice che è attivo, il vecchio servizio gira ancora |

**B. Nuovo servizio con Claude Code nel plugin di VS Code**

| # | Che cosa fai | Che cosa devi vedere |
| --- | --- | --- |
| 8 | `.\src-tauri\target\debug\nido.exe`; se lo chiede, «Usa i miei agenti» | la pillola si apre e non segnala errori di collegamento |
| 9 | In un'altra finestra di PowerShell, sempre da `desktop`: ridai `$a = …` del passo 6, poi `& $a status` | «the service is running» |
| 10 | `& $a install-hooks claude`, leggi la modifica e rispondi `y` | «written». Vale per tutte le sessioni Claude Code del PC |
| 11 | Apri VS Code su una cartella di prova e fai fare a Claude un lavoro breve | la sessione compare in Nidō, al lavoro e poi finita |
| 12 | Fai chiedere un permesso, per esempio «crea il file prova.txt», e approva da Nidō | Claude prosegue senza chiedere di nuovo |
| 13 | Ripeti e nega da Nidō | il file non viene creato |
| 14 | Con due sessioni aperte, scrivi a una da Nidō | arriva una volta, solo a quella. Se l'invio non è possibile, Nidō lo dice |
| 15 | Chiudi Nidō con «Esci» e usa Claude in VS Code | Claude lavora come sempre |
| 16 | Riapri Nidō come al passo 8. Clic sull'icona di Nidō vicino all'orologio, poi un altro clic | il primo apre il pannello con gli agenti, il secondo lo chiude |
| 17 | Tasto destro sull'icona, «Impostazioni», cambia «Tema» | i colori cambiano subito |
| 18 | Chiudi Nidō con «Esci» e riaprilo | le sessioni aperte tornano e il tema è quello scelto |

**C. Telegram**, solo se la parte B è andata bene. Nidō deve essere aperto.

| # | Che cosa fai | Che cosa devi vedere |
| --- | --- | --- |
| 19 | `& $a telegram setup` e segui i passi | sul computer «Collegato», sul telefono «Collegato a Nidō» |
| 20 | Fai chiedere un permesso a Claude e premi **Approva** sul telefono entro 45 secondi | Claude prosegue; il messaggio diventa «Approvato» |
| 21 | Ripeti e premi **Nega** | Claude non lo fa; il messaggio diventa «Negato» |
| 22 | Fai chiedere un permesso e non rispondere | dopo 45 secondi «Tempo scaduto»; si risponde in VS Code |
| 23 | Fai finire un lavoro e premi «Leggi la risposta» | arriva il testo dell'ultima risposta |
| 24 | Rispondi a quel messaggio con un testo | «Consegnato» e il testo arriva una volta, oppure il motivo per cui non è partito |
| 25 | `/pausa`, poi un altro lavoro, poi `/riprendi` | nessun avviso durante la pausa |

**D. Tornare come prima**

| # | Che cosa fai | Che cosa devi vedere |
| --- | --- | --- |
| 26 | Se non vuoi tenere Telegram: `& $a telegram off` | «Telegram è scollegato» |
| 27 | `& $a uninstall-hooks claude`, rispondi `y`, poi chiudi Nidō | «written» |
| 28 | Apri il Nidō di prima e reinstalla gli hook da «Impostazioni», sezione «Claude Code» | le sessioni tornano a comparire |

Con gli esiti segna versione di Windows, `claude --version` e versione del plugin. Non copiare il token
del bot.

Su macOS e Linux, da `desktop/`: `npm run sidecar && npm run tauri dev`.

**E. Più computer**, se ne hai due: segui [computers.md](computers.md#collegarli). Fai chiedere un permesso sul
primo e approvalo dal secondo; poi `computers revoke`, e controlla che le sessioni spariscano.

## Che cosa si perde passando al nuovo programma

Il nuovo `agentctl` serve solo l'app desktop. La vecchia app della barra dei menu, telefono, schede e
dashboard web parlano con il vecchio e senza di lui non funzionano. Telegram e i computer collegati sono nuovi e vanno
ricollegati con `agentctl telegram setup` e `agentctl computers`. I due
servizi usano la stessa cartella e lo stesso socket, quindi ne gira uno alla volta.

## Che cosa resta aperto

- La storia di git di questo repo contiene ancora il codice originale, e così le cartelle che non sono
  state toccate. Per questo serve il repo nuovo.
- Il vecchio `agentctl` resta un'opera basata su Agents Deck, anche se ora usa i nostri pacchetti.
- Questo lavoro riduce il problema; che lo risolva del tutto può dirlo solo un legale.
