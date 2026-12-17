package podman

import (
	"slices"
	"strings"
	"testing"
)

func TestArgvHardening(t *testing.T) {
	s := Spec{
		Name: "aditor-x-0123456789ab", Image: "img", Entrypoint: "/g", Command: []string{"run"},
		Mounts: []Mount{
			{Source: "/home/u/x", Dest: "/work"},
			{Source: "/run/user/1/aditor/i/x", Dest: "/run/aditor", ReadOnly: true},
			{Volume: true, Source: "aditor-home-x", Dest: "/home/aditor"},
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
		"--network=none", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--userns=" + UserNS,
		"type=bind,src=/run/user/1/aditor/i/x,dst=/run/aditor,ro",
		"type=volume,src=aditor-home-x,dst=/home/aditor",
		"--label io.aditor.managed=true", "--entrypoint /g img run",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv has no %q:\n%s", want, joined)
		}
	}
	if !slices.Contains(argv, "type=bind,src=/home/u/x,dst=/work") {
		t.Errorf("the workspace mount is not writable: %s", joined)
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
