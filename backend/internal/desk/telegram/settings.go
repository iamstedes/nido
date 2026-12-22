// Package telegram tells the person on Telegram what their sessions need, and
// brings their answers back. It is off until `agentctl telegram setup` pairs
// one private chat; only that person, in that chat, is listened to.
//
// It is a client of /desk/v1 like the app: what the service refuses to the
// app, it refuses here.
package telegram

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"

	"github.com/iamstedes/nido/backend/internal/desk/home"
	"github.com/iamstedes/nido/backend/internal/desk/jsondoc"
)

// Settings is the pairing, in a file of the data folder only this user reads.
type Settings struct {
	Token  string `json:"token"`
	Bot    string `json:"bot"`  // its user name
	Chat   int64  `json:"chat"` // the paired private chat
	User   int64  `json:"user"` // and the person in it
	Paused bool   `json:"paused,omitempty"`
}

// File is where the pairing is kept.
func File() string { return filepath.Join(home.Data(), "nido-telegram.json") }

var tokenForm = regexp.MustCompile(`^[0-9]{5,20}:[A-Za-z0-9_-]{30,100}$`)

// ValidToken reports whether s looks like a bot's token.
func ValidToken(s string) bool { return tokenForm.MatchString(s) }

// Load reads the pairing; os.ErrNotExist when there is none.
func Load(file string) (Settings, error) {
	var s Settings
	text, err := os.ReadFile(file)
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(text, &s); err != nil {
		return Settings{}, err
	}
	if !ValidToken(s.Token) || s.Chat == 0 || s.User == 0 {
		return Settings{}, errors.New("the Telegram pairing is not complete: run agentctl telegram setup again")
	}
	return s, nil
}

// Save writes the pairing.
func Save(file string, s Settings) error {
	text, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return jsondoc.WriteFile(file, append(text, '\n'), 0o600)
}
