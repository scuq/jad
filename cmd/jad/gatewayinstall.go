package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/scuq/jad/internal/fsutil"
	"github.com/scuq/jad/internal/gateway"
)

// gatewayBin is the copy of jad that the system units run. It belongs to
// root, so the gateway user cannot change the program of the root helper.
const gatewayBin = "/usr/local/bin/jad"

// packageBin is the binary of the Debian package (ADR-020). dpkg installs
// it as root, so the units run it in place.
const packageBin = "/usr/bin/jad"

const gatewayUnit = `[Unit]
Description=jad gateway: the network login of jad
Documentation=https://github.com/scuq/jad
After=network-online.target jad-login.socket
Wants=network-online.target jad-login.socket

[Service]
Type=notify
User=jad-gateway
Group=jad-gateway
ExecStart=BIN gateway
ExecReload=/bin/kill -HUP $MAINPID
Restart=on-failure
RestartSec=5
RuntimeDirectory=jad
RuntimeDirectoryMode=0755
StateDirectory=jad-gateway
StateDirectoryMode=0755
NoNewPrivileges=yes
CapabilityBoundingSet=
AmbientCapabilities=
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectKernelLogs=yes
ProtectControlGroups=yes
ProtectClock=yes
ProtectHostname=yes
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native
SystemCallFilter=@system-service
UMask=0077

[Install]
WantedBy=multi-user.target
`

const loginSocketUnit = `[Unit]
Description=jad login helper socket

[Socket]
ListenStream=/run/jad-login.sock
SocketUser=root
SocketGroup=jad-gateway
SocketMode=0660

[Install]
WantedBy=sockets.target
`

// The helper runs PAM and systemctl, so it keeps root and a writable /var
// for PAM modules such as pam_faillock. It has no network.
const loginServiceUnit = `[Unit]
Description=jad login helper: PAM for the jad gateway
Requires=jad-login.socket

[Service]
ExecStart=BIN login-helper
PrivateNetwork=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectSystem=full
ProtectHome=read-only
ProtectKernelTunables=yes
ProtectKernelModules=yes
ProtectKernelLogs=yes
ProtectControlGroups=yes
ProtectClock=yes
ProtectHostname=yes
RestrictAddressFamilies=AF_UNIX AF_NETLINK
RestrictNamespaces=yes
RestrictRealtime=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native
`

// sudoUser returns the user that started the install through sudo, or "".
func sudoUser() string {
	name := os.Getenv("SUDO_USER")
	if name == "" || name == "root" {
		return ""
	}
	if u, err := user.Lookup(name); err != nil || u.Uid == "0" {
		return ""
	}
	return name
}

// cmdGatewayInstall installs the gateway as root: the system user and
// group, a copy of the binary, the configuration, the PAM service, and the
// system units.
func cmdGatewayInstall(args []string) int {
	fs := flag.NewFlagSet("gateway install", flag.ContinueOnError)
	if fs.Parse(args) != nil || fs.NArg() != 0 {
		return 2
	}
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return fail("run 'jad gateway install' as root on Linux, for example with sudo")
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		return fail("the gateway needs systemd as the init system")
	}
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return fail("%v", err)
	}
	if _, err := user.LookupGroup(gateway.Group); err != nil {
		if err := runCmd("groupadd", "--system", gateway.Group); err != nil {
			return fail("add the group %s: %v", gateway.Group, err)
		}
		fmt.Println("added the group", gateway.Group)
	}
	if _, err := user.Lookup(gateway.User); err != nil {
		if err := runCmd("useradd", "--system", "--user-group", "--home-dir", gateway.StateDir,
			"--no-create-home", "--shell", "/usr/sbin/nologin", gateway.User); err != nil {
			return fail("add the user %s: %v", gateway.User, err)
		}
		fmt.Println("added the system user", gateway.User)
	}
	bin := gatewayBin
	if exe == packageBin {
		bin = packageBin
	} else if exe != gatewayBin {
		b, err := os.ReadFile(exe)
		if err != nil {
			return fail("%v", err)
		}
		if err := fsutil.WriteAtomic(gatewayBin, b, 0o755); err != nil {
			return fail("copy jad to %s: %v", gatewayBin, err)
		}
		fmt.Println("copied", exe, "to", gatewayBin)
	}
	if err := os.MkdirAll(filepath.Dir(gateway.ConfigPath), 0o755); err != nil {
		return fail("%v", err)
	}
	if _, err := os.Stat(gateway.ConfigPath); errors.Is(err, os.ErrNotExist) {
		conf := fmt.Sprintf("{\n  \"listen\": %q\n}\n", gateway.DefaultListen)
		if err := fsutil.WriteAtomic(gateway.ConfigPath, []byte(conf), 0o644); err != nil {
			return fail("%v", err)
		}
		fmt.Println("wrote", gateway.ConfigPath)
	}
	if _, err := os.Stat("/etc/pam.d/jad"); errors.Is(err, os.ErrNotExist) {
		pamConf := "auth include system-auth\naccount include system-auth\n"
		if _, err := os.Stat("/etc/pam.d/common-auth"); err == nil {
			pamConf = "@include common-auth\n@include common-account\n"
		}
		if err := fsutil.WriteAtomic("/etc/pam.d/jad", []byte(pamConf), 0o644); err != nil {
			return fail("%v", err)
		}
		fmt.Println("wrote /etc/pam.d/jad")
	}
	units := map[string]string{
		"jad-gateway.service": strings.ReplaceAll(gatewayUnit, "BIN", bin),
		"jad-login.socket":    loginSocketUnit,
		"jad-login.service":   strings.ReplaceAll(loginServiceUnit, "BIN", bin),
	}
	for name, text := range units {
		if err := fsutil.WriteAtomic(filepath.Join("/etc/systemd/system", name), []byte(text), 0o644); err != nil {
			return fail("%v", err)
		}
	}
	// The user who runs the install through sudo gets the gateway at once:
	// that user joins the group, and the daemon of that user restarts in the
	// gateway mode, which frees the port of the gateway.
	invoker := sudoUser()
	if invoker != "" {
		if err := runCmd("usermod", "-aG", gateway.Group, invoker); err != nil {
			return fail("add %s to the group %s: %v", invoker, gateway.Group, err)
		}
		fmt.Printf("%s is in the group %s\n", invoker, gateway.Group)
	}
	if err := runCmd("systemctl", "daemon-reload"); err != nil {
		return fail("%v", err)
	}
	if invoker != "" && exec.Command("systemctl", "--user", "-M", invoker+"@.host", "is-active", "--quiet", "jad.service").Run() == nil {
		if err := runCmd("systemctl", "--user", "-M", invoker+"@.host", "restart", "jad.service"); err != nil {
			fmt.Fprintf(os.Stderr, "warn: restart the daemon of %s: %v\n", invoker, err)
		} else {
			fmt.Printf("restarted the daemon of %s in the gateway mode\n", invoker)
		}
	}
	for _, c := range [][]string{
		{"systemctl", "enable", "jad-login.socket", "jad-gateway.service"},
		{"systemctl", "restart", "jad-login.socket"},
		{"systemctl", "try-restart", "jad-login.service"},
		{"systemctl", "restart", "jad-gateway.service"},
	} {
		if err := runCmd(c[0], c[1:]...); err != nil {
			return fail("%v", err)
		}
	}
	fmt.Printf(`the gateway runs; its configuration is %s
next steps:
  add each other user to the group:  usermod -aG %s USER
  restart the daemon of each user (as that user):  systemctl --user restart jad
  CA certificate for the browsers:  %s
`, gateway.ConfigPath, gateway.Group, filepath.Join(gateway.StateDir, "ca.pem"))
	return 0
}
