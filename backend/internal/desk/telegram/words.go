package telegram

import (
	"fmt"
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
	return "Chiede il subagente " + oneLine(agentType) + ".\n"
}

const helpText = `Ti avviso quando una sessione ha bisogno di te o ha finito.

• I bottoni sotto un avviso approvano, negano o rispondono.
• Per scrivere a una sessione, rispondi a un suo messaggio.

/sessioni: le sessioni aperte
/pausa: ferma gli avvisi
/riprendi: riaccende gli avvisi

Per scollegare questa chat, sul computer: agentctl telegram off`

func outcome(state string) string {
	switch state {
	case api.PermAllowed:
		return "✅ Approvato."
	case api.PermDenied:
		return "⛔ Negato."
	case api.PermExpired:
		return "⌛ Tempo scaduto: ora si risponde sul computer."
	case api.PermAnsweredElsewhere:
		return "Risposto sul computer."
	}
	return "Non è più in attesa."
}

func stateName(s api.State) string {
	switch s {
	case api.Working:
		return "al lavoro"
	case api.NeedsAttention:
		return "ha bisogno di te"
	case api.Completed:
		return "ha finito"
	}
	return "ferma"
}

// whyNot says why a session can't be written to.
func whyNot(block string) string {
	switch block {
	case api.BlockNotRun:
		return "è stata aperta senza Nidō, quindi si può scrivere solo dal computer."
	case api.BlockTwoRuns:
		return "è aperta in due terminali e non so quale scegliere."
	case api.BlockConnecting:
		return "si sta ancora collegando. Riprova tra poco."
	case api.BlockRestarted:
		return "Nidō è ripartito: serve prima un messaggio dal computer."
	case api.BlockWaiting:
		return "aspetta una risposta a un permesso o a una domanda. Prima rispondi a quella."
	case api.BlockBypass:
		return "salta i permessi, quindi si può scrivere solo dal computer."
	case api.BlockEnded:
		return "è finita."
	case api.BlockCloud:
		return "è una sessione cloud: da qui non si può scrivere."
	}
	return "adesso non può ricevere messaggi."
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
