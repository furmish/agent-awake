// Managed by Agent Awake (furmish/agent-awake)
import { spawn } from "node:child_process";
const executable = __BIN__;
function manager() {
  const active = new Set();
  let child;
  function refresh() {
    if (active.size && !child) {
      const current = child = spawn(executable, ["hold"], {
        windowsHide: true, stdio: ["pipe", "ignore", "ignore"]
      });
      const reset = () => { if (child === current) child = undefined; };
      current.once("error", reset);
      current.once("exit", reset);
      current.stdin.on("error", () => {});
      current.stdin.unref?.();
      current.unref();
    } else if (!active.size && child) {
      child.stdin.end();
      child = undefined;
    }
  }
  return {
    start(id) { active.add(id); refresh(); },
    stop(id) { active.delete(id); refresh(); },
    close() { active.clear(); refresh(); }
  };
}
