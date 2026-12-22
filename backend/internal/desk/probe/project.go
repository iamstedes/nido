package probe

import "path/filepath"

// ProjectFiles are the files of a phase 0 test project besides its hook
// settings: the scenarios to run (PROBE.md) and a few small files for the
// agents to work on. Names use the OS's separator.
func ProjectFiles() map[string][]byte {
	return map[string][]byte{
		"PROBE.md":                         []byte(probeMD),
		"README.txt":                       []byte("Nidō test project (phase 0).\nIt only serves to generate hook events: it holds nothing important.\n"),
		"story.txt":                        []byte(story),
		filepath.Join("docs", "alfa.txt"):  []byte("Alfa\nthe first document\nhas three lines\n"),
		filepath.Join("docs", "beta.txt"):  []byte("Beta\nthe second document\nhas four lines\nthis is the fourth\n"),
		filepath.Join("docs", "gamma.txt"): []byte("Gamma\nthe last one\n"),
		filepath.Join("src", "sums.txt"):   []byte("income: 120, 80, 45\nexpenses: 60, 30\n"),
		filepath.Join("src", "notes.txt"):  []byte("TODO: add up the income\nTODO: add up the expenses\n"),
	}
}

const story = `Once upon a time there was a small deck of agents. Each agent had a hat and a task.
The first explored the folders, the second wrote code, the third read everything again.
When one of them needed help it raised its hand, and the deck said so out loud.
At the end of the day they all went to sleep, except the reviewer, who was still reading.
`

const probeMD = `# Phase 0 scenarios

This folder only serves to generate hook events. The project settings
(` + "`.claude/settings.local.json`, `.codex/hooks.json`" + `) send every event to the probe;
your global files are not touched.

Before you start: run the probe (` + "`agentctl hook-probe serve …`" + `, the exact command was
printed by ` + "`setup-project`" + `) and leave that window open: it shows every event live.

For each scenario note in the table at the bottom what you see in the app and the time (the probe's
window shows the time of each event). Repeat the scenarios in: Claude CLI, Claude desktop app (Code tab,
opening this folder), Codex CLI, Codex app.

## S1 — simple prompt
> Read README.txt and summarise it in one sentence.

Expected: SessionStart, UserPromptSubmit, PreToolUse/PostToolUse (read), Stop.

## S2 — permission (H3, H4, H5)
> Create the file note.txt containing "hello".

Repeat it with the probe started in four ways (stop it with Ctrl+C and start it again):
1. ` + "`--permission empty --hold 0s`" + `: does the app's permission dialog appear at once? (H3)
2. ` + "`--permission empty --hold 30s`" + `: does the dialog appear **during** the 30 s or only after? If it
   appears before, answer from the app and note what happens (H4).
3. ` + "`--permission allow --hold 3s`" + `: is the file created without a dialog?
4. ` + "`--permission deny --hold 3s`" + `: what does the agent say? Does it show the message "Denied by the Nidō
   hook probe"? Does the session go on? (H5)

## S3 — parallel subagents (H8)
> Use three subagents in parallel: one counts the lines of each file in docs/, one finds the three
> most frequent words in story.txt, one describes the folder structure. Then summarise the results.

Expected: three SubagentStart with agent_id and agent_type, tool events with agent_id, three SubagentStop.

## S4 — background subagent asking for a permission
> Start a background subagent that reads src/ and writes the total income to
> src/total.txt. Meanwhile just answer "ok".

Expected: the parent's Stop while the child works, then PermissionRequest with agent_id, then SubagentStop.

## S5 — question to the person
> Before doing anything, ask me a multiple choice question about which file in docs/ to analyse.

## S6 — compaction
Type ` + "`/compact`" + ` (where it exists).

## S7 — interruption
> Count from 1 to 200, writing each number to a different file inside tmp/.

Interrupt it after a few seconds (Esc in the CLI, the stop button in the app).

## S8 — closing
Close the session (` + "`/exit`" + `, or close the tab or the window in the app).

## Notes

| scenario | surface | OS | what you saw in the app | time |
|---|---|---|---|---|
| S1 | Claude CLI | | | |
| S2.1 | | | | |
| … | | | | |

At the end: ` + "`agentctl hook-probe summary`" + ` and send the result along with this table.
The full log file (` + "`hooks-YYYYMMDD.jsonl`" + `) holds your prompts and paths: share it only
after ` + "`agentctl hook-probe anonymize`" + `, and read it through first.
`
