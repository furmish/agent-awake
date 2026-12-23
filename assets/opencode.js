export default {
  id: "local.agent-awake",
  setup(ctx) {
    const guard = manager();
    const controller = new AbortController();
    const types = ["started", "succeeded", "failed", "interrupted"].map(k => "session.execution." + k);
    const events = ctx.event.subscribe({ types, signal: controller.signal });
    (async () => {
      try {
        for await (const event of events) {
          if (controller.signal.aborted) break;
          if (!types.includes(event.type)) continue;
          if (event.type === types[0]) guard.start(event.data.sessionID);
          else guard.stop(event.data.sessionID);
        }
      } finally { guard.close(); }
    })().catch(() => guard.close());
    return () => { controller.abort(); guard.close(); };
  }
};
