export const name = "agent-awake";
export function apply(ctx) {
  const guard = manager();
  ctx.on("session/event", (session, event) => {
    if (event.type === "turn/start") guard.start(session);
    if (event.type === "turn/end") guard.stop(session);
  });
  ctx.on("dispose", () => guard.close());
}
