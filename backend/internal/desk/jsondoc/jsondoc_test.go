package jsondoc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestOrderAndSpellingStay(t *testing.T) {
	o, err := Parse([]byte(`{"z":12345678901234567890,"a":"\u00e8 <b>","m":[1, 2]}`), "x.json")
	if err != nil {
		t.Fatal(err)
	}
	o.Set("m", json.RawMessage(`true`))
	o.Set("new&", json.RawMessage(`{}`))
	b, err := o.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"z\": 12345678901234567890,\n  \"a\": \"\\u00e8 <b>\",\n  \"m\": true,\n  \"new&\": {}\n}\n"
	if string(b) != want {
		t.Errorf("got %s\nwant %s", b, want)
	}
	o.Delete("a")
	o.Delete("nothing")
	if got := strings.Join(o.Keys(), " "); got != "z m new&" || o.Len() != 3 {
		t.Errorf("keys %q", got)
	}
	if _, ok := o.Get("a"); ok {
		t.Error("deleted, still there")
	}
}

func TestParse(t *testing.T) {
	for _, s := range []string{"", " \n"} {
		if o, err := Parse([]byte(s), "x"); err != nil || o.Len() != 0 {
			t.Errorf("%q: %v", s, err)
		}
	}
	if o, err := Parse([]byte(`{"a":1,"b":2,"a":3}`), "x"); err != nil || strings.Join(o.Keys(), "") != "ab" {
		t.Errorf("twice: %v", err)
	} else if v, _ := o.Get("a"); string(v) != "3" {
		t.Errorf("twice: %s", v)
	}
	for _, s := range []string{`[]`, `null`, `{"a":1} x`, `{"a":1`, "{// note\n\"a\":1}"} {
		if _, err := Parse([]byte(s), "x.json"); err == nil || !strings.Contains(err.Error(), "x.json") {
			t.Errorf("%q: %v", s, err)
		}
	}
}

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "s.json")
	for _, text := range []string{"one", "two"} {
		if err := WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(file); string(b) != text {
			t.Fatalf("%q", b)
		}
	}
	if err := WriteFile(filepath.Join(dir, "no", "s.json"), nil, 0o600); err == nil {
		t.Error("wrote in a folder that isn't there")
	}
	if l, _ := os.ReadDir(dir); len(l) != 1 {
		t.Errorf("%d files left", len(l))
	}
	if runtime.GOOS == "windows" {
		return
	}
	if fi, _ := os.Stat(file); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	link := filepath.Join(dir, "link.json")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(link, []byte("three"), 0o600); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Lstat(link); fi.Mode()&os.ModeSymlink == 0 {
		t.Error("the link became a file")
	}
	if b, _ := os.ReadFile(file); string(b) != "three" {
		t.Errorf("behind the link: %q", b)
	}
}
