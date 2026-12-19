package podman

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"time"
)

// Image is one image of the store of the user.
type Image struct {
	ID         string
	Names      []string
	Labels     map[string]string
	Size       int64
	Created    time.Time
	Dangling   bool
	Containers int // the containers that use the image
}

// Volume is one named volume of the user.
type Volume struct {
	Name       string
	Labels     map[string]string
	Mountpoint string
	Created    time.Time
}

// Entry is one container of the user, of any owner and any state.
type Entry struct {
	ID     string
	Name   string
	State  string
	Image  string
	Labels map[string]string
}

// Store lists and removes the images, volumes and containers of the user,
// for the janitor (ADR-017). Its removals never use force: an image or a
// volume that a container uses stays, and the call returns an error.
type Store interface {
	ListImages(ctx context.Context) ([]Image, error)
	ListVolumes(ctx context.Context) ([]Volume, error)
	ListAll(ctx context.Context) ([]Entry, error)
	ImageRemove(ctx context.Context, id string) error
	VolumeRemoveUnused(ctx context.Context, name string) error
	ContainerRemoveStopped(ctx context.Context, name string) error
}

// ListImages implements Store.
func (c *CLI) ListImages(ctx context.Context) ([]Image, error) {
	out, err := c.run(ctx, "images", "--format", "json")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ID         string `json:"Id"`
		Names      []string
		Labels     map[string]string
		Size       int64
		Created    int64
		Dangling   bool
		Containers int
	}
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return nil, fmt.Errorf("podman images: unexpected output: %w", err)
	}
	list := make([]Image, 0, len(raw))
	for _, r := range raw {
		list = append(list, Image{
			ID: r.ID, Names: r.Names, Labels: r.Labels, Size: r.Size,
			Created: time.Unix(r.Created, 0), Dangling: r.Dangling, Containers: r.Containers,
		})
	}
	return list, nil
}

// ListVolumes implements Store.
func (c *CLI) ListVolumes(ctx context.Context) ([]Volume, error) {
	out, err := c.run(ctx, "volume", "ls", "--format", "json")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Name       string
		Labels     map[string]string
		Mountpoint string
		CreatedAt  time.Time
	}
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return nil, fmt.Errorf("podman volume ls: unexpected output: %w", err)
	}
	list := make([]Volume, 0, len(raw))
	for _, r := range raw {
		list = append(list, Volume{Name: r.Name, Labels: r.Labels, Mountpoint: r.Mountpoint, Created: r.CreatedAt})
	}
	return list, nil
}

// ListAll implements Store.
func (c *CLI) ListAll(ctx context.Context) ([]Entry, error) {
	out, err := c.run(ctx, "ps", "--all", "--format", "json")
	if err != nil {
		return nil, err
	}
	var raw []struct {
		ID     string `json:"Id"`
		Names  []string
		State  string
		Image  string
		Labels map[string]string
	}
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return nil, fmt.Errorf("podman ps: unexpected output: %w", err)
	}
	list := make([]Entry, 0, len(raw))
	for _, r := range raw {
		name := r.ID
		if len(r.Names) > 0 {
			name = r.Names[0]
		}
		list = append(list, Entry{ID: r.ID, Name: name, State: r.State, Image: r.Image, Labels: r.Labels})
	}
	return list, nil
}

// ImageRemove implements Store.
func (c *CLI) ImageRemove(ctx context.Context, id string) error {
	_, err := c.run(ctx, "image", "rm", id)
	return err
}

// VolumeRemoveUnused implements Store.
func (c *CLI) VolumeRemoveUnused(ctx context.Context, name string) error {
	_, err := c.run(ctx, "volume", "rm", name)
	return err
}

// ContainerRemoveStopped implements Store.
func (c *CLI) ContainerRemoveStopped(ctx context.Context, name string) error {
	_, err := c.run(ctx, "rm", name)
	return err
}

// ListImages implements Store.
func (None) ListImages(context.Context) ([]Image, error) { return nil, nil }

// ListVolumes implements Store.
func (None) ListVolumes(context.Context) ([]Volume, error) { return nil, nil }

// ListAll implements Store.
func (None) ListAll(context.Context) ([]Entry, error) { return nil, nil }

// ImageRemove implements Store.
func (None) ImageRemove(context.Context, string) error { return ErrNoContainers }

// VolumeRemoveUnused implements Store.
func (None) VolumeRemoveUnused(context.Context, string) error { return ErrNoContainers }

// ContainerRemoveStopped implements Store.
func (None) ContainerRemoveStopped(context.Context, string) error { return ErrNoContainers }

// ListImages implements Store.
func (f *Fake) ListImages(context.Context) ([]Image, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Image(nil), f.ImageList...), nil
}

// ListVolumes implements Store.
func (f *Fake) ListVolumes(context.Context) ([]Volume, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Volume(nil), f.VolumeList...), nil
}

// ListAll implements Store.
func (f *Fake) ListAll(context.Context) ([]Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Entry
	for _, c := range f.Containers {
		out = append(out, Entry{ID: c.Name, Name: c.Name, State: c.State, Labels: maps.Clone(c.Labels)})
	}
	return out, nil
}

// ImageRemove implements Store.
func (f *Fake) ImageRemove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, im := range f.ImageList {
		if im.ID == id {
			if im.Containers > 0 {
				return fmt.Errorf("fake: image %s is in use", id)
			}
			f.ImageList = append(f.ImageList[:i], f.ImageList[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("fake: no image %s", id)
}

// VolumeRemoveUnused implements Store.
func (f *Fake) VolumeRemoveUnused(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.Containers {
		if c.Labels[LabelRepo] == strings.TrimPrefix(name, "jad-home-") && c.Running {
			return fmt.Errorf("fake: volume %s is in use", name)
		}
	}
	for i, v := range f.VolumeList {
		if v.Name == name {
			f.VolumeList = append(f.VolumeList[:i], f.VolumeList[i+1:]...)
			f.Volumes = append(f.Volumes, name)
			return nil
		}
	}
	return fmt.Errorf("fake: no volume %s", name)
}

// ContainerRemoveStopped implements Store.
func (f *Fake) ContainerRemoveStopped(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.Containers[name]
	if !ok {
		return ErrNotFound
	}
	if c.Running {
		return fmt.Errorf("fake: container %s runs", name)
	}
	delete(f.Containers, name)
	return nil
}
