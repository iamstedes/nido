//go:build !windows

package lang

// system has nothing to add: a terminal sets LANG, and the app sets NIDO_LANG.
func system() string { return "" }
