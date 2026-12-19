package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallMacApp(t *testing.T) {
	home := t.TempDir()
	if err := installMacApp(home, "/Users/alice/.local/bin/jad"); err != nil {
		t.Fatal(err)
	}
	contents := filepath.Join(home, "Applications", "jad.app", "Contents")
	script := filepath.Join(contents, "MacOS", "jad")
	b, err := os.ReadFile(script)
	if err != nil || !strings.Contains(string(b), `exec "/Users/alice/.local/bin/jad" open`) {
		t.Fatalf("script = %q, %v", b, err)
	}
	if st, _ := os.Stat(script); st.Mode().Perm()&0o111 == 0 {
		t.Error("the script is not executable")
	}
	plist, _ := os.ReadFile(filepath.Join(contents, "Info.plist"))
	for _, want := range []string{"<string>jad</string>", "CFBundleIconFile", "LSUIElement"} {
		if !bytes.Contains(plist, []byte(want)) {
			t.Errorf("Info.plist has no %s", want)
		}
	}
}

func TestICNS(t *testing.T) {
	png := []byte("\x89PNG fake")
	b := icns(png)
	if string(b[:4]) != "icns" || int(binary.BigEndian.Uint32(b[4:8])) != len(b) {
		t.Fatalf("header = %q %d, len %d", b[:4], binary.BigEndian.Uint32(b[4:8]), len(b))
	}
	if string(b[8:12]) != "ic09" || int(binary.BigEndian.Uint32(b[12:16])) != 8+len(png) || !bytes.Equal(b[16:], png) {
		t.Fatalf("entry = %q", b[8:])
	}
}
