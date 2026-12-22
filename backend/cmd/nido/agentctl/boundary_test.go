package main

import (
	"os/exec"
	"strings"
	"testing"
)

// The program, its tests included, is made of Nidō's own packages and Go's
// library: nothing else of this repository, and no module of others.
func TestOnlyOwnPackages(t *testing.T) {
	const module = "github.com/iamstedes/nido/backend/"
	for _, goos := range []string{"linux", "darwin", "windows"} {
		cmd := exec.Command("go", "list", "-deps", "-test", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "./...", "../../../internal/desk/...")
		cmd.Env = append(cmd.Environ(), "GOOS="+goos, "CGO_ENABLED=0")
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		own := 0
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			path, _, _ := strings.Cut(line, " ") // "pkg [pkg.test]"
			path = strings.TrimSuffix(strings.TrimSuffix(path, ".test"), "_test")
			if rest, ok := strings.CutPrefix(path, module); ok &&
				(rest == "internal/desk" || strings.HasPrefix(rest, "internal/desk/") || strings.HasPrefix(rest, "cmd/nido/")) {
				own++
				continue
			}
			t.Errorf("%s: %s is not Nidō's own", goos, path)
		}
		if own < 10 {
			t.Errorf("%s: only %d packages: is the list right?", goos, own)
		}
	}
}

func TestCommands(t *testing.T) {
	for _, c := range []struct {
		args string
		want int
	}{{"", 2}, {"nothing", 2}, {"version", 0}, {"help", 0}, {"serve now", 2}, {"serve --port 1", 2}, {"desk-socket", 0}, {"hook other", 2}} {
		if got := command(strings.Fields(c.args)); got != c.want {
			t.Errorf("agentctl %s: exit %d, want %d", c.args, got, c.want)
		}
	}
}
