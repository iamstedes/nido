// Package client asks a service through /desk/v1.
package client

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/api"
	"github.com/iamstedes/nido/backend/internal/desk/webio"
)

// Client asks the service at Base.
type Client struct {
	HTTP *http.Client
	Base string // scheme and host
}

// ErrClosed: the request is no longer there to answer.
var ErrClosed = errors.New("no longer open")

// ErrForbidden: the service doesn't let this computer in (any more).
var ErrForbidden = errors.New("not allowed")

// Do sends in and reads the answer into out; both may be nil.
func (d *Client) Do(ctx context.Context, method, path string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var body io.Reader
	if in != nil {
		text, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(text)
	}
	req, err := http.NewRequestWithContext(ctx, method, d.Base+path, body)
	if err != nil {
		return err
	}
	resp, err := d.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusConflict:
		return ErrClosed
	case resp.StatusCode == http.StatusForbidden:
		return ErrForbidden
	case resp.StatusCode >= 300:
		var why api.Error
		_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&why)
		return fmt.Errorf("%d %s", resp.StatusCode, why.Error)
	case out == nil:
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(out)
}

// Tree is the whole state now.
func (d *Client) Tree(ctx context.Context) (t api.Tree, err error) {
	return t, d.Do(ctx, "GET", "/desk/v1/tree", nil, &t)
}

// Decide answers a permission request.
func (d *Client) Decide(ctx context.Context, id string, allow bool) error {
	decision := api.Decision{Decision: "deny"}
	if allow {
		decision.Decision = "allow"
	}
	return d.Do(ctx, "POST", "/desk/v1/permissions/"+url.PathEscape(id), decision, nil)
}

func nodePath(id, action string) string {
	parts := strings.Split(id, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return "/desk/v1/nodes/" + strings.Join(parts, "/") + "/" + action
}

// Text sends text to a node's session, with Enter after it.
func (d *Client) Text(ctx context.Context, node, text string) (r api.TextResult, err error) {
	return r, d.Do(ctx, "POST", nodePath(node, "text"), api.TextRequest{Text: text, Submit: true}, &r)
}

// Choose answers a question.
func (d *Client) Choose(ctx context.Context, node string, c api.ChoiceRequest) (r api.ChoiceResult, err error) {
	return r, d.Do(ctx, "POST", nodePath(node, "choice"), c, &r)
}

// Answer is the last final answer of a node.
func (d *Client) Answer(ctx context.Context, node string) (a api.Answer, err error) {
	return a, d.Do(ctx, "GET", nodePath(node, "answer"), nil, &a)
}

// Listen passes the stream's events to on until it breaks. last is the seq
// of the last journal event seen; "" asks for none of the past.
func (d *Client) Listen(ctx context.Context, last string, on func(event, id string, data []byte)) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", d.Base+"/desk/v1/events", nil)
	if err != nil {
		return err
	}
	if last != "" {
		req.Header.Set("Last-Event-ID", last)
	}
	// The service pings: silence means it is gone.
	quiet := time.AfterFunc(3*webio.PingEvery, cancel)
	defer quiet.Stop()
	resp, err := d.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return ErrForbidden
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("events: %d", resp.StatusCode)
	}
	lines := bufio.NewScanner(resp.Body)
	lines.Buffer(nil, 32<<20)
	var event, id string
	var data []byte
	for lines.Scan() {
		quiet.Reset(3 * webio.PingEvery)
		name, value, _ := strings.Cut(lines.Text(), ":")
		value = strings.TrimPrefix(value, " ")
		switch name {
		case "event":
			event = value
		case "id":
			id = value
		case "data":
			data = append(data, value...)
		case "": // a blank line ends an event; a comment starts with ":"
			if lines.Text() == "" && event != "" {
				quiet.Stop() // on may wait for Telegram
				on(event, id, data)
				quiet.Reset(3 * webio.PingEvery)
				event, id, data = "", "", nil
			}
		}
	}
	if err := lines.Err(); err != nil {
		return err
	}
	return io.ErrUnexpectedEOF
}
