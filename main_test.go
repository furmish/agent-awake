package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func sandbox(t *testing.T) {
	t.Helper()
	old, prev, exe := home, root, bin
	t.Cleanup(func() { home, root, bin = old, prev, exe })
	home = filepath.Join(t.TempDir(), "Test User")
	root = filepath.Join(home, ".agent-awake")
	bin = filepath.Join(root, "agent-awake"+suffix)
	for _, k := range []string{"CODEX_HOME", "COPILOT_HOME", "DSH_HOME", "CLAUDE_CONFIG_DIR", "XDG_CONFIG_HOME"} {
		t.Setenv(k, "")
	}
}
func TestRoundtrip(t *testing.T) {
	sandbox(t)
	for n, a := range registry() {
		if a.Format == "plugin" {
			continue
		}
		src := []byte(`{"other":99999999999999999,"hooks":{"Stop":[{"command":"existing"}]}}`)
		one, e := patchJSON(n, a, src, true)
		if e != nil {
			t.Fatal(e)
		}
		two, e := patchJSON(n, a, one, true)
		if e != nil || !bytes.Equal(one, two) {
			t.Fatal(n, "not idempotent")
		}
		out, e := patchJSON(n, a, two, false)
		if e != nil || !bytes.Contains(out, []byte("existing")) || !bytes.Contains(out, []byte("99999999999999999")) || bytes.Contains(out, []byte(" hook ")) {
			t.Fatal(n, string(out))
		}
		for _, bad := range []string{"null", "{", "[]", `{"hooks":false}`} {
			if _, e := patchJSON(n, a, []byte(bad), true); e == nil {
				t.Fatal("expected rejection", bad)
			}
		}
	}
}
func TestConfig(t *testing.T) {
	sandbox(t)
	p := pathFor("deepseek", registry()["deepseek"])
	if e := atomicWrite(p, []byte("# empty\n[]\n"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := configure("install", []string{"all", "--dry-run"}); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(root); !os.IsNotExist(e) {
		t.Fatal("dry run wrote files")
	}
	if e := configure("install", []string{"all"}); e != nil {
		t.Fatal(e)
	}
	for n, a := range registry() {
		changes, e := plan(n, a, true)
		if e != nil || len(changes) != 0 {
			t.Fatal(n, "duplicate installation", e)
		}
	}
	if e := configure("uninstall", nil); e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(p)
	if bytes.Contains(b, []byte("local-agent-awake")) || !bytes.Contains(b, []byte("[]")) {
		t.Fatal(string(b))
	}
}
func TestPower(t *testing.T) {
	release, e := awake()
	if e != nil {
		t.Fatal(e)
	}
	release()
}
func TestPayload(t *testing.T) {
	for _, key := range []string{"session_id", "sessionId", "sessionID", "conversation_id", "trajectory_id"} {
		id, e := session(strings.NewReader(`{"` + key + `":"task"}`))
		if id != "task" || e != nil {
			t.Fatal(key)
		}
	}
	if _, e := session(strings.NewReader("{}")); e == nil {
		t.Fatal("missing id")
	}
}
func TestParentDeath(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestSleeper$")
	cmd.Env = append(os.Environ(), "SLEEPER_TEST=1")
	if e := cmd.Start(); e != nil {
		t.Fatal(e)
	}
	done := exited(cmd.Process.Pid)
	time.Sleep(150 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("premature exit")
	default:
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("owner exit missed")
	}
}
func TestSleeper(t *testing.T) {
	if os.Getenv("SLEEPER_TEST") == "1" {
		time.Sleep(15 * time.Second)
	}
}

func TestCustomAdapter(t *testing.T) {
	sandbox(t)
	cfg := filepath.Join(root, "adapters.json")
	if err := atomicWrite(cfg, []byte(`{"myagent":{"path":".myagent/settings.json","format":"nested","start":"Begin","stop":"Done Error"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := configure("install", []string{"myagent"}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(home, ".myagent", "settings.json")
	b, err := os.ReadFile(file)
	if err != nil || !bytes.Contains(b, []byte(" hook myagent start")) || bytes.Count(b, []byte(" hook myagent stop")) != 2 {
		t.Fatal(string(b), err)
	}
	if err := configure("uninstall", []string{"myagent"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("managed file remained")
	}
}
