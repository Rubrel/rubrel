# Contributing to Rubrel

Thank you for your interest. Rubrel is young, has one maintainer, and is not released yet: answers may take a while.

- **Found a vulnerability?** Do not open an issue: see [SECURITY.md](SECURITY.md).
- **Found a bug?** Open an issue with the commit, the steps, what you expected and what happened.
- **Have an idea?** Open an issue before you write code. [docs/ROADMAP-STATUS.md](docs/ROADMAP-STATUS.md) says what
  exists, what is missing and what is planned.

Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md).

## Before you write code

The project plans a contributor license agreement (CLA), and its text does not exist yet. Until it does, a pull request
from outside may have to wait before it can be merged. Ask in an issue first, so that you do not work for nothing.

[AGENTS.md](AGENTS.md) holds the rules, for people and for code agents alike. Read it in full. The ones that surprise
most often:

- The content model has a single source, JSON Schema. Validation, forms, API and MCP tools derive from it.
- Nothing is merged without a green harness, and no gate is weakened to get a change through.
- An architecture decision needs an ADR in [docs/adr/](docs/adr/README.md), reviewed by the maintainer.
- Dependencies carry a license of the list in `harness/licenses-allowlist.txt`. No GPL or AGPL in the product.
- Everything in the repository is written in English.

## Setting up

You need Go (the version of `go.mod`), Node (the version of `.nvmrc`), Python 3, GNU Make and Docker. "Developing" in the
[README](README.md#developing) shows how to start the test database and try the admin.

```bash
make check    # every gate of a pull request, exactly like CI
make format   # format the admin; run gofmt on Go files
```

`make go-check`, `make front-check` and `make sec-check` run one part. The other targets are described in
`.agents/skills/rubrel-harness/SKILL.md`.

## Opening a pull request

1. Branch from `main`. One change per pull request, under about 400 lines without generated code.
2. Write the test before or with the code, and cite the requirement it covers (`F-CONT-01`).
3. Fill in the template. The "Spec:" line must name a requirement of `docs/specs/` or an ADR, or CI refuses the pull
   request.
4. Write commit messages in English: imperative, one summary line, with the spec reference.
5. Say so when you touch a sensitive zone: authentication, permissions, migrations, extensions, AI providers, outgoing
   requests, uploads, publishing. The maintainer reviews those line by line.

Code written with an AI agent is welcome under the same rules. You answer for it: read it, understand it and test it.

By contributing, you agree that your work is published under the [MIT license](LICENSE) of the project.
