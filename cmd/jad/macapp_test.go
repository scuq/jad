package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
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

func TestInstallMacAppKeepsDesktopApp(t *testing.T) {
	home := t.TempDir()
	contents := filepath.Join(macAppDir(home), "Contents")
	plist := "<dict><key>CFBundleIdentifier</key><string>" + desktopID + "</string></dict>"
	if err := os.MkdirAll(filepath.Join(contents, "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(contents, "Info.plist"), []byte(plist), 0o644)
	_ = os.WriteFile(filepath.Join(contents, "MacOS", "jad"), []byte("electron"), 0o755)
	if err := installMacApp(home, "/usr/local/bin/jad"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(contents, "MacOS", "jad")); string(b) != "electron" {
		t.Errorf("the Electron app was replaced: %q", b)
	}
}

func TestDesktopCommandLinux(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("Linux layout")
	}
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", "")
	if got := desktopCommand(home); got != nil {
		t.Fatalf("no app: %v", got)
	}
	exe := filepath.Join(home, ".local", "share", "jad", "desktop", "jad-desktop")
	_ = os.MkdirAll(filepath.Dir(exe), 0o755)
	_ = os.WriteFile(exe, nil, 0o755)
	if got := desktopCommand(home); len(got) != 1 || got[0] != exe {
		t.Fatalf("desktopCommand = %v", got)
	}
}
