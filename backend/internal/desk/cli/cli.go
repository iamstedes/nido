// Package cli holds Nidō's commands of agentctl: the hooks' own command and
// those that install them, terminals the deck can send to, the mock, the
// phase 0 probe and the diagnosis.
package cli

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/home"
)

// Version is agentctl's, set by main.
var Version = "dev"

// Socket is where the service listens. The older agentctl, whose service
// names a long path its own way, sets its own.
var Socket = home.Socket

// Usage lists the commands Run knows.
const Usage = `  agentctl install-hooks [claude|codex|all] [--dry-run] [--yes]
  agentctl uninstall-hooks [claude|codex|all] [--dry-run] [--yes]
  agentctl hooks status
  agentctl hook claude|codex          what Claude Code and Codex run, not you
  agentctl run claude [args]          a session the deck can send to
  agentctl open-terminal [--cwd DIR] [program [args]]
  agentctl install-shell [zsh|bash], uninstall-shell
  agentctl desk-diagnose [--out FILE] [--json]
  agentctl desk-socket                where the service listens
  agentctl desk-mock, hook-probe      for development
`

// Run runs command cmd and returns its exit code; false when it isn't one of
// this package's.
func Run(cmd string, args []string) (code int, known bool) {
	switch cmd {
	case "hook":
		if len(args) == 0 || args[0] != "claude" && args[0] != "codex" {
			return 0, false
		}
		return deskHookCmd(args), true
	case "install-hooks", "uninstall-hooks", "hooks":
		return hooksCmd(cmd, args), true
	case "install-shell", "uninstall-shell":
		return shellCmd(cmd, args), true
	case "run":
		return deskRun(args), true
	case "open-terminal":
		return deskOpenTerminal(args), true
	case "desk-diagnose":
		return deskDiagnose(args), true
	case "desk-socket":
		fmt.Println(Socket())
		return 0, true
	case "desk-mock":
		return deskMock(args), true
	case "hook-probe":
		return hookProbe(args), true
	}
	return 0, false
}

// serviceURL stands for the service: its client connects to the socket
// whatever the host says.
const serviceURL = "http://agentd"

// serviceClient talks to the service on socket sock, or on the default one:
// what $AGENTSTERM_SOCK names, unless this is a test deck. A service that
// isn't there fails within two seconds, whatever limit is.
func serviceClient(sock string, limit time.Duration) *http.Client {
	if sock == "" && !home.Separate() {
		sock = os.Getenv("AGENTSTERM_SOCK")
	}
	if sock == "" {
		sock = Socket()
	}
	dialer := net.Dialer{Timeout: min(limit, 2*time.Second)}
	connect := func(ctx context.Context, _, _ string) (net.Conn, error) { return dialer.DialContext(ctx, "unix", sock) }
	return &http.Client{Timeout: limit, Transport: &http.Transport{DialContext: connect, DisableKeepAlives: true}}
}

// confirm asks a yes or no question in the terminal. Only a clear yes is one:
// no answer (no terminal, end of input) is a no.
func confirm(question string) bool {
	fmt.Print(question)
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return isYes(answer)
}

func isYes(answer string) bool {
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes", "s", "si", "sì":
		return true
	}
	return false
}
