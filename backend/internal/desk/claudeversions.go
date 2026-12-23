package desk

// Claude Code versions tried with Nidō. Nidō leans on parts of Claude Code
// that are not documented (`claude agents --json`, the inbox, the transcript
// format, the terminal menus), and Claude Code changes often. A version is
// "tried" only if it has a real check recorded in docs/PRODUCT.md or
// desktop/README.md; add it here when a new check is written down there.
// No network: nothing here asks anyone what the latest version is.

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/agentpath"
	"github.com/iamstedes/nido/backend/internal/desk/procs"
)

// testedClaude is the list, oldest first.
var testedClaude = []string{"2.1.346", "2.1.352", "2.1.353", "2.1.357"}

// Values of VersionTested.
const (
	versionYes = "yes"
	versionNo  = "no"
)

var versionRe = regexp.MustCompile(`(?:^|[^\d.])(\d+)\.(\d+)\.(\d+)`)

type semver [3]int

// parseVersion takes the first major.minor.patch in s ("2.1.353 (Claude
// Code)" and "v2.1.353" both work).
func parseVersion(s string) (semver, bool) {
	m := versionRe.FindStringSubmatch(s)
	if m == nil {
		return semver{}, false
	}
	var v semver
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return semver{}, false
		}
		v[i] = n
	}
	return v, true
}

func (a semver) cmp(b semver) int {
	for i := range a {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return 0
}

// VersionTested: "yes" when v is in the list, "no" when it is not (older
// than the oldest, newer than the newest, or between two that were tried),
// "" when v is empty or unreadable.
func VersionTested(v string) string {
	got, ok := parseVersion(v)
	if !ok {
		return ""
	}
	for _, t := range testedClaude {
		if w, ok := parseVersion(t); ok && w == got {
			return versionYes
		}
	}
	return versionNo
}

// ClaudeTested is Server.ClaudeTested: the span, with the list in full when
// it is short.
func ClaudeTested() string {
	switch len(testedClaude) {
	case 0:
		return ""
	case 1:
		return testedClaude[0]
	}
	first, last := testedClaude[0], testedClaude[len(testedClaude)-1]
	if len(testedClaude) <= 3 {
		return strings.Join(testedClaude, ", ")
	}
	return first + "–" + last
}

// versionWait is how long `claude --version` may take.
const versionWait = 3 * time.Second

// ClaudeVersion is the version of the Claude Code on this computer.
func ClaudeVersion() string { return runVersion("claude") }

// runVersion asks a tool for its version; "" when it cannot say.
func runVersion(command string) string {
	path, ok := agentpath.Find(command)
	if !ok {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), versionWait)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	procs.Quiet(cmd)
	// The limit stops a launcher (npm's claude.cmd), not what it started, which
	// keeps the output open: without WaitDelay the desk would wait for that.
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	if v, ok := parseVersion(string(out)); ok {
		return strconv.Itoa(v[0]) + "." + strconv.Itoa(v[1]) + "." + strconv.Itoa(v[2])
	}
	return ""
}
