package daemon

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/scuq/aditor/internal/peercred"
)

// ListenControl opens the control socket of the daemon. If a daemon answers
// on the socket, it returns an error: two daemons would start the same
// containers.
func ListenControl(path string) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
		_ = c.Close()
		return nil, fmt.Errorf("an aditor daemon listens on %s already", path)
	}
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		return nil, err
	}
	return &uidListener{Listener: ln, uid: os.Getuid()}, nil
}

// uidListener drops connections of other users. The mode of the socket
// already keeps them out. This check also holds if the mode changes.
type uidListener struct {
	net.Listener
	uid int
}

func (l *uidListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if _, uid, err := peercred.Of(c); err == nil && uid == l.uid {
			return c, nil
		}
		_ = c.Close()
	}
}

// Notify sends a state to systemd, for a unit of Type=notify. Outside such
// a unit it does nothing.
func Notify(state string) error {
	sock := os.Getenv("NOTIFY_SOCKET")
	if sock == "" {
		return nil
	}
	if sock[0] != '/' && sock[0] != '@' {
		return errors.New("NOTIFY_SOCKET is not a unix socket path")
	}
	if sock[0] == '@' {
		sock = "\x00" + sock[1:]
	}
	c, err := net.DialUnix("unixgram", nil, &net.UnixAddr{Name: sock, Net: "unixgram"})
	if err != nil {
		return err
	}
	defer c.Close()
	_, err = c.Write([]byte(state))
	return err
}
