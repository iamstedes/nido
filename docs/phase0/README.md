# Fase 0 — come eseguire le verifiche sui tuoi PC

Tempo stimato: circa 1 ora per computer. Per la verifica del daemon Desk su Windows 11 vai a
[§8](#8-windows-11-verifica-del-daemon-desk-powershell). Nessun passo modifica `~/.claude/settings.json` o
`~/.codex/hooks.json`: gli hook vanno nelle impostazioni **di progetto** di una cartella di prova
nuova (`.claude/settings.local.json` e `.codex/hooks.json`), che valgono solo per le sessioni aperte
in quella cartella.

Lo stato delle verifiche è in [report.md](report.md).

## 1. Preparazione

### Windows 11 (PowerShell)

```powershell
winget install --id GoLang.Go -e          # Go 1.24 o più recente; poi riapri PowerShell
git clone https://github.com/iamstedes/nido
cd nido\backend
go build -o "$HOME\nido-probe\agentctl.exe" .\cmd\agentctl
$A = "$HOME\nido-probe\agentctl.exe"
```

### macOS 26 (zsh)

```sh
brew install go                            # oppure il pacchetto da go.dev
git clone https://github.com/iamstedes/nido
cd nido/backend
go build -o ~/nido-probe/agentctl ./cmd/nido/agentctl
A=~/nido-probe/agentctl
```

#### Mac senza Homebrew (per esempio Intel con macOS 26)

Homebrew non supporta più i Mac Intel. Usa i pacchetti ufficiali; Go può stare in una cartella di
lavoro, senza password di amministratore:

```sh
mkdir -p ~/nido-probe/tools && cd ~/nido-probe/tools
# nome e SHA256 dell'archivio: https://go.dev/dl/ (darwin-amd64 per Intel, darwin-arm64 per Apple Silicon)
curl -fsSLO https://go.dev/dl/go1.27.5.darwin-amd64.tar.gz
shasum -a 256 go1.27.5.darwin-amd64.tar.gz      # confrontalo con quello della pagina
tar -xzf go1.27.5.darwin-amd64.tar.gz           # crea ~/nido-probe/tools/go
export PATH="$HOME/nido-probe/tools/go/bin:$PATH"
export GOPATH="$HOME/nido-probe/tools/gopath" GOCACHE="$HOME/nido-probe/tools/gocache" GOTOOLCHAIN=local
go version
```

In alternativa c'è il pacchetto `.pkg` di go.dev (va in `/usr/local/go`, chiede la password). Per
`gh` usa l'archivio `macOS amd64` (o `arm64`) delle [release ufficiali](https://github.com/cli/cli/releases),
con l'eseguibile in una cartella del `PATH` (per esempio `~/.local/bin`). La CLI di Claude Code si
installa con l'installer ufficiale:

```sh
curl -fsSL https://claude.ai/install.sh | bash     # → ~/.local/bin/claude
```

Attenzione: la configurazione iniziale al primo avvio di `claude` (tema, login) ha aggiornato
`~/.claude/settings.json` (osservato dalla data di modifica). Lo fa la CLI, non la prova: se vuoi
confrontare, fai una copia del file prima del primo avvio.

I test che richiedono `tmux` o mbedTLS 3 di Homebrew vengono saltati: è normale.

## 2. Build e test del daemon

Dalla cartella `backend`:

```sh
go vet ./...
go test ./... > ~/nido-probe-gotest.txt 2>&1     # PowerShell: 2>&1 | Out-File $HOME\nido-probe-gotest.txt
```

Poi avvia un daemon **di prova**, con una cartella dati separata. Così non vede né tocca le tue
sessioni reali, perché un deck di prova non osserva le altre app:

```powershell
# Windows
$env:AGENTSTERM_HOME = "$HOME\nido-probe\deck"
mkdir $env:AGENTSTERM_HOME -Force | Out-Null
'{"localAddr":"127.0.0.1:7350","deviceAddr":""}' | Out-File -Encoding ascii "$env:AGENTSTERM_HOME\config.json"
& $A serve                                 # resta in esecuzione: lascia aperta questa finestra
```

In una **seconda** finestra PowerShell, con la stessa variabile:

```powershell
$A = "$HOME\nido-probe\agentctl.exe"; $env:AGENTSTERM_HOME = "$HOME\nido-probe\deck"
& $A status                                # deve rispondere tramite il socket unix
& $A ls
```

```sh
# macOS
export AGENTSTERM_HOME=~/nido-probe/deck; mkdir -p $AGENTSTERM_HOME
echo '{"localAddr":"127.0.0.1:7350","deviceAddr":""}' > $AGENTSTERM_HOME/config.json
$A serve &                                # in background nella stessa finestra
$A status; $A ls
```

Annota: il daemon parte? `status` risponde (cioè il socket unix funziona)? Quali test falliscono?
Al termine fermalo: Ctrl+C nella sua finestra (Windows), `kill %1` (macOS).

## 3. Cartella di prova e probe

```sh
# Windows: & $A hook-probe setup-project "$HOME\nido-probe-project" --hold 30s
$A hook-probe setup-project ~/nido-probe-project --hold 30s
```

Il comando crea la cartella (deve essere nuova) e stampa il comando per avviare il probe. I record
vanno di default in `~/nido-probe`; per tenerli in una sola cartella di lavoro aggiungi
`--dir <cartella>` sia a `setup-project` sia a `serve` (il percorso finisce anche negli hook di Codex).
Avvialo in una finestra che resta aperta:

```sh
$A hook-probe serve --hold 30s          # mostra ogni evento in tempo reale
```

Se Windows chiede di consentire `agentctl.exe` sulla rete, rispondi di no: il probe ascolta solo su
`127.0.0.1`.

## 4. Scenari

Apri `~/nido-probe-project` in quattro modi e segui `PROBE.md` (è nella cartella):

| Superficie | Come aprirla |
|---|---|
| Claude CLI | `cd ~/nido-probe-project; claude` |
| Claude app desktop | scheda **Code**, scegli la cartella `nido-probe-project` |
| Codex CLI | `cd ~/nido-probe-project; codex`; quando chiede, considera la cartella **affidabile** e **approva gli hook** |
| Codex app | apri la cartella come progetto, con la stessa approvazione |

Per lo scenario S2 il probe va riavviato con opzioni diverse (`PROBE.md` dice quali).

Accorgimenti emersi su macOS:

- Nell'app desktop scegli esplicitamente la cartella di prova quando apri la sessione: altrimenti
  parte nell'ultima cartella usata, senza hook, e il probe non riceve niente.
- Imposta la modalità di permessi che chiede ogni volta: in `auto` le richieste di S2 non compaiono.
- In S2 usa un nome di file nuovo a ogni variante (`note2.txt`, `note3.txt`…): se ricorda di aver
  già creato il file, il modello risponde senza usare tool.
- In S7 chiedi un testo lungo senza tool (per esempio un racconto) e interrompi mentre scorre:
  i comandi brevi finiscono prima di poter premere Esc, e in `auto` un `sleep` va in background.
- Il probe scrive il record di un `PermissionRequest` solo quando risponde (dopo `--hold`): non
  riavviarlo prima che sia passato il tempo di attesa.

## 5. Processi, finestre e transcript (solo lettura)

Con almeno una sessione per superficie aperta:

```powershell
# Windows
claude agents --json > "$HOME\nido-probe\claude-agents.json"
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'claude|codex|node|WindowsTerminal|OpenConsole|conhost|Code' } |
  Select-Object ProcessId, ParentProcessId, Name, CommandLine | Export-Csv "$HOME\nido-probe\processes.csv" -NoTypeInformation
Get-ChildItem "$HOME\.claude\projects" -Recurse -Filter *.meta.json | Select-Object -First 5 FullName
Get-ChildItem "$HOME\.codex\sessions" -Recurse -Filter rollout-*.jsonl | Sort-Object LastWriteTime -Descending | Select-Object -First 5 FullName
Start-Process "codex://threads/<id di un thread>"     # H12: si apre il thread nell'app Codex?
```

```sh
# macOS
claude agents --json > ~/nido-probe/claude-agents.json
ps -axo pid,ppid,comm | grep -iE 'claude|codex|node|Terminal|iTerm' > ~/nido-probe/processes.txt
find ~/.claude/projects -name '*.meta.json' | head -5
find ~/.codex/sessions -name 'rollout-*.jsonl' -mtime -1 | head -5
```

## 6. Cosa mandarmi

1. `agentctl hook-probe summary` (il testo).
2. La tabella delle annotazioni di `PROBE.md`.
3. `~/nido-probe-gotest.txt` e l'esito di `status`/`ls`.
4. Per le fixture: `agentctl hook-probe anonymize --in <hooks-AAAAMMGG.jsonl> --out fixture.jsonl
   --replace "<nome progetto>=probe-project"`. **Rileggi il file prima di mandarlo**: contiene i
   prompt degli scenari e i percorsi già sostituiti.

In alternativa a tutto il punto 6, puoi collegare una cartella del tuo computer a questa sessione
(Remote Control nell'app desktop di Claude): leggo io i file, sempre senza modificare quelli globali.

## 7. Pulizia

Cancella `~/nido-probe-project`, `~/nido-probe` e `~/nido-probe`. Per Codex, rimuovi
anche la voce di trust della cartella di prova da `~/.codex/config.toml`: è una sezione
`[hooks.state."…nido-probe-project…"]` aggiunta da Codex quando hai approvato gli hook.

## 8. Windows 11: verifica del daemon Desk (PowerShell)

Lo stesso giro della verifica su macOS ([report.md](report.md), «macOS 26 Intel: verifica del
daemon»), su Windows 11 con Claude Code: è il flusso principale del pilota. Tempo stimato: 1 ora.
Strumenti solo ufficiali: PowerShell di Windows, `winget` o l'installer di go.dev, `git`, `curl.exe`
(incluso in Windows 11), Claude Code dall'installer ufficiale. **Nessun passo scrive in
`%USERPROFILE%\.claude\settings.json`, `%USERPROFILE%\.codex\hooks.json` o in
`%LOCALAPPDATA%\nido`**: daemon, token e socket stanno in una cartella di prova, gli
hook nelle impostazioni di una cartella di progetto nuova.

### 8.1 Preparazione

```powershell
winget install --id GoLang.Go -e            # oppure l'installer .msi di https://go.dev/dl/; poi riapri PowerShell
winget install --id Git.Git -e              # se manca git
go version                                  # 1.24.1 o più recente
git clone https://github.com/iamstedes/nido "$HOME\nido-desk\nido"
cd "$HOME\nido-desk\nido\backend"
go build -o "$HOME\nido-desk\agentctl.exe" .\cmd\agentctl
$A = "$HOME\nido-desk\agentctl.exe"
```

Claude Code: installalo con l'installer ufficiale (https://docs.claude.com, sezione Claude Code)
se non c'è già. **Prima del primo avvio** prendi l'impronta delle impostazioni globali, per
mostrare alla fine che la prova non le ha toccate (la CLI stessa le aggiorna al primo avvio: tema,
login):

```powershell
Get-FileHash "$HOME\.claude\settings.json" -ErrorAction SilentlyContinue | Format-List Hash, Path
```

Annota anche:

```powershell
claude --version
[Environment]::OSVersion.Version            # build di Windows
$env:USERNAME                               # ha lettere accentate? (vedi 8.6, socket)
Get-Command bash -ErrorAction SilentlyContinue | Format-List Source   # c'è Git Bash nel PATH?
curl.exe --version                          # tra le Features deve esserci UnixSockets
```

### 8.2 Build e test

```powershell
cd "$HOME\nido-desk\nido\backend"
go vet ./...
go test ./... 2>&1 | Out-File "$HOME\nido-desk\gotest.txt"
go test ./internal/desk/... ./cmd/nido/agentctl/
```

Su Windows alcuni test di upstream saltano per l'ambiente (tmux, Bluetooth): annota quali
**falliscono**.

### 8.3 Daemon di prova

Prima finestra PowerShell:

```powershell
$A = "$HOME\nido-desk\agentctl.exe"
$env:AGENTSTERM_HOME = "$HOME\nido-desk\deck"
New-Item -ItemType Directory -Force $env:AGENTSTERM_HOME | Out-Null
'{"localAddr":"127.0.0.1:7350","deviceAddr":""}' | Out-File -Encoding ascii "$env:AGENTSTERM_HOME\config.json"
& $A serve                                  # resta in esecuzione: lascia aperta la finestra
```

Se Windows Defender Firewall chiede di consentire `agentctl.exe`, rispondi di no: il daemon di
prova ascolta solo su `127.0.0.1` e sul socket.

Seconda finestra PowerShell, con le stesse variabili (servono in tutte le finestre che seguono):

```powershell
$A = "$HOME\nido-desk\agentctl.exe"; $env:AGENTSTERM_HOME = "$HOME\nido-desk\deck"
& $A status                                 # risponde tramite il socket unix
$S = & $A desk-socket; $S                   # il percorso del socket
curl.exe -s --unix-socket $S http://x/desk/v1/tree
```

Le decisioni del deck si mandano con `curl.exe` e un file JSON (così PowerShell non tocca le
virgolette):

```powershell
'{"decision":"allow"}' | Out-File -Encoding ascii "$HOME\nido-desk\allow.json"
'{"decision":"deny","message":"prova"}' | Out-File -Encoding ascii "$HOME\nido-desk\deny.json"
```

Annota: il daemon parte? `status` risponde? `desk-socket` stampa un percorso dentro
`nido-desk\deck` (o nella cartella temporanea, se è più lungo di 100 byte)? `curl.exe` legge il
tree?

Lascia aperta una **terza** finestra che registra il journal per tutta la prova:

```powershell
$A = "$HOME\nido-desk\agentctl.exe"; $env:AGENTSTERM_HOME = "$HOME\nido-desk\deck"
$S = & $A desk-socket
curl.exe -sN --unix-socket $S http://x/desk/v1/events | Tee-Object "$HOME\nido-desk\events.txt"
```

### 8.4 Hook di progetto da `install-hooks --dry-run`

`install-hooks --dry-run` mostra il file che scriverebbe e non scrive niente. Puntato su una
cartella di configurazione **vuota** (`CLAUDE_CONFIG_DIR`, solo per quel comando), il «file nuovo»
che mostra è il blocco `hooks` completo per il daemon di prova: socket, porta e token della
cartella `deck`. Lo si copia nelle impostazioni locali di una cartella di progetto nuova.

```powershell
$P = "$HOME\nido-desk-project"
New-Item -ItemType Directory $P | Out-Null              # deve essere nuova
New-Item -ItemType Directory "$P\.claude" | Out-Null
$empty = "$HOME\nido-desk\claude-config-empty"
New-Item -ItemType Directory -Force $empty | Out-Null
$env:CLAUDE_CONFIG_DIR = $empty
$out = & $A install-hooks claude --dry-run
Remove-Item Env:CLAUDE_CONFIG_DIR
$out | Select-Object -First 1                            # "claude: ...\claude-config-empty\settings.json"
$json = $out | Where-Object { $_ -like '+ *' } | ForEach-Object { $_.Substring(2) }
[IO.File]::WriteAllLines("$P\.claude\settings.local.json", [string[]]$json)   # UTF-8 senza BOM
Get-Content "$P\.claude\settings.local.json" -Raw | ConvertFrom-Json | Out-Null   # nessun errore: JSON valido
Get-ChildItem $empty                                     # vuota: il dry-run non ha scritto
```

Controlla nel file: `SessionStart` ha un hook `command` che inizia con il percorso di
`agentctl.exe` **tra virgolette** e finisce con `--socket "<percorso del socket>"`; gli altri eventi
hanno un hook `http` verso `http://127.0.0.1:7350/desk/v1/hooks/claude` con `X-Desk-Token`.

Per Codex (facoltativo, non blocca il pilota): lo stesso con `$env:CODEX_HOME` su una cartella
vuota, `install-hooks codex --dry-run`, e il risultato in `$P\.codex\hooks.json`. Codex chiede di
approvare gli hook alla prima sessione.

### 8.5 Scenari a–f

Apri `$P` con la CLI (`cd $P; claude`) e, in un secondo giro, nella scheda **Code** dell'app
desktop scegliendo esplicitamente la cartella. Imposta la modalità di permessi che chiede ogni volta.
Per ogni scenario guarda il journal (terza finestra) e, se serve, il tree:

```powershell
curl.exe -s --unix-socket $S http://x/desk/v1/tree | ConvertFrom-Json | ConvertTo-Json -Depth 8
```

| Scenario | Cosa fare | Atteso |
|---|---|---|
| a) turno semplice | «Leggi README.md e riassumilo in due righe» (crea prima un README.md) | un `task_done`, nessun `subagent_done`; nel tree `surface` `cli` (o `desktop` nell'app), `model`, titolo |
| b) permesso risposto nello strumento | «Crea note.txt con scritto ciao»; rispondi **Sì** nella finestra del terminale o dell'app | `needs_you(permission)` con `requestId`, poi `permission_closed` `answered_elsewhere`, nodo `working`. Poi una decisione tardiva: `curl.exe -s -w "%{http_code}" -X POST --unix-socket $S -H "Content-Type: application/json" -d "@$HOME\nido-desk\allow.json" http://x/desk/v1/permissions/<requestId>` → `409` "answered in the agent's own dialog", file scritto una volta |
| c) deny dal deck | «Crea note2.txt…»; entro 45 s: `curl.exe -s -w "%{http_code}" -X POST --unix-socket $S -H "Content-Type: application/json" -d "@$HOME\nido-desk\deny.json" http://x/desk/v1/permissions/<requestId>` | `204`, `permission_closed` `denied`, nodo non appeso. Annota cosa fa poi l'agente: **non** deve cercare la causa nei file di `.claude` (V2) |
| d) domanda | «Prima di fare qualsiasi cosa chiedimi con AskUserQuestion quale file leggere» | `needs_you(question)` senza `requestId`, nessuna voce in `permissions`, `attention_cleared(question)` alla risposta |
| e1) subagenti in background | «Usa due subagenti Explore in background per contare le righe di due file» | 2 `subagent_started`/`subagent_done`, un solo `task_done` alla fine |
| e2) comando in background | «Esegui con Bash `Start-Sleep 60` (o `sleep 60` se la shell è bash) in background e dimmi quando ha finito» | `working` con `activity` "1 background command running" per circa 60 s, poi un solo `task_done` |
| f) interruzione | chiedi un racconto lungo e premi Esc (CLI) o stop (app) mentre scorre | nessun `task_done`; il nodo passa a `idle` circa 30 s dopo l'interruzione |

Alla fine della CLI: `/exit` → `session_ended`.

Annota anche quale shell usa Claude Code per i comandi `Bash` (si vede nel tool) e se l'hook
`SessionStart` è arrivato (nel tree la sessione compare **prima** del primo prompt, con
`surface: unknown`, come V4 su macOS). Se non compare prima del primo prompt, l'hook `command` non è
partito: annota l'errore che mostra Claude Code (`claude --debug` lo stampa).

### 8.6 Controlli specifici di Windows

- **Socket con un nome utente accentato**: se `$env:USERNAME` ha lettere accentate e `status` o
  `curl.exe --unix-socket` falliscono, annota il messaggio e il percorso di `desk-socket`.
- **Catena dei processi** (focus): con la sessione della CLI aperta,
  `curl.exe -s -X POST --unix-socket $S http://x/desk/v1/nodes/<id del nodo padre>/focus-target`
  deve dire `"kind":"terminal"` e una `processChain` che arriva a `WindowsTerminal.exe` (o
  `OpenConsole.exe`, `conhost.exe`, `Code.exe`); per la sessione dell'app `claude-desktop`. L'id del
  nodo padre è il `rootId` della sessione nel tree (per esempio `claude:<id della sessione>`).
- **Processi**: con le sessioni aperte, esporta i processi con l'ora di avvio (il daemon la usa per
  non seguire un PID padre riusato):

  ```powershell
  Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'claude|codex|node|pwsh|powershell|cmd|bash|WindowsTerminal|OpenConsole|conhost|Code' } |
    Select-Object ProcessId, ParentProcessId, Name, CreationDate | Export-Csv "$HOME\nido-desk\processes.csv" -NoTypeInformation
  ```

### 8.7 Controllo V3 (costo dopo l'ultimo turno)

Subito dopo il `task_done` di e2, e di nuovo 20 s dopo, leggi il costo della sessione:

```powershell
(curl.exe -s --unix-socket $S http://x/desk/v1/tree | ConvertFrom-Json).sessions | Select-Object key, costUsd
```

Poi confronta l'ora dell'ultima risposta nel transcript con quella del `task_done` nel journal:

```powershell
$t = Get-ChildItem "$HOME\.claude\projects" -Recurse -Filter *.jsonl | Where-Object { $_.FullName -notmatch '\\subagents\\' } |
  Sort-Object LastWriteTime -Descending | Select-Object -First 1
$t.FullName
Get-Content $t.FullName -Tail 3 | ForEach-Object { ($_ | ConvertFrom-Json) | Select-Object type, timestamp }
Select-String -Path "$HOME\nido-desk\events.txt" -Pattern 'task_done' | Select-Object -Last 1
```

Annota: il costo sale tra le due letture? L'ultima riga `assistant` del transcript ha un
`timestamp` **dopo** il `task_done`? Se sì, l'uso arriva dopo lo `Stop`, e la correzione di V3
(il daemon rilegge per 15 s) deve far salire il costo entro quei 15 s.

### 8.8 Fine e pulizia

1. Ferma il daemon (Ctrl+C nella prima finestra) e la registrazione (Ctrl+C nella terza).
2. Ripeti `Get-FileHash "$HOME\.claude\settings.json"`: l'impronta deve essere uguale a quella di
   8.1 (se la CLI non l'ha cambiata al primo avvio).
3. Mandami: `gotest.txt`, le annotazioni, l'esito della tabella 8.5 per CLI e app, `processes.csv`
   e `events.txt` **dopo averli riletti** (contiene i prompt degli scenari e percorsi locali).
4. Cancella `$HOME\nido-desk` e `$HOME\nido-desk-project`. Per Codex, se l'hai provato,
   togli da `%USERPROFILE%\.codex\config.toml` la sezione `[hooks.state."…nido-desk-project…"]`
   che Codex ha aggiunto quando hai approvato gli hook.
