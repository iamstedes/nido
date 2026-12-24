// Package run is `agentctl run`: it starts a program (Claude Code) in a
// pseudo-terminal of its own, relays the person's terminal to it, and
// opens a private unix socket through which the deck's daemon can write a
// confirmed message into that session, and only that one.
//
// The run is tied to its session by a run id: the wrapper passes it to the
// program in NIDO_RUN, the program's command hooks inherit it, and
// `agentctl hook` forwards it with SessionStart (docs/desk-protocol.md does
// not carry it: it is between agentctl and its own daemon).
//
// The socket (<data>/runs/<id>.sock, 0600 in a 0700 folder) speaks one JSON
// object per line, request then reply:
//
//	{"op":"hello"}                          → {"ok":true,"run":"<id>","pid":123,"session":"claude:…"}
//	{"op":"session","session":"claude:…"}   → {"ok":true}   (from the program's SessionStart hook)
//	{"op":"send","text":"…","submit":true}  → {"ok":true} | {"ok":false,"code":"…","error":"…"}
//
// The daemon keeps its connection open: when it ends, the run is gone.
package run

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/iamstedes/nido/backend/internal/desk/home"
)

// EnvRun names the variable that carries the run id to the program and its
// hooks.
const EnvRun = "NIDO_RUN"

// idLen is the length of a run id: 16 hex characters (64 random bits).
const idLen = 16

// NewID is a fresh random run id.
func NewID() string {
	b := make([]byte, idLen/2)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// ValidID reports whether s has the form of a run id (it names a file:
// nothing else may pass).
func ValidID(s string) bool {
	if len(s) != idLen {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// ValidSession reports whether s has the form of a session key
// ("claude:<id>" or "codex:<id>").
func ValidSession(s string) bool {
	harness, id, ok := strings.Cut(s, ":")
	if !ok || harness != "claude" && harness != "codex" || id == "" || len(id) > 200 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// List returns the ids of the runs whose socket is in this data folder's
// place (some may be left by a run that crashed: dialing tells).
func List() []string {
	probe := strings.Repeat("0", idLen)
	dir, prefix := Dir(), ""
	if filepath.Dir(SocketPath(probe)) != Dir() { // a deep data folder
		dir, prefix = filepath.Dir(home.ShortSocket("x")), "nido-run-"
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var ids []string
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".sock")
		if !ok {
			continue
		}
		if id, ok = strings.CutPrefix(id, prefix); ok && ValidID(id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// Dir is the folder of the runs' sockets.
func Dir() string { return filepath.Join(home.Data(), "runs") }

// SocketPath is run id's socket. Socket paths are capped near 104 bytes
// (macOS): a deep data folder falls back to the same short private folder as
// the daemon's own socket.
func SocketPath(id string) string {
	p := filepath.Join(Dir(), id+".sock")
	if len(p) < 100 {
		return p
	}
	return home.ShortSocket("nido-run-" + id + ".sock")
}
