// Package service is Nidō's service: the desk on this computer's own socket.
// Only the person's own programs reach the socket; that is the whole of its
// access control (docs/desk-protocol.md). It calls Telegram once a chat is
// paired, and listens on the network only while the person shares this
// computer with their others (internal/desk/computers).
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk"
	"github.com/iamstedes/nido/backend/internal/desk/cli"
	"github.com/iamstedes/nido/backend/internal/desk/computers"
	"github.com/iamstedes/nido/backend/internal/desk/home"
	"github.com/iamstedes/nido/backend/internal/desk/inbox"
	"github.com/iamstedes/nido/backend/internal/desk/run"
	"github.com/iamstedes/nido/backend/internal/desk/telegram"
)

// ErrRunning: another service already answers on the socket.
var ErrRunning = errors.New("the service is already running")

// config is what the service reads of config.json.
type config struct {
	Desk desk.Config `json:"desk"`
	// LocalAddr is where the http hooks of an older Nidō post (oldhooks.go).
	LocalAddr string `json:"localAddr"`
}

// readConfig reads the configuration. The file is optional; a broken one is
// told and left out, so that a typo doesn't take the sessions away.
func readConfig(file string) config {
	c := config{}
	text, err := os.ReadFile(file)
	if err == nil {
		err = json.Unmarshal(text, &c)
	}
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			log.Printf("%s not used: %v", file, err)
		}
		c = config{}
	}
	if c.LocalAddr == "" {
		c.LocalAddr = "127.0.0.1:7350"
	}
	return c
}

// Serve runs the service until ctx ends. self is agentctl's own path: the
// hooks and the commands the app shows name it.
func Serve(ctx context.Context, version, self string) error {
	if err := home.Ensure(); err != nil {
		return err
	}
	unlock, err := lock(filepath.Join(home.Data(), "service.lock"))
	if err != nil {
		return err
	}
	defer unlock()
	socket := home.Socket()
	ln, err := listen(socket)
	if err != nil {
		return err
	}
	defer ln.Close()

	cfg := readConfig(home.Config())
	hooks := cli.Hooks(self)
	sessions := inbox.New("")
	d := desk.New(desk.Options{
		Config: cfg.Desk, Version: version, Agentctl: self,
		HooksStatus: hooks.CachedStatus, Runs: desk.DialRun, ListRuns: run.List,
		Inbox: sessions, Upstream: &finder{open: sessions.List, ask: askClaude},
	})
	stop := make(chan struct{})
	defer close(stop)
	go d.Run(stop)

	srv := &http.Server{Handler: d.Handler(hooks), ReadHeaderTimeout: 10 * time.Second}
	defer srv.Close() // the app's stream never ends by itself: don't wait for it
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	log.Printf("agentctl %s listens on %s", version, socket)

	if old := oldHooks(cfg.LocalAddr, filepath.Join(home.Data(), "desk-hook-token"), d.HookHandler); old != nil {
		defer old.Close()
	}
	// Off, and silent, until the person pairs a chat (agentctl telegram setup).
	go telegram.Run(ctx, telegram.File(), socketClient(0), "http://agentd")

	// Off too, both ways, until the person joins two computers.
	joined := computers.Default()
	go joined.Serve(ctx, d.SharedHandler())
	go joined.Watch(ctx, d)

	select {
	case <-ctx.Done():
		return nil
	case err := <-failed:
		return err
	}
}

// listen opens the service's socket, for this user only. A socket file nobody
// answers on is what a killed service leaves: it is replaced.
func listen(path string) (net.Listener, error) {
	if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
		c.Close()
		return nil, ErrRunning
	}
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode().IsRegular() && fi.Size() > 0 || fi.IsDir() {
			return nil, fmt.Errorf("%s is not a socket: move it away", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	}
	return listenPrivate(path)
}

// Status asks the running service who it is.
func Status() (version string, err error) {
	resp, err := socketClient(3 * time.Second).Get("http://agentd/desk/v1/tree")
	if err != nil {
		return "", errors.New("the service is not running")
	}
	defer resp.Body.Close()
	var tree struct {
		Server struct {
			Version string `json:"version"`
		} `json:"server"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&tree); err != nil {
		return "", fmt.Errorf("the service gave an unexpected answer: %w", err)
	}
	return strings.TrimSpace(tree.Server.Version), nil
}

// socketClient reaches the service on its socket. limit is for a whole
// request, 0 for none.
func socketClient(limit time.Duration) *http.Client {
	socket := home.Socket()
	return &http.Client{Timeout: limit, Transport: &http.Transport{
		IdleConnTimeout: time.Minute,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: 3 * time.Second}
			return d.DialContext(ctx, "unix", socket)
		},
	}}
}
