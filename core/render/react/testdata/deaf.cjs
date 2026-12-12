// Greets, then never answers: a renderer that hangs while idle.
process.stdout.write(JSON.stringify({ ready: true, protocol: 1, theme: "fixture@1.0.0" }) + "\n");
process.stdin.resume();
