// Package webio writes the service's HTTP answers: JSON, errors, and the
// stream of events (server-sent events, https://html.spec.whatwg.org/#server-sent-events).
// The daemon and the mock share it, so the app sees the same bytes from both.
package webio

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
)

// JSON answers with v.
func JSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n')) // the client may be gone: nobody to tell
}

// Fail answers with an error the app can show.
func Fail(w http.ResponseWriter, status int, why string) {
	JSON(w, status, api.Error{Error: why})
}

// PingEvery is how often a quiet stream says it is alive.
const PingEvery = 15 * time.Second

// writeWait is how long one write may take: a client that stopped reading
// must not hold its handler forever.
const writeWait = 10 * time.Second

// Stream is an open stream of events.
type Stream struct {
	w   http.ResponseWriter
	ctl *http.ResponseController
}

// OpenStream starts a stream on w. When w can't stream it answers with an
// error itself.
func OpenStream(w http.ResponseWriter) (*Stream, error) {
	s := &Stream{w: w, ctl: http.NewResponseController(w)}
	if _, ok := w.(http.Flusher); !ok {
		err := errors.New("this connection can't stream")
		Fail(w, http.StatusInternalServerError, err.Error())
		return nil, err
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	return s, nil
}

// Send writes one event. data must be on one line, as JSON is. An empty id
// sends none.
func (s *Stream) Send(event, id string, data []byte) error {
	var text []byte
	if id != "" {
		text = append(text, "id: "+id+"\n"...)
	}
	text = append(text, "event: "+event+"\ndata: "...)
	text = append(text, data...)
	return s.write(append(text, "\n\n"...))
}

// Ping writes a comment, which clients skip.
func (s *Stream) Ping() error { return s.write([]byte(": ping\n\n")) }

func (s *Stream) write(text []byte) error {
	_ = s.ctl.SetWriteDeadline(time.Now().Add(writeWait))
	if _, err := s.w.Write(text); err != nil {
		return err
	}
	return s.ctl.Flush()
}
