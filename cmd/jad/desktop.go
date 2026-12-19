package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
)

// desktopID is the bundle ID of the Electron app on macOS (ADR-018). The
// app that installMacApp writes has io.jad.app.
const desktopID = "io.jad.desktop"

// desktopDir is the directory of the Electron app on Linux, where
// install.sh puts it.
func desktopDir(home string) string {
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(data, "jad", "desktop")
}

// isDesktopApp reports that the app at path is the Electron app.
func isDesktopApp(app string) bool {
	b, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	return err == nil && bytes.Contains(b, []byte("<string>"+desktopID+"</string>"))
}

// desktopCommand returns the command that starts the Electron app, or nil
// if it is not installed.
func desktopCommand(home string) []string {
	if runtime.GOOS == "darwin" {
		if app := macAppDir(home); isDesktopApp(app) {
			return []string{"/usr/bin/open", "-a", app}
		}
		return nil
	}
	exe := filepath.Join(desktopDir(home), "jad-desktop")
	if st, err := os.Stat(exe); err == nil && st.Mode().IsRegular() && st.Mode().Perm()&0o111 != 0 {
		return []string{exe}
	}
	return nil
}
