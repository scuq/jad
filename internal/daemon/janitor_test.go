package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/scuq/jad/internal/janitor"
	"github.com/scuq/jad/internal/podman"
)

func TestJanitor(t *testing.T) {
	e := newEnv(t, os.Getpid())
	ctx := context.Background()
	r, _, err := e.d.AddRepo(e.repo)
	if err != nil {
		t.Fatal(err)
	}
	vol := filepath.Join(t.TempDir(), "vol")
	cache := filepath.Join(vol, ".cache", "go-build", "x")
	if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(cache, make([]byte, 64), 0o644)
	e.rt.VolumeList = []podman.Volume{{Name: HomeVolume(r.ID), Mountpoint: vol}}
	orphan := e.p.RepoState("gone")
	_ = os.MkdirAll(orphan, 0o700)

	if err := e.d.Start(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	rep, err := e.d.Janitor(ctx, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Days != janitor.DefaultDays || rep.Daemon.Pid != os.Getpid() || rep.Proxy.Repos != 1 {
		t.Errorf("report: days %d daemon %+v proxy %+v", rep.Days, rep.Daemon, rep.Proxy)
	}
	if len(rep.Containers) != 1 || !rep.Containers[0].Known {
		t.Errorf("containers = %+v", rep.Containers)
	}
	kinds := map[string]janitor.Item{}
	for _, it := range rep.Items {
		kinds[it.Kind] = it
	}
	if it := kinds[janitor.KindCache]; it.Bytes != 64 || it.Skip == "" {
		t.Errorf("cache of a running repo = %+v", it)
	}
	if _, ok := kinds[janitor.KindStateOrphan]; !ok {
		t.Errorf("no orphan state: %+v", rep.Items)
	}

	srv := httptest.NewServer(e.d.Handler())
	defer srv.Close()
	post := func(body string) (int, JanitorClean) {
		resp, err := http.Post(srv.URL+"/v1/janitor/clean", "application/json", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out JanitorClean
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
	if code, _ := post(`{}`); code != http.StatusBadRequest {
		t.Errorf("clean without IDs = %d", code)
	}
	if code, _ := post(`{"ids":["nope"]}`); code != http.StatusBadRequest {
		t.Errorf("clean of an unknown ID = %d", code)
	}
	code, out := post(`{"safe":true}`)
	if code != http.StatusOK {
		t.Fatalf("clean = %d", code)
	}
	if _, err := os.Stat(cache); err != nil {
		t.Error("the cache of a running repo is gone")
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Error("the orphan state stays")
	}

	if err := e.d.Stop(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if code, out = post(`{"safe":true}`); code != http.StatusOK {
		t.Fatalf("clean = %d", code)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Errorf("the cache of a stopped repo stays: %+v", out.Results)
	}
	if out.Report.Reclaim != 0 {
		t.Errorf("reclaim after the clean = %d", out.Report.Reclaim)
	}
	b, _ := os.ReadFile(e.p.Audit())
	if !strings.Contains(string(b), "janitor.remove") {
		t.Error("no audit entry")
	}
}
