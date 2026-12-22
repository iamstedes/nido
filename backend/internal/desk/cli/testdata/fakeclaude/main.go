// fakeclaude stands in for Claude Code in desk_run_test.go: in its
// terminal (agentctl run's pseudo-terminal) it turns on bracketed paste,
// runs the SessionStart command hook as Claude does, then appends every
// byte it reads from the terminal to a file. Ctrl+] (0x1d) ends it with
// exit code 3.
//
//	fakeclaude <session id> <output file> <agentctl> <daemon socket>
//
// With FAKECLAUDE_NESTED=<session id> it then runs, through a shell as
// Claude's Bash tool does, a second fake that only reports its
// SessionStart (as a `claude -p` inside a session would).
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"

	"github.com/iamstedes/nido/backend/internal/desk/pty"
)

// sessionStart runs the SessionStart command hook for sid.
func sessionStart(sid, agentctl, sock string) {
	cwd, _ := os.Getwd()
	hook := exec.Command(agentctl, "hook", "claude", "--socket", sock)
	hook.Stdin = bytes.NewReader([]byte(fmt.Sprintf(
		`{"session_id":%q,"hook_event_name":"SessionStart","source":"startup","cwd":%q}`, sid, cwd)))
	if err := hook.Run(); err != nil {
		os.Exit(13)
	}
}

func main() {
	if len(os.Args) == 5 && os.Args[1] == "hook-only" {
		sessionStart(os.Args[2], os.Args[3], os.Args[4])
		return
	}
	sid, outPath, agentctl, sock := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	if !pty.IsTerminal(os.Stdin) {
		fmt.Fprintln(os.Stderr, "fakeclaude: stdin is not a terminal")
		os.Exit(10)
	}
	restore, err := pty.MakeRaw(os.Stdin, os.Stdout)
	if err != nil {
		os.Exit(11)
	}
	defer restore()
	out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		os.Exit(12)
	}
	os.Stdout.WriteString("\x1b[?2004hfake claude ready\r\n")

	sessionStart(sid, agentctl, sock)
	if nested := os.Getenv("FAKECLAUDE_NESTED"); nested != "" {
		// "; true": the shell stays between the two, it does not exec.
		sh := exec.Command("/bin/sh", "-c", `"$0" hook-only "$1" "$2" "$3"; true`, os.Args[0], nested, agentctl, sock)
		if err := sh.Run(); err != nil {
			os.Exit(14)
		}
	}
	os.Stdout.WriteString("hooked\r\n")

	b := make([]byte, 4096)
	for {
		n, err := os.Stdin.Read(b)
		if i := bytes.IndexByte(b[:n], 0x1d); i >= 0 {
			out.Write(b[:i])
			out.Close()
			restore()
			os.Exit(3)
		}
		out.Write(b[:n])
		if err != nil {
			return
		}
	}
}
