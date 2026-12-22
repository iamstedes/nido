// Package secrets hides keys, tokens and passwords in text the deck shows,
// keeps or reads aloud. It knows the public shapes of common keys, and values
// written next to a name that says what they are. It is a net, not a proof:
// a secret with neither passes.
package secrets

import (
	"regexp"
	"strings"
)

// rule hides one kind of secret. The pattern's group "s" is what is replaced;
// without one, the whole match is.
type rule struct {
	kind string
	hint string // lower case; "" or a text without which the rule can't match
	re   *regexp.Regexp
}

// names is what a variable, field, header or option that holds a secret is
// called, as the end of its name.
const names = `(?:password|passwd|passphrase|pwd|secret|token|api[_-]?key|access[_-]?key(?:[_-]?id)?|secret[_-]?key|private[_-]?key|encryption[_-]?key|signing[_-]?key|auth[_-]?key|account[_-]?key|credentials?)`

var rules = []rule{
	{"private-key", "private key", regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|$)`)},
	{"anthropic", "sk-ant-", regexp.MustCompile(`\bsk-ant-[A-Za-z0-9_-]{8,}`)},
	{"openai", "sk-", regexp.MustCompile(`\bsk-(?:proj-|svcacct-|admin-)?[A-Za-z0-9_-]{20,}`)},
	{"stripe", "_live_", regexp.MustCompile(`\b[srp]k_live_[A-Za-z0-9]{10,}`)},
	{"stripe", "_test_", regexp.MustCompile(`\b[srp]k_test_[A-Za-z0-9]{10,}`)},
	{"github", "gh", regexp.MustCompile(`\bgh[a-z]_[A-Za-z0-9]{20,}`)},
	{"github", "github_pat_", regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`)},
	{"gitlab", "glpat-", regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{16,}`)},
	{"npm", "npm_", regexp.MustCompile(`\bnpm_[A-Za-z0-9]{30,}`)},
	{"huggingface", "hf_", regexp.MustCompile(`\bhf_[A-Za-z0-9]{30,}`)},
	{"aws", "", regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`)},
	{"google", "aiza", regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{30,}`)},
	{"slack", "xox", regexp.MustCompile(`\bxox[a-z]-[A-Za-z0-9-]{10,}`)},
	{"slack", "hooks.slack.com", regexp.MustCompile(`hooks\.slack\.com/services/(?P<s>[A-Za-z0-9/_-]+)`)},
	{"telegram", ":aa", regexp.MustCompile(`\b[0-9]{8,12}:(?P<s>AA[A-Za-z0-9_-]{30,})`)},
	{"jwt", "eyj", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]*`)},
	// Authorization: Bearer x, Basic x
	{"auth", "bearer", regexp.MustCompile(`(?i)\bbearer\s+(?P<s>[A-Za-z0-9._~+/=-]{8,})`)},
	{"auth", "authorization", regexp.MustCompile(`(?i)\bauthorization["']?\s*[:=]\s*["']?(?:basic|token|digest)\s+(?P<s>[^\s"',;]{4,})`)},
	// scheme://user:password@host
	{"password", "://", regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@"']*:(?P<s>[^\s/@"']+)@`)},
	// NAME=value, name: value, "name": "value", ?name=value, --name value.
	// Quoted first: such a value may hold spaces.
	{"secret", "", regexp.MustCompile(`(?i)[a-z0-9_.-]*` + names + `\\?["']?\s*[:=]\s*\\?"(?P<s>[^"\\\n]+)`)},
	{"secret", "", regexp.MustCompile(`(?i)[a-z0-9_.-]*` + names + `["']?\s*[:=]\s*'(?P<s>[^'\n]+)`)},
	{"secret", "", regexp.MustCompile(`(?i)[a-z0-9_.-]*` + names + `["']?\s*[:=]\s*(?P<s>[^\s"'\\&;,)}\]]+)`)},
	{"secret", "--", regexp.MustCompile(`(?i)--[a-z0-9-]*` + names + `\s+["']?(?P<s>[^\s"'-][^\s"']*)`)},
}

// variable is a reference to a shell variable: it names a value, it isn't one.
var variable = regexp.MustCompile(`^\$(?:[A-Za-z_][A-Za-z0-9_]*|\{[A-Za-z_][A-Za-z0-9_]*)$`)

// String is s with what looks like a secret replaced by "[redacted:<kind>]".
func String(s string) string { return hide(s, false) }

// Lines is String line by line of a text: a secret over several lines (a
// private key) leaves as many lines as it had, so line i of the answer is
// line i of s.
func Lines(s string) []string { return strings.Split(hide(s, true), "\n") }

func hide(s string, keepLines bool) string {
	if len(s) < 5 {
		return s
	}
	low := strings.ToLower(s)
	for _, r := range rules {
		if r.hint == "" || strings.Contains(low, r.hint) {
			s = r.apply(s, keepLines)
		}
	}
	return s
}

func (r rule) apply(s string, keepLines bool) string {
	group := max(r.re.SubexpIndex("s"), 0)
	var b strings.Builder
	last := 0
	for _, m := range r.re.FindAllStringSubmatchIndex(s, -1) {
		from, to := m[2*group], m[2*group+1]
		// already hidden, or a reference to a variable: nothing to hide
		if v := s[from:to]; strings.HasPrefix(v, "[redacted:") || variable.MatchString(v) {
			continue
		}
		b.WriteString(s[last:from])
		b.WriteString("[redacted:" + r.kind + "]")
		if keepLines {
			b.WriteString(strings.Repeat("\n", strings.Count(s[from:to], "\n")))
		}
		last = to
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}
