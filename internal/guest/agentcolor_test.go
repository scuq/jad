package guest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestColorWatch(t *testing.T) {
	home := t.TempDir()
	sid := "85004bc7-01ad-463c-9b40-74d21b95495f"
	write := func(rel, s string, add bool) {
		p := filepath.Join(home, ".claude", rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		flag := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		if add {
			flag = os.O_CREATE | os.O_WRONLY | os.O_APPEND
		}
		f, err := os.OpenFile(p, flag, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}
	}
	color := func(c string) string {
		return `{"type":"agent-color","agentColor":"` + c + `","sessionId":"` + sid + `"}` + "\n"
	}
	var w colorWatch

	if got := w.update(home, 42); got != "" {
		t.Fatalf("no files: got %q", got)
	}
	write("sessions/42.json", `{"pid":42,"sessionId":"`+sid+`","cwd":"/work"}`, false)
	if got := w.update(home, 42); got != "" {
		t.Fatalf("no transcript: got %q", got)
	}
	jl := "projects/-work/" + sid + ".jsonl"
	long := `{"type":"user","text":"` + strings.Repeat("x", 200<<10) + `\"agent-color\""}` + "\n"
	write(jl, `{"type":"user"}`+"\n"+color("yellow")+long+color("green"), false)
	if got := w.update(home, 42); got != "green" {
		t.Fatalf("last color wins: got %q", got)
	}
	write(jl, color("magenta"), true)
	if got := w.update(home, 42); got != "green" {
		t.Fatalf("unknown name is ignored: got %q", got)
	}
	write(jl, `{"type":"agent-color","agentColor":"red"`, true) // no newline yet
	if got := w.update(home, 42); got != "green" {
		t.Fatalf("partial line: got %q", got)
	}
	write(jl, `}`+"\n", true)
	if got := w.update(home, 42); got != "red" {
		t.Fatalf("completed line: got %q", got)
	}
	write(jl, color("default"), true)
	if got := w.update(home, 42); got != "" {
		t.Fatalf("default clears: got %q", got)
	}

	// /clear or --resume gives the process another session id.
	other := "11111111-2222-3333-4444-555555555555"
	write("sessions/42.json", `{"pid":42,"sessionId":"`+other+`"}`, false)
	write("projects/-work/"+other+".jsonl", `{"type":"agent-color","agentColor":"cyan"}`+"\n", false)
	if got := w.update(home, 42); got != "cyan" {
		t.Fatalf("new session: got %q", got)
	}

	if w.title() != "" {
		t.Fatalf("title without a title line: %q", w.title())
	}
	write("projects/-work/"+other+".jsonl", `{"type":"ai-title","aiTitle":"Jad  installation\nand resume","sessionId":"`+other+`"}`+"\n", true)
	w.update(home, 42)
	if got := w.title(); got != "Jad installation and resume" {
		t.Fatalf("ai title: got %q", got)
	}
	write("projects/-work/"+other+".jsonl", `{"type":"custom-title","customTitle":"tabs"}`+"\n"+`{"type":"ai-title","aiTitle":"later"}`+"\n", true)
	w.update(home, 42)
	if got := w.title(); got != "tabs" {
		t.Fatalf("rename wins over the generated title: got %q", got)
	}
	write("projects/-work/"+other+".jsonl", `{"type":"custom-title","customTitle":""}`+"\n", true)
	w.update(home, 42)
	if got := w.title(); got != "later" {
		t.Fatalf("an empty rename clears it: got %q", got)
	}

	// A chat gives its session id directly.
	var wc colorWatch
	wc.follow(home, other)
	if got := wc.title(); got != "later" {
		t.Fatalf("follow: got %q", got)
	}
	if got := wc.follow(home, "../x"); got != "cyan" || wc.sid != other {
		t.Fatalf("follow takes a bad session id: %q, %q", got, wc.sid)
	}

	write("sessions/43.json", `{"pid":43,"sessionId":"../../x*"}`, false)
	var w2 colorWatch
	if got := w2.update(home, 43); got != "" {
		t.Fatalf("bad session id: got %q", got)
	}
}
