// Package guestbin holds the embedded aditor-guest binary. The daemon writes
// it to the state directory and mounts it read-only into each container.
package guestbin

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
)

// Binary is aditor-guest, built for the architecture of the host.
//
//go:embed bin/aditor-guest
var Binary []byte

// Hash returns the first 16 hex characters of the SHA-256 of Binary. The
// daemon uses it as the filename, so a new build never replaces the binary
// of a container that runs.
func Hash() string {
	sum := sha256.Sum256(Binary)
	return hex.EncodeToString(sum[:])[:16]
}
