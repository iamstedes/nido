// Package home says where Nidō keeps its files on this computer: the data
// folder, the service's socket and the configuration.
//
//	macOS, Linux   ~/.local/share/nido
//	Windows        %LOCALAPPDATA%\nido
//	anywhere       $AGENTSTERM_HOME, for a test deck next to the real one
//
// The variable keeps the name that installed hooks and scripts already use.
package home

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
)

// Env names the variable that moves everything to another folder.
const Env = "AGENTSTERM_HOME"

// maxSocketPath is the longest socket path used as it is. The systems stop
// between 104 (macOS) and 108 bytes (Linux, Windows), the final zero included.
const maxSocketPath = 100

// Separate reports whether this is a test deck, with a data folder of its own.
func Separate() bool { return os.Getenv(Env) != "" }

// Data is the data folder. It may not exist yet: see Ensure.
func Data() string {
	if dir := os.Getenv(Env); dir != "" {
		return dir
	}
	return defaultData(runtime.GOOS, os.Getenv, userHome)
}

// userHome is the person's home folder. A hook or a service may run without
// $HOME: the system knows the folder too.
func userHome() (string, error) {
	if dir, err := os.UserHomeDir(); err == nil {
		return dir, nil
	}
	me, err := user.Current()
	if err != nil {
		return "", err
	}
	if me.HomeDir == "" {
		return "", errors.New("this user has no home folder")
	}
	return me.HomeDir, nil
}

func defaultData(goos string, env func(string) string, userHome func() (string, error)) string {
	if goos == "windows" {
		if local := env("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "nido")
		}
		// a hook may run without LOCALAPPDATA: the same folder, from the profile
		if profile := env("USERPROFILE"); profile != "" {
			return filepath.Join(profile, "AppData", "Local", "nido")
		}
	}
	own, err := userHome()
	if err != nil {
		own = os.TempDir() // never the root of the disk or the current folder
	}
	if goos == "windows" {
		return filepath.Join(own, "AppData", "Local", "nido")
	}
	return filepath.Join(own, ".local", "share", "nido")
}

// Ensure makes the data folder, readable by its owner only.
func Ensure() error {
	dir := Data()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// It may be there already, more open than this: the socket's safety is
	// the folder's.
	return os.Chmod(dir, 0o700)
}

// Config is the configuration file. It is optional.
func Config() string { return filepath.Join(Data(), "config.json") }

// Socket is where the service listens and everything local connects.
func Socket() string { return socketIn(Data(), privateTemp()) }

// ShortSocket is a socket called name outside the data folder, for one whose
// path there is too long.
func ShortSocket(name string) string { return filepath.Join(privateTemp(), name) }

// socketIn is the socket of data folder dir. A path too long for a socket
// moves to the user's private folder tmp, under a name made from the folder's.
func socketIn(dir, tmp string) string {
	path := filepath.Join(dir, "agentd.sock")
	if len(path) <= maxSocketPath {
		return path
	}
	sum := sha256.Sum256([]byte(dir))
	return filepath.Join(tmp, "nido-"+hex.EncodeToString(sum[:8])+".sock")
}
