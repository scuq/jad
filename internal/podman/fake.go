package podman

import (
	"context"
	"errors"
	"maps"
	"strings"
	"sync"
	"time"
)

// Fake is a Runtime in memory, for tests.
type Fake struct {
	mu         sync.Mutex
	Pid        int    // process ID that a new container gets
	HomeDir    string // the HOME of every image
	NoImage    bool   // ImageExists reports false
	Containers map[string]*Info
	Created    [][]string // the argv of each Create
	Volumes    []string   // the names given to VolumeRemove
	// Named are the volumes that exist, for VolumeCopy.
	Named map[string]bool
	// CopyOf is the label LabelCopyOf of a volume, by name.
	CopyOf map[string]string
	// Copies counts the copies that VolumeCopy made.
	Copies int
	// ImageList and VolumeList are the images and volumes of Store.
	ImageList  []Image
	VolumeList []Volume
}

// NewFake returns a Fake with no containers.
func NewFake() *Fake {
	return &Fake{Pid: 4242, HomeDir: "/home/jad", Containers: map[string]*Info{}, Named: map[string]bool{}, CopyOf: map[string]string{}}
}

// Create implements Runtime. It reads the name and the labels from argv.
func (f *Fake) Create(_ context.Context, argv []string) error {
	if len(argv) == 0 || argv[0] != "run" {
		return errors.New("fake: argv does not start with run")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	info := &Info{State: "running", Running: true, Pid: f.Pid, Labels: map[string]string{}}
	for i := 1; i < len(argv)-1; i++ {
		switch argv[i] {
		case "--name":
			info.Name = argv[i+1]
			i++
		case "--label":
			k, v, _ := strings.Cut(argv[i+1], "=")
			info.Labels[k] = v
			i++
		}
	}
	if _, ok := f.Containers[info.Name]; ok {
		return errors.New("fake: the name is in use")
	}
	f.Containers[info.Name] = info
	f.Created = append(f.Created, argv)
	return nil
}

// Inspect implements Runtime.
func (f *Fake) Inspect(_ context.Context, name string) (Info, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.Containers[name]
	if !ok {
		return Info{}, ErrNotFound
	}
	out := *c
	out.Labels = maps.Clone(c.Labels)
	return out, nil
}

// List implements Runtime.
func (f *Fake) List(_ context.Context, labels map[string]string) ([]Container, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Container
next:
	for _, c := range f.Containers {
		for k, v := range labels {
			if c.Labels[k] != v {
				continue next
			}
		}
		out = append(out, Container{Name: c.Name, State: c.State, Labels: maps.Clone(c.Labels)})
	}
	return out, nil
}

// Stop implements Runtime.
func (f *Fake) Stop(_ context.Context, name string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.Containers[name]; ok {
		c.Running, c.State, c.Pid = false, "exited", 0
	}
	return nil
}

// Remove implements Runtime.
func (f *Fake) Remove(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.Containers, name)
	return nil
}

// ImageExists implements Runtime.
func (f *Fake) ImageExists(context.Context, string) (bool, error) { return !f.NoImage, nil }

// ImageHome implements Runtime.
func (f *Fake) ImageHome(context.Context, string) (string, error) { return f.HomeDir, nil }

// VolumeRemove implements Runtime.
func (f *Fake) VolumeRemove(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Volumes = append(f.Volumes, name)
	return nil
}

// VolumeCopy implements Runtime.
func (f *Fake) VolumeCopy(_ context.Context, src, dst string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.Named[src] || (f.Named[dst] && f.CopyOf[dst] != src) {
		return false, nil
	}
	f.Named[dst] = true
	f.CopyOf[dst] = src
	f.Copies++
	return true, nil
}
