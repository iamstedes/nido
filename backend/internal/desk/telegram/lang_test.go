package telegram

import (
	"os"
	"testing"
)

// The tests read the Italian texts, whatever the machine's language.
func TestMain(m *testing.M) {
	_ = os.Setenv("NIDO_LANG", "it")
	os.Exit(m.Run())
}
