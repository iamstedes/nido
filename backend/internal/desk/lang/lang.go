// Package lang picks the language of what the service and its commands say to
// the person: Italian or English. The app's choice (NIDO_LANG) comes first,
// then the locale variables, then the system's own; anything that isn't
// Italian is English.
//
// The two texts stay side by side where they are used:
//
//	lang.Pick("Nessuna sessione aperta.", "No open sessions.")
package lang

import (
	"os"
	"strings"
)

// Italian reports whether the person reads Italian.
func Italian() bool {
	tag := ""
	for _, name := range []string{"NIDO_LANG", "LC_ALL", "LC_MESSAGES", "LANG"} {
		if tag = os.Getenv(name); tag != "" {
			break
		}
	}
	if tag == "" {
		tag = system()
	}
	first, _, _ := strings.Cut(strings.ReplaceAll(tag, "_", "-"), "-")
	first, _, _ = strings.Cut(first, ".")
	return strings.EqualFold(first, "it")
}

// Pick returns the text in the person's language.
func Pick(it, en string) string {
	if Italian() {
		return it
	}
	return en
}
