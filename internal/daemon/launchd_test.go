package daemon

import (
	"context"
	"encoding/xml"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const testID = "0123456789ab"

func TestLaunchdLabel(t *testing.T) {
	if got := launchdLabel(HostUnit(testID)); got != "io.jad.host-"+testID {
		t.Fatalf("launchdLabel = %q", got)
	}
	if got := launchdLabel("other.service"); got != "" {
		t.Fatalf("launchdLabel of a foreign unit = %q, want empty", got)
	}
}

func TestParseLaunchdPrint(t *testing.T) {
	out := "gui/501/io.jad.host-x = {\n\tactive count = 1\n\tstate = running\n\tpid = 4242\n\tendpoints = {\n\t\tstate = active\n\t}\n}\n"
	if run, pid := parseLaunchdPrint(out); !run || pid != 4242 {
		t.Fatalf("running job: got %v %d", run, pid)
	}
	out = "gui/501/io.jad.host-x = {\n\tstate = not running\n\tlast exit code = 0\n}\n"
	if run, pid := parseLaunchdPrint(out); run || pid != 0 {
		t.Fatalf("ended job: got %v %d", run, pid)
	}
}

func TestParseLaunchdList(t *testing.T) {
	out := "PID\tStatus\tLabel\n" +
		"812\t0\tio.jad.host-" + testID + "\n" +
		"-\t0\tio.jad.host-ba9876543210\n" +
		"77\t0\tio.jad.daemon\n" +
		"90\t0\tio.jad.host-short\n"
	got := parseLaunchdList(out)
	if !slices.Equal(got, []string{HostUnit(testID)}) {
		t.Fatalf("parseLaunchdList = %v", got)
	}
}

func TestLaunchdPlistEscapes(t *testing.T) {
	b := LaunchdPlist("io.jad.host-x", []string{"/a b/guest", "run-host", "<&>"},
		[]string{"JAD_REPO=x", "TERM=xterm"}, "/r", "/l.log", false)
	var v struct{}
	if err := xml.Unmarshal(b, &v); err != nil {
		t.Fatalf("not XML: %v\n%s", err, b)
	}
	for _, want := range []string{"<string>&lt;&amp;&gt;</string>", "<key>JAD_REPO</key><string>x</string>",
		"<key>WorkingDirectory</key><string>/r</string>", "<key>KeepAlive</key><false/>"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("plist has no %s", want)
		}
	}
}

func TestLaunchdStartStop(t *testing.T) {
	dir := t.TempDir()
	var calls []string
	loaded := false
	l := Launchd{Dir: dir, Run: func(_ context.Context, args ...string) (string, error) {
		calls = append(calls, args[0])
		switch args[0] {
		case "bootstrap":
			loaded = true
		case "bootout":
			if !loaded {
				return "", errors.New("no such service")
			}
			loaded = false
		case "print":
			if !loaded {
				return "", errors.New("no such service")
			}
			return "state = running\npid = 5\n", nil
		}
		return "", nil
	}}
	ctx := context.Background()
	if err := l.Start(ctx, HostUnit(testID), []string{"/g"}, nil, "/r"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "io.jad.host-"+testID+".plist")); err != nil {
		t.Fatal(err)
	}
	if run, pid, err := l.State(ctx, HostUnit(testID)); err != nil || !run || pid != 5 {
		t.Fatalf("State = %v %d %v", run, pid, err)
	}
	if err := l.Stop(ctx, HostUnit(testID)); err != nil {
		t.Fatal(err)
	}
	if err := l.Stop(ctx, HostUnit(testID)); err != nil {
		t.Fatalf("a second stop: %v", err)
	}
	if run, _, err := l.State(ctx, HostUnit(testID)); err != nil || run {
		t.Fatalf("State after stop = %v %v", run, err)
	}
	if want := []string{"bootout", "bootstrap", "print", "print", "bootout", "print", "print"}; !slices.Equal(calls, want) {
		t.Fatalf("calls = %v, want %v", calls, want)
	}
}

func TestLaunchdPlistRestart(t *testing.T) {
	b := LaunchdPlist("io.jad.daemon", []string{"/jad", "daemon"}, nil, "/", "/d.log", true)
	if !strings.Contains(string(b), "<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>") {
		t.Fatalf("no restart after a failure:\n%s", b)
	}
}
