package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/scuq/jad/internal/web"
)

// macAppPlist is the Info.plist of jad.app. LSUIElement keeps the app out
// of the Dock: its script starts the browser and ends.
const macAppPlist = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleExecutable</key><string>jad</string>
	<key>CFBundleIdentifier</key><string>io.jad.app</string>
	<key>CFBundleName</key><string>jad</string>
	<key>CFBundleDisplayName</key><string>jad</string>
	<key>CFBundleIconFile</key><string>jad</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>1.0</string>
	<key>LSUIElement</key><true/>
</dict>
</plist>
`

// macAppScript runs "jad open". The install refuses a path with a quote,
// a backslash, a dollar sign, or a backtick, so the path is safe in
// double quotes.
const macAppScript = "#!/bin/sh\nexec \"%s\" open\n"

// macAppDir is the app in the Applications folder of the user, where
// Spotlight and Launchpad find it.
func macAppDir(home string) string { return filepath.Join(home, "Applications", "jad.app") }

// installMacApp writes jad.app, which runs "jad open", with the icon of
// jad.
// It keeps the Electron app of install.sh, which runs "jad open" itself
// (ADR-018).
func installMacApp(home, exe string) error {
	app := macAppDir(home)
	if isDesktopApp(app) {
		fmt.Printf("kept the jad app in %s\n", app)
		return nil
	}
	contents := filepath.Join(app, "Contents")
	if err := writeFile(filepath.Join(contents, "Info.plist"), []byte(macAppPlist)); err != nil {
		return err
	}
	script := filepath.Join(contents, "MacOS", "jad")
	if err := writeFile(script, []byte(fmt.Sprintf(macAppScript, exe))); err != nil {
		return err
	}
	if err := os.Chmod(script, 0o755); err != nil {
		return err
	}
	png, err := fs.ReadFile(web.FS(), "icon-512.png")
	if err != nil {
		fmt.Fprintln(os.Stderr, "this build has no client files, so no icon: run make build")
	} else if err := writeFile(filepath.Join(contents, "Resources", "jad.icns"), icns(png)); err != nil {
		return err
	}
	// Finder caches the icon of a bundle. A new time on the bundle and a
	// registration with Launch Services make it read the icon again.
	_ = exec.Command("touch", app).Run()
	_ = exec.Command("/System/Library/Frameworks/CoreServices.framework/Frameworks/LaunchServices.framework/Support/lsregister", "-f", app).Run()
	return nil
}

// icns returns an Apple icon file with one 512x512 PNG image (type ic09).
// macOS scales it for the smaller sizes.
func icns(png []byte) []byte {
	var b bytes.Buffer
	b.WriteString("icns")
	_ = binary.Write(&b, binary.BigEndian, uint32(8+8+len(png)))
	b.WriteString("ic09")
	_ = binary.Write(&b, binary.BigEndian, uint32(8+len(png)))
	b.Write(png)
	return b.Bytes()
}
