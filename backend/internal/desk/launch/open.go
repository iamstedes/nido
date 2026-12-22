package launch

import (
	"os"
	"os/exec"
	"runtime"
)

// Open writes a launch for cwd and args and opens a new terminal window
// running it, with agentctl (an absolute path). It returns once the window
// is asked for: it doesn't wait for the session.
func Open(agentctl, cwd string, args []string) (Plan, error) {
	id, err := Write(cwd, args)
	if err != nil {
		return Plan{}, err
	}
	p, err := For(runtime.GOOS, agentctl, id, exec.LookPath)
	if err == nil {
		err = Start(p)
	}
	if err != nil {
		os.Remove(specPath(id))
		return Plan{}, err
	}
	return p, nil
}

// Start carries out a plan.
func Start(p Plan) error {
	if p.Script != "" {
		f, err := os.OpenFile(p.ScriptPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
		if err != nil {
			return err
		}
		if _, err := f.WriteString(p.Script); err != nil {
			f.Close()
			os.Remove(p.ScriptPath)
			return err
		}
		if err := f.Close(); err != nil {
			return err
		}
	}
	cmd := exec.Command(p.Argv[0], p.Argv[1:]...)
	if p.NewConsole {
		newConsole(cmd)
	}
	if err := cmd.Start(); err != nil {
		if p.Script != "" {
			os.Remove(p.ScriptPath)
		}
		return err
	}
	go cmd.Wait() // open and wt return at once; a console runs on: not waited for by the caller
	return nil
}

// Preview is Open's plan, opened nowhere: no launch is written.
func Preview(agentctl, cwd string, args []string) (Plan, error) {
	if len(args) == 0 || args[0] == "" {
		return Plan{}, os.ErrInvalid
	}
	if fi, err := os.Stat(cwd); err != nil || !fi.IsDir() {
		return Plan{}, os.ErrNotExist
	}
	return For(runtime.GOOS, agentctl, newID(), exec.LookPath)
}
