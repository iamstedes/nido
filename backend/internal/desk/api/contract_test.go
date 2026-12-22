package api

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
)

var (
	repoRoot = filepath.Join("..", "..", "..", "..")
	docPath  = filepath.Join(repoRoot, "docs", "desk-protocol.md")
	tsPath   = filepath.Join(repoRoot, "desktop", "contract", "desk-api.ts")
)

// goTypes are the contract's types by their TypeScript name.
var goTypes = map[string]reflect.Type{
	"Tree": reflect.TypeOf(Tree{}), "Server": reflect.TypeOf(Server{}), "Session": reflect.TypeOf(Session{}),
	"SessionTree": reflect.TypeOf(SessionTree{}), "Node": reflect.TypeOf(Node{}), "Activity": reflect.TypeOf(Activity{}), "Repeat": reflect.TypeOf(Repeat{}),
	"Attention": reflect.TypeOf(Attention{}), "Tokens": reflect.TypeOf(Tokens{}),
	"PermissionRequest": reflect.TypeOf(PermissionRequest{}), "Decision": reflect.TypeOf(Decision{}),
	"Change": reflect.TypeOf(Change{}), "ChangeLine": reflect.TypeOf(ChangeLine{}),
	"JournalEvent": reflect.TypeOf(JournalEvent{}), "FocusTarget": reflect.TypeOf(FocusTarget{}),
	"Process": reflect.TypeOf(Process{}), "TextRequest": reflect.TypeOf(TextRequest{}),
	"TextResult": reflect.TypeOf(TextResult{}), "ApiError": reflect.TypeOf(Error{}),
	"Capabilities": reflect.TypeOf(Capabilities{}), "Answer": reflect.TypeOf(Answer{}),
	"AgentInfo": reflect.TypeOf(AgentInfo{}), "PendingRun": reflect.TypeOf(PendingRun{}), "RunAnnounce": reflect.TypeOf(RunAnnounce{}), "History": reflect.TypeOf(History{}),
	"ChoiceRequest": reflect.TypeOf(ChoiceRequest{}),
	"ChoiceResult":  reflect.TypeOf(ChoiceResult{}),
	"Diagnosis":     reflect.TypeOf(Diagnosis{}), "ClaudeCheck": reflect.TypeOf(ClaudeCheck{}), "HooksCheck": reflect.TypeOf(HooksCheck{}),
}

// TestDocExamples: every JSON example marked in docs/desk-protocol.md
// decodes into its type with no unknown field.
func TestDocExamples(t *testing.T) {
	doc, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	// A Windows checkout with core.autocrlf=true has CRLF line ends.
	doc = bytes.ReplaceAll(doc, []byte("\r\n"), []byte("\n"))
	re := regexp.MustCompile("(?s)<!-- example: (\\w+) -->\\s*```json\\n(.*?)```")
	found := re.FindAllSubmatch(doc, -1)
	if len(found) < 5 {
		t.Fatalf("only %d examples found", len(found))
	}
	for _, m := range found {
		name := string(m[1])
		typ, ok := goTypes[name]
		if !ok {
			t.Errorf("example of unknown type %s", name)
			continue
		}
		dec := json.NewDecoder(bytes.NewReader(m[2]))
		dec.DisallowUnknownFields()
		if err := dec.Decode(reflect.New(typ).Interface()); err != nil {
			t.Errorf("example %s: %v", name, err)
		}
	}
}

// goFields lists a struct's JSON fields, with whether each may be left out
// (omitempty), flattening embedded structs as encoding/json does.
func goFields(t reflect.Type) map[string]bool {
	out := map[string]bool{}
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Anonymous {
			for k, v := range goFields(f.Type) {
				out[k] = v
			}
			continue
		}
		tag := f.Tag.Get("json")
		name, opts, _ := strings.Cut(tag, ",")
		if name == "-" || !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		out[name] = strings.Contains(opts, "omitempty") || strings.Contains(opts, "omitzero")
	}
	return out
}

// tsInterfaces reads `export interface X [extends Y] { field?: … }` blocks.
func tsInterfaces(src string) (fields map[string]map[string]bool, extends map[string]string) {
	fields, extends = map[string]map[string]bool{}, map[string]string{}
	block := regexp.MustCompile(`(?s)export interface (\w+)(?: extends (\w+))? \{(.*?)\n\}`)
	field := regexp.MustCompile(`(?m)^\s+(\w+)(\??):`)
	for _, m := range block.FindAllStringSubmatch(src, -1) {
		f := map[string]bool{}
		for _, fm := range field.FindAllStringSubmatch(m[3], -1) {
			f[fm[1]] = fm[2] == "?"
		}
		fields[m[1]] = f
		if m[2] != "" {
			extends[m[1]] = m[2]
		}
	}
	return fields, extends
}

// TestTypeScriptMatchesGo: desktop/contract/desk-api.ts has the same
// interfaces, fields and optional fields as this package.
func TestTypeScriptMatchesGo(t *testing.T) {
	src, err := os.ReadFile(tsPath)
	if err != nil {
		t.Fatal(err)
	}
	ts, ext := tsInterfaces(string(src))
	for name, typ := range goTypes {
		tf, ok := ts[name]
		if !ok {
			t.Errorf("desk-api.ts has no interface %s", name)
			continue
		}
		all := map[string]bool{}
		for k, v := range tf {
			all[k] = v
		}
		if base := ext[name]; base != "" {
			for k, v := range ts[base] {
				all[k] = v
			}
		}
		gf := goFields(typ)
		var diffs []string
		for k, opt := range gf {
			tsOpt, ok := all[k]
			switch {
			case !ok:
				diffs = append(diffs, "missing in TS: "+k)
			case tsOpt != opt:
				diffs = append(diffs, "optional differs: "+k)
			}
		}
		for k := range all {
			if _, ok := gf[k]; !ok {
				diffs = append(diffs, "missing in Go: "+k)
			}
		}
		sort.Strings(diffs)
		if len(diffs) > 0 {
			t.Errorf("%s: %s", name, strings.Join(diffs, "; "))
		}
	}
	for name := range ts {
		if _, ok := goTypes[name]; !ok {
			t.Errorf("desk-api.ts interface %s has no Go type in goTypes", name)
		}
	}
}

// TestVersionInTS: the TypeScript constant names the same version.
func TestVersionInTS(t *testing.T) {
	src, err := os.ReadFile(tsPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `DESK_API_VERSION = "`+Version+`"`) {
		t.Fatalf("desk-api.ts DESK_API_VERSION is not %q", Version)
	}
}
