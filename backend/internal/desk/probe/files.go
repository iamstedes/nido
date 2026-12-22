package probe

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/secrets"
)

// readAllLimit reads r whole, failing when it is longer than max.
func readAllLimit(r io.Reader, max int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, errors.New("payload too large")
	}
	return b, nil
}

// ReadPayload reads a command hook's stdin (at most MaxBody).
func ReadPayload(r io.Reader) ([]byte, error) { return readAllLimit(r, MaxBody) }

// eachRecord calls fn for every record in a JSON-lines file; lines that
// aren't records are skipped.
func eachRecord(path string, fn func(Record)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), MaxBody*2)
	for sc.Scan() {
		var r Record
		if json.Unmarshal(sc.Bytes(), &r) == nil {
			fn(r)
		}
	}
	return sc.Err()
}

// Anonymizer turns recorded payloads into fixtures that can go into the
// repository: the home folder, the user name, the computer's name and any
// extra words become neutral stand-ins, and secrets are redacted.
type Anonymizer struct {
	Home  string            // e.g. C:\Users\sam or /Users/sam → C:\Users\user, /Users/user
	User  string            // the login name → "user"
	Host  string            // the computer's name → "workstation"
	Extra map[string]string // anything else, e.g. a project or company name
}

func (a Anonymizer) pairs() []string {
	var p []string
	if a.Home != "" {
		stand := "/home/user"
		switch {
		case strings.Contains(a.Home, `\`):
			stand = `C:\Users\user`
		case strings.HasPrefix(a.Home, "/Users/"):
			stand = "/Users/user"
		}
		p = append(p, a.Home, stand)
		if strings.Contains(a.Home, `\`) {
			p = append(p, strings.ReplaceAll(a.Home, `\`, `/`), strings.ReplaceAll(stand, `\`, `/`))
		}
	}
	// Longest first: strings.Replacer tries its pairs in order, so a short
	// key ("/tmp/x/") must not win over a longer one that contains it.
	keys := make([]string, 0, len(a.Extra))
	for k := range a.Extra {
		if k != "" {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return len(keys[i]) > len(keys[j]) })
	for _, k := range keys {
		p = append(p, k, a.Extra[k])
	}
	return p
}

// String anonymizes one piece of text.
func (a Anonymizer) String(s string) string {
	if p := a.pairs(); len(p) > 0 {
		s = strings.NewReplacer(p...).Replace(s)
	}
	// The computer's name first: it often holds the user name ("SAM-PC").
	if a.Host != "" {
		s = wordRe(a.Host).ReplaceAllString(s, "workstation")
	}
	if a.User != "" {
		s = wordRe(a.User).ReplaceAllString(s, "user")
	}
	return secrets.String(s)
}

func wordRe(w string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(w) + `\b`)
}

// Value anonymizes every string inside a JSON value, keys included.
func (a Anonymizer) Value(v any) any {
	switch x := v.(type) {
	case string:
		return a.String(x)
	case []any:
		for i := range x {
			x[i] = a.Value(x[i])
		}
		return x
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[a.String(k)] = a.Value(val)
		}
		return out
	}
	return v
}

// Record anonymizes a whole record: payload, headers and environment.
func (a Anonymizer) Record(r Record) Record {
	var body any
	if json.Unmarshal(r.Body, &body) == nil {
		r.Body, _ = json.Marshal(a.Value(body))
	}
	for k, v := range r.Headers {
		r.Headers[k] = a.String(v)
	}
	for k, v := range r.Env {
		r.Env[k] = a.String(v)
	}
	r.Response = a.String(r.Response)
	return r
}

// AnonymizeFile writes an anonymized copy of a probe log to out.
func (a Anonymizer) AnonymizeFile(in, out string) (int, error) {
	var lines [][]byte
	err := eachRecord(in, func(r Record) {
		b, err := json.Marshal(a.Record(r))
		if err == nil {
			lines = append(lines, append(b, '\n'))
		}
	})
	if err != nil {
		return 0, err
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	for _, l := range lines {
		if _, err := f.Write(l); err != nil {
			f.Close()
			return 0, err
		}
	}
	return len(lines), f.Close()
}
