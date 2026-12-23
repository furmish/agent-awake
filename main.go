package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const version = "0.1.0"

var home, _ = os.UserHomeDir()
var root = filepath.Join(home, ".agent-awake")
var bin = filepath.Join(root, "agent-awake"+suffix)
var valid = regexp.MustCompile("^[a-z][a-z0-9-]{0,40}$")

const help = `Agent Awake — keep the system and display on during local AI tasks
  agent-awake install [auto|all|codex,claude,gemini,cursor,copilot,opencode,deepseek] [--dry-run]
  agent-awake uninstall [auto|all|name,...] [--dry-run]
  agent-awake status | stop-all | version
  agent-awake run -- COMMAND [ARG...]
  agent-awake hook NAME start|stop     (JSON on stdin)
  agent-awake hold                     (until stdin closes)
Docs: https://github.com/furmish/agent-awake`

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "agent-awake:", err)
		if len(os.Args) > 1 && os.Args[1] == "hook" {
			return
		} // never block the agent
		var x *exec.ExitError
		if errors.As(err, &x) {
			os.Exit(x.ExitCode())
		}
		os.Exit(1)
	}
}
func dispatch(a []string) error {
	if len(a) == 0 {
		fmt.Println(help)
		return nil
	}
	switch a[0] {
	case "help", "--help", "-h":
		fmt.Println(help)
		return nil
	case "version", "--version":
		fmt.Println(version, runtime.GOOS, runtime.GOARCH)
		return nil
	case "install", "uninstall":
		return configure(a[0], a[1:])
	case "hook":
		if len(a) == 3 {
			return hook(a[1], a[2], os.Stdin)
		}
	case "_watch":
		if len(a) == 3 {
			return watch(a[1], a[2])
		}
	case "status", "stop-all":
		return status(a[0] == "stop-all")
	case "run", "hold":
		if a[0] == "run" && len(a) > 1 && a[1] == "--" {
			a = append([]string{"run"}, a[2:]...)
		}
		if a[0] == "run" && len(a) < 2 {
			return errors.New("missing command")
		}
		release, e := awake()
		if e != nil {
			return e
		}
		defer release()
		if a[0] == "hold" {
			_, e = io.Copy(io.Discard, os.Stdin)
			return e
		}
		c := exec.Command(a[1], a[2:]...)
		c.Stdin = os.Stdin
		c.Stdout = os.Stdout
		c.Stderr = os.Stderr
		return c.Run()
	}
	return errors.New(help)
}
func dir() string { return filepath.Join(root, "active") }
func session(r io.Reader, adapter ...string) (string, error) {
	var x map[string]any
	dec := json.NewDecoder(io.LimitReader(r, 32<<20))
	if e := dec.Decode(&x); e != nil {
		return "", e
	}
	if len(adapter) > 0 && adapter[0] == "codex" && x["hook_event_name"] == "SubagentStop" {
		if agent, ok := x["agent_id"].(string); ok && agent != "" {
			return agent, nil
		}
	}
	for _, k := range []string{"conversation_id", "session_id", "sessionId", "sessionID", "conversationId", "trajectory_id", "id"} {
		if s, ok := x[k].(string); ok && s != "" {
			return s, nil
		}
	}
	return "", errors.New("missing session id")
}
func hook(name, action string, r io.Reader) error {
	if !valid.MatchString(name) {
		return errors.New("invalid adapter")
	}
	id, e := session(r, name)
	if e != nil {
		return e
	}
	key := fmt.Sprintf("%s-%x", name, sha256.Sum256([]byte(id)))
	path := filepath.Join(dir(), key)
	if action == "stop" {
		return remove(path)
	}
	if action != "start" {
		return errors.New("invalid action")
	}
	if e = os.MkdirAll(dir(), 0700); e != nil {
		return e
	}
	// Each new start supersedes only the previous lease for this session.
	pid := owner()
	if prev, err := os.ReadFile(path); err == nil {
		var previous, worker int
		var timestamp int64
		side, _ := os.ReadFile(path + fmt.Sprintf(".%x", sha256.Sum256(prev)))
		fmt.Sscanf(string(side), "%d", &worker)
		if count, _ := fmt.Sscanf(string(prev), "%d:%d", &previous, &timestamp); count == 2 && previous == pid && worker > 1 && alive(worker) {
			now := time.Now()
			if os.Chtimes(path, now, now) == nil {
				return nil
			}
		}
	}
	token := fmt.Sprintf("%d:%d", pid, time.Now().UnixNano())
	if e = atomicWrite(path, []byte(token), 0600); e != nil {
		return e
	}
	self, e := os.Executable()
	if e != nil {
		return e
	}
	cmd := exec.Command(self, "_watch", key, token)
	if e = detach(cmd); e != nil {
		clear(path, token)
		return e
	}
	return cmd.Process.Release()
}
func remove(path string) error {
	e := os.Remove(path)
	if os.IsNotExist(e) {
		return nil
	}
	return e
}
func same(path, t string) bool { b, e := os.ReadFile(path); return e == nil && string(b) == t }
func clear(path, t string) {
	if same(path, t) {
		_ = os.Remove(path)
	}
}
func watch(key, token string) error {
	if filepath.Base(key) != key || !leaseName.MatchString(key) {
		return errors.New("invalid lease")
	}
	path := filepath.Join(dir(), key)
	if !same(path, token) {
		return nil
	}
	defer clear(path, token)
	side := path + fmt.Sprintf(".%x", sha256.Sum256([]byte(token)))
	if err := atomicWrite(side, []byte(fmt.Sprint(os.Getpid())), 0600); err == nil {
		defer os.Remove(side)
	}
	var pid int
	var stamp int64
	if _, e := fmt.Sscanf(token, "%d:%d", &pid, &stamp); e != nil {
		return e
	}
	done := exited(pid)
	release, e := awake()
	if e != nil {
		return e
	}
	defer release()
	ttl := 12 * time.Hour
	if d, e := time.ParseDuration(os.Getenv("AGENT_AWAKE_TIMEOUT")); e == nil && d > 0 {
		ttl = d
	}
	timer := time.NewTimer(ttl)
	defer timer.Stop()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-done:
			return nil
		case <-timer.C:
			if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) < ttl {
				timer.Reset(ttl - time.Since(info.ModTime()))
				continue
			}
			return nil
		case <-tick.C:
			if !same(path, token) {
				return nil
			}
		}
	}
}

var leaseName = regexp.MustCompile("^[a-z][a-z0-9-]{0,40}-[0-9a-f]{64}$")

func status(stop bool) error {
	files, e := os.ReadDir(dir())
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	n := 0
	for _, f := range files {
		if !leaseName.MatchString(f.Name()) {
			continue
		}
		n++
		if stop {
			if e = remove(filepath.Join(dir(), f.Name())); e != nil {
				return e
			}
		} else {
			fmt.Println(strings.TrimSuffix(f.Name()[:len(f.Name())-64], "-"), "hook lease")
		}
	}
	if stop {
		fmt.Println("Released hook leases:", n)
	} else {
		fmt.Println("Hook leases:", n, "(excludes run and hold)")
	}
	return nil
}
func atomicWrite(path string, b []byte, mode os.FileMode) error {
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".awake-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Chmod(mode)
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func skip(name string) bool {
	switch strings.ToLower(strings.TrimSuffix(filepath.Base(name), ".exe")) {
	case "sh", "bash", "zsh", "dash", "fish", "cmd", "powershell", "pwsh", "env":
		return true
	}
	return false
}
