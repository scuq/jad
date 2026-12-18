// Package podman starts and inspects the repo containers through the podman
// command. The labels on a container are the truth about which repo it
// belongs to.
package podman

import (
	"context"
	"errors"
	"time"
)

// The labels on each container of aditor.
const (
	LabelManaged = "io.aditor.managed" // always "true"
	LabelRepo    = "io.aditor.repo"    // the repo ID
	LabelPath    = "io.aditor.path"    // the repo path, for a human who reads podman ps
	LabelGuest   = "io.aditor.guest"   // the hash of the guest binary
	LabelGitMode = "io.aditor.gitmode" // the git mode at the creation of the container
	LabelSkills  = "io.aditor.skills"  // on or off: the host skills at the creation
	LabelRecipe  = "io.aditor.recipe"  // on the image: the hash of the image recipe
	LabelOverlay = "io.aditor.overlay" // on the image: the hash of the local overlay, if any
)

// ErrNotFound reports a container that does not exist.
var ErrNotFound = errors.New("no such container")

// Info is the state of one container.
type Info struct {
	Name    string
	State   string // running, exited, created, and other podman states
	Running bool
	Pid     int // the host process ID of process 1, zero when not running
	Labels  map[string]string
}

// Container is one entry of a list.
type Container struct {
	Name   string
	State  string
	Labels map[string]string
}

// Runtime is what the daemon needs from the container engine. CLI is the
// real one and Fake is the one for tests.
type Runtime interface {
	// Create starts a container from a "podman run" argv without the
	// executable name.
	Create(ctx context.Context, argv []string) error
	Inspect(ctx context.Context, name string) (Info, error)
	List(ctx context.Context, labels map[string]string) ([]Container, error)
	// Stop stops a container. A missing container is not an error.
	Stop(ctx context.Context, name string, timeout time.Duration) error
	// Remove removes a container. A missing container is not an error.
	Remove(ctx context.Context, name string) error
	ImageExists(ctx context.Context, ref string) (bool, error)
	// ImageHome returns the HOME of the image, or /home/aditor if it sets
	// none.
	ImageHome(ctx context.Context, ref string) (string, error)
	// VolumeRemove removes a named volume. A missing volume is not an
	// error.
	VolumeRemove(ctx context.Context, name string) error
}
