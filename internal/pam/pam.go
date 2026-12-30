//go:build linux && cgo

// Package pam checks the password of a user through Linux-PAM.
//
// The conversation runs in C: it answers one hidden prompt with the
// password and refuses each other prompt, so a PAM stack that asks for a
// second factor cannot log in through it (ADR-005).
package pam

/*
#cgo LDFLAGS: -lpam
#include <security/pam_appl.h>
#include <stdlib.h>
#include <string.h>

struct jad_conv {
	const char *password;
	int used;
};

static void jad_wipe(char *s, size_t n) {
	if (s != NULL) {
		explicit_bzero(s, n);
	}
}

static void jad_free(struct pam_response *out, int n) {
	for (int i = 0; i < n; i++) {
		if (out[i].resp != NULL) {
			explicit_bzero(out[i].resp, strlen(out[i].resp));
			free(out[i].resp);
		}
	}
	free(out);
}

static int jad_converse(int n, const struct pam_message **msg,
		struct pam_response **resp, void *appdata) {
	struct jad_conv *c = appdata;
	if (n <= 0 || n > PAM_MAX_NUM_MSG || msg == NULL || resp == NULL || c == NULL) {
		return PAM_CONV_ERR;
	}
	struct pam_response *out = calloc((size_t)n, sizeof *out);
	if (out == NULL) {
		return PAM_BUF_ERR;
	}
	for (int i = 0; i < n; i++) {
		switch (msg[i]->msg_style) {
		case PAM_PROMPT_ECHO_OFF:
			if (c->used) {
				jad_free(out, n);
				return PAM_CONV_ERR;
			}
			c->used = 1;
			out[i].resp = strdup(c->password);
			if (out[i].resp == NULL) {
				jad_free(out, n);
				return PAM_BUF_ERR;
			}
			break;
		case PAM_ERROR_MSG:
		case PAM_TEXT_INFO:
			break;
		default:
			jad_free(out, n);
			return PAM_CONV_ERR;
		}
	}
	*resp = out;
	return PAM_SUCCESS;
}

// jad_login returns PAM_SUCCESS or the PAM code of the failure. On a
// failure, *stage is 1 for pam_start, 2 for pam_authenticate, and 3 for
// pam_acct_mgmt, and *reason is the static text of the code.
static int jad_login(const char *service, const char *confdir, const char *user,
		const char *password, int *stage, const char **reason) {
	struct jad_conv c = { password, 0 };
	struct pam_conv conv = { jad_converse, &c };
	pam_handle_t *h = NULL;
	int rc = pam_start_confdir(service, user, &conv, confdir, &h);
	if (rc != PAM_SUCCESS || h == NULL) {
		*stage = 1;
		if (rc == PAM_SUCCESS) {
			rc = PAM_SYSTEM_ERR;
		}
		*reason = pam_strerror(NULL, rc);
		return rc;
	}
	pam_set_item(h, PAM_TTY, "jad");
	pam_set_item(h, PAM_RHOST, "localhost");
	rc = pam_authenticate(h, PAM_DISALLOW_NULL_AUTHTOK);
	if (rc != PAM_SUCCESS) {
		*stage = 2;
	} else {
		rc = pam_acct_mgmt(h, PAM_DISALLOW_NULL_AUTHTOK);
		if (rc != PAM_SUCCESS) {
			*stage = 3;
		}
	}
	if (rc != PAM_SUCCESS) {
		*reason = pam_strerror(h, rc);
	}
	pam_end(h, rc);
	return rc;
}
*/
import "C"

import (
	"bytes"
	"errors"
	"fmt"
	"unsafe"
)

// Available reports that this build checks passwords through PAM.
const Available = true

// ErrUnavailable reports a build without PAM.
var ErrUnavailable = errors.New("this build has no PAM support: use jad open")

// ErrFault reports that PAM could not start. It is a fault of the host,
// not a refusal, and it refuses the login.
var ErrFault = errors.New("PAM could not start")

// Failure is a login that PAM refused.
type Failure struct {
	Code    int
	Account bool   // the password was correct, and the account check refused
	Reason  string // the text of the PAM code
}

func (f *Failure) Error() string {
	if f.Account {
		return "PAM refused the account: " + f.Reason
	}
	return "PAM refused the password: " + f.Reason
}

// AccountRefused reports whether the password was correct and the account
// check refused the login.
func (f *Failure) AccountRefused() bool { return f.Account }

// Authenticate checks the password of user with the PAM service, and then
// the account. confdir is the PAM configuration directory; empty means
// /etc/pam.d. It returns nil, a *Failure, or an error that wraps ErrFault.
func Authenticate(service, confdir, user string, password []byte) error {
	if bytes.IndexByte(password, 0) >= 0 {
		return &Failure{Reason: "the password has a NUL byte"}
	}
	cService := C.CString(service)
	defer C.free(unsafe.Pointer(cService))
	cUser := C.CString(user)
	defer C.free(unsafe.Pointer(cUser))
	var cConf *C.char
	if confdir != "" {
		cConf = C.CString(confdir)
		defer C.free(unsafe.Pointer(cConf))
	}
	buf := make([]byte, len(password)+1)
	copy(buf, password)
	cPass := (*C.char)(C.CBytes(buf))
	clear(buf)
	defer func() {
		C.jad_wipe(cPass, C.size_t(len(password)))
		C.free(unsafe.Pointer(cPass))
	}()

	var stage C.int
	var reason *C.char
	rc := C.jad_login(cService, cConf, cUser, cPass, &stage, &reason)
	if rc == C.PAM_SUCCESS {
		return nil
	}
	text := C.GoString(reason)
	if stage == 1 {
		return fmt.Errorf("%w: %s", ErrFault, text)
	}
	return &Failure{Code: int(rc), Account: stage == 3, Reason: text}
}
