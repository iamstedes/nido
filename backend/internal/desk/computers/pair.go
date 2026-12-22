package computers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/iamstedes/nido/backend/internal/desk/lang"
	"net"
	"os"
	"strings"
	"time"

	"github.com/iamstedes/nido/backend/internal/desk/client"
)

// InviteFor is how long an invitation waits.
const InviteFor = 10 * time.Minute

const codeStart = "nido-"

// code is what the person copies from the sharing computer to the other.
type code struct {
	Addresses []string `json:"a"`
	Print     []byte   `json:"f"` // the sharing computer's fingerprint
	Secret    []byte   `json:"s"` // good once, until the invitation ends
}

// Invite opens an invitation, in place of any other, and returns its code.
func (s Store) Invite() (string, error) {
	share, on := s.Sharing()
	if !on {
		return "", errors.New(lang.Pick("la condivisione è spenta", "sharing is off"))
	}
	_, print, err := s.identity()
	if err != nil {
		return "", err
	}
	addresses, err := reachable(share.Address)
	if err != nil {
		return "", err
	}
	c := code{Addresses: addresses, Secret: make([]byte, 16)}
	c.Print, _ = hex.DecodeString(print)
	if _, err := rand.Read(c.Secret); err != nil {
		return "", err
	}
	sum := sha256.Sum256(c.Secret)
	if err := s.save(invite{Secret: hex.EncodeToString(sum[:]), Expires: time.Now().Add(InviteFor)}, "invite.json"); err != nil {
		return "", err
	}
	text, err := json.Marshal(c)
	return codeStart + base64.RawURLEncoding.EncodeToString(text), err
}

// invited is the open invitation, if there is one.
func (s Store) invited() (invite, bool) {
	var in invite
	ok := s.load(&in, "invite.json") == nil && time.Now().Before(in.Expires) && time.Until(in.Expires) <= InviteFor
	return in, ok
}

func readCode(text string) (code, error) {
	bad := errors.New(lang.Pick("il codice non è valido: copialo intero dall'altro computer", "the code is not valid: copy all of it from the other computer"))
	rest, ok := strings.CutPrefix(strings.Join(strings.Fields(text), ""), codeStart)
	if !ok {
		return code{}, bad
	}
	raw, err := base64.RawURLEncoding.DecodeString(rest)
	var c code
	if err != nil || json.Unmarshal(raw, &c) != nil || len(c.Print) != sha256.Size || len(c.Secret) != 16 || len(c.Addresses) == 0 || len(c.Addresses) > 20 {
		return code{}, bad
	}
	return c, nil
}

// reachable lists where others may find a service that listens on address.
func reachable(address string) ([]string, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if ip := net.ParseIP(host); host != "" && (ip == nil || !ip.IsUnspecified()) {
		return []string{address}, nil
	}
	var list []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil, err
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() && len(list) < 12 {
			list = append(list, net.JoinHostPort(n.IP.String(), port))
		}
	}
	// The addresses may change; the name may still be found. A wrong computer
	// behind either has the wrong certificate.
	if name, err := os.Hostname(); err == nil && name != "" {
		list = append(list, net.JoinHostPort(name, port))
		if !strings.Contains(name, ".") {
			list = append(list, net.JoinHostPort(name+".local", port))
		}
	}
	if len(list) == 0 {
		return nil, errors.New(lang.Pick("questo computer non è collegato a nessuna rete", "this computer is not connected to any network"))
	}
	return list, nil
}

type pairRequest struct {
	Secret []byte `json:"secret"`
	Name   string `json:"name"`
}

type pairAnswer struct {
	Name string `json:"name"`
}

const pairPath = "/nido/v1/pair"

// Pair uses a code from another computer: from now on this one sees it.
func (s Store) Pair(ctx context.Context, text string) (Peer, error) {
	c, err := readCode(text)
	if err != nil {
		return Peer{}, err
	}
	p := Peer{Fingerprint: hex.EncodeToString(c.Print), Addresses: c.Addresses, Since: time.Now().UTC()}
	if _, own, err := s.identity(); err != nil {
		return Peer{}, err
	} else if own == p.Fingerprint {
		return Peer{}, errors.New(lang.Pick("il codice è di questo computer: va incollato nell'altro", "this is this computer's own code: paste it on the other one"))
	}
	there, err := s.reach(p)
	if err != nil {
		return Peer{}, err
	}
	defer there.HTTP.CloseIdleConnections()
	var answer pairAnswer
	err = there.Do(ctx, "POST", pairPath, pairRequest{Secret: c.Secret, Name: OwnName()}, &answer)
	switch {
	case errors.Is(err, client.ErrForbidden):
		return Peer{}, errors.New(lang.Pick("il codice è scaduto o già usato: creane un altro", "the code has expired or was already used: make another"))
	case err != nil:
		return Peer{}, err
	}
	p.Name = CleanName(answer.Name)
	return p, s.addPeer(watched, p)
}
