package probe

import "path/filepath"

// ProjectFiles are the files of a phase 0 test project besides its hook
// settings: the scenarios to run (PROBE.md) and a few small files for the
// agents to work on. Names use the OS's separator.
func ProjectFiles() map[string][]byte {
	return map[string][]byte{
		"PROBE.md":                          []byte(probeMD),
		"README.txt":                        []byte("Progetto di prova di Nidō (fase 0).\nServe solo a generare eventi degli hook: non contiene niente di importante.\n"),
		"story.txt":                         []byte(story),
		filepath.Join("docs", "alfa.txt"):   []byte("Alfa\nil primo documento\nha tre righe\n"),
		filepath.Join("docs", "beta.txt"):   []byte("Beta\nil secondo documento\nha quattro righe\nquesta è la quarta\n"),
		filepath.Join("docs", "gamma.txt"):  []byte("Gamma\nl'ultimo\n"),
		filepath.Join("src", "conti.txt"):   []byte("entrate: 120, 80, 45\nuscite: 60, 30\n"),
		filepath.Join("src", "appunti.txt"): []byte("TODO: sommare le entrate\nTODO: sommare le uscite\n"),
	}
}

const story = `C'era una volta un piccolo deck di agenti. Ogni agente aveva un cappello e un compito.
Il primo esplorava le cartelle, il secondo scriveva codice, il terzo rileggeva tutto.
Quando uno di loro aveva bisogno di aiuto alzava la mano, e il deck lo diceva ad alta voce.
Alla fine della giornata tutti tornavano a dormire, tranne il revisore, che rileggeva ancora.
`

const probeMD = `# Scenari della fase 0

Questa cartella serve solo a generare eventi degli hook. Le impostazioni di progetto
(` + "`.claude/settings.local.json`, `.codex/hooks.json`" + `) mandano ogni evento al probe;
i tuoi file globali non sono toccati.

Prima di iniziare: avvia il probe (` + "`agentctl hook-probe serve …`" + `, il comando esatto è stato
stampato da ` + "`setup-project`" + `) e lascia aperta quella finestra: mostra ogni evento in tempo reale.

Per ogni scenario annota nella tabella in fondo cosa vedi nell'app e l'ora (la finestra del probe
mostra l'ora di ogni evento). Ripeti gli scenari in: Claude CLI, Claude app desktop (scheda Code,
aprendo questa cartella), Codex CLI, Codex app.

## S1 — prompt semplice
> Leggi README.txt e riassumilo in una frase.

Atteso: SessionStart, UserPromptSubmit, PreToolUse/PostToolUse (lettura), Stop.

## S2 — permesso (H3, H4, H5)
> Crea il file note.txt con scritto "ciao".

Ripetilo con il probe avviato in quattro modi (fermalo con Ctrl+C e riavvialo):
1. ` + "`--permission empty --hold 0s`" + `: compare subito la finestra di permesso dell'app? (H3)
2. ` + "`--permission empty --hold 30s`" + `: la finestra compare **durante** i 30 s o solo dopo? Se compare
   prima, rispondi dall'app e annota cosa succede (H4).
3. ` + "`--permission allow --hold 3s`" + `: il file viene creato senza finestra?
4. ` + "`--permission deny --hold 3s`" + `: cosa dice l'agente? Mostra il messaggio "Denied by the Nidō
   hook probe"? La sessione continua? (H5)

## S3 — subagenti in parallelo (H8)
> Usa tre subagenti in parallelo: uno conta le righe di ogni file in docs/, uno trova le tre
> parole più frequenti in story.txt, uno descrive la struttura delle cartelle. Poi riassumi i risultati.

Atteso: tre SubagentStart con agent_id e agent_type, eventi di tool con agent_id, tre SubagentStop.

## S4 — subagente in background che chiede un permesso
> Lancia in background un subagente che legge src/ e scrive il totale delle entrate in
> src/totale.txt. Intanto rispondimi solo "ok".

Atteso: Stop del padre mentre il figlio lavora, poi PermissionRequest con agent_id, poi SubagentStop.

## S5 — domanda all'utente
> Prima di fare qualsiasi cosa, fammi una domanda a scelta multipla su quale file di docs/ analizzare.

## S6 — compattazione
Digita ` + "`/compact`" + ` (dove esiste).

## S7 — interruzione
> Conta da 1 a 200 scrivendo ogni numero in un file diverso dentro tmp/.

Interrompilo dopo qualche secondo (Esc nella CLI, pulsante stop nell'app).

## S8 — chiusura
Chiudi la sessione (` + "`/exit`" + `, oppure chiudi la scheda o la finestra nell'app).

## Annotazioni

| scenario | superficie | OS | cosa hai visto nell'app | ora |
|---|---|---|---|---|
| S1 | Claude CLI | | | |
| S2.1 | | | | |
| … | | | | |

Alla fine: ` + "`agentctl hook-probe summary`" + ` e manda il risultato insieme a questa tabella.
Il file di log completo (` + "`hooks-YYYYMMDD.jsonl`" + `) contiene i tuoi prompt e percorsi: condividilo solo
dopo ` + "`agentctl hook-probe anonymize`" + `, e rileggilo prima.
`
