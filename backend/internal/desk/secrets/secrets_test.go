package secrets

import (
	"strings"
	"testing"
)

// fill makes a value of a key's length that is no real key.
func fill(n int) string { return strings.Repeat("Ab1", n/3+1)[:n] }

func TestHidden(t *testing.T) {
	for name, c := range map[string]struct{ text, secret string }{
		"anthropic":      {"key sk-ant-api03-" + fill(40) + " end", fill(40)},
		"openai":         {"sk-proj-" + fill(40), fill(40)},
		"github":         {"git clone https://ghp_" + fill(36) + "@example.com/a", fill(36)},
		"github new":     {"github_pat_" + fill(40), fill(40)},
		"gitlab":         {"glpat-" + fill(20), fill(20)},
		"npm":            {"npm_" + fill(36), fill(36)},
		"aws":            {"AKIA" + strings.Repeat("Z", 16), strings.Repeat("Z", 16)},
		"google":         {"AIza" + fill(35), fill(35)},
		"slack":          {"xoxb-" + fill(24), fill(24)},
		"stripe":         {"sk_live_" + fill(24), fill(24)},
		"telegram":       {"1234567890:AA" + fill(33), fill(33)},
		"jwt":            {"eyJ" + fill(20) + "." + fill(20) + "." + fill(20), fill(20)},
		"bearer":         {"curl -H 'Authorization: Bearer abcdef0123456789'", "abcdef0123456789"},
		"basic":          {"Authorization: Basic dXNlcjpwYXNz", "dXNlcjpwYXNz"},
		"url":            {"psql postgres://user:hunter2@db/x", "hunter2"},
		"variable":       {"API_KEY=hunter2 npm test", "hunter2"},
		"quoted":         {`export DB_PASSWORD='my long phrase'`, "phrase"},
		"double quoted":  {`client_secret: "my long phrase"`, "phrase"},
		"json":           {`{"token":"hunter2"}`, "hunter2"},
		"json in string": {`{\"token\":\"hunter2\"}`, "hunter2"},
		"option":         {"tool --password hunter2", "hunter2"},
		"option =":       {"tool --token=hunter2", "hunter2"},
		"query":          {"https://example.com/?token=hunter2&a=1", "hunter2"},
		"header":         {"X-Desk-Token: hunter2", "hunter2"},
		"aws secret":     {"aws_secret_access_key = hunter2/x", "hunter2"},
		"pem":            {"-----BEGIN PRIVATE KEY-----\nhunter2\n-----END PRIVATE KEY-----", "hunter2"},
		"pem cut":        {"-----BEGIN RSA PRIVATE KEY-----\nhunter2", "hunter2"},
	} {
		got := String(c.text)
		if strings.Contains(got, c.secret) || !strings.Contains(got, "[redacted:") {
			t.Errorf("%s: %q", name, got)
		}
		if again := String(got); again != got {
			t.Errorf("%s: a second pass changes it: %q", name, again)
		}
	}
}

func TestLeftAlone(t *testing.T) {
	for _, s := range []string{
		"", "npm test", "token count 5", "tokens: 1200", "input_tokens=1200", "MONKEY=banana", "keyboard: x",
		"secret=", "TOKEN=$TOKEN make", "0123456789abcdef0123456789abcdef01234567",
		"https://example.com:8080/a", "ask-me-about-the-long-refactoring-plan", "tool --token --verbose",
		"src/secrets/secrets.go",
	} {
		if got := String(s); got != s {
			t.Errorf("%q became %q", s, got)
		}
	}
}

func TestRestOfTheTextStays(t *testing.T) {
	got := String("API_KEY=hunter2 npm test && curl 'https://example.com/?token=x1y2z3&a=1'")
	want := "API_KEY=[redacted:secret] npm test && curl 'https://example.com/?token=[redacted:secret]&a=1'"
	if got != want {
		t.Errorf("%q\nwant %q", got, want)
	}
}
