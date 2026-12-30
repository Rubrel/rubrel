# Evaluations of the AI tasks

One file per task (F-IA-01, ADR 0098): what the site would send, a recorded answer, and what any answer must
respect. `core/ai/evals_test.go` runs them.

- **In CI**, a fake provider gives the recorded answer. No network, no key: this checks the instructions, the
  shape of the requests, the schemas and the checks themselves. A case marked `refused` has an answer that must
  be turned down.
- **By hand, against a real provider**, when a task's instructions or a model change:

  ```sh
  RUBREL_EVAL_KIND=anthropic RUBREL_EVAL_URL=https://api.anthropic.com RUBREL_EVAL_MODEL=claude-haiku-5-5 \
    RUBREL_EVAL_KEY="$YOUR_KEY" go test -tags evals ./core/ai -run TestARealProvider -v
  ```

  `RUBREL_EVAL_KIND` is `anthropic` or `openai`. The code is behind a build tag that CI never sets. It costs a
  few thousand tokens. For a server on your own machine, also set `RUBREL_OUTBOUND_NETWORKS=127.0.0.1/32` and
  `RUBREL_OUTBOUND_PORTS`.

A case holds invented content only, never a real site's.
