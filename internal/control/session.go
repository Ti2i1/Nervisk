// Package control connects clients to the daemon for one local data directory.
package control

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"time"
)

// Session contains private access material, separate from the backup and
// SQLite database. Never send it to the UI or include it in diagnostics.
type Session struct {
	Address     string `json:"address"`
	Certificate []byte `json:"certificate"`
	Native      string `json:"native"`
	Web         string `json:"web,omitempty"`
	Operator    string `json:"operator,omitempty"`
	Reader      string `json:"reader,omitempty"`
	Issued      int64  `json:"issued"`
}

const filename = "control.json"

var ErrUnavailable = errors.New("local service unavailable")
var ErrPrivate = errors.New("the local session must be a private file owned by the current user")

func DataDir(dir string) (string, error) {
	if dir != "" {
		return filepath.Abs(dir)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "SteadyNet"), nil
}

func localAddress(value string) bool {
	addr, err := netip.ParseAddrPort(value)
	return err == nil && addr.Port() > 0 && addr.Addr() == netip.MustParseAddr("127.0.0.1")
}

func Load(dir string) (Session, error) {
	path := filepath.Join(dir, filename)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return Session{}, ErrUnavailable
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 8192 {
		return Session{}, ErrPrivate
	}
	f, err := os.Open(path)
	if err != nil {
		return Session{}, ErrUnavailable
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !isPrivate(f, opened) {
		return Session{}, ErrPrivate
	}
	var s Session
	decoder := json.NewDecoder(io.LimitReader(f, 8193))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&s) != nil || decoder.Decode(new(any)) != io.EOF || !localAddress(s.Address) || len(s.Native) < 26 || len(s.Certificate) == 0 {
		return Session{}, ErrPrivate
	}
	if s.Web != "" && (!localAddress(s.Web) || len(s.Operator) < 26 || len(s.Reader) < 26 || s.Reader == s.Operator || s.Operator == s.Native || s.Reader == s.Native) {
		return Session{}, ErrPrivate
	}
	return s, nil
}

func (s Session) Save(dir string) error {
	file, err := os.CreateTemp(dir, ".control-*")
	if err != nil {
		return err
	}
	path := file.Name()
	defer os.Remove(path)
	if err = restrict(file); err == nil {
		info, statErr := file.Stat()
		if statErr != nil || !isPrivate(file, info) {
			err = ErrPrivate
		}
	}
	if err == nil {
		err = json.NewEncoder(file).Encode(s)
	}
	if err = errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	return os.Rename(path, filepath.Join(dir, filename))
}

// CreateSession issues a new native token and a per-process TLS identity.
// A recent browser session can reconnect on the same loopback origin.
// Changing the listener, disabling the console or rotating the session
// revokes both browser roles.
func CreateSession(dir, address, web string, rotate bool) (Session, tls.Certificate, error) {
	if !localAddress(address) || web != "" && !localAddress(web) {
		return Session{}, tls.Certificate{}, ErrPrivate
	}
	now := time.Now()
	s := Session{Address: address, Native: rand.Text(), Web: web, Issued: now.Unix()}
	old, err := Load(dir)
	if err != nil && !errors.Is(err, ErrUnavailable) {
		return Session{}, tls.Certificate{}, err
	}
	if web != "" {
		s.Operator, s.Reader = rand.Text(), rand.Text()
		if !rotate && old.Web == web && old.Issued <= s.Issued && s.Issued-old.Issued < 12*3600 {
			s.Operator, s.Reader, s.Issued = old.Operator, old.Reader, old.Issued
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Session{}, tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return Session{}, tls.Certificate{}, err
	}
	template := &x509.Certificate{
		SerialNumber: serial, NotBefore: now.Add(-time.Minute), NotAfter: now.AddDate(2, 0, 0),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return Session{}, tls.Certificate{}, err
	}
	s.Certificate = der
	return s, tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}
