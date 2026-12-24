package podman

import (
	"slices"
	"strings"
	"testing"
)

func TestArgvHardening(t *testing.T) {
	s := Spec{
		Name: "jad-x-0123456789ab", Image: "img", Entrypoint: "/g", Command: []string{"run"},
		Mounts: []Mount{
			{Source: "/home/u/x", Dest: "/work"},
			{Source: "/run/user/1/jad/i/x", Dest: "/run/jad", ReadOnly: true},
			{Volume: true, Source: "jad-home-x", Dest: "/home/jad"},
		},
		Labels: map[string]string{LabelManaged: "true", LabelRepo: "x"},
		Env:    []string{"A=1"},
	}
	argv, err := s.Argv()
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(argv, " ")
	for _, want := range []string{
		"--network=none", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--security-opt=label=disable", "--userns=" + UserNS,
		"type=bind,src=/run/user/1/jad/i/x,dst=/run/jad,ro",
		"type=volume,src=jad-home-x,dst=/home/jad",
		"--label io.jad.managed=true", "--entrypoint /g img run",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv has no %q:\n%s", want, joined)
		}
	}
	if !slices.Contains(argv, "type=bind,src=/home/u/x,dst=/work") {
		t.Errorf("the workspace mount is not writable: %s", joined)
	}
}

func TestArgvNested(t *testing.T) {
	s := Spec{Name: "n", Image: "img"}
	plain, _ := s.Argv()
	if j := strings.Join(plain, " "); strings.Contains(j, "--cap-add") || strings.Contains(j, "/dev/fuse") {
		t.Fatalf("a container without Nested has extra rights: %s", j)
	}
	s.Nested = true
	argv, err := s.Argv()
	if err != nil {
		t.Fatal(err)
	}
	j := strings.Join(argv, " ")
	for _, want := range []string{
		"--cap-drop=ALL", "--security-opt=no-new-privileges", "--userns=" + UserNS, "--network=none",
		"--cap-add=CHOWN,DAC_OVERRIDE,FOWNER,FSETID,KILL,SETFCAP,SETGID,SETPCAP,SETUID,SYS_CHROOT", "--device=/dev/fuse",
	} {
		if !strings.Contains(j, want) {
			t.Errorf("argv has no %q:\n%s", want, j)
		}
	}
	for _, bad := range []string{"SYS_ADMIN", "NET_ADMIN", "--privileged", "NET_RAW"} {
		if strings.Contains(j, bad) {
			t.Errorf("argv has %q:\n%s", bad, j)
		}
	}
}

func TestArgvRefusesBadValues(t *testing.T) {
	for _, s := range []Spec{
		{Name: "n", Image: "i", Mounts: []Mount{{Source: "/a,b", Dest: "/x"}}},
		{Name: "n", Image: "i", Mounts: []Mount{{Source: "/a", Dest: ""}}},
		{Name: "n", Image: "i", Env: []string{"NOVALUE"}},
		{Name: "n", Image: "i", Labels: map[string]string{"k": "a\nb"}},
		{Image: "i"},
	} {
		if _, err := s.Argv(); err == nil {
			t.Errorf("Argv accepted %+v", s)
		}
	}
}
