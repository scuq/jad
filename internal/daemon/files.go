package daemon

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/scuq/aditor/internal/guestclient"
	"github.com/scuq/aditor/internal/preview"
	"github.com/scuq/aditor/internal/proto"
)

// ErrFile reports a file call that the guest refused, for example a path
// out of the work directory, or a file that is too large.
var ErrFile = errors.New("file")

// maxChanges bounds the paths that FileChanges holds for one repo.
const maxChanges = 2000

// FileChanges is the state of the topic files/ID. Each changed path has the
// generation of its last change. A file of the editor changed after the
// generation of its read if Paths has a larger generation for it, or if
// Reset is larger.
type FileChanges struct {
	Gen   uint64            `json:"gen"`
	Reset uint64            `json:"reset"` // at this generation, each file can have changed
	Paths map[string]uint64 `json:"paths"`
}

func (d *Daemon) fileChanged(repo string, c proto.FsChange) {
	d.fmu.Lock()
	if d.files == nil {
		d.files = map[string]*FileChanges{}
	}
	fc := d.files[repo]
	if fc == nil {
		fc = &FileChanges{Paths: map[string]uint64{}}
		d.files[repo] = fc
	}
	fc.Gen++
	if c.All || len(fc.Paths)+len(c.Paths) > maxChanges {
		fc.Reset = fc.Gen
		clear(fc.Paths)
	} else {
		for _, p := range c.Paths {
			fc.Paths[p] = fc.Gen
		}
	}
	d.fmu.Unlock()
	d.changed(TopicFiles + "/" + repo)
}

func (d *Daemon) fileChanges(repo string) FileChanges {
	d.fmu.Lock()
	defer d.fmu.Unlock()
	fc := d.files[repo]
	if fc == nil {
		return FileChanges{Paths: map[string]uint64{}}
	}
	return FileChanges{Gen: fc.Gen, Reset: fc.Reset, Paths: maps.Clone(fc.Paths)}
}

func (d *Daemon) dropFiles(repo string) {
	d.fmu.Lock()
	delete(d.files, repo)
	d.fmu.Unlock()
}

// fileCall does a file call in the guest of the repo. A refusal of the
// guest becomes ErrFile.
func (d *Daemon) fileCall(ctx context.Context, id, method string, params, out any) error {
	c, err := d.guest(id)
	if err != nil {
		return err
	}
	err = c.Call(ctx, method, params, out)
	if re, ok := errors.AsType[*guestclient.RemoteError](err); ok {
		return fmt.Errorf("%w: %s", ErrFile, re.Msg)
	}
	return err
}

// ListFiles lists one directory of the repo.
func (d *Daemon) ListFiles(ctx context.Context, id, path string) (proto.FsList, error) {
	var out proto.FsList
	err := d.fileCall(ctx, id, proto.MFsList, proto.FsPath{Path: path}, &out)
	return out, err
}

// ReadFile reads a text file of the repo.
func (d *Daemon) ReadFile(ctx context.Context, id, path string) (proto.FsFile, error) {
	var out proto.FsFile
	err := d.fileCall(ctx, id, proto.MFsRead, proto.FsPath{Path: path}, &out)
	return out, err
}

// WriteFile writes a text file of the repo, if its hash is still base.
func (d *Daemon) WriteFile(ctx context.Context, id, path, content, base string) (proto.FsWritten, error) {
	var out proto.FsWritten
	err := d.fileCall(ctx, id, proto.MFsWrite, proto.FsWrite{Path: path, Content: content, BaseHash: base}, &out)
	d.record("user", "file.write", id, map[string]any{"path": path, "size": len(content), "conflict": out.Conflict}, err)
	return out, err
}

// AllFiles lists the files of the repo for quick open.
func (d *Daemon) AllFiles(ctx context.Context, id string) (proto.FsFiles, error) {
	var out proto.FsFiles
	err := d.fileCall(ctx, id, proto.MFsFiles, nil, &out)
	return out, err
}

// Search searches the text of the files of the repo.
func (d *Daemon) Search(ctx context.Context, id string, q proto.FsSearch) (proto.FsMatches, error) {
	var out proto.FsMatches
	err := d.fileCall(ctx, id, proto.MFsSearch, q, &out)
	return out, err
}

// GitStatus returns the git status of the work tree of the repo.
func (d *Daemon) GitStatus(ctx context.Context, id string) (proto.GitStatus, error) {
	var out proto.GitStatus
	err := d.fileCall(ctx, id, proto.MGitStatus, nil, &out)
	return out, err
}

// GitHead returns the text of a file of the repo in HEAD.
func (d *Daemon) GitHead(ctx context.Context, id, path string) (proto.GitHead, error) {
	var out proto.GitHead
	err := d.fileCall(ctx, id, proto.MGitHead, proto.FsPath{Path: path}, &out)
	return out, err
}

// ReadBytes reads a file of the repo of any content, up to proto.MaxFile
// bytes.
func (d *Daemon) ReadBytes(ctx context.Context, id, path string) (proto.FsBytes, error) {
	var out proto.FsBytes
	err := d.fileCall(ctx, id, proto.MFsBytes, proto.FsPath{Path: path}, &out)
	return out, err
}

// Previews returns the tokens of the preview origin.
func (d *Daemon) Previews() *preview.Tokens { return d.previews }
