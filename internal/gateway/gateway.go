// Package gateway connects the daemons of the users to the network gateway
// of jad (ADR-019).
//
// The gateway runs as the system user jad-gateway and listens on the
// network. It sends no password to PAM itself: the login helper, which runs
// as root with no network, does that. Each daemon of a user in the group
// jad-users connects to the link socket of the gateway, and the gateway
// sends the requests of that user over this link.
package gateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"os/user"
	"slices"
	"strconv"
)

const (
	// ConfigPath is the configuration of the gateway. If it exists, each
	// daemon on the host uses the gateway mode.
	ConfigPath = "/etc/jad/gateway.json"
	// LinkSocket is the socket of the links of the daemons.
	LinkSocket = "/run/jad/link.sock"
	// LoginSocket is the socket of the login helper.
	LoginSocket = "/run/jad-login.sock"
	// StateDir holds the CA of the gateway.
	StateDir = "/var/lib/jad-gateway"
	// User is the system user of the gateway.
	User = "jad-gateway"
	// Group has the users that can use the gateway.
	Group = "jad-users"
	// DefaultListen is the listen address of the workbench.
	DefaultListen = "0.0.0.0:7433"
)

// Config is the content of ConfigPath.
type Config struct {
	// Listen is the address and the port of the workbench. The previews
	// use the next port.
	Listen string `json:"listen"`
	// Cert and Key are the PEM files of a certificate of the
	// administrator. Without them, the gateway signs its own certificate
	// with the CA in StateDir.
	Cert string `json:"cert,omitempty"`
	Key  string `json:"key,omitempty"`
	// Hosts are more hostnames and addresses of the gateway, for the
	// certificate and the check of the Host header.
	Hosts []string `json:"hosts,omitempty"`
}

// Enabled reports whether the host uses the gateway mode.
func Enabled() bool {
	_, err := os.Stat(ConfigPath)
	return err == nil
}

// Load reads the configuration at path.
func Load(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return c, fmt.Errorf("%s does not exist: run 'jad gateway install' as root", path)
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("%s: %v", path, err)
	}
	if c.Listen == "" {
		c.Listen = DefaultListen
	}
	ap, err := netip.ParseAddrPort(c.Listen)
	if err != nil || ap.Port() == 0 || ap.Port() == 65535 {
		return c, fmt.Errorf("%s: listen must be an address and a port, for example %s", path, DefaultListen)
	}
	if (c.Cert == "") != (c.Key == "") {
		return c, fmt.Errorf("%s: give both cert and key, or neither", path)
	}
	return c, nil
}

// Port returns the port of the workbench.
func (c Config) Port() int {
	return int(netip.MustParseAddrPort(c.Listen).Port())
}

// Member returns the name of the user uid if that user is in Group. It
// refuses root.
func Member(uid int) (string, error) {
	if uid == 0 {
		return "", errors.New("root cannot use the gateway")
	}
	u, err := user.LookupId(strconv.Itoa(uid))
	if err != nil {
		return "", err
	}
	g, err := user.LookupGroup(Group)
	if err != nil {
		return "", err
	}
	if u.Gid == g.Gid {
		return u.Username, nil
	}
	ids, err := u.GroupIds()
	if err != nil {
		return "", err
	}
	if !slices.Contains(ids, g.Gid) {
		return "", fmt.Errorf("the user %s is not in the group %s", u.Username, Group)
	}
	return u.Username, nil
}

// UID returns the user ID of the user name.
func UID(name string) (int, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(u.Uid)
}
