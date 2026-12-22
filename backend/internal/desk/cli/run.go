package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/iamstedes/nido/backend/internal/desk/home"
	"github.com/iamstedes/nido/backend/internal/desk/launch"
	deskrun "github.com/iamstedes/nido/backend/internal/desk/run"
)

// deskRun is `agentctl run <program> [args]`: the program (claude) in a
// pseudo-terminal of agentctl's, so the deck can type a confirmed message
// into that session (internal/desk/run). It exits with the program's code.
// `agentctl run --launch <id>` runs what open-terminal prepared.
func deskRun(args []string) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		os.Stdout.WriteString(deskrun.Usage)
		return 0
	}
	if err := home.Ensure(); err != nil {
		fmt.Fprintln(os.Stderr, "agentctl run:", err)
		return 1
	}
	in, out := os.Stdin, os.Stdout
	if len(args) == 2 && args[0] == "--launch" {
		in, out = launchStreams()
		spec, err := launch.Take(args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, "agentctl run:", err)
			return 1
		}
		if err := os.Chdir(spec.Cwd); err != nil {
			fmt.Fprintln(os.Stderr, "agentctl run:", err)
			return 1
		}
		args = spec.Args
	}
	stderr := io.Writer(os.Stderr)
	if out != os.Stdout {
		stderr = out
	}
	return deskrun.Run(deskrun.Options{Announce: announceRun(args)}, args, in, out, stderr)
}

const openTerminalUsage = `agentctl open-terminal [--cwd DIR] [--print] [--] [program [args]]
  Opens a new terminal window in DIR (default: this folder) running
  agentctl run program [args] (program defaults to claude): a session the
  deck can send to. macOS: Terminal; Windows: Windows Terminal, or a new
  console; Linux: x-terminal-emulator. It returns at once.
  --print shows what would be opened, as JSON, and opens nothing.
`

// deskOpenTerminal is `agentctl open-terminal`.
func deskOpenTerminal(args []string) int {
	fs := flag.NewFlagSet("open-terminal", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	cwd := fs.String("cwd", "", "")
	dryRun := fs.Bool("print", false, "")
	if err := fs.Parse(args); err != nil {
		fmt.Fprint(os.Stderr, openTerminalUsage)
		return 2
	}
	prog := fs.Args()
	if len(prog) == 0 {
		prog = []string{"claude"}
	}
	dir := *cwd
	if dir == "" {
		dir, _ = os.Getwd()
	}
	if err := home.Ensure(); err != nil {
		fmt.Fprintln(os.Stderr, "agentctl open-terminal:", err)
		return 1
	}
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentctl open-terminal:", err)
		return 1
	}
	var p launch.Plan
	if *dryRun {
		p, err = launch.Preview(self, dir, prog)
	} else {
		p, err = launch.Open(self, dir, prog)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentctl open-terminal:", err)
		return 1
	}
	if *dryRun {
		b, _ := json.MarshalIndent(p, "", "  ")
		fmt.Println(string(b))
	}
	return 0
}
