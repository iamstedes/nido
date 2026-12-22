package run

import (
	"errors"
	"strings"
	"unicode/utf8"
)

// MaxText is the largest message, in bytes (the contract's limit).
const MaxText = 4000

// Bracketed paste: the program receives the text as one paste, so a
// newline inside it doesn't submit.
const (
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
)

var (
	ErrEmpty    = errors.New("the text is empty")
	ErrTooLong  = errors.New("the text is over 4000 bytes")
	ErrEncoding = errors.New("the text isn't valid UTF-8")
	ErrControl  = errors.New("the text holds control characters (only newlines and tabs are allowed)")
)

// Clean checks a message and returns it as it will be typed: CRLF and CR
// become LF; any other control character (ESC above all: no escape
// sequence may reach the terminal from the text) is refused.
func Clean(text string) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	switch {
	case strings.TrimSpace(text) == "":
		return "", ErrEmpty
	case len(text) > MaxText:
		return "", ErrTooLong
	case !utf8.ValidString(text):
		return "", ErrEncoding
	}
	for _, r := range text {
		if r == '\n' || r == '\t' {
			continue
		}
		// C0, DEL, C1 (0x9b is a one-byte CSI on some terminals)
		if r < 0x20 || r == 0x7f || r >= 0x80 && r <= 0x9f {
			return "", ErrControl
		}
	}
	return text, nil
}

// Encode is what is written to the terminal for a clean message: a
// bracketed paste when the program has asked for them; otherwise the text
// as typed, which only works for one line.
func Encode(text string, paste bool) (string, error) {
	if paste {
		return pasteStart + text + pasteEnd, nil
	}
	if strings.Contains(text, "\n") {
		return "", ErrNotReady
	}
	return text, nil
}

// ErrNotReady: a message of several lines, but the program hasn't turned
// on bracketed paste (each newline would submit).
var ErrNotReady = errors.New("the session hasn't turned on bracketed paste: a message of several lines can't be typed into it")
