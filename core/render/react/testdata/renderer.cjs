// A fixture renderer for the supervisor's tests: it does what the view's template says, so each test
// can make it hang, crash or misbehave. It runs under the same permission flags as the real bundle.
const readline = require("node:readline");
const fs = require("node:fs");
const out = (m) => process.stdout.write(JSON.stringify(m) + "\n");
out({ ready: true, protocol: 1, theme: "fixture@1.0.0" });
const lines = readline.createInterface({ input: process.stdin });
let renders = 0;
lines.on("line", (line) => {
  const req = JSON.parse(line);
  if (req.ping) return out({ id: req.id, pong: true });
  const view = req.view;
  renders++;
  switch (view.template) {
    case "loop":
      for (;;);
    case "exit":
      process.exit(3);
    case "garbage":
      return process.stdout.write("this is not json\n");
    case "huge":
      return process.stdout.write("x".repeat(17 << 20) + "\n");
    case "silent":
      return;
    case "stale": // answers with the wrong id, then the right one
      out({ id: req.id - 1000, page: { head: { title: "stale" }, body: "stale" } });
      return out({ id: req.id, page: { head: { title: "fresh" }, body: "fresh" } });
    case "missing":
      return out({ id: req.id, error: { kind: "template", message: "no template" } });
    case "block":
      return out({ id: req.id, error: { kind: "block", message: "boom", blockId: "b1", blockType: "hero" } });
    case "bug":
      return out({ id: req.id, error: { kind: "render", message: "oops" } });
    case "nothing":
      return out({ id: req.id });
    case "env":
      return out({ id: req.id, page: { head: { title: "env" }, body: Object.keys(process.env).sort().join(",") } });
    case "fs": {
      const tried = {};
      for (const [name, fn] of Object.entries({
        read: () => fs.readFileSync("/etc/hosts"),
        write: () => fs.writeFileSync("rubrel-should-not-exist", "x"),
        spawn: () => require("node:child_process").execSync("echo hi"),
        eval: () => eval("1 + 1"),
      })) {
        try {
          fn();
          tried[name] = "allowed";
        } catch (e) {
          tried[name] = e.code || e.name;
        }
      }
      // A connection fails asynchronously.
      const socket = require("node:net").connect(9, "127.0.0.1");
      const done = (code) => {
        socket.destroy();
        tried.net = code;
        out({ id: req.id, page: { head: { title: "fs" }, body: JSON.stringify(tried) } });
      };
      socket.on("connect", () => done("allowed"));
      socket.on("error", (e) => done(e.code === "ECONNREFUSED" ? "allowed" : e.code));
      return;
    }
    case "log":
      process.stderr.write("a log line from the renderer\n");
      break;
  }
  out({
    id: req.id,
    page: { status: view.locale === "gone" ? 410 : 0, head: { title: view.entry ? view.entry.slug : "none", meta: [{ name: "description", content: "d" }] }, body: `<p>${renders}</p>` },
  });
});
lines.on("close", () => process.exit(0));
