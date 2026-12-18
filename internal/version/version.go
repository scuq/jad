// Package version holds the build version of aditor.
package version

// Version is the release of this build. The Makefile sets it with -ldflags.
var Version = "0.0.0-dev"

// Proto is the version of the protocol between the daemon and the guest.
// A container keeps its guest binary across a daemon upgrade, so the daemon
// must know which protocol a connected guest speaks. 2 added chat sessions
// (ADR-010). 3 added the chat compose options and history (ADR-011).
const Proto = 3
