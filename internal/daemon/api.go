package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/scuq/aditor/internal/guestbin"
	"github.com/scuq/aditor/internal/registry"
	"github.com/scuq/aditor/internal/version"
)

// DaemonStatus is the answer of GET /v1/status.
type DaemonStatus struct {
	Version string `json:"version"`
	Guest   string `json:"guest"`
	Proto   int    `json:"proto"`
	Repos   int    `json:"repos"`
	Running int    `json:"running"`
}

// Handler returns the control API for the command-line client. Only the
// user of the daemon can connect to its socket.
func (d *Daemon) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", d.hStatus)
	mux.HandleFunc("GET /v1/repos", d.hRepos)
	mux.HandleFunc("POST /v1/repos", d.hAdd)
	mux.HandleFunc("DELETE /v1/repos/{id}", d.hRemove)
	mux.HandleFunc("POST /v1/repos/{id}/start", d.hStart)
	mux.HandleFunc("POST /v1/repos/{id}/stop", d.hStop)
	mux.HandleFunc("GET /v1/repos/{id}/sessions", d.hSessions)
	mux.HandleFunc("POST /v1/repos/{id}/sessions", d.hNewSession)
	return http.MaxBytesHandler(mux, 64<<10)
}

// opCtx is the context of a change. It does not end when the client goes
// away, because a podman command that stops halfway leaves a container in
// an unknown state.
func opCtx(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, registry.ErrNotFound):
		code = http.StatusNotFound
	case errors.Is(err, registry.ErrBadPath), errors.Is(err, ErrBadKind):
		code = http.StatusBadRequest
	case errors.Is(err, ErrRunning), errors.Is(err, ErrNoGuest), errors.Is(err, ErrNoImage):
		code = http.StatusConflict
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.Join(registry.ErrBadPath, err)
	}
	return nil
}

func (d *Daemon) hStatus(w http.ResponseWriter, r *http.Request) {
	all, err := d.Status(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	st := DaemonStatus{Version: version.Version, Guest: guestbin.Hash(), Proto: version.Proto, Repos: len(all)}
	for _, s := range all {
		if s.State == "running" {
			st.Running++
		}
	}
	writeJSON(w, http.StatusOK, st)
}

func (d *Daemon) hRepos(w http.ResponseWriter, r *http.Request) {
	all, err := d.Status(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, all)
}

func (d *Daemon) hAdd(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Path string `json:"path"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	repo, created, err := d.AddRepo(in.Path)
	if err != nil {
		writeErr(w, err)
		return
	}
	code := http.StatusOK
	if created {
		code = http.StatusCreated
	}
	writeJSON(w, code, repo)
}

func (d *Daemon) hRemove(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := opCtx(r)
	defer cancel()
	if err := d.RemoveRepo(ctx, r.PathValue("id"), r.URL.Query().Get("volumes") == "true"); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) hStart(w http.ResponseWriter, r *http.Request) { d.change(w, r, d.Start) }
func (d *Daemon) hStop(w http.ResponseWriter, r *http.Request)  { d.change(w, r, d.Stop) }

func (d *Daemon) change(w http.ResponseWriter, r *http.Request, op func(context.Context, string) error) {
	ctx, cancel := opCtx(r)
	defer cancel()
	id := r.PathValue("id")
	if err := op(ctx, id); err != nil {
		writeErr(w, err)
		return
	}
	st, err := d.StatusOf(ctx, id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (d *Daemon) hSessions(w http.ResponseWriter, r *http.Request) {
	list, err := d.Sessions(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (d *Daemon) hNewSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind string `json:"kind"`
		Cols uint16 `json:"cols"`
		Rows uint16 `json:"rows"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	info, err := d.StartSession(r.Context(), r.PathValue("id"), in.Kind, in.Cols, in.Rows)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, info)
}
