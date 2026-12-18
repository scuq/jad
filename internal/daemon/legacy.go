package daemon

import (
	"context"
	"errors"
	"time"

	"github.com/scuq/jad/internal/paths"
)

// legacyLabelManaged marks a container of aditor, the name of jad before
// ADR-012.
const legacyLabelManaged = "io." + paths.LegacyName + ".managed"

// legacyHomeVolume is the home volume of a repo under aditor.
func legacyHomeVolume(id string) string { return paths.LegacyName + "-home-" + id }

// MigrateLegacy moves the containers and volumes of aditor to jad
// (ADR-012). It removes each container of aditor: a container holds no
// state of its own, and the next start makes it again under the new name.
// It copies the home volume of each repo to the new name, if the new one
// does not exist yet. It keeps the old volume, so the user removes it after
// a check. It goes on after an error and returns all errors.
func (d *Daemon) MigrateLegacy(ctx context.Context) error {
	var errs []error
	list, err := d.opt.Runtime.List(ctx, map[string]string{legacyLabelManaged: "true"})
	if err != nil {
		errs = append(errs, err)
	}
	for _, c := range list {
		err := d.opt.Runtime.Stop(ctx, c.Name, 10*time.Second)
		if err == nil {
			err = d.opt.Runtime.Remove(ctx, c.Name)
		}
		d.record("daemon", "legacy.container.remove", c.Labels["io."+paths.LegacyName+".repo"], map[string]any{"container": c.Name}, err)
		errs = append(errs, err)
	}
	for _, r := range d.reg.List() {
		old := legacyHomeVolume(r.ID)
		copied, err := d.opt.Runtime.VolumeCopy(ctx, old, HomeVolume(r.ID))
		if copied || err != nil {
			d.record("daemon", "legacy.volume.copy", r.ID, map[string]any{"from": old, "to": HomeVolume(r.ID)}, err)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
