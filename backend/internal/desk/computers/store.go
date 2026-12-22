// Package computers joins the person's computers: one shows its sessions,
// another sees them next to its own and answers.
//
// Both sides are off until the person turns them on. A computer that shares
// listens on the network with TLS 1.3 and talks only to the computers it was
// paired with: each side knows the other by its certificate's fingerprint,
// carried by a code the person copies from one to the other. No authority, no
// server in the middle.
package computers

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"github.com/iamstedes/nido/backend/internal/desk/lang"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/iamstedes/nido/backend/internal/desk/home"
	"github.com/iamstedes/nido/backend/internal/desk/jsondoc"
)

// DefaultAddress is where a computer that shares listens.
const DefaultAddress = ":7353"

// Store is the folder of the pairings, which only this user reads. Each thing
// is a file of its own, so the service and the commands never write over each
// other:
//
//	identity.pem          this computer's certificate and key
//	share.json            sharing is on (Share)
//	invite.json           the open invitation (invite)
//	viewers/<print>.json  a computer that may see this one (Peer)
//	watched/<print>.json  a computer this one sees (Peer)
type Store struct{ dir string }

// Default is the store of this user's service.
func Default() Store { return At(filepath.Join(home.Data(), "computers")) }

// At is the store in dir.
func At(dir string) Store { return Store{dir} }

// Share is how this computer shares.
type Share struct {
	Address string `json:"address"` // host:port to listen on; no host: every address
}

// Peer is another computer.
type Peer struct {
	Name        string    `json:"name"`
	Fingerprint string    `json:"fingerprint"`         // of its certificate: SHA-256, in hex
	Addresses   []string  `json:"addresses,omitempty"` // where it listens (watched ones)
	Since       time.Time `json:"since"`
}

type invite struct {
	Secret  string    `json:"secret"` // SHA-256 of it, in hex
	Expires time.Time `json:"expires"`
}

const (
	viewers = "viewers"
	watched = "watched"
)

func (s Store) path(parts ...string) string {
	return filepath.Join(append([]string{s.dir}, parts...)...)
}

func (s Store) save(v any, parts ...string) error {
	file := s.path(parts...)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	text, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return jsondoc.WriteFile(file, append(text, '\n'), 0o600)
}

func (s Store) load(v any, parts ...string) error {
	text, err := os.ReadFile(s.path(parts...))
	if err != nil {
		return err
	}
	return json.Unmarshal(text, v)
}

func remove(file string) error {
	if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// Sharing is how this computer shares; false: it doesn't.
func (s Store) Sharing() (Share, bool) {
	var sh Share
	return sh, s.load(&sh, "share.json") == nil && sh.Address != ""
}

// StartSharing turns sharing on, at address.
func (s Store) StartSharing(address string) error {
	return s.save(Share{Address: address}, "share.json")
}

// StopSharing turns it off. The paired computers stay known.
func (s Store) StopSharing() error {
	return errors.Join(remove(s.path("invite.json")), remove(s.path("share.json")))
}

var printForm = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (s Store) peers(kind string) []Peer {
	files, _ := os.ReadDir(s.path(kind))
	var list []Peer
	for _, f := range files {
		var p Peer
		print, ok := strings.CutSuffix(f.Name(), ".json")
		if ok && s.load(&p, kind, f.Name()) == nil && p.Fingerprint == print && printForm.MatchString(print) {
			list = append(list, p)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}

func (s Store) addPeer(kind string, p Peer) error {
	if !printForm.MatchString(p.Fingerprint) {
		return errors.New("not a certificate's fingerprint")
	}
	return s.save(p, kind, p.Fingerprint+".json")
}

func (s Store) knows(kind, print string) bool {
	var p Peer
	return printForm.MatchString(print) && s.load(&p, kind, print+".json") == nil && p.Fingerprint == print
}

// Viewers are the computers that may see this one.
func (s Store) Viewers() []Peer { return s.peers(viewers) }

// Watched are the computers this one sees.
func (s Store) Watched() []Peer { return s.peers(watched) }

// Revoke shuts out the viewer called name.
func (s Store) Revoke(name string) (Peer, error) { return s.forget(viewers, name) }

// Unwatch forgets the watched computer called name.
func (s Store) Unwatch(name string) (Peer, error) { return s.forget(watched, name) }

// forget removes one computer, by its name or the start of its fingerprint.
func (s Store) forget(kind, name string) (Peer, error) {
	var found []Peer
	for _, p := range s.peers(kind) {
		if strings.EqualFold(p.Name, name) || len(name) >= 6 && strings.HasPrefix(p.Fingerprint, name) {
			found = append(found, p)
		}
	}
	switch len(found) {
	case 0:
		return Peer{}, fmt.Errorf(lang.Pick("nessun computer si chiama %q", "no computer is called %q"), name)
	case 1:
		return found[0], os.Remove(s.path(kind, found[0].Fingerprint+".json"))
	}
	var ids []string
	for _, p := range found {
		ids = append(ids, p.Fingerprint[:8])
	}
	return Peer{}, fmt.Errorf(lang.Pick("più computer si chiamano %q: indica uno di questi codici: %s", "several computers are called %q: give one of these codes: %s"), name, strings.Join(ids, ", "))
}

// CleanName makes a name fit to show: short, one line, printable.
func CleanName(name string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) || r == ' ' {
			return r
		}
		return -1
	}, name)), " ")
	if r := []rune(name); len(r) > 40 {
		name = string(r[:40])
	}
	if name == "" {
		return "computer"
	}
	return name
}

// OwnName is what this computer calls itself.
func OwnName() string {
	name, _ := os.Hostname()
	name, _, _ = strings.Cut(name, ".")
	return CleanName(name)
}

func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// identity is this computer's certificate, made the first time.
func (s Store) identity() (tls.Certificate, string, error) {
	file := s.path("identity.pem")
	text, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		if text, err = newIdentity(); err != nil {
			return tls.Certificate{}, "", err
		}
		if err = os.MkdirAll(s.dir, 0o700); err == nil {
			err = createOnce(file, text)
		}
		if err == nil { // another program may have been first
			text, err = os.ReadFile(file)
		}
	}
	if err != nil {
		return tls.Certificate{}, "", err
	}
	cert, err := tls.X509KeyPair(text, text)
	if err != nil {
		return tls.Certificate{}, "", fmt.Errorf("%s: %w", file, err)
	}
	return cert, fingerprint(cert.Certificate[0]), nil
}

// createOnce writes file whole, unless it is there.
func createOnce(file string, text []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), "new-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(text)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	if err := os.Link(tmp.Name(), file); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return nil
}

// newIdentity makes a key and a certificate that vouches for itself. Nothing
// in it matters but the key: the others compare its fingerprint.
func newIdentity() ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "nido"},
		NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().AddDate(50, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	return append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})...), nil
}
