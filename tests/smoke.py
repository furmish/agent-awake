"""Exercise the release binary with temporary agent profiles and real OS APIs."""
import json
import os
from pathlib import Path
import subprocess as sp
import tempfile
import time

executable = Path("dist/agent-awake.exe").resolve()
with tempfile.TemporaryDirectory() as temp:
    home = Path(temp) / "User Space"
    home.mkdir()
    env = dict(os.environ, HOME=str(home), USERPROFILE=str(home))
    for k in ("CODEX_HOME", "COPILOT_HOME", "DSH_HOME", "CLAUDE_CONFIG_DIR", "XDG_CONFIG_HOME"):
        env.pop(k, None)
    root = home / ".agent-awake"
    def run(*args, session="test"):
        sp.run([executable, *args], env=env, input=json.dumps({"session_id": session}),
               text=True, timeout=15, check=True)
    def leases():
        return list((root / "active").glob("codex-*"))
    run("install", "all")
    run("hook", "codex", "start")
    run("hook", "codex", "start", session="parallel")
    time.sleep(1.6)
    assert len(leases()) == 2, leases()
    run("hook", "codex", "stop")
    assert len(leases()) == 1
    run("stop-all")
    time.sleep(1.3)
    assert not leases()
    env["AGENT_AWAKE_TIMEOUT"] = "500ms"
    run("hook", "codex", "start")
    time.sleep(1.8)
    assert not leases()
    run("uninstall")
