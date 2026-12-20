package gateway

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"

	"github.com/scuq/jad/internal/auth"
)

// HelperRequest is one line from the gateway to the login helper.
type HelperRequest struct {
	User     string `json:"user"`
	Password string `json:"password"`
	Addr     string `json:"addr"`
}

// HelperReply is one line from the login helper to the gateway. Status 0
// with OK false is a fault of the helper.
type HelperReply struct {
	OK         bool   `json:"ok"`
	UID        int    `json:"uid,omitempty"`
	User       string `json:"user,omitempty"`
	Status     int    `json:"status,omitempty"`
	Text       string `json:"text,omitempty"`
	RetryAfter int    `json:"retry_after,omitempty"`
}

// helperTimeout covers the wait after a failure and a slow PAM module.
const helperTimeout = 30 * time.Second

// Login asks the login helper on the socket path to check a password.
// A refusal is an *auth.Refusal.
func Login(ctx context.Context, path, user, password, addr string) (auth.Owner, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", path)
	if err != nil {
		return auth.Owner{}, err
	}
	defer c.Close()
	deadline := time.Now().Add(helperTimeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = c.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	if err := json.NewEncoder(c).Encode(HelperRequest{User: user, Password: password, Addr: addr}); err != nil {
		return auth.Owner{}, err
	}
	line, err := bufio.NewReaderSize(c, 4096).ReadBytes('\n')
	if err != nil {
		return auth.Owner{}, err
	}
	var rep HelperReply
	if err := json.Unmarshal(line, &rep); err != nil {
		return auth.Owner{}, err
	}
	switch {
	case rep.OK && rep.UID > 0:
		return auth.Owner{UID: rep.UID, User: rep.User}, nil
	case rep.OK:
		return auth.Owner{}, errors.New("the login helper accepted root")
	case rep.Status == 0:
		return auth.Owner{}, errors.New("the login helper failed: see 'journalctl -u jad-login'")
	}
	return auth.Owner{}, &auth.Refusal{Status: rep.Status, Text: rep.Text, RetryAfter: time.Duration(rep.RetryAfter) * time.Second}
}
