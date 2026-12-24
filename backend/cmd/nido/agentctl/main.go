// Command agentctl is Nidō's own program: the service the desktop app talks
// to, the hooks' command, and the tools around them. It holds only code
// written for Nidō (docs/BACKEND-NOSTRO.md); boundary_test.go checks it.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/iamstedes/nido/backend/internal/desk/cli"
	"github.com/iamstedes/nido/backend/internal/desk/service"
)

// version is set when building: -ldflags "-X main.version=1.2.3".
var version = "dev"

const usage = `agentctl: Nidō on this computer

  agentctl serve                      the service the app talks to
  agentctl status                     is it running?
  agentctl version
` + cli.TelegramUsage + cli.ComputersUsage + cli.Usage

func main() { os.Exit(command(os.Args[1:])) }

func command(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usage)
		return 2
	}
	cli.Version = version
	name, rest := args[0], args[1:]
	if code, known := cli.Run(name, rest); known {
		return code
	}
	switch name {
	case "serve":
		return serve(rest)
	case "telegram":
		return cli.Telegram(rest)
	case "computers":
		return cli.Computers(rest)
	case "status":
		running, err := service.Status()
		if err != nil {
			fmt.Fprintln(os.Stderr, "agentctl:", err)
			return 1
		}
		fmt.Println("the service is running, version", running)
		return 0
	case "version", "--version", "-v":
		fmt.Println("agentctl", version)
		return 0
	case "help", "--help", "-h":
		fmt.Print(usage)
		return 0
	}
	fmt.Fprintf(os.Stderr, "agentctl: no command %q\n\n%s", name, usage)
	return 2
}

func serve(args []string) int {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	// The app passes them to the older agentctl. Here they change nothing: only
	// `agentctl computers share` opens a network port, and the service always
	// stays in the foreground.
	flags.Bool("network-opt-in", true, "")
	flags.Bool("foreground", true, "")
	withStdin := flags.Bool(cli.StopFlag, false, "")
	if err := flags.Parse(args); err != nil || flags.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "agentctl serve: it takes no arguments")
		return 2
	}
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if *withStdin {
			ctx = cli.UntilStdin(ctx)
		}
		err = service.Serve(ctx, version, self)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "agentctl serve:", err)
		return 1
	}
	return 0
}
