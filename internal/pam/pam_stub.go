//go:build !(linux && cgo)

// Package pam checks the password of a user through Linux-PAM. This build
// has no cgo, so each check returns ErrUnavailable.
package pam

import "errors"

// ErrUnavailable reports a build without PAM.
var ErrUnavailable = errors.New("this build has no PAM support: use aditor open")

// ErrFault reports that PAM could not start.
var ErrFault = errors.New("PAM could not start")

// Authenticate returns ErrUnavailable.
func Authenticate(_, _, _ string, _ []byte) error { return ErrUnavailable }
