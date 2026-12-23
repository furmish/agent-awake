package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

//go:embed assets/*.js
var templates embed.FS

type adapter struct{ Path, Start, Stop, Format string }

func registry() map[string]adapter {
	r := map[string]adapter{
		"codex":    {".codex/hooks.json", "UserPromptSubmit PreModelRequest", "Stop Interrupt SessionEnd SubagentStop", "nested"},
		"claude":   {".claude/settings.json", "UserPromptSubmit", "Stop StopFailure Interrupt SessionEnd", "nested"},
		"gemini":   {".gemini/settings.json", "BeforeAgent", "AfterAgent SessionEnd", "nested"},
		"cursor":   {".cursor/hooks.json", "beforeSubmitPrompt", "stop sessionEnd", "flat"},
		"copilot":  {".copilot/hooks/agent-awake.json", "userPromptSubmitted", "agentStop sessionEnd", "copilot"},
		"deepseek": {".dsh/profiles/desktop/cordis.patch.yml", "", "", "plugin"},
		"opencode": {".config/opencode/plugins/agent-awake.js", "", "", "plugin"},
	}
	return r
}
func pathFor(n string, a adapter) string {
	env := map[string]string{"codex": "CODEX_HOME", "claude": "CLAUDE_CONFIG_DIR", "copilot": "COPILOT_HOME", "deepseek": "DSH_HOME", "opencode": "XDG_CONFIG_HOME"}
	if v := os.Getenv(env[n]); filepath.IsAbs(v) {
		return filepath.Join(v, strings.SplitN(a.Path, "/", 2)[1])
	}
	return filepath.Join(home, a.Path)
}
func detect(n, path string) bool {
	d := filepath.Dir(path)
	switch n {
	case "copilot", "opencode":
		d = filepath.Dir(d)
	}
	info, e := os.Stat(d)
	return e == nil && info.IsDir()
}

type obj = map[string]any

func quote(s string) string {
	if runtime.GOOS == "windows" {
		return `"` + filepath.ToSlash(s) + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
func entry(n, action, format string) obj {
	cmd := quote(bin) + " hook " + n + " " + action
	switch format {
	case "copilot":
		return obj{"type": "command", "bash": cmd, "powershell": "& " + cmd}
	case "flat":
		return obj{"command": cmd}
	default:
		return obj{"hooks": []any{obj{"type": "command", "command": cmd}}}
	}
}
func marshal(v any) string { b, _ := json.Marshal(v); return string(b) }
func patchJSON(n string, a adapter, b []byte, add bool) ([]byte, error) {
	v := obj{}
	if len(b) > 0 {
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		if !json.Valid(b) || dec.Decode(&v) != nil || v == nil {
			return nil, errors.New("expected a JSON object; comments or invalid JSON left untouched")
		}
	}
	if add && n == "codex" && bytes.Contains(b, []byte("AgentAwake/codex-awake.py")) {
		return nil, errors.New("legacy Codex hook detected; review it before migrating")
	}
	h := obj{}
	if raw, ok := v["hooks"]; ok {
		var good bool
		h, good = raw.(obj)
		if !good {
			return nil, errors.New("hooks is not an object")
		}
	}
	if add && (a.Format == "flat" || a.Format == "copilot") {
		if _, ok := v["version"]; !ok {
			v["version"] = 1
		}
	}
	for action, names := range map[string]string{"start": a.Start, "stop": a.Stop} {
		for _, event := range strings.Fields(names) {
			var rows []any
			if x, ok := h[event]; ok {
				var good bool
				rows, good = x.([]any)
				if !good {
					return nil, fmt.Errorf("non-array hooks.%s", event)
				}
			}
			own := entry(n, action, a.Format)
			keep := []any{}
			found := false
			for _, row := range rows {
				if marshal(row) == marshal(own) {
					found = true
				} else {
					keep = append(keep, row)
				}
			}
			if add && !found {
				h[event] = append(rows, own)
			}
			if !add && found {
				if len(keep) == 0 {
					delete(h, event)
				} else {
					h[event] = keep
				}
			}
		}
	}
	if len(h) > 0 {
		v["hooks"] = h
	} else {
		delete(v, "hooks")
	}
	if !add && len(v) == 1 && marshal(v["version"]) == "1" && (a.Format == "flat" || a.Format == "copilot") {
		return nil, nil
	}
	if len(v) == 0 {
		return nil, nil
	}
	out, e := json.MarshalIndent(v, "", "  ")
	return append(out, '\n'), e
}
func plugin(n string) []byte {
	shared, _ := templates.ReadFile("assets/guard.js")
	specific, _ := templates.ReadFile("assets/" + n + ".js")
	return append(bytes.Replace(shared, []byte("__BIN__"), []byte(marshal(bin)), 1), specific...)
}

type change struct {
	path          string
	before, after []byte
	mode          os.FileMode
}

func plan(n string, a adapter, add bool) ([]change, error) {
	path := pathFor(n, a)
	var list []change
	stage := func(path string, fn func([]byte) ([]byte, error)) error {
		info, err := os.Lstat(path)
		mode := os.FileMode(0600)
		if err == nil {
			if !info.Mode().IsRegular() {
				return errors.New("refusing symlink or special file")
			}
			mode = info.Mode().Perm()
		} else if !os.IsNotExist(err) {
			return err
		}
		b, e := os.ReadFile(path)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if !add && e != nil {
			return nil
		}
		out, e := fn(b)
		if e != nil {
			return e
		}
		if !bytes.Equal(b, out) {
			list = append(list, change{path, b, out, mode})
		}
		return nil
	}
	if a.Format != "plugin" {
		e := stage(path, func(b []byte) ([]byte, error) {
			if !add && !bytes.Contains(b, []byte(" hook "+n+" ")) {
				return b, nil
			}
			out, e := patchJSON(n, a, b, add)
			if e == nil && len(out) > 0 && len(b) > 0 {
				var compact bytes.Buffer
				_ = json.Compact(&compact, b)
				var c bytes.Buffer
				_ = json.Compact(&c, out)
				if bytes.Equal(compact.Bytes(), c.Bytes()) {
					return b, nil
				}
			}
			return out, e
		})
		return list, e
	}
	target := path
	if n == "deepseek" {
		target = filepath.Join(root, "deepseek.mjs")
	}
	e := stage(target, func(b []byte) ([]byte, error) {
		if len(b) > 0 && !bytes.HasPrefix(b, []byte("// Managed by Agent Awake (furmish/agent-awake)")) {
			if !add {
				return b, nil
			}
			return nil, errors.New("plugin path already in use")
		}
		if add {
			return plugin(n), nil
		}
		return nil, nil
	})
	if e != nil {
		return nil, e
	}
	if n == "deepseek" {
		e = stage(path, func(b []byte) ([]byte, error) {
			if b == nil {
				return nil, errors.New("open DeepSeek Harness once to initialize its desktop profile")
			}
			block := "# agent-awake begin\n- insert:\n    - id: local-agent-awake\n      name: " + marshal(filepath.ToSlash(target)) + "\n# agent-awake end\n"
			s := string(b)
			if strings.Contains(s, block) {
				if add {
					return b, nil
				}
				s = strings.Replace(s, block, "", 1)
				if strings.TrimSpace(s) == "" || !strings.Contains("\n"+s, "\n- ") {
					s = strings.TrimRight(s, "\n") + "\n[]\n"
				}
				return []byte(s), nil
			}
			if !add {
				if strings.Contains(s, "agent-awake begin") || strings.Contains(s, filepath.ToSlash(target)) {
					return nil, errors.New("edited DeepSeek block; check profile before removing plugin")
				}
				return b, nil
			}
			if strings.Contains(s, "local-agent-awake") {
				return nil, errors.New("existing DeepSeek integration; review manually")
			}
			for _, line := range strings.Split(s, "\n") {
				t := strings.TrimSpace(line)
				if t == "" || strings.HasPrefix(t, "#") {
					continue
				}
				if t == "[]" {
					s = strings.Replace(s, line, "", 1)
				} else if !strings.HasPrefix(t, "- ") {
					return nil, errors.New("expected YAML list")
				}
				break
			}
			return []byte(strings.TrimRight(s, "\n") + "\n" + block), nil
		})
	}
	return list, e
}
func configure(action string, args []string) error {
	add := action == "install"
	dry := false
	choice := "auto"
	for _, arg := range args {
		if arg == "--dry-run" {
			dry = true
		} else {
			choice = arg
		}
	}
	if !add && choice == "auto" {
		choice = "all"
	}
	reg := registry()
	if b, e := os.ReadFile(filepath.Join(root, "adapters.json")); e == nil {
		var extra map[string]adapter
		if e = json.Unmarshal(b, &extra); e != nil {
			return e
		}
		for n, a := range extra {
			_, exists := reg[n]
			if exists || !valid.MatchString(n) || !filepath.IsLocal(a.Path) || !strings.HasSuffix(a.Path, ".json") || a.Start == "" || a.Stop == "" || (a.Format != "nested" && a.Format != "flat") {
				return fmt.Errorf("invalid adapter %s", n)
			}
			reg[n] = a
		}
	}
	names := strings.Split(choice, ",")
	if choice == "all" || choice == "auto" {
		names = nil
		for n, a := range reg {
			if choice == "all" || detect(n, pathFor(n, a)) {
				names = append(names, n)
			}
		}
		sort.Strings(names)
	}
	if len(names) == 0 {
		fmt.Println("No agent profiles detected. Run install NAME after first launch.")
	}
	var changes []change
	seen := map[string]bool{}
	for _, n := range names {
		a, ok := reg[n]
		if !ok {
			return fmt.Errorf("unknown adapter %q", n)
		}
		path := pathFor(n, a)
		if seen[path] {
			return fmt.Errorf("duplicate target %s", path)
		}
		seen[path] = true
		if n == "deepseek" && add && choice == "all" && !detect(n, path) {
			fmt.Println("deepseek: missing profile, skipped")
			continue
		}
		items, e := plan(n, a, add)
		if e != nil {
			return fmt.Errorf("%s: %w", n, e)
		}
		fmt.Printf("%s: %d change(s)\n", n, len(items))
		changes = append(changes, items...)
	}
	if add {
		self, e := os.Executable()
		if e != nil {
			return e
		}
		src, e := os.ReadFile(self)
		if e != nil {
			return e
		}
		old, e := os.ReadFile(bin)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if !bytes.Equal(src, old) {
			changes = append([]change{{bin, old, src, 0755}}, changes...)
		}
	}
	backup := filepath.Join(root, "backups", time.Now().UTC().Format("20060102-150405.000000000"))
	for i, c := range changes {
		fmt.Println(" ", c.path)
		if dry || c.before == nil {
			continue
		}
		name := filepath.Join(backup, fmt.Sprintf("%02d-%s", i, filepath.Base(c.path)))
		if e := atomicWrite(name, c.before, 0600); e != nil {
			return e
		}
		if e := atomicWrite(name+".path", []byte(c.path), 0600); e != nil {
			return e
		}
	}
	if dry {
		fmt.Println("Preview only")
		return nil
	}
	for _, c := range changes {
		current, e := os.ReadFile(c.path)
		if (e != nil && !os.IsNotExist(e)) || !bytes.Equal(current, c.before) {
			return fmt.Errorf("file changed: %s; backups: %s", c.path, backup)
		}
		if c.after == nil {
			e = remove(c.path)
		} else {
			e = atomicWrite(c.path, c.after, c.mode)
		}
		if e != nil {
			return fmt.Errorf("%w; backups: %s", e, backup)
		}
	}
	if len(changes) > 0 {
		fmt.Println("Backups for replaced files:", backup)
	}
	if add {
		fmt.Println("Restart agents. In Codex review and trust Agent Awake commands in /hooks.")
	}
	return nil
}
