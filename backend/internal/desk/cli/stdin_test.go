//go:build linux || darwin

package cli

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/client"
	"github.com/iamstedes/nido/backend/internal/desk/home"
	deskrun "github.com/iamstedes/nido/backend/internal/desk/run"
)

// started is a service started as the app does: a pipe on each stream.
type started struct {
	cmd            *exec.Cmd
	in             io.WriteCloser
	stdout, stderr io.ReadCloser
	done           chan error
}

func startService(t *testing.T, program string, args ...string) *started {
	t.Helper()
	s := &started{cmd: exec.Command(program, args...), done: make(chan error, 1)}
	s.in, _ = s.cmd.StdinPipe()
	s.stdout, _ = s.cmd.StdoutPipe()
	s.stderr, _ = s.cmd.StderrPipe()
	if err := s.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.cmd.Process.Kill() })
	go func() {
		state, err := s.cmd.Process.Wait() // Cmd.Wait would close the pipes
		if err == nil && !state.Success() {
			err = &exec.ExitError{ProcessState: state}
		}
		s.done <- err
	}()
	return s
}

// endsWell: by itself, with 0, before its own limit forces it.
func (s *started) endsWell(t *testing.T) {
	t.Helper()
	select {
	case err := <-s.done:
		if err != nil {
			t.Errorf("the service ended with %v", err)
		}
	case <-time.After(stopWithin - time.Second):
		t.Fatal("the service is still there")
	}
}

// The service ends with whoever holds its standard input, cleanly, and leaves
// what isn't its own: a permission goes back to Claude with no decision, a
// session of `agentctl run` goes on and the next service finds it.
func TestServiceStopsWithStdin(t *testing.T) {
	if testing.Short() {
		t.Skip("builds agentctl")
	}
	dir, err := os.MkdirTemp("", "dkin") // short: sockets go in it
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv(home.Env, filepath.Join(dir, "d"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(dir, "claude"))
	t.Setenv("CODEX_HOME", filepath.Join(dir, "codex"))
	t.Setenv(deskrun.EnvRun, "")
	bin := func(name, pkg string) string {
		out := filepath.Join(dir, name)
		if b, err := exec.Command("go", "build", "-o", out, pkg).CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, b)
		}
		return out
	}
	agentctl, fake := bin("agentctl", "../../../cmd/nido/agentctl"), bin("claude", "./testdata/fakeclaude")
	mockSocket := filepath.Join(dir, "m.sock")
	services := map[string]struct {
		args   []string
		socket string
	}{
		"serve":     {[]string{"serve"}, home.Socket()},
		"desk-mock": {[]string{"desk-mock", "--socket", mockSocket, "--addr", ""}, mockSocket},
	}
	answers := func(socket string) bool {
		_, err := (&client.Client{HTTP: serviceClient(socket, 5*time.Second), Base: serviceURL}).Tree(t.Context())
		return err == nil
	}
	flag := "--" + StopFlag

	for name, svc := range services {
		for how, end := range map[string]func(*started){
			"asked by the app": func(s *started) { io.WriteString(s.in, "\n") },
			"the app is gone":  func(s *started) { s.stdout.Close(); s.stderr.Close(); s.in.Close() },
		} {
			t.Run(name+", "+how, func(t *testing.T) {
				s := startService(t, agentctl, append(svc.args, flag)...)
				waitUntil(t, "the service answers", func() bool { return answers(svc.socket) })
				end(s)
				s.endsWell(t)
				if _, err := os.Lstat(svc.socket); err == nil {
					t.Error("its socket is still there")
				}
			})
		}
		t.Run(name+", started by hand", func(t *testing.T) {
			s := startService(t, agentctl, svc.args...)
			waitUntil(t, "the service answers", func() bool { return answers(svc.socket) })
			io.WriteString(s.in, "\n")
			s.in.Close()
			select {
			case err := <-s.done:
				t.Fatalf("it ended with its standard input: %v", err)
			case <-time.After(time.Second):
			}
			if out, err := exec.Command(agentctl, svc.args...).CombinedOutput(); err == nil || !answers(svc.socket) {
				t.Errorf("a second one took its place: %v\n%s", err, out)
			}
			s.cmd.Process.Kill()
			<-s.done
		})
	}

	t.Run("a permission and a run", func(t *testing.T) {
		s := startService(t, agentctl, "serve", flag)
		desk := (&client.Client{HTTP: serviceClient(home.Socket(), 5*time.Second), Base: serviceURL})
		waitUntil(t, "the service answers", func() bool { return answers(home.Socket()) })

		typed, screen := filepath.Join(dir, "typed"), &lockedBuf{}
		run := exec.Command(agentctl, "run", fake, "sess-a", typed, agentctl, home.Socket())
		run.Stdout, run.Stderr = screen, screen
		keys, _ := run.StdinPipe()
		if err := run.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { run.Process.Kill() })
		waitUntil(t, "the run's session is linked", func() bool {
			tree, _ := desk.Tree(t.Context())
			return len(tree.Sessions) == 1 && tree.Sessions[0].Capabilities.Send
		})

		hook := exec.Command(agentctl, "hook", "claude")
		hook.Stdin = strings.NewReader(`{"session_id":"sess-a","cwd":"/x","hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls"}}`)
		var decision bytes.Buffer
		hook.Stdout = &decision
		if err := hook.Start(); err != nil {
			t.Fatal(err)
		}
		waitUntil(t, "the permission waits", func() bool {
			tree, _ := desk.Tree(t.Context())
			return len(tree.Permissions) == 1
		})
		s.in.Close()
		s.endsWell(t)
		if err := hook.Wait(); err != nil || decision.Len() != 0 {
			t.Errorf("the hook must leave the permission to Claude: %v, %q", err, &decision)
		}

		startService(t, agentctl, "serve", flag)
		waitUntil(t, "the next service answers", func() bool { return answers(home.Socket()) })
		again := exec.Command(agentctl, "hook", "claude")
		again.Stdin = strings.NewReader(`{"session_id":"sess-a","cwd":"/x","hook_event_name":"Stop"}`)
		waitUntil(t, "the next service lists the run's session", func() bool {
			tree, _ := desk.Tree(t.Context())
			if len(tree.Permissions) != 0 {
				t.Fatal("the old permission is back")
			}
			if again.Process == nil {
				if err := again.Run(); err != nil {
					t.Fatal(err)
				}
			}
			return len(tree.Sessions) == 1 && tree.Sessions[0].Capabilities.Send
		})
		io.WriteString(keys, "abc")
		waitUntil(t, "keys reach the run", func() bool { return fileText(typed) == "abc" })
	})
}
