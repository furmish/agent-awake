# Agent Awake

[Русский](README.ru.md) · [Download](https://github.com/furmish/agent-awake/releases/latest) · [Add an agent](#add-an-agent) · [MIT](LICENSE)

Keep your Mac or Windows PC and its display awake while local AI agents work. Leave the editor open after the last task finishes and your usual sleep timers take over.

**No background service.** Each active session holds its own power request. Start a build in Codex and a review in OpenCode, cancel the build, and the review keeps the machine awake.

## Quick start

Launch each agent once so it creates its profile. Close active tasks before installing. Choose one command below. These download and run the [macOS](install.sh) or [Windows](install.ps1) installer for v0.1.0, verify the release binary against its SHA-256 list and install under your home directory. No administrator access, Python or Go required.

**macOS** · Terminal · Apple Silicon or Intel

```sh
curl -fsSL https://raw.githubusercontent.com/furmish/agent-awake/v0.1.0/install.sh | sh
```

**Windows** · PowerShell · x64 or ARM64

```powershell
irm https://raw.githubusercontent.com/furmish/agent-awake/v0.1.0/install.ps1 | iex
```

Prefer to inspect the files first? Download the installer from the [release](https://github.com/furmish/agent-awake/releases/latest), read it, then use `sh install.sh --dry-run` or `.\install.ps1 --dry-run`. The binaries are unsigned. Follow your organization's software policy.

**Restart your agents.** In Codex, open `/hooks` or Settings → Hooks. Review and trust only the new commands pointing to your own `.agent-awake` directory. Approve local plugins in other clients if prompted.

## What gets installed?

Auto-detection looks for existing profile directories. Use `install codex,claude` to select agents or `install all` to prepare all profiles except uninitialized DeepSeek. The executable stays in `~/.agent-awake`. Your PATH and system sleep settings stay unchanged.

| Agent | Events | User configuration |
|---|---|---|
| [Codex](https://learn.chatgpt.com/docs/hooks) | Prompt, model request, stop, interrupt, subagent stop, session end | `.codex/hooks.json` |
| [Claude Code](https://code.claude.com/docs/en/hooks) | Prompt, stop, failure, interrupt, session end | `.claude/settings.json` |
| [Gemini CLI](https://geminicli.com/docs/hooks/reference/) | BeforeAgent, AfterAgent, SessionEnd | `.gemini/settings.json` |
| [Cursor](https://cursor.com/docs/agent/hooks) | beforeSubmitPrompt, stop, sessionEnd | `.cursor/hooks.json` |
| [GitHub Copilot CLI](https://docs.github.com/en/copilot/reference/hooks-configuration) | userPromptSubmitted, agentStop, sessionEnd | `.copilot/hooks/agent-awake.json` |
| [OpenCode 2.x](https://opencode.ai/docs/plugins/) | Execution started, succeeded, failed, interrupted | `.config/opencode/plugins/agent-awake.js` |
| [DeepSeek Harness desktop](https://github.com/deepseek-ai/deepseek-harness/blob/master/docs/subsystems/session.md) | Session turn/start and turn/end | `.dsh/profiles/desktop/cordis.patch.yml` |

Paths are relative to the user home folder. Absolute CODEX_HOME, CLAUDE_CONFIG_DIR, COPILOT_HOME, XDG_CONFIG_HOME and DSH_HOME overrides are supported. DeepSeek requires its desktop profile and a YAML list in the standard layout. JSON settings must be strict JSON. Review the preview if you have custom hooks.

### Check the installation

Run these in a second terminal during a task. The first line creates a shortcut for the current shell only.

```sh
# macOS
aa="$HOME/.agent-awake/agent-awake"
"$aa" status
pmset -g assertions | grep caffeinate
```

```powershell
# Windows
$aa = "$HOME\.agent-awake\agent-awake.exe"
& $aa status
powercfg /requests
```

Windows may require elevation for the diagnostic command. The `status` command counts JSON hook sessions only. OpenCode and DeepSeek use a direct pipe to a child process. Check their power requests at OS level. For a quick independent test, run `"$aa" run -- sleep 30` or `& $aa run -- powershell -NoProfile -Command "Start-Sleep 30"`.

## Add an agent

**Any command** can be wrapped without editing a config. Use the shortcuts above.

```sh
"$aa" run -- my-agent --task "Run the test suite"
```

```powershell
& $aa run -- my-agent --task "Run the test suite"
```

Protection lasts until that process exits, including idle time in interactive shells. Wrap a single task when possible.

**JSON hook clients** can be added in `~/.agent-awake/adapters.json`. This example is a template for an agent that supports nested command hooks.

```json
{
  "myagent": {
    "path": ".myagent/settings.json",
    "format": "nested",
    "start": "BeforeTask",
    "stop": "AfterTask CancelTask TaskError"
  }
}
```

Run `"$aa" install myagent --dry-run`, then repeat without the preview flag. On Windows use `& $aa install myagent`. Use `flat` for Cursor-style version 1 command arrays. Custom definitions must stay in the file until after uninstall.

**Other event APIs** can invoke `agent-awake hook myagent start` and `agent-awake hook myagent stop` with the same JSON on stdin, for example `{"session_id":"job-42"}`. Use a unique ID per simultaneous job. Recognized fields in priority order are `conversation_id`, `session_id`, `sessionId`, `sessionID`, `conversationId`, `trajectory_id`, `id`. A plugin can also spawn `agent-awake hold` and close its stdin on completion. See [the JS helper](assets/guard.js).

## Failure handling and privacy

- On macOS, the worker uses `caffeinate -di` and a brief user-activity signal at start and release. This may wake a dark display. Windows uses [SetThreadExecutionState](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-setthreadexecutionstate) on a dedicated OS thread.
- An active JSON worker checks its own marker once a second and watches the launching process when identifiable. Repeated starts refresh the same session. A missing stop in a surviving host expires **12 hours** after the last start. Set `AGENT_AWAKE_TIMEOUT=4h` in the agent's environment to change this. Long tasks with no new start can outlast the limit.
- `stop-all` releases JSON sessions within about a second. A new task can reacquire protection. For pipe-based plugins, stop the task or quit the agent. If the owner crashes, closing the pipe releases protection.
- Hook input is read locally, up to 32 MiB. Runtime markers contain hashed session identifiers, process IDs and timestamps. No transcript scanning or telemetry. Backups under `~/.agent-awake/backups` can include secrets from existing settings. Keep them private.
- The display can remain visible and battery use can increase. Manual sleep, closing a lid, screen savers, managed locks, critical battery and remote machines are outside the guarantee. Existing display timers apply after release. For example, set 5 minutes on battery and 30 minutes plugged in under macOS Lock Screen or Windows Power settings.

## Update or uninstall

Finish tasks before changing the installation. Run the new installer to update. The installer prepares changes first and backs up replaced files with a matching `.path` file. Each replacement is atomic. If a write fails midway, inspect the backup directory before retrying.

```sh
"$aa" uninstall --dry-run
"$aa" uninstall
"$aa" stop-all
```

```powershell
& $aa uninstall --dry-run
& $aa uninstall
& $aa stop-all
```

Select a subset with `uninstall codex,gemini`. Restart affected agents. Uninstall removes managed hooks and plugins, leaving the executable and backups for recovery. After checking other integrations, delete the remaining `.agent-awake` directory manually if desired.

## Development and verification

Go 1.24+ on macOS or Windows. Run `go test ./...` and `go vet ./...`. Run `sh build.sh` on macOS to produce four binaries and checksums. [CI](https://github.com/furmish/agent-awake/actions) exercises temporary profiles, parent exit, concurrent sessions and timeout cleanup. Client integration coverage varies. OpenCode CLI 2.3.0 and desktop CLI 2.6.6 were exercised with local responses on macOS. DeepSeek Harness 0.3.0-rc.4 was exercised on an error path. Other clients require verification with your own version and policy. CI does not simulate physical sleep.
