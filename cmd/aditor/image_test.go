package main

import "testing"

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
