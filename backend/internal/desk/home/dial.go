package home

import (
	"context"
	"net"
	"time"
)

// Dial connects to a service's socket, only if it is this user's own: what
// answers there reads the sessions and decides their permission requests.
func Dial(ctx context.Context, path string, timeout time.Duration) (net.Conn, error) {
	if err := checkOwner(path); err != nil {
		return nil, err
	}
	d := net.Dialer{Timeout: timeout}
	return d.DialContext(ctx, "unix", path)
}
