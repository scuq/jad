package podman

import (
	"context"
	"errors"
	"time"
)

// ErrNoContainers reports a host without containers (ADR-015).
var ErrNoContainers = errors.New("this host runs no containers: add the repo as a host repo")

// None is the Runtime of a host without containers, such as macOS. It has
// no container, no image and no volume. Each start fails.
type None struct{}

// Create implements Runtime.
func (None) Create(context.Context, []string) error { return ErrNoContainers }

// Inspect implements Runtime.
func (None) Inspect(context.Context, string) (Info, error) { return Info{}, ErrNotFound }

// List implements Runtime.
func (None) List(context.Context, map[string]string) ([]Container, error) { return nil, nil }

// Stop implements Runtime.
func (None) Stop(context.Context, string, time.Duration) error { return nil }

// Remove implements Runtime.
func (None) Remove(context.Context, string) error { return nil }

// ImageExists implements Runtime.
func (None) ImageExists(context.Context, string) (bool, error) { return false, ErrNoContainers }

// ImageHome implements Runtime.
func (None) ImageHome(context.Context, string) (string, error) { return "", ErrNoContainers }

// VolumeRemove implements Runtime.
func (None) VolumeRemove(context.Context, string) error { return nil }

// VolumeCopy implements Runtime.
func (None) VolumeCopy(context.Context, string, string) (bool, error) { return false, nil }
