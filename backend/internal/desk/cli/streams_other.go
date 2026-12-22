//go:build !windows

package cli

import "os"

// launchStreams is the keyboard and screen of a window that open-terminal
// started: the standard streams, which the terminal gives the program.
func launchStreams() (in, out *os.File) { return os.Stdin, os.Stdout }
