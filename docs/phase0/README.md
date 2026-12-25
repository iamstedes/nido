# Phase 0 — how to run the checks on your PCs

Estimated time: about 1 hour per computer. To check the Desk daemon on Windows 11 go to
[§8](#8-windows-11-checking-the-desk-daemon-powershell). No step modifies `~/.claude/settings.json` or
`~/.codex/hooks.json`: the hooks go into the **project** settings of a new test folder
(`.claude/settings.local.json` and `.codex/hooks.json`), which apply only to sessions opened
in that folder.

The state of the checks is in [report.md](report.md).

## 1. Preparation

### Windows 11 (PowerShell)

```powershell
winget install --id GoLang.Go -e          # Go 1.27.5 or newer; then reopen PowerShell
git clone https://github.com/tinyoddthings/nido
cd nido\backend
go build -o "$HOME\nido-probe\agentctl.exe" .\cmd\agentctl
$A = "$HOME\nido-probe\agentctl.exe"
```

### macOS 26 (zsh)

```sh
brew install go                            # or the package from go.dev
git clone https://github.com/tinyoddthings/nido
cd nido/backend
go build -o ~/nido-probe/agentctl ./cmd/nido/agentctl
A=~/nido-probe/agentctl
```

#### Mac without Homebrew (for example Intel with macOS 26)

Homebrew no longer supports Intel Macs. Use the official packages; Go can live in a work
folder, without an administrator password:

```sh
mkdir -p ~/nido-probe/tools && cd ~/nido-probe/tools
# archive name and SHA256: https://go.dev/dl/ (darwin-amd64 for Intel, darwin-arm64 for Apple Silicon)
curl -fsSLO https://go.dev/dl/go1.27.5.darwin-amd64.tar.gz
shasum -a 256 go1.27.5.darwin-amd64.tar.gz      # compare it with the one on the page
tar -xzf go1.27.5.darwin-amd64.tar.gz           # creates ~/nido-probe/tools/go
export PATH="$HOME/nido-probe/tools/go/bin:$PATH"
export GOPATH="$HOME/nido-probe/tools/gopath" GOCACHE="$HOME/nido-probe/tools/gocache" GOTOOLCHAIN=local
go version
```

Alternatively there is go.dev's `.pkg` package (goes into `/usr/local/go`, asks for the password). For
`gh` use the `macOS amd64` (or `arm64`) archive of the [official releases](https://github.com/cli/cli/releases),
with the executable in a folder of the `PATH` (for example `~/.local/bin`). The Claude Code CLI is
installed with the official installer:

```sh
curl -fsSL https://claude.ai/install.sh | bash     # → ~/.local/bin/claude
```

Note: the initial setup at the first run of `claude` (theme, login) updated
`~/.claude/settings.json` (observed from the modification date). The CLI does it, not the test: if you want
to compare, copy the file before the first run.

Tests that need `tmux` or Homebrew's mbedTLS 3 are skipped: that's normal.

## 2. Build and test of the daemon

From the `backend` folder:

```sh
go vet ./...
go test ./... > ~/nido-probe-gotest.txt 2>&1     # PowerShell: 2>&1 | Out-File $HOME\nido-probe-gotest.txt
```

Then start a **test** daemon, with a separate data folder. That way it neither sees nor touches your
real sessions, because a test deck doesn't watch other apps:

```powershell
# Windows
$env:AGENTSTERM_HOME = "$HOME\nido-probe\deck"
mkdir $env:AGENTSTERM_HOME -Force | Out-Null
'{"localAddr":"127.0.0.1:7350","deviceAddr":""}' | Out-File -Encoding ascii "$env:AGENTSTERM_HOME\config.json"
& $A serve                                 # keeps running: leave this window open
```

In a **second** PowerShell window, with the same variable:

```powershell
$A = "$HOME\nido-probe\agentctl.exe"; $env:AGENTSTERM_HOME = "$HOME\nido-probe\deck"
& $A status                                # must answer through the unix socket
& $A ls
```

```sh
# macOS
export AGENTSTERM_HOME=~/nido-probe/deck; mkdir -p $AGENTSTERM_HOME
echo '{"localAddr":"127.0.0.1:7350","deviceAddr":""}' > $AGENTSTERM_HOME/config.json
$A serve &                                # in the background in the same window
$A status; $A ls
```

Note: does the daemon start? Does `status` answer (that is, does the unix socket work)? Which tests fail?
When done stop it: Ctrl+C in its window (Windows), `kill %1` (macOS).

## 3. Test folder and probe

```sh
# Windows: & $A hook-probe setup-project "$HOME\nido-probe-project" --hold 30s
$A hook-probe setup-project ~/nido-probe-project --hold 30s
```

The command creates the folder (it must be new) and prints the command to start the probe. Records
go by default into `~/nido-probe`; to keep them in a single work folder add
`--dir <folder>` to both `setup-project` and `serve` (the path also ends up in the Codex hooks).
Start it in a window that stays open:

```sh
$A hook-probe serve --hold 30s          # shows every event in real time
```

If Windows asks to allow `agentctl.exe` on the network, answer no: the probe listens only on
`127.0.0.1`.

## 4. Scenarios

Open `~/nido-probe-project` in four ways and follow `PROBE.md` (it is in the folder):

| Surface | How to open it |
|---|---|
| Claude CLI | `cd ~/nido-probe-project; claude` |
| Claude desktop app | **Code** tab, choose the `nido-probe-project` folder |
| Codex CLI | `cd ~/nido-probe-project; codex`; when asked, consider the folder **trusted** and **approve the hooks** |
| Codex app | open the folder as a project, with the same approval |

For scenario S2 the probe must be restarted with different options (`PROBE.md` says which).

Precautions that emerged on macOS:

- In the desktop app explicitly choose the test folder when you open the session: otherwise it
  starts in the last folder used, without hooks, and the probe receives nothing.
- Set the permission mode that asks every time: in `auto` S2's requests don't appear.
- In S2 use a new file name for each variant (`note2.txt`, `note3.txt`…): if it remembers having
  already created the file, the model answers without using tools.
- In S7 ask for a long text without tools (for example a story) and interrupt while it flows:
  short commands finish before you can press Esc, and in `auto` a `sleep` goes to the background.
- The probe writes a `PermissionRequest` record only when it answers (after `--hold`): don't
  restart it before the wait time has passed.

## 5. Processes, windows and transcripts (read only)

With at least one session per surface open:

```powershell
# Windows
claude agents --json > "$HOME\nido-probe\claude-agents.json"
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'claude|codex|node|WindowsTerminal|OpenConsole|conhost|Code' } |
  Select-Object ProcessId, ParentProcessId, Name, CommandLine | Export-Csv "$HOME\nido-probe\processes.csv" -NoTypeInformation
Get-ChildItem "$HOME\.claude\projects" -Recurse -Filter *.meta.json | Select-Object -First 5 FullName
Get-ChildItem "$HOME\.codex\sessions" -Recurse -Filter rollout-*.jsonl | Sort-Object LastWriteTime -Descending | Select-Object -First 5 FullName
Start-Process "codex://threads/<id of a thread>"     # H12: does the thread open in the Codex app?
```

```sh
# macOS
claude agents --json > ~/nido-probe/claude-agents.json
ps -axo pid,ppid,comm | grep -iE 'claude|codex|node|Terminal|iTerm' > ~/nido-probe/processes.txt
find ~/.claude/projects -name '*.meta.json' | head -5
find ~/.codex/sessions -name 'rollout-*.jsonl' -mtime -1 | head -5
```

## 6. What to send me

1. `agentctl hook-probe summary` (the text).
2. The notes table of `PROBE.md`.
3. `~/nido-probe-gotest.txt` and the result of `status`/`ls`.
4. For the fixtures: `agentctl hook-probe anonymize --in <hooks-YYYYMMDD.jsonl> --out fixture.jsonl
   --replace "<project name>=probe-project"`. **Reread the file before sending it**: it contains the
   scenarios' prompts and the paths already replaced.

As an alternative to all of point 6, you can link a folder of your computer to this session
(Remote Control in the Claude desktop app): I read the files myself, still without modifying the global ones.

## 7. Cleanup

Delete `~/nido-probe-project` and `~/nido-probe`. For Codex, also remove
the trust entry of the test folder from `~/.codex/config.toml`: it is a
`[hooks.state."…nido-probe-project…"]` section added by Codex when you approved the hooks.

## 8. Windows 11: checking the Desk daemon (PowerShell)

The same round as the check on macOS ([report.md](report.md), "macOS 26 Intel: daemon
check"), on Windows 11 with Claude Code: it is the pilot's main flow. Estimated time: 1 hour.
Official tools only: Windows PowerShell, `winget` or go.dev's installer, `git`, `curl.exe`
(included in Windows 11), Claude Code from the official installer. **No step writes to
`%USERPROFILE%\.claude\settings.json`, `%USERPROFILE%\.codex\hooks.json` or
`%LOCALAPPDATA%\nido`**: daemon, token and socket live in a test folder, the
hooks in the settings of a new project folder.

### 8.1 Preparation

```powershell
winget install --id GoLang.Go -e            # or the .msi installer from https://go.dev/dl/; then reopen PowerShell
winget install --id Git.Git -e              # if git is missing
go version                                  # 1.27.5 or newer
git clone https://github.com/tinyoddthings/nido "$HOME\nido-desk\nido"
cd "$HOME\nido-desk\nido\backend"
go build -o "$HOME\nido-desk\agentctl.exe" .\cmd\agentctl
$A = "$HOME\nido-desk\agentctl.exe"
```

Claude Code: install it with the official installer (https://docs.claude.com, Claude Code section)
if it isn't there already. **Before the first run** take the fingerprint of the global settings, to
show at the end that the test didn't touch them (the CLI itself updates them at first run: theme,
login):

```powershell
Get-FileHash "$HOME\.claude\settings.json" -ErrorAction SilentlyContinue | Format-List Hash, Path
```

Also note:

```powershell
claude --version
[Environment]::OSVersion.Version            # Windows build
$env:USERNAME                               # does it have accented letters? (see 8.6, socket)
Get-Command bash -ErrorAction SilentlyContinue | Format-List Source   # is Git Bash in the PATH?
curl.exe --version                          # Features must include UnixSockets
```

### 8.2 Build and tests

```powershell
cd "$HOME\nido-desk\nido\backend"
go vet ./...
go test ./... 2>&1 | Out-File "$HOME\nido-desk\gotest.txt"
go test ./internal/desk/... ./cmd/nido/agentctl/
```

On Windows some upstream tests are skipped for the environment (tmux, Bluetooth): note which ones
**fail**.

### 8.3 Test daemon

First PowerShell window:

```powershell
$A = "$HOME\nido-desk\agentctl.exe"
$env:AGENTSTERM_HOME = "$HOME\nido-desk\deck"
New-Item -ItemType Directory -Force $env:AGENTSTERM_HOME | Out-Null
'{"localAddr":"127.0.0.1:7350","deviceAddr":""}' | Out-File -Encoding ascii "$env:AGENTSTERM_HOME\config.json"
& $A serve                                  # keeps running: leave the window open
```

If Windows Defender Firewall asks to allow `agentctl.exe`, answer no: the test
daemon listens only on `127.0.0.1` and on the socket.

Second PowerShell window, with the same variables (needed in all the windows that follow):

```powershell
$A = "$HOME\nido-desk\agentctl.exe"; $env:AGENTSTERM_HOME = "$HOME\nido-desk\deck"
& $A status                                 # answers through the unix socket
$S = & $A desk-socket; $S                   # the socket path
curl.exe -s --unix-socket $S http://x/desk/v1/tree
```

The deck's decisions are sent with `curl.exe` and a JSON file (so PowerShell doesn't touch the
quotes):

```powershell
'{"decision":"allow"}' | Out-File -Encoding ascii "$HOME\nido-desk\allow.json"
'{"decision":"deny","message":"test"}' | Out-File -Encoding ascii "$HOME\nido-desk\deny.json"
```

Note: does the daemon start? Does `status` answer? Does `desk-socket` print a path inside
`nido-desk\deck` (or in the temporary folder, if longer than 100 bytes)? Does `curl.exe` read the
tree?

Leave a **third** window open that records the journal for the whole test:

```powershell
$A = "$HOME\nido-desk\agentctl.exe"; $env:AGENTSTERM_HOME = "$HOME\nido-desk\deck"
$S = & $A desk-socket
curl.exe -sN --unix-socket $S http://x/desk/v1/events | Tee-Object "$HOME\nido-desk\events.txt"
```

### 8.4 Project hooks from `install-hooks --dry-run`

`install-hooks --dry-run` shows the file it would write and writes nothing. Pointed at an
**empty** configuration folder (`CLAUDE_CONFIG_DIR`, only for that command), the "new file"
it shows is the complete `hooks` block for the test daemon: socket, port and token of the
`deck` folder. You copy it into the local settings of a new project folder.

```powershell
$P = "$HOME\nido-desk-project"
New-Item -ItemType Directory $P | Out-Null              # must be new
New-Item -ItemType Directory "$P\.claude" | Out-Null
$empty = "$HOME\nido-desk\claude-config-empty"
New-Item -ItemType Directory -Force $empty | Out-Null
$env:CLAUDE_CONFIG_DIR = $empty
$out = & $A install-hooks claude --dry-run
Remove-Item Env:CLAUDE_CONFIG_DIR
$out | Select-Object -First 1                            # "claude: ...\claude-config-empty\settings.json"
$json = $out | Where-Object { $_ -like '+ *' } | ForEach-Object { $_.Substring(2) }
[IO.File]::WriteAllLines("$P\.claude\settings.local.json", [string[]]$json)   # UTF-8 without BOM
Get-Content "$P\.claude\settings.local.json" -Raw | ConvertFrom-Json | Out-Null   # no error: valid JSON
Get-ChildItem $empty                                     # empty: the dry-run didn't write
```

Check in the file: `SessionStart` has a `command` hook that starts with the path of
`agentctl.exe` **in quotes** and ends with `--socket "<socket path>"`; the other events
have an `http` hook towards `http://127.0.0.1:7350/desk/v1/hooks/claude` with `X-Desk-Token`.

For Codex (optional, doesn't block the pilot): the same with `$env:CODEX_HOME` on an empty
folder, `install-hooks codex --dry-run`, and the result in `$P\.codex\hooks.json`. Codex asks to
approve the hooks at the first session.

### 8.5 Scenarios a–f

Open `$P` with the CLI (`cd $P; claude`) and, in a second round, in the desktop app's **Code** tab
explicitly choosing the folder. Set the permission mode that asks every time.
For each scenario watch the journal (third window) and, if needed, the tree:

```powershell
curl.exe -s --unix-socket $S http://x/desk/v1/tree | ConvertFrom-Json | ConvertTo-Json -Depth 8
```

| Scenario | What to do | Expected |
|---|---|---|
| a) simple turn | "Read README.md and summarize it in two lines" (create a README.md first) | one `task_done`, no `subagent_done`; in the tree `surface` `cli` (or `desktop` in the app), `model`, title |
| b) permission answered in the tool | "Create note.txt saying hello"; answer **Yes** in the terminal or app window | `needs_you(permission)` with `requestId`, then `permission_closed` `answered_elsewhere`, node `working`. Then a late decision: `curl.exe -s -w "%{http_code}" -X POST --unix-socket $S -H "Content-Type: application/json" -d "@$HOME\nido-desk\allow.json" http://x/desk/v1/permissions/<requestId>` → `409` "answered in the agent's own dialog", file written once |
| c) deny from the deck | "Create note2.txt…"; within 45 s: `curl.exe -s -w "%{http_code}" -X POST --unix-socket $S -H "Content-Type: application/json" -d "@$HOME\nido-desk\deny.json" http://x/desk/v1/permissions/<requestId>` | `204`, `permission_closed` `denied`, node not left hanging. Note what the agent does next: it must **not** look for the cause in the `.claude` files (V2) |
| d) question | "Before doing anything, ask me with AskUserQuestion which file to read" | `needs_you(question)` without `requestId`, no entry in `permissions`, `attention_cleared(question)` on the answer |
| e1) background subagents | "Use two Explore subagents in the background to count the lines of two files" | 2 `subagent_started`/`subagent_done`, only one `task_done` at the end |
| e2) background command | "Run `Start-Sleep 60` with Bash (or `sleep 60` if the shell is bash) in the background and tell me when it's done" | `working` with `activity` "1 background command running" for about 60 s, then only one `task_done` |
| f) interruption | ask for a long story and press Esc (CLI) or stop (app) while it flows | no `task_done`; the node goes to `idle` about 30 s after the interruption |

At the end of the CLI: `/exit` → `session_ended`.

Also note which shell Claude Code uses for `Bash` commands (seen in the tool) and whether the
`SessionStart` hook arrived (in the tree the session appears **before** the first prompt, with
`surface: unknown`, like V4 on macOS). If it doesn't appear before the first prompt, the `command` hook didn't
start: note the error Claude Code shows (`claude --debug` prints it).

### 8.6 Windows-specific checks

- **Socket with an accented user name**: if `$env:USERNAME` has accented letters and `status` or
  `curl.exe --unix-socket` fail, note the message and the `desk-socket` path.
- **Process chain** (focus): with the CLI session open,
  `curl.exe -s -X POST --unix-socket $S http://x/desk/v1/nodes/<id of the parent node>/focus-target`
  must say `"kind":"terminal"` and a `processChain` that reaches `WindowsTerminal.exe` (or
  `OpenConsole.exe`, `conhost.exe`, `Code.exe`); for the app session `claude-desktop`. The id of the
  parent node is the session's `rootId` in the tree (for example `claude:<session id>`).
- **Processes**: with the sessions open, export the processes with their start time (the daemon uses it so as
  not to follow a reused parent PID):

  ```powershell
  Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'claude|codex|node|pwsh|powershell|cmd|bash|WindowsTerminal|OpenConsole|conhost|Code' } |
    Select-Object ProcessId, ParentProcessId, Name, CreationDate | Export-Csv "$HOME\nido-desk\processes.csv" -NoTypeInformation
  ```

### 8.7 Check V3 (cost after the last turn)

Right after e2's `task_done`, and again 20 s later, read the session's cost:

```powershell
(curl.exe -s --unix-socket $S http://x/desk/v1/tree | ConvertFrom-Json).sessions | Select-Object key, costUsd
```

Then compare the time of the last answer in the transcript with that of `task_done` in the journal:

```powershell
$t = Get-ChildItem "$HOME\.claude\projects" -Recurse -Filter *.jsonl | Where-Object { $_.FullName -notmatch '\\subagents\\' } |
  Sort-Object LastWriteTime -Descending | Select-Object -First 1
$t.FullName
Get-Content $t.FullName -Tail 3 | ForEach-Object { ($_ | ConvertFrom-Json) | Select-Object type, timestamp }
Select-String -Path "$HOME\nido-desk\events.txt" -Pattern 'task_done' | Select-Object -Last 1
```

Note: does the cost rise between the two readings? Does the last `assistant` line of the transcript have a
`timestamp` **after** `task_done`? If so, usage arrives after `Stop`, and the V3 fix
(the daemon rereads for 15 s) must make the cost rise within those 15 s.

### 8.8 End and cleanup

1. Stop the daemon (Ctrl+C in the first window) and the recording (Ctrl+C in the third).
2. Repeat `Get-FileHash "$HOME\.claude\settings.json"`: the fingerprint must equal that of
   8.1 (if the CLI didn't change it at first run).
3. Send me: `gotest.txt`, the notes, the result of the 8.5 table for CLI and app, `processes.csv`
   and `events.txt` **after rereading them** (they contain the scenarios' prompts and local paths).
4. Delete `$HOME\nido-desk` and `$HOME\nido-desk-project`. For Codex, if you tried it,
   remove from `%USERPROFILE%\.codex\config.toml` the `[hooks.state."…nido-desk-project…"]` section
   that Codex added when you approved the hooks.
