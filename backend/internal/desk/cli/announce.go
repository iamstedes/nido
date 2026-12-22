package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// announceRun says to the deck that this run started (POST /desk/v1/runs on
// the unix socket), so the app can show a session that has not reported
// yet: Claude waits for an answer about its theme and trust before any hook
// can run, in a folder it has not seen. Best effort: no deck, a slow one or
// a refusal change nothing, and the session never waits for it.
func announceRun(args []string) func(id string) {
	cwd, _ := os.Getwd()
	prog := ""
	if len(args) > 0 {
		prog = filepath.Base(args[0])
	}
	return func(id string) {
		if cwd == "" || prog == "" || prog == "." {
			return
		}
		body, _ := json.Marshal(api.RunAnnounce{Run: id, Program: prog, Cwd: cwd})
		resp, err := serviceClient("", 2*time.Second).Post(serviceURL+"/desk/v1/runs", "application/json", bytes.NewReader(body))
		if err == nil {
			resp.Body.Close()
		}
	}
}
