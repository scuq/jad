// Package tlsca keeps the local certificate authority (CA) of the web
// interface and signs the server certificate for the loopback names, or,
// for the gateway (ADR-019), for the names of the host.
//
// The CA of a daemon can sign only for localhost, 127.0.0.0/8, and ::1
// (name constraints), so a stolen CA key cannot sign for a real site. The
// CA of the gateway can sign only for the names and addresses of the host
// at its creation. The user
// trusts the CA one time. The server key lives only in memory and changes
// at each start.
package tlsca

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/scuq/jad/internal/fsutil"
)

const (
	caValidity   = 10 * 365 * 24 * time.Hour
	leafValidity = 365 * 24 * time.Hour
	renewBefore  = 24 * time.Hour
)

// CA is the local certificate authority.
type CA struct {
	dir  string
	cert *x509.Certificate
	key  *ecdsa.PrivateKey

	// The names of the server certificate.
	dns []string
	ips []net.IP

	mu   sync.Mutex
	leaf *tls.Certificate
}

var loopback = []*net.IPNet{
	{IP: net.IPv4(127, 0, 0, 0).To4(), Mask: net.CIDRMask(8, 32)},
	{IP: net.IPv6loopback, Mask: net.CIDRMask(128, 128)},
}

// Load reads the CA from dir, or makes a new one if dir has neither file.
// If only one file exists, or a file is not valid, it returns an error and
// changes nothing.
func Load(dir string) (*CA, error) {
	ca, err := load(dir, "jad local CA", []string{"localhost"}, loopback)
	if err != nil {
		return nil, err
	}
	ca.dns, ca.ips = []string{"localhost"}, []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
	return ca, nil
}

// LoadFor reads the CA of the gateway from dir, or makes a new one that can
// sign only for dns, ips, and the loopback names. The server certificate
// gets each name of dns and ips that the CA can sign for. LoadFor returns
// the other names, which a CA of an earlier start does not permit.
func LoadFor(dir string, dns []string, ips []net.IP) (*CA, []string, error) {
	ranges := slices.Clone(loopback)
	for _, ip := range ips {
		bits := 128
		if ip.To4() != nil {
			ip, bits = ip.To4(), 32
		}
		ranges = append(ranges, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	ca, err := load(dir, "jad gateway CA", append([]string{"localhost"}, dns...), ranges)
	if err != nil {
		return nil, nil, err
	}
	var dropped []string
	for _, d := range append([]string{"localhost"}, dns...) {
		if ca.permitsDNS(d) && !slices.Contains(ca.dns, d) {
			ca.dns = append(ca.dns, d)
		} else if !ca.permitsDNS(d) {
			dropped = append(dropped, d)
		}
	}
	for _, ip := range append([]net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}, ips...) {
		if slices.ContainsFunc(ca.ips, ip.Equal) {
			continue
		}
		if ca.permitsIP(ip) {
			ca.ips = append(ca.ips, ip)
		} else {
			dropped = append(dropped, ip.String())
		}
	}
	return ca, dropped, nil
}

func (ca *CA) permitsDNS(name string) bool {
	for _, d := range ca.cert.PermittedDNSDomains {
		if strings.EqualFold(name, d) || strings.HasSuffix(strings.ToLower(name), "."+strings.ToLower(d)) {
			return true
		}
	}
	return false
}

func (ca *CA) permitsIP(ip net.IP) bool {
	for _, r := range ca.cert.PermittedIPRanges {
		if r.Contains(ip) {
			return true
		}
	}
	return false
}

func load(dir, cn string, dns []string, ranges []*net.IPNet) (*CA, error) {
	cb, cerr := os.ReadFile(filepath.Join(dir, "ca.pem"))
	kb, kerr := os.ReadFile(filepath.Join(dir, "ca-key.pem"))
	switch {
	case errors.Is(cerr, fs.ErrNotExist) && errors.Is(kerr, fs.ErrNotExist):
		return create(dir, cn, dns, ranges)
	case cerr != nil:
		return nil, cerr
	case kerr != nil:
		return nil, kerr
	}
	cp, _ := pem.Decode(cb)
	kp, _ := pem.Decode(kb)
	if cp == nil || kp == nil || cp.Type != "CERTIFICATE" || kp.Type != "PRIVATE KEY" {
		return nil, fmt.Errorf("the CA files in %s are not PEM", dir)
	}
	cert, err := x509.ParseCertificate(cp.Bytes)
	if err != nil {
		return nil, err
	}
	k, err := x509.ParsePKCS8PrivateKey(kp.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := k.(*ecdsa.PrivateKey)
	pub, ok2 := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || !ok2 || !pub.Equal(&key.PublicKey) || !cert.IsCA {
		return nil, fmt.Errorf("the CA key in %s does not match the CA certificate", dir)
	}
	if time.Now().After(cert.NotAfter) {
		return nil, fmt.Errorf("the CA in %s expired: move the directory away, start the daemon, and trust the new CA", dir)
	}
	return &CA{dir: dir, cert: cert, key: key}, nil
}

func create(dir, cn string, dns []string, ranges []*net.IPNet) (*CA, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:                serial(),
		Subject:                     pkix.Name{CommonName: cn, Organization: []string{"jad"}},
		NotBefore:                   now.Add(-time.Hour),
		NotAfter:                    now.Add(caValidity),
		IsCA:                        true,
		BasicConstraintsValid:       true,
		MaxPathLenZero:              true,
		KeyUsage:                    x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         dns,
		PermittedIPRanges:           ranges,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	kder, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	// The key first: a crash between the two writes leaves no certificate
	// without its key.
	if err := fsutil.WriteAtomic(filepath.Join(dir, "ca-key.pem"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: kder}), 0o600); err != nil {
		return nil, err
	}
	if err := fsutil.WriteAtomic(filepath.Join(dir, "ca.pem"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil {
		return nil, err
	}
	return &CA{dir: dir, cert: cert, key: key}, nil
}

func serial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	return n.Add(n, big.NewInt(1))
}

// CertPath is the file that the user imports into the browser.
func (ca *CA) CertPath() string { return filepath.Join(ca.dir, "ca.pem") }

// Cert returns the CA certificate.
func (ca *CA) Cert() *x509.Certificate { return ca.cert }

// Fingerprint is the SHA-256 hash of the CA certificate, in hexadecimal.
func (ca *CA) Fingerprint() string {
	h := sha256.Sum256(ca.cert.Raw)
	return hex.EncodeToString(h[:])
}

// TLSConfig returns the server configuration: TLS 1.3 only, and a server
// certificate that the CA signs again one day before it expires.
func (ca *CA) TLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS13,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			return ca.serverCert(time.Now())
		},
	}
}

func (ca *CA) serverCert(now time.Time) (*tls.Certificate, error) {
	ca.mu.Lock()
	defer ca.mu.Unlock()
	if ca.leaf != nil && ca.leaf.Leaf.NotAfter.Sub(now) > renewBefore {
		return ca.leaf, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	notAfter := now.Add(leafValidity)
	if notAfter.After(ca.cert.NotAfter) {
		notAfter = ca.cert.NotAfter
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: ca.dns[0]},
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     ca.dns,
		IPAddresses:  ca.ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, err
	}
	ca.leaf = &tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}
	return ca.leaf, nil
}
