package main

import (
	"bytes"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
)

// caNick is the nickname of the local CA in an NSS database.
const caNick = "jad"

// chromiumDB is the NSS database of the user that Chromium and Chrome read.
func chromiumDB(home string) string { return filepath.Join(home, ".pki", "nssdb") }

// firefoxDBs returns the Firefox profiles below home that have an NSS
// database. A profile without cert9.db has not run yet: Firefox makes the
// file at the first start.
func firefoxDBs(home string) []string {
	var out []string
	for _, root := range []string{
		filepath.Join(home, ".mozilla", "firefox"),
		filepath.Join(home, "snap", "firefox", "common", ".mozilla", "firefox"),
	} {
		m, _ := filepath.Glob(filepath.Join(root, "*", "cert9.db"))
		for _, f := range m {
			out = append(out, filepath.Dir(f))
		}
	}
	sort.Strings(out)
	return out
}

// trustCA adds the CA in certPath to the NSS database of Chromium and to
// each Firefox profile of the user, with trust for websites only. An old
// entry of the same nickname goes first, so a new CA replaces it. A
// missing certutil or a failed database gives a warning, not an error.
// It returns the number of databases that trust the CA now.
func trustCA(certPath string) int {
	certutil, err := exec.LookPath("certutil")
	if err != nil {
		fmt.Fprintln(os.Stderr, "warn: certutil is not on PATH, so the browser does not trust the local CA yet")
		fmt.Fprintln(os.Stderr, "  install it (Debian, Ubuntu: libnss3-tools; Fedora: nss-tools; Arch: nss) and run jad install again, or run:")
		fmt.Fprintf(os.Stderr, "  certutil -d sql:$HOME/.pki/nssdb -A -t C,, -n %s -i %s\n", caNick, certPath)
		return 0
	}
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "warn: %v\n", err)
		return 0
	}
	chromium := chromiumDB(home)
	if _, err := os.Stat(filepath.Join(chromium, "cert9.db")); err != nil {
		if err := os.MkdirAll(chromium, 0o700); err == nil {
			err = exec.Command(certutil, "-N", "-d", "sql:"+chromium, "--empty-password").Run()
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "warn: make the NSS database %s: %v\n", chromium, err)
		}
	}
	n := 0
	for _, db := range append([]string{chromium}, firefoxDBs(home)...) {
		if err := addCA(certutil, db, certPath); err != nil {
			fmt.Fprintf(os.Stderr, "warn: trust the local CA in %s: %v\n", db, err)
			continue
		}
		fmt.Printf("trusted the local CA in %s\n", db)
		n++
	}
	return n
}

// addCA replaces the entry caNick in the NSS database db with the CA.
func addCA(certutil, db, certPath string) error {
	if _, err := os.Stat(filepath.Join(db, "cert9.db")); err != nil {
		return err
	}
	// Each entry of the nickname goes, as certutil deletes one per call.
	for i := 0; i < 8; i++ {
		if exec.Command(certutil, "-D", "-d", "sql:"+db, "-n", caNick).Run() != nil {
			break
		}
	}
	out, err := exec.Command(certutil, "-A", "-d", "sql:"+db, "-t", "C,,", "-n", caNick, "-i", certPath).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, bytes.TrimSpace(out))
	}
	return nil
}

// caTrusted says whether the NSS database db holds the CA in certPath
// under caNick.
func caTrusted(db, certPath string) bool {
	certutil, err := exec.LookPath("certutil")
	if err != nil {
		return false
	}
	want, err := os.ReadFile(certPath)
	if err != nil {
		return false
	}
	wb, _ := pem.Decode(want)
	out, err := exec.Command(certutil, "-L", "-d", "sql:"+db, "-n", caNick, "-a").Output()
	if err != nil || wb == nil {
		return false
	}
	for rest := out; ; {
		var b *pem.Block
		b, rest = pem.Decode(rest)
		if b == nil {
			return false
		}
		if bytes.Equal(b.Bytes, wb.Bytes) {
			return true
		}
	}
}
