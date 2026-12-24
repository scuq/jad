package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/scuq/jad/internal/egress"
	"github.com/scuq/jad/internal/folder"
	"github.com/scuq/jad/internal/guestbin"
	"github.com/scuq/jad/internal/podman"
	"github.com/scuq/jad/internal/preview"
	"github.com/scuq/jad/internal/proto"
	"github.com/scuq/jad/internal/registry"
	"github.com/scuq/jad/internal/secret"
	"github.com/scuq/jad/internal/version"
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
	mux.HandleFunc("GET /v1/janitor", d.hJanitor)
	mux.HandleFunc("POST /v1/janitor/clean", d.hJanitorClean)
	mux.HandleFunc("GET /v1/repos", d.hRepos)
	mux.HandleFunc("POST /v1/repos", d.hAdd)
	mux.HandleFunc("DELETE /v1/repos/{id}", d.hRemove)
	mux.HandleFunc("POST /v1/repos/{id}/start", d.hStart)
	mux.HandleFunc("POST /v1/repos/{id}/stop", d.hStop)
	mux.HandleFunc("GET /v1/repos/{id}/sessions", d.hSessions)
	mux.HandleFunc("POST /v1/repos/{id}/sessions", d.hNewSession)
	mux.HandleFunc("DELETE /v1/repos/{id}/sessions/{session}", d.hCloseSession)
	mux.HandleFunc("POST /v1/repos/{id}/sessions/{session}/chat", d.hChat)
	mux.HandleFunc("GET /v1/repos/{id}/sessions/{session}/chat", d.hChatState)
	mux.HandleFunc("GET /v1/repos/{id}/chats", d.hChats)
	mux.HandleFunc("GET /v1/repos/{id}/egress/rules", d.hRules)
	mux.HandleFunc("POST /v1/repos/{id}/egress/rules", d.hAllow)
	mux.HandleFunc("DELETE /v1/repos/{id}/egress/rules/{rule}", d.hRevoke)
	mux.HandleFunc("POST /v1/repos/{id}/egress/rules/{rule}/extend", d.hExtend)
	mux.HandleFunc("POST /v1/repos/{id}/egress/rules/{rule}/share", d.hShareRule)
	// The rules for all repos (ADR-027).
	mux.HandleFunc("GET /v1/egress/rules", d.hAllRules)
	mux.HandleFunc("POST /v1/egress/rules", d.hAllow)
	mux.HandleFunc("DELETE /v1/egress/rules/{rule}", d.hRevoke)
	mux.HandleFunc("POST /v1/egress/rules/{rule}/extend", d.hExtend)
	mux.HandleFunc("GET /v1/repos/{id}/egress/log", d.hEgressLog)
	mux.HandleFunc("GET /v1/repos/{id}/secrets", d.hGrants)
	mux.HandleFunc("POST /v1/repos/{id}/secrets", d.hGrant)
	mux.HandleFunc("DELETE /v1/repos/{id}/secrets/{grant}", d.hRevokeGrant)
	mux.HandleFunc("POST /v1/repos/{id}/secrets/{grant}/extend", d.hExtendGrant)
	mux.HandleFunc("GET /v1/secrets", d.hSecrets)
	mux.HandleFunc("GET /v1/secrets/grants", d.hAllGrants)
	mux.HandleFunc("GET /v1/secrets/requests", d.hSecretRequests)
	mux.HandleFunc("POST /v1/secrets/requests/{req}", d.hSecretAnswer)
	mux.HandleFunc("PUT /v1/secrets/{name}", d.hSetSecret)
	mux.HandleFunc("DELETE /v1/secrets/{name}", d.hRemoveSecret)
	mux.HandleFunc("PUT /v1/repos/{id}/logins/{agent}", d.hSetLogin)
	mux.HandleFunc("DELETE /v1/repos/{id}/logins/{agent}", d.hSetLogin)
	mux.HandleFunc("GET /v1/login-kinds", d.hLoginKinds)
	mux.HandleFunc("GET /v1/logins", d.hLogins)
	mux.HandleFunc("PUT /v1/logins/{agent}", d.hDefaultLogin)
	mux.HandleFunc("DELETE /v1/logins/{agent}", d.hDefaultLogin)
	mux.HandleFunc("POST /v1/logins/{agent}/setup", d.hSetupLogin)
	mux.HandleFunc("POST /v1/logins/codex/import", d.hImportCodex)
	mux.HandleFunc("POST /v1/logins/{agent}/run", d.hLoginRun)
	mux.HandleFunc("POST /v1/logins/{agent}/code", d.hLoginCode)
	mux.HandleFunc("POST /v1/logins/{agent}/cancel", d.hLoginCancel)
	mux.HandleFunc("PUT /v1/repos/{id}/git-mode", d.hGitMode)
	mux.HandleFunc("PUT /v1/repos/{id}/skills", d.hSkills)
	mux.HandleFunc("PUT /v1/repos/{id}/chat-mode", d.hChatMode)
	mux.HandleFunc("GET /v1/repos/{id}/folders", d.hFolders)
	mux.HandleFunc("POST /v1/repos/{id}/preview", d.hPreview)
	mux.HandleFunc("POST /v1/repos/{id}/preview/doc", d.hPreviewDoc)
	mux.HandleFunc("POST /v1/repos/{id}/folders", d.hGrantFolder)
	mux.HandleFunc("DELETE /v1/repos/{id}/folders/{grant}", d.hRevokeFolder)
	mux.HandleFunc("POST /v1/repos/{id}/folders/{grant}/extend", d.hExtendFolder)
	mux.HandleFunc("POST /v1/repos/{id}/tests", d.hStartTest)
	mux.HandleFunc("POST /v1/repos/{id}/test/extend", d.hExtendTest)
	mux.HandleFunc("DELETE /v1/repos/{id}/test", d.hEndTest)
	mux.HandleFunc("GET /v1/repos/{id}/ports", d.hPorts)
	mux.HandleFunc("POST /v1/repos/{id}/ports", d.hAddForward)
	mux.HandleFunc("DELETE /v1/repos/{id}/ports/{port}", d.hRemoveForward)
	mux.HandleFunc("GET /v1/repos/{id}/files", d.hListFiles)
	mux.HandleFunc("GET /v1/repos/{id}/file", d.hReadFile)
	mux.HandleFunc("GET /v1/repos/{id}/files/all", d.hAllFiles)
	mux.HandleFunc("GET /v1/repos/{id}/search", d.hSearch)
	mux.HandleFunc("GET /v1/repos/{id}/git/status", d.hGitStatus)
	mux.HandleFunc("GET /v1/repos/{id}/git/head", d.hGitHead)
	mux.HandleFunc("PUT /v1/repos/{id}/file", d.hWriteFile)
	mux.HandleFunc("GET /v1/fs", d.hFS)
	mux.HandleFunc("GET /v1/fs/index", d.hFSIndex)
	mux.HandleFunc("GET /v1/egress/requests", d.hRequests)
	mux.HandleFunc("POST /v1/egress/requests/{req}", d.hAnswer)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A nested MaxBytesReader cannot raise the limit of an outer one,
		// so the routes with a limit of their own get no default.
		if _, pattern := mux.Handler(r); !ownLimit[pattern] {
			r.Body = http.MaxBytesReader(w, r.Body, bodyMax)
		}
		mux.ServeHTTP(w, r)
	})
}

// bodyMax is the limit of a request body, except on the ownLimit routes.
const bodyMax = 64 << 10

// chatBodyMax is the limit of a chat command: a message of 256 KiB, escaped,
// or files of 512 KiB as base64.
const chatBodyMax = 2 << 20

// ownLimit are the routes whose handler sets a limit of its own.
var ownLimit = map[string]bool{
	"POST /v1/repos/{id}/sessions/{session}/chat": true,
	"PUT /v1/repos/{id}/file":                     true,
	"POST /v1/repos/{id}/preview/doc":             true,
	"PUT /v1/secrets/{name}":                      true,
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
	case errors.Is(err, registry.ErrNotFound), errors.Is(err, ErrNoSession):
		code = http.StatusNotFound
	case errors.Is(err, registry.ErrBadPath), errors.Is(err, ErrBadKind), errors.Is(err, egress.ErrBadInput),
		errors.Is(err, secret.ErrBadInput), errors.Is(err, ErrBadLogin), errors.Is(err, registry.ErrBadGitMode), errors.Is(err, ErrBadSkills),
		errors.Is(err, registry.ErrBadChatMode),
		errors.Is(err, ErrFile), errors.Is(err, folder.ErrRefused), errors.Is(err, folder.ErrBadInput), errors.Is(err, ErrChat),
		errors.Is(err, preview.ErrBadDoc), errors.Is(err, ErrHostRepo), errors.Is(err, ErrBadTest), errors.Is(err, podman.ErrNoContainers):
		code = http.StatusBadRequest
	case errors.Is(err, egress.ErrNoRule), errors.Is(err, egress.ErrNoRequest),
		errors.Is(err, secret.ErrNoSecret), errors.Is(err, secret.ErrNoGrant),
		errors.Is(err, secret.ErrNoRequest), errors.Is(err, folder.ErrNoGrant), errors.Is(err, ErrNoForward):
		code = http.StatusNotFound
	case errors.Is(err, ErrRunning), errors.Is(err, ErrNoGuest), errors.Is(err, ErrNoImage),
		errors.Is(err, ErrNoLogin):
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
		Host bool   `json:"host"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	repo, created, err := d.AddRepoAs(in.Path, in.Host)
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
		Kind   string `json:"kind"`
		Cols   uint16 `json:"cols"`
		Rows   uint16 `json:"rows"`
		Resume string `json:"resume"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	info, err := d.StartSession(r.Context(), r.PathValue("id"), in.Kind, in.Cols, in.Rows, in.Resume)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

// sessionNum returns the session number in the path, or writes 404.
func sessionNum(w http.ResponseWriter, r *http.Request) (uint32, bool) {
	n, err := strconv.ParseUint(r.PathValue("session"), 10, 32)
	if err != nil {
		writeErr(w, ErrNoSession)
		return 0, false
	}
	return uint32(n), true
}

func (d *Daemon) hChat(w http.ResponseWriter, r *http.Request) {
	n, ok := sessionNum(w, r)
	if !ok {
		return
	}
	var in struct {
		Op      string            `json:"op"`
		Text    string            `json:"text"`
		Files   []proto.ChatFile  `json:"files"`
		Request string            `json:"request"`
		Allow   bool              `json:"allow"`
		Message string            `json:"message"`
		Answers map[string]string `json:"answers"`
		Mode    string            `json:"mode"`
		Model   string            `json:"model"`
		Effort  string            `json:"effort"`
		On      bool              `json:"on"`
		Server  string            `json:"server"`
		URL     string            `json:"url"`
		Action  string            `json:"action"`
		Content json.RawMessage   `json:"content"`
		MCP     *proto.ChatMCPAdd `json:"mcp"`
		Plugin  string            `json:"plugin"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, chatBodyMax)
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	cmd := proto.ChatCmd{
		Op: in.Op, Text: in.Text, Files: in.Files, Request: in.Request, Allow: in.Allow, Message: in.Message, Answers: in.Answers,
		Mode: in.Mode, Model: in.Model, Effort: in.Effort, On: in.On,
		Server: in.Server, URL: in.URL, Action: in.Action, Content: in.Content, MCP: in.MCP, Plugin: in.Plugin,
	}
	if err := d.Chat(r.Context(), r.PathValue("id"), n, cmd); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) hCloseSession(w http.ResponseWriter, r *http.Request) {
	n, ok := sessionNum(w, r)
	if !ok {
		return
	}
	if err := d.CloseSession(r.Context(), r.PathValue("id"), n); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) hChatState(w http.ResponseWriter, r *http.Request) {
	n, ok := sessionNum(w, r)
	if !ok {
		return
	}
	st, err := d.ChatState(r.Context(), r.PathValue("id"), n)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (d *Daemon) hChats(w http.ResponseWriter, r *http.Request) {
	list, err := d.ChatHistory(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// repo returns the ID in the path, or writes 404.
func (d *Daemon) repo(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := r.PathValue("id")
	if _, ok := d.reg.Get(id); !ok {
		writeErr(w, registry.ErrNotFound)
		return "", false
	}
	return id, true
}

// ruleOwner is the repo of the path, or egress.AllRepos for a path of the
// rules for all repos, which has no repo.
func (d *Daemon) ruleOwner(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.PathValue("id") == "" {
		return egress.AllRepos, true
	}
	return d.repo(w, r)
}

func (d *Daemon) hAllRules(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, d.egress.Rules(egress.AllRepos))
}

func (d *Daemon) hShareRule(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	rule, err := d.egress.Share(id, r.PathValue("rule"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (d *Daemon) hRules(w http.ResponseWriter, r *http.Request) {
	if id, ok := d.repo(w, r); ok {
		writeJSON(w, http.StatusOK, d.egress.Rules(id))
	}
}

func (d *Daemon) hAllow(w http.ResponseWriter, r *http.Request) {
	id, ok := d.ruleOwner(w, r)
	if !ok {
		return
	}
	var in struct {
		Target  string `json:"target"`
		For     string `json:"for"`
		Private bool   `json:"private"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	rule, err := d.egress.Allow(id, in.Target, in.For, in.Private)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (d *Daemon) hRevoke(w http.ResponseWriter, r *http.Request) {
	id, ok := d.ruleOwner(w, r)
	if !ok {
		return
	}
	if err := d.egress.Revoke(id, r.PathValue("rule")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) hExtend(w http.ResponseWriter, r *http.Request) {
	id, ok := d.ruleOwner(w, r)
	if !ok {
		return
	}
	var in struct {
		For string `json:"for"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	rule, err := d.egress.Extend(id, r.PathValue("rule"), in.For)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (d *Daemon) hEgressLog(w http.ResponseWriter, r *http.Request) {
	if id, ok := d.repo(w, r); ok {
		writeJSON(w, http.StatusOK, d.egress.Log(id))
	}
}

func (d *Daemon) hFS(w http.ResponseWriter, r *http.Request) {
	l, err := d.ListDir(r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (d *Daemon) hFSIndex(w http.ResponseWriter, r *http.Request) {
	idx, err := d.DirIndex(r.URL.Query().Get("hidden") == "1")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, idx)
}

func (d *Daemon) hRequests(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, d.egress.Requests())
}

func (d *Daemon) hAnswer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Allow bool   `json:"allow"`
		For   string `json:"for"`
		// All allows with a rule for all repos (ADR-027).
		All bool `json:"all"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	var rule *egress.Rule
	var err error
	if in.Allow && in.All {
		rule, err = d.egress.AnswerAll(r.PathValue("req"), in.For)
	} else {
		rule, err = d.egress.Answer(r.PathValue("req"), in.Allow, in.For)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"allowed": in.Allow, "rule": rule})
}

func (d *Daemon) hSecrets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, d.secrets.List())
}

func (d *Daemon) hAllGrants(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, d.secrets.Grants(""))
}

// hSetSecret reads the value from the body only: a value in the path or the
// query would go into logs and the browser history.
func (d *Daemon) hSetSecret(w http.ResponseWriter, r *http.Request) {
	// The JSON escapes of a value can take up to six bytes for each byte.
	r.Body = http.MaxBytesReader(w, r.Body, 6*secret.MaxValue+1024)
	var in struct {
		Value string `json:"value"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	v := []byte(in.Value)
	err := d.secrets.Set(r.PathValue("name"), v)
	clear(v)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) hRemoveSecret(w http.ResponseWriter, r *http.Request) {
	if err := d.secrets.Remove(r.PathValue("name")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) hGrants(w http.ResponseWriter, r *http.Request) {
	if id, ok := d.repo(w, r); ok {
		writeJSON(w, http.StatusOK, d.secrets.Grants(id))
	}
}

func (d *Daemon) hGrant(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	var in struct {
		Name string `json:"name"`
		For  string `json:"for"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	g, err := d.secrets.Grant("user", id, in.Name, in.For, "user")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

func (d *Daemon) hRevokeGrant(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	if err := d.secrets.Revoke(id, r.PathValue("grant")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) hExtendGrant(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	var in struct {
		For string `json:"for"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	g, err := d.secrets.Extend(id, r.PathValue("grant"), in.For)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (d *Daemon) hSecretRequests(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, d.secrets.Requests())
}

func (d *Daemon) hSecretAnswer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Allow bool   `json:"allow"`
		For   string `json:"for"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	g, err := d.secrets.Answer(r.PathValue("req"), in.Allow, in.For)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, g)
}

func (d *Daemon) hLoginKinds(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, LoginKinds)
}

func (d *Daemon) hLogins(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, d.DefaultLogins())
}

// hDefaultLogin sets the login of an agent for all repos with PUT and
// removes it with DELETE.
func (d *Daemon) hDefaultLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind   string `json:"kind"`
		Secret string `json:"secret"`
	}
	if r.Method == http.MethodPut {
		if err := readJSON(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		if in.Kind == "" || in.Secret == "" {
			writeErr(w, fmt.Errorf("%w: kind and secret are necessary", ErrBadLogin))
			return
		}
	}
	if err := d.SetDefaultLogin(r.PathValue("agent"), in.Kind, in.Secret); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d.DefaultLogins())
}

// hSetupLogin stores a login value and makes it the login for all repos.
// The value is in the body, never in the URL.
func (d *Daemon) hSetupLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	v := []byte(in.Value)
	defer clear(v)
	if err := d.SetupLogin(r.PathValue("agent"), in.Kind, v); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d.DefaultLogins())
}

// hLoginRun starts the login of an agent in the container of a repo.
func (d *Daemon) hLoginRun(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Repo string `json:"repo"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if _, ok := d.reg.Get(in.Repo); !ok {
		writeErr(w, registry.ErrNotFound)
		return
	}
	info, err := d.StartLoginRun(r.Context(), in.Repo, r.PathValue("agent"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, info)
}

// hLoginCode types the code of the sign-in page into a login run. The code
// is in the body, never in the URL.
func (d *Daemon) hLoginCode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	v := []byte(in.Code)
	defer clear(v)
	if err := d.SendLoginCode(r.PathValue("agent"), v); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) hLoginCancel(w http.ResponseWriter, r *http.Request) {
	if err := d.CancelLoginRun(r.Context(), r.PathValue("agent")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) hImportCodex(w http.ResponseWriter, _ *http.Request) {
	if err := d.ImportCodexLogin(); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d.DefaultLogins())
}

// hSetLogin sets the login of an agent with PUT and removes it with DELETE.
func (d *Daemon) hSetLogin(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	var in struct {
		Kind   string `json:"kind"`
		Secret string `json:"secret"`
	}
	if r.Method == http.MethodPut {
		if err := readJSON(r, &in); err != nil {
			writeErr(w, err)
			return
		}
		if in.Kind == "" || in.Secret == "" {
			writeErr(w, fmt.Errorf("%w: kind and secret are necessary", ErrBadLogin))
			return
		}
	}
	repo, err := d.SetLogin(id, r.PathValue("agent"), in.Kind, in.Secret)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, repo)
}

func (d *Daemon) hListFiles(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	list, err := d.ListFiles(r.Context(), id, r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (d *Daemon) hReadFile(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	f, err := d.ReadFile(r.Context(), id, r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

// hWriteFile answers 409 with the current hash if the file changed since
// the read of the editor.
func (d *Daemon) hWriteFile(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	// The JSON escapes of a text can take up to six bytes for each byte.
	r.Body = http.MaxBytesReader(w, r.Body, 6*proto.MaxFile+1024)
	var in struct {
		Content  string `json:"content"`
		BaseHash string `json:"base_hash"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	res, err := d.WriteFile(r.Context(), id, r.URL.Query().Get("path"), in.Content, in.BaseHash)
	if err != nil {
		writeErr(w, err)
		return
	}
	if res.Conflict {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "the file changed since it was read", "current": res.Current, "conflict": true})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) hAllFiles(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	list, err := d.AllFiles(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// hSearch takes q, and regex=1 and case=1 as options.
func (d *Daemon) hSearch(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	q := proto.FsSearch{Query: v.Get("q"), Regex: v.Get("regex") == "1", Case: v.Get("case") == "1"}
	res, err := d.Search(r.Context(), id, q)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (d *Daemon) hGitStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	st, err := d.GitStatus(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (d *Daemon) hGitHead(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	h, err := d.GitHead(r.Context(), id, r.URL.Query().Get("path"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (d *Daemon) hSkills(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	var in struct {
		On *bool `json:"on"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.On == nil {
		writeErr(w, fmt.Errorf("%w: skills needs \"on\": true or false", ErrBadSkills))
		return
	}
	repo, err := d.SetSkills(id, *in.On)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, repo)
}

func (d *Daemon) hChatMode(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	var in struct {
		Mode string `json:"mode"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	repo, err := d.SetChatMode(id, in.Mode)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, repo)
}

func (d *Daemon) hGitMode(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	var in struct {
		Mode registry.GitMode `json:"mode"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	repo, err := d.SetGitMode(id, in.Mode)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, repo)
}

func (d *Daemon) hFolders(w http.ResponseWriter, r *http.Request) {
	if id, ok := d.repo(w, r); ok {
		writeJSON(w, http.StatusOK, d.folders.Grants(id))
	}
}

func (d *Daemon) hGrantFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	var in struct {
		Path  string `json:"path"`
		Write bool   `json:"write"`
		For   string `json:"for"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	if in.For == "" {
		in.For = "1h"
	}
	ctx, cancel := opCtx(r)
	defer cancel()
	g, err := d.GrantFolder(ctx, id, in.Path, in.Write, in.For)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, g)
}

func (d *Daemon) hRevokeFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	if err := d.folders.Revoke(id, r.PathValue("grant")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Daemon) hExtendFolder(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	var in struct {
		For string `json:"for"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	g, err := d.folders.Extend(id, r.PathValue("grant"), in.For)
	if err != nil {
		writeErr(w, err)
		return
	}
	d.changed(TopicFolders + "/" + id)
	writeJSON(w, http.StatusOK, g)
}

// hPreview gives a token of the preview origin for the repo.
func (d *Daemon) hPreview(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	tok, until := d.previews.Issue(id)
	writeJSON(w, http.StatusCreated, map[string]any{"token": tok, "until": until.UTC()})
}

// hPreviewDoc keeps a Markdown text of the browser, as the plan of a chat,
// for an hour and gives the token of its preview. The text never becomes a
// file of the repo.
func (d *Daemon) hPreviewDoc(w http.ResponseWriter, r *http.Request) {
	id, ok := d.repo(w, r)
	if !ok {
		return
	}
	var in struct {
		Name     string `json:"name"`
		Markdown string `json:"markdown"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4*preview.DocMax)
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	tok, until, err := d.previews.IssueDoc(id, in.Name, in.Markdown)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": tok, "until": until.UTC()})
}

func (d *Daemon) hPorts(w http.ResponseWriter, r *http.Request) {
	st, err := d.Ports(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (d *Daemon) hAddForward(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Port     int `json:"port"`
		HostPort int `json:"host_port"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	f, err := d.AddForward(r.Context(), r.PathValue("id"), in.Port, in.HostPort)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, f)
}

func (d *Daemon) hRemoveForward(w http.ResponseWriter, r *http.Request) {
	port, err := strconv.Atoi(r.PathValue("port"))
	if err != nil {
		writeErr(w, errBadPort)
		return
	}
	if err := d.RemoveForward(r.PathValue("id"), port); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// hStartTest makes a test container of the repo (ADR-024).
func (d *Daemon) hStartTest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		For    string `json:"for"`
		Ports  []int  `json:"ports"`
		Podman bool   `json:"podman"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	ctx, cancel := opCtx(r)
	defer cancel()
	t, err := d.StartTest(ctx, r.PathValue("id"), TestOptions{Life: in.For, Ports: in.Ports, Podman: in.Podman})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (d *Daemon) hExtendTest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		For string `json:"for"`
	}
	if err := readJSON(r, &in); err != nil {
		writeErr(w, err)
		return
	}
	t, err := d.ExtendTest(r.PathValue("id"), in.For)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (d *Daemon) hEndTest(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := opCtx(r)
	defer cancel()
	if err := d.EndTest(ctx, r.PathValue("id")); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
