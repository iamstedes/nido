package telegram

import (
	"fmt"
	"github.com/iamstedes/nido/backend/internal/desk/lang"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// maxText is the longest message Telegram takes, in UTF-16 units.
const maxText = 4096

func units(s string) int {
	n := 0
	for _, r := range s {
		n += max(utf16.RuneLen(r), 1)
	}
	return n
}

// split returns the start of s that fits in limit units, and the rest.
func split(s string, limit int) (head, rest string) {
	n := 0
	for i, r := range s {
		if n += max(utf16.RuneLen(r), 1); n > limit {
			return s[:i], s[i:]
		}
	}
	return s, ""
}

// cut shortens s to limit units.
func cut(s string, limit int) string {
	if units(s) <= limit {
		return s
	}
	head, _ := split(s, limit-1)
	return head + "…"
}

// name is how a message calls a session: its folder, and its title when known.
func name(s api.Session) string {
	n := s.Folder
	if n == "" {
		n = s.Harness
	}
	if s.Title != "" {
		n += " · " + cut(oneLine(s.Title), 60)
	}
	return n
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func who(agentType string) string {
	if agentType == "" || agentType == "main" {
		return ""
	}
	return lang.Pick("Chiede il subagente ", "The subagent asking is ") + oneLine(agentType) + ".\n"
}

func helpText() string { return lang.Pick(helpIT, helpEN) }

const helpEN = `I tell you when a session needs you or has finished.

• The buttons under a notice approve, deny or answer.
• To write to a session, reply to one of its messages.

/sessions: the open sessions
/pause: stop the notices
/resume: turn the notices back on

To disconnect this chat, on the computer: agentctl telegram off`

const helpIT = `Ti avviso quando una sessione ha bisogno di te o ha finito.

• I bottoni sotto un avviso approvano, negano o rispondono.
• Per scrivere a una sessione, rispondi a un suo messaggio.

/sessioni: le sessioni aperte
/pausa: ferma gli avvisi
/riprendi: riaccende gli avvisi

Per scollegare questa chat, sul computer: agentctl telegram off`

func outcome(state string) string {
	switch state {
	case api.PermAllowed:
		return lang.Pick("✅ Approvato.", "✅ Approved.")
	case api.PermDenied:
		return lang.Pick("⛔ Negato.", "⛔ Denied.")
	case api.PermExpired:
		return lang.Pick("⌛ Tempo scaduto: ora si risponde sul computer.", "⌛ Time is up: answer on the computer now.")
	case api.PermAnsweredElsewhere:
		return lang.Pick("Risposto sul computer.", "Answered on the computer.")
	}
	return lang.Pick("Non è più in attesa.", "No longer waiting.")
}

func stateName(s api.State) string {
	switch s {
	case api.Working:
		return lang.Pick("al lavoro", "working")
	case api.NeedsAttention:
		return lang.Pick("ha bisogno di te", "needs you")
	case api.Completed:
		return lang.Pick("ha finito", "has finished")
	}
	return lang.Pick("ferma", "stopped")
}

// whyNot says why a session can't be written to.
func whyNot(block string) string {
	switch block {
	case api.BlockNotRun:
		return lang.Pick("è stata aperta senza Nidō, quindi si può scrivere solo dal computer.", "it was opened without Nidō, so you can write to it only from the computer.")
	case api.BlockTwoRuns:
		return lang.Pick("è aperta in due terminali e non so quale scegliere.", "it is open in two terminals and I don't know which to choose.")
	case api.BlockConnecting:
		return lang.Pick("si sta ancora collegando. Riprova tra poco.", "it is still connecting. Try again shortly.")
	case api.BlockRestarted:
		return lang.Pick("Nidō è ripartito: serve prima un messaggio dal computer.", "Nidō restarted: it first needs a message from the computer.")
	case api.BlockWaiting:
		return lang.Pick("aspetta una risposta a un permesso o a una domanda. Prima rispondi a quella.", "it is waiting for an answer to a permission or a question. Answer that first.")
	case api.BlockBypass:
		return lang.Pick("salta i permessi, quindi si può scrivere solo dal computer.", "it skips permissions, so you can write to it only from the computer.")
	case api.BlockEnded:
		return lang.Pick("è finita.", "it is over.")
	case api.BlockCloud:
		return lang.Pick("è una sessione cloud: da qui non si può scrivere.", "it is a cloud session: you can't write to it from here.")
	}
	return lang.Pick("adesso non può ricevere messaggi.", "it can't take messages right now.")
}

// numbered lists a question's options, one a line, as the tool's dialog does.
func numbered(options []string) string {
	var b strings.Builder
	for i, o := range options {
		fmt.Fprintf(&b, "%d. %s\n", i+1, o)
	}
	return b.String()
}

// whole reports whether a request's detail came complete: the service cuts a
// long one and ends it with "…".
func whole(detail string) bool {
	last, _ := utf8.DecodeLastRuneInString(detail)
	return last != '…'
}
