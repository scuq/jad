package tlsca

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCreateLoadAndSign(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tls")
	ca, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(filepath.Join(dir, "ca-key.pem")); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v %v", st, err)
	}
	again, err := Load(dir)
	if err != nil || again.Fingerprint() != ca.Fingerprint() {
		t.Fatalf("second Load made another CA: %v", err)
	}

	leaf, err := ca.TLSConfig().GetCertificate(nil)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca.Cert())
	for _, name := range []string{"127.0.0.1", "localhost", "::1"} {
		if _, err := leaf.Leaf.Verify(x509.VerifyOptions{DNSName: name, Roots: pool}); err != nil {
			t.Errorf("verify %s: %v", name, err)
		}
	}
	if _, err := leaf.Leaf.Verify(x509.VerifyOptions{DNSName: "example.com", Roots: pool}); err == nil {
		t.Error("the server certificate is valid for example.com")
	}

	// The name constraints refuse a certificate for another name, also if
	// the CA key signs it.
	ca.leaf = nil
	ca.leaf, _ = ca.serverCert(time.Now())
	ca.leaf.Leaf.DNSNames = []string{"example.com"}
	der, err := x509.CreateCertificate(nil, ca.leaf.Leaf, ca.cert, ca.leaf.Leaf.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	bad, _ := x509.ParseCertificate(der)
	if _, err := bad.Verify(x509.VerifyOptions{DNSName: "example.com", Roots: pool}); err == nil {
		t.Error("the CA can sign for example.com")
	}
}

func TestRenewBeforeExpiry(t *testing.T) {
	ca, err := Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	a, _ := ca.serverCert(now)
	b, _ := ca.serverCert(now.Add(time.Hour))
	if a != b {
		t.Fatal("a new server certificate after one hour")
	}
	c, _ := ca.serverCert(a.Leaf.NotAfter.Add(-time.Hour))
	if c == a {
		t.Fatal("no new server certificate one hour before the end")
	}
}

func TestOneFileMissingIsAnError(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "ca-key.pem")); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(dir); err == nil {
		t.Fatal("Load made a new CA over an old certificate")
	}
}

func TestLoadForSignsOnlyTheNamesOfItsCreation(t *testing.T) {
	dir := t.TempDir()
	ip := net.ParseIP("192.0.2.10")
	ca, dropped, err := LoadFor(dir, []string{"host.example"}, []net.IP{ip})
	if err != nil || len(dropped) != 0 {
		t.Fatalf("LoadFor: %v %v", dropped, err)
	}
	leaf, err := x509.ParseCertificate(mustLeaf(t, ca).Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(leaf.IPAddresses) != 3 {
		t.Errorf("addresses %v", leaf.IPAddresses)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca.cert)
	for _, name := range []string{"host.example", "localhost", "192.0.2.10", "127.0.0.1"} {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: pool, DNSName: name}); err != nil {
			t.Errorf("verify %s: %v", name, err)
		}
	}
	// A second start with a new name keeps the CA and drops the name.
	ca2, dropped, err := LoadFor(dir, []string{"host.example", "other.example"}, []net.IP{ip, net.ParseIP("198.51.100.1")})
	if err != nil {
		t.Fatal(err)
	}
	if !ca2.cert.Equal(ca.cert) || len(dropped) != 2 {
		t.Errorf("dropped %v", dropped)
	}
	if ca.permitsDNS("evil.example") || !ca.permitsDNS("a.host.example") {
		t.Error("name constraints")
	}
}

func mustLeaf(t *testing.T, ca *CA) *tls.Certificate {
	t.Helper()
	c, err := ca.serverCert(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return c
}
