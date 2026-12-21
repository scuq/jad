package daemon

import (
	"context"
	"fmt"
	"time"

	"github.com/scuq/jad/internal/folder"
)

// TopicFolders is the topic of the folder grants of a repo.
const TopicFolders = "folders" // + "/" + repo ID

// Folders returns the folder grant manager.
func (d *Daemon) Folders() *folder.Manager { return d.folders }

// syncFolders makes the mounts of the repo equal to its grants. Each call
// runs alone, so two changes do not mount the same folder twice.
func (d *Daemon) syncFolders(ctx context.Context, id string) (map[string]error, error) {
	d.foldMu.Lock()
	defer d.foldMu.Unlock()
	failed, err := folder.Sync(ctx, d.mounter, d.opt.Paths.Folders(id), d.folders.Grants(id))
	if err != nil {
		d.log.Error("folder mounts", "repo", id, "err", err)
	}
	for gid, ferr := range failed {
		d.log.Error("folder mount", "repo", id, "grant", gid, "err", ferr)
	}
	d.changed(TopicFolders + "/" + id)
	return failed, err
}

// folderEnded mounts again after grants of the repo ended.
func (d *Daemon) folderEnded(id string) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, _ = d.syncFolders(ctx, id)
}

// GrantFolder gives the repo a host folder for a lifetime and mounts it at
// /folders/NAME, also in a container that runs. If the mount fails, the
// grant ends at once.
func (d *Daemon) GrantFolder(ctx context.Context, id, path string, write bool, life string) (folder.Grant, error) {
	own, ok := d.reg.Get(id)
	if !ok {
		return folder.Grant{}, fmt.Errorf("repo %s: not found", id)
	} else if own.Host {
		return folder.Grant{}, fmt.Errorf("%w: it reaches the folders of the host already", ErrHostRepo)
	}
	var repos []string
	for _, r := range d.reg.List() {
		repos = append(repos, r.Path)
	}
	// Another registered repo is permitted, read-only and with an end
	// (ADR-022).
	real, shared, err := d.folders.CheckShare(path, own.Path, repos)
	if err == nil && shared != "" && write {
		err = fmt.Errorf("%w: %s is in the repo %s, and a grant of another repo is read-only", folder.ErrRefused, real, shared)
	}
	if err != nil {
		d.record("user", "folder.grant", id, map[string]any{"path": path}, err)
		return folder.Grant{}, err
	}
	var g folder.Grant
	if shared != "" {
		g, err = d.folders.GrantShared(id, real, shared, life)
	} else {
		g, err = d.folders.Grant(id, real, write, life)
	}
	if err != nil {
		return g, err
	}
	failed, err := d.syncFolders(ctx, id)
	if ferr := failed[g.ID]; ferr != nil || err != nil {
		_ = d.folders.Revoke(id, g.ID)
		if ferr == nil {
			ferr = err
		}
		return folder.Grant{}, fmt.Errorf("mount %s: %w", real, ferr)
	}
	return g, nil
}
