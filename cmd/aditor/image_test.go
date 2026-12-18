package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseImageMode(t *testing.T) {
	for _, s := range []string{"auto", "always", "never"} {
		if m, err := parseImageMode(s); err != nil || string(m) != s {
			t.Errorf("parseImageMode(%q) = %q, %v", s, m, err)
		}
	}
	for _, s := range []string{"", "yes", "Auto"} {
		if _, err := parseImageMode(s); err == nil {
			t.Errorf("parseImageMode(%q) accepted", s)
		}
	}
}

func TestNeedBuild(t *testing.T) {
	cases := []struct {
		mode            imageMode
		exists, current bool
		want            bool
	}{
		{imageAuto, false, false, true},
		{imageAuto, true, false, true},
		{imageAuto, true, true, false},
		{imageAlways, true, true, true},
		{imageNever, false, false, false},
	}
	for _, c := range cases {
		if got := c.mode.needBuild(c.exists, c.current); got != c.want {
			t.Errorf("%s.needBuild(%v, %v) = %v, want %v", c.mode, c.exists, c.current, got, c.want)
		}
	}
}

func TestCheckOverlay(t *testing.T) {
	good := []string{
		overlayExample,
		"ARG BASE\nFROM $BASE\nRUN true\n",
		"FROM localhost/aditor-base:latest\n",
		"ARG BASE\nFROM --platform=linux/arm64 ${BASE} AS b\nFROM b\nUSER 1000:1000\n",
		"ARG BASE\nFROM golang AS build\nRUN go build\nFROM ${BASE}\nCOPY --from=build /x /usr/local/bin/x\n",
		"ARG BASE\nFROM ${BASE}\nUSER root\nRUN apt-get install -y \\\n  jq \\\n  # a comment\n  yq\nUSER aditor\n",
	}
	for _, s := range good {
		if err := checkOverlay(s); err != nil {
			t.Errorf("refused %q: %v", s, err)
		}
	}
	bad := []string{
		"",
		"RUN true\n",
		"FROM debian\n",
		"ARG BASE\nFROM ${BASE}\nFROM debian\n",
		"ARG BASE\nFROM debian AS b\nFROM b\n",
		"ARG BASE\nFROM ${BASE}\nUSER root\n",
		"ARG BASE\nFROM ${BASE}\nUSER 0\n",
	}
	for _, s := range bad {
		if err := checkOverlay(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestOverlayHash(t *testing.T) {
	dir := t.TempDir()
	if h, err := overlayHash(dir); err != nil || h != "" {
		t.Fatalf("empty dir: %q, %v", h, err)
	}
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Containerfile", overlayExample)
	h1, err := overlayHash(dir)
	if err != nil || len(h1) != 16 {
		t.Fatalf("hash %q, %v", h1, err)
	}
	if h, _ := overlayHash(dir); h != h1 {
		t.Error("the hash is not stable")
	}
	write("tool.sh", "echo hi\n")
	h2, _ := overlayHash(dir)
	if h2 == h1 {
		t.Error("a new file in the context does not change the hash")
	}
	write("tool.sh", "echo ho\n")
	if h3, _ := overlayHash(dir); h3 == h2 {
		t.Error("a changed file does not change the hash")
	}
}
