package pair

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"time"
)

// Both machines pin the other's key after the first pairing on a trusted LAN.
// Invitations and live doorbell events never go to disk.
type identity struct {
	Name, Peer, Pin, Address string
	Host                     bool
	Seed                     []byte
}

func newIdentity(name string, host bool) (identity, error) {
	seed := make([]byte, ed25519.SeedSize)
	_, err := rand.Read(seed)
	return identity{Name: name, Host: host, Seed: seed}, err
}

func (id identity) certificate() (tls.Certificate, error) {
	key := ed25519.NewKeyFromSeed(id.Seed)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		NotBefore:    time.Now().Add(-24 * time.Hour),
		NotAfter:     time.Now().AddDate(10, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, err
}

func fingerprint(key []byte) string {
	sum := sha256.Sum256(key)
	return hex.EncodeToString(sum[:])
}

func (id identity) ownPin() string {
	return fingerprint(ed25519.NewKeyFromSeed(id.Seed).Public().(ed25519.PublicKey))
}

func remotePin(s tls.ConnectionState) string {
	if len(s.PeerCertificates) == 1 {
		if key, ok := s.PeerCertificates[0].PublicKey.(ed25519.PublicKey); ok {
			return fingerprint(key)
		}
	}
	return ""
}

func (id identity) tlsConfig() (*tls.Config, error) {
	cert, err := id.certificate()
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
		ClientAuth:   tls.RequireAnyClientCert,
		// Self-signed peers use key pinning, not Web PKI. Only the initial
		// invitation accepts an unknown key and requires the single-use PIN.
		InsecureSkipVerify: true,
		VerifyConnection: func(s tls.ConnectionState) error {
			pin := remotePin(s)
			if pin == "" || (id.Pin != "" && id.Pin != pin) {
				return errors.New("equipo desconocido")
			}
			return nil
		},
	}, nil
}

func load(path string) (identity, error) {
	var id identity
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return id, nil
	}
	if err != nil {
		return id, err
	}
	parseErr := json.Unmarshal(data, &id)
	_, pinErr := hex.DecodeString(id.Pin)
	if parseErr != nil || len(id.Seed) != ed25519.SeedSize || pinErr != nil || len(id.Pin) != 64 || !validName(id.Name) || !validName(id.Peer) {
		// Preserve the unreadable file, but allow the user to pair again.
		if err := os.Rename(path, path+".invalid-"+time.Now().UTC().Format("20060102T150405.000000000")); err != nil {
			return identity{}, err
		}
		return identity{}, nil
	}
	return id, nil
}

func (id identity) save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.Marshal(id)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "pair-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
