package daemon

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// launchdPrefix starts the label of each launchd job of a host repo.
const launchdPrefix = "io.jad.host-"

// Launchd is the HostRunner of launchd on macOS (ADR-015). Each guest is a
// job in the gui domain of the user, from a property list in Dir. Like a
// systemd unit, the job runs on through a restart of the daemon.
type Launchd struct {
	Dir string // the property lists and the logs of the jobs
	// Run runs launchctl; exec if nil. Tests set it.
	Run func(ctx context.Context, args ...string) (string, error)
}

func (l Launchd) launchctl(ctx context.Context, args ...string) (string, error) {
	if l.Run != nil {
		return l.Run(ctx, args...)
	}
	cmd := exec.CommandContext(ctx, "launchctl", args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("launchctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errb.String()+out.String()))
	}
	return out.String(), nil
}

// launchdLabel returns the job label of a unit name of HostUnit, or "".
func launchdLabel(unit string) string {
	id := hostUnitRepo(unit)
	if id == "" {
		return ""
	}
	return launchdPrefix + id
}

func guiDomain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

// Start implements HostRunner.
func (l Launchd) Start(ctx context.Context, unit string, argv, env []string, dir string) error {
	label := launchdLabel(unit)
	if label == "" {
		return fmt.Errorf("launchd: %q is not the unit of a host repo", unit)
	}
	// A job of the same label that ended stays loaded and blocks the label.
	_, _ = l.launchctl(ctx, "bootout", guiDomain()+"/"+label)
	if err := os.MkdirAll(l.Dir, 0o700); err != nil {
		return err
	}
	plist := filepath.Join(l.Dir, label+".plist")
	body := LaunchdPlist(label, argv, env, dir, filepath.Join(l.Dir, label+".log"), false)
	if err := os.WriteFile(plist, body, 0o600); err != nil {
		return err
	}
	_, err := l.launchctl(ctx, "bootstrap", guiDomain(), plist)
	return err
}

// State implements HostRunner. A job that is not loaded does not run.
func (l Launchd) State(ctx context.Context, unit string) (bool, int, error) {
	label := launchdLabel(unit)
	if label == "" {
		return false, 0, nil
	}
	out, err := l.launchctl(ctx, "print", guiDomain()+"/"+label)
	if err != nil {
		return false, 0, nil
	}
	running, pid := parseLaunchdPrint(out)
	return running, pid, nil
}

// Stop implements HostRunner. bootout ends the process group of the job
// and unloads it.
func (l Launchd) Stop(ctx context.Context, unit string) error {
	label := launchdLabel(unit)
	if label == "" {
		return nil
	}
	if _, err := l.launchctl(ctx, "print", guiDomain()+"/"+label); err != nil {
		return nil
	}
	_, err := l.launchctl(ctx, "bootout", guiDomain()+"/"+label)
	return err
}

// List implements HostRunner.
func (l Launchd) List(ctx context.Context) ([]string, error) {
	out, err := l.launchctl(ctx, "list")
	if err != nil {
		return nil, err
	}
	return parseLaunchdList(out), nil
}

// Program implements HostRunner.
func (l Launchd) Program(ctx context.Context, unit string) (string, error) {
	label := launchdLabel(unit)
	if label == "" {
		return "", nil
	}
	out, err := l.launchctl(ctx, "print", guiDomain()+"/"+label)
	if err != nil {
		return "", nil
	}
	return parseLaunchdProgram(out), nil
}

// parseLaunchdProgram reads the program path from the output of
// "launchctl print", or "".
func parseLaunchdProgram(out string) string {
	for l := range strings.SplitSeq(out, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), " = "); ok && k == "program" {
			return v
		}
	}
	return ""
}

// parseLaunchdPrint reads the state and the process ID from the output of
// "launchctl print".
func parseLaunchdPrint(out string) (bool, int) {
	var state string
	var pid int
	for l := range strings.SplitSeq(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), " = ")
		if !ok {
			continue
		}
		switch k {
		case "state":
			if state == "" {
				state = v
			}
		case "pid":
			if pid == 0 {
				pid, _ = strconv.Atoi(v)
			}
		}
	}
	if state != "running" || pid <= 0 {
		return false, 0
	}
	return true, pid
}

// parseLaunchdList returns the units of the host repos whose jobs have a
// process, from the output of "launchctl list": PID, status and label.
func parseLaunchdList(out string) []string {
	var units []string
	for l := range strings.SplitSeq(out, "\n") {
		f := strings.Fields(l)
		if len(f) != 3 {
			continue
		}
		if pid, err := strconv.Atoi(f[0]); err != nil || pid <= 0 {
			continue
		}
		if id, ok := strings.CutPrefix(f[2], launchdPrefix); ok {
			if u := HostUnit(id); hostUnitRepo(u) != "" {
				units = append(units, u)
			}
		}
	}
	return units
}

// LaunchdPlist returns the property list of a job that runs argv in dir,
// with env, and writes its output to logPath. A job with restart starts
// again after a failure. A job without restart runs once.
func LaunchdPlist(label string, argv, env []string, dir, logPath string, restart bool) []byte {
	var b bytes.Buffer
	str := func(s string) {
		b.WriteString("<string>")
		_ = xml.EscapeText(&b, []byte(s))
		b.WriteString("</string>")
	}
	key := func(k string) { b.WriteString("<key>" + k + "</key>") }
	b.WriteString(xml.Header)
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString("<plist version=\"1.0\"><dict>\n")
	key("Label")
	str(label)
	b.WriteString("\n")
	key("ProgramArguments")
	b.WriteString("<array>")
	for _, a := range argv {
		str(a)
	}
	b.WriteString("</array>\n")
	key("EnvironmentVariables")
	b.WriteString("<dict>")
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		key(k)
		str(v)
	}
	b.WriteString("</dict>\n")
	key("WorkingDirectory")
	str(dir)
	b.WriteString("\n")
	key("StandardOutPath")
	str(logPath)
	key("StandardErrorPath")
	str(logPath)
	b.WriteString("\n")
	key("RunAtLoad")
	b.WriteString("<true/>")
	key("KeepAlive")
	if restart {
		b.WriteString("<dict><key>SuccessfulExit</key><false/></dict>")
	} else {
		b.WriteString("<false/>")
	}
	key("ProcessType")
	str("Interactive")
	b.WriteString("\n</dict></plist>\n")
	return b.Bytes()
}
