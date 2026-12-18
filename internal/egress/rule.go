// Package egress is the only network access of a repo container: an HTTP
// proxy in the daemon, with one unix socket for each container. A rule lets
// a repo reach one host and port, and it has an end. A connection without a
// rule waits for the answer of the user.
package egress

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

// ErrBadInput reports a target or a lifetime that is not valid.
var ErrBadInput = errors.New("egress: input is not valid")

// Rule lets one repo, or all repos for a default rule, reach a host.
type Rule struct {
	ID   string `json:"id"`
	Repo string `json:"repo,omitempty"` // empty for a default rule
	// Host is an exact host name or IP address, or ".example.com" for the
	// domain and each subdomain.
	Host string `json:"host"`
	Port int    `json:"port"` // 0 for any port
	// Private lets the rule reach private and link-local addresses, for a
	// host in the LAN. Loopback and the addresses of the host stay refused.
	Private   bool      `json:"private,omitempty"`
	Until     time.Time `json:"until,omitzero"` // zero for no time limit
	UntilStop bool      `json:"until_stop,omitempty"`
	Created   time.Time `json:"created"`
	Source    string    `json:"source"` // default, user, or request
	// Open is the count of open connections of one repo on the rule. Only
	// Rules fills it, and the state file never has it.
	Open int `json:"open,omitempty"`
}

// Matches reports whether the rule covers host and port. It does not look
// at the end of the rule.
func (r Rule) Matches(host string, port int) bool {
	if r.Port != 0 && r.Port != port {
		return false
	}
	if suffix, ok := strings.CutPrefix(r.Host, "."); ok {
		return host == suffix || strings.HasSuffix(host, r.Host)
	}
	return host == r.Host
}

// Active reports whether the rule is in force at now.
func (r Rule) Active(now time.Time) bool { return r.Until.IsZero() || now.Before(r.Until) }

// Lifetimes are the ends that a user can give a rule.
var Lifetimes = []string{"5m", "15m", "1h", "stop", "permanent"}

// ParseLifetime turns a lifetime into the end of a rule. "stop" ends the
// rule when the container stops. "permanent" has no end.
func ParseLifetime(s string, now time.Time) (until time.Time, untilStop bool, err error) {
	switch s {
	case "5m", "15m", "1h":
		d, _ := time.ParseDuration(s)
		return now.Add(d), false, nil
	case "stop":
		return time.Time{}, true, nil
	case "permanent":
		return time.Time{}, false, nil
	}
	return time.Time{}, false, fmt.Errorf("%w: lifetime %q (use %s)", ErrBadInput, s, strings.Join(Lifetimes, ", "))
}

// ParseTarget reads HOST, HOST:PORT, or HOST:*. The port is 443 if the
// target names none, and 0 for "*". A leading dot in HOST is a suffix,
// which only a rule can have.
func ParseTarget(s string) (host string, port int, err error) {
	s = strings.TrimSpace(s)
	host, portStr := s, "443"
	if strings.HasPrefix(s, "[") || strings.Count(s, ":") == 1 {
		if host, portStr, err = net.SplitHostPort(s); err != nil {
			return "", 0, fmt.Errorf("%w: %v", ErrBadInput, err)
		}
	}
	if portStr == "*" {
		port = 0
	} else if port, err = parsePort(portStr); err != nil {
		return "", 0, err
	}
	host, err = normalizeHost(host, true)
	return host, port, err
}

func parsePort(s string) (int, error) {
	p, err := strconv.Atoi(s)
	if err != nil || p < 1 || p > 65535 {
		return 0, fmt.Errorf("%w: port %q", ErrBadInput, s)
	}
	return p, nil
}

// normalizeHost lowercases a host name, removes a trailing dot, and checks
// the characters. An IP address gets its canonical form.
func normalizeHost(h string, allowSuffix bool) (string, error) {
	if a, err := netip.ParseAddr(strings.Trim(h, "[]")); err == nil {
		return a.Unmap().String(), nil
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	name := h
	if allowSuffix {
		name = strings.TrimPrefix(h, ".")
	}
	if name == "" || len(name) > 253 {
		return "", fmt.Errorf("%w: host %q", ErrBadInput, h)
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("%w: host %q", ErrBadInput, h)
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return "", fmt.Errorf("%w: host %q", ErrBadInput, h)
			}
		}
	}
	return h, nil
}

// Ranges that no rule opens, in addition to those that netip reports as
// loopback, private, link-local, multicast, or unspecified.
var refusedRanges = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT, often a VPN
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
}

// refused reports why the proxy must not dial a, or "" if it can. local
// holds the addresses of the host.
func refused(a netip.Addr, private bool, local []netip.Addr) string {
	a = a.Unmap()
	switch {
	case a.IsLoopback() || a.IsUnspecified():
		return "a loopback address"
	case a.IsMulticast() || a.IsInterfaceLocalMulticast() || a.IsLinkLocalMulticast():
		return "a multicast address"
	}
	for _, l := range local {
		if a == l.Unmap() {
			return "an address of this host"
		}
	}
	if private {
		return ""
	}
	if a.IsPrivate() || a.IsLinkLocalUnicast() {
		return "a private address (a rule must allow private addresses)"
	}
	for _, p := range refusedRanges {
		if p.Contains(a) {
			return "a reserved address (a rule must allow private addresses)"
		}
	}
	return ""
}
