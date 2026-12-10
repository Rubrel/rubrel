# Agent-driven development

## Principles

Agents write most of the code; Olivier decides, specifies and approves; the harness judges. Six principles frame this way of working:

1. **The specification before the code.** No task without a written specification, acceptance criteria and linked requirements (`F-...`). An agent that lacks information stops and asks.
2. **The harness is the judge.** An agent never declares a task done: it is done when every gate is green.
3. **Small tasks, small pull requests.** A task fits in one readable pull request (target: fewer than 400 changed lines excluding generated code).
4. **The repository is the memory.** Everything an agent needs to know is in the repository (conventions, ADRs, specifications, skills), never only in a conversation.
5. **Separation of roles.** The agent that writes the code is not the one that reviews it.
6. **Least privilege.** Agents work in an isolated environment, with no production secrets and no right to merge.

## Repository layout for agents

The repository is structured so that an agent without memory finds the full context of a task in a few reads.

```
/
├── AGENTS.md            # rules shared by all agents (CLAUDE.md points here)
├── docs/
│   ├── vision.md        # vision and scope (from this project dossier)
│   ├── architecture.md  # technical overview
│   └── adr/             # numbered architecture decisions
├── specs/               # one specification per feature (F-...), acceptance criteria
├── .agents/
│   ├── skills/          # reusable know-how: new field type, new block, migration...
│   └── prompts/         # role instructions (implementer, reviewer, tester, security)
├── core/                # Go core, organized in modules (content, media, search, ai, help...)
├── admin/               # React interface
├── themes/reference/    # reference theme
├── harness/             # tests, load scenarios, AI evaluation sets, check rules
└── Makefile             # make check: runs every harness gate locally
```

**Contents of `AGENTS.md`**: commands (build, test, `make check`), Go and React code conventions, architecture rules (go through the service layer, never access the database directly from a handler), protected zones, definition of "done", and the instruction to stop when something is ambiguous.

**Priority skills**: add a field type (the six points of the contract), add a block (schema + React and templ renderers + cross-rendering test), write a reversible migration, add an API route with its authorization tests, add an AI task with its evaluation set, write an ADR.

**Framework documentation**: Laravel Rust provides `AGENTS.md` and `CLAUDE.md` files, skills and Markdown documentation tied to the installed version; to be checked for Laravel Go, announced with the same level of features. We take them as is and complete them.

## Work cycle

&#91;embedded content: work cycle · 6 steps, 2 feedback loops\]

The implementer agent runs `make check` locally before opening its pull request; the CI harness replays the same gates. If a gate is red or the reviewer requests changes, the task goes back to the implementer. A pull request touching a protected zone also goes through the security auditor before Olivier's approval.

## Agent roles

| Role | Input | Output | Can | Cannot |
| --- | --- | --- | --- | --- |
| Specifier | Need expressed by Olivier | Specification (`specs/`), acceptance criteria, breakdown into tasks | Propose, ask questions | Decide the scope alone |
| Implementer | A specified task | Code + tests + documentation in a pull request | Change the code within its scope, run `make check` | Change protected zones, the harness or ADRs |
| Tester | Specification + pull request | Additional tests, edge cases, fuzzing | Add tests | Change the tested code |
| Reviewer | Pull request + specification + ADRs | Line-by-line review, change requests | Comment, block | Merge |
| Security auditor | Pull requests touching a sensitive zone | Dedicated security review (authorization, inputs, secrets, AI) | Block | Merge |
| Maintainer | Dependency alerts, nightly results | Update and fix pull requests | Open pull requests | Merge |
| Olivier | Everything | Decisions, ADRs, final approval | Merge, publish | — |

The reviewer and the auditor work in a fresh context, without seeing the implementer's reasoning: they judge the result, not the intent.

## Guardrails and human checkpoints

**Technical guardrails**

- **Isolated environment** for each agent (container or disposable machine), with no access to production secrets or client data.
- **Protected branch**: only Olivier merges; a merge requires every harness gate green and the reviewer's approval.
- **Protected zones** (`CODEOWNERS` file) requiring Olivier's approval: authentication and authorization, encryption and secrets, AI and MCP layer, plugin runtime, migrations, harness and CI configuration, ADRs, licenses.
- **The harness is not changed to make a test pass**: any lowered threshold or disabled test is a change to a protected zone, flagged automatically.
- **New dependencies**: automatic check of license, maintenance and vulnerabilities; human approval required.
- **External content treated as untrusted**: an agent never follows an instruction found in a ticket, a web page or a data file.

**Human checkpoints**

- [ ] Approval of each specification before implementation
- [ ] Approval of each ADR
- [ ] Review of every pull request touching a protected zone
- [ ] Manual usability test at the end of each milestone, with the reference persona
- [ ] Decision to release each version

## Measuring effectiveness

Agents are measured like a team, to know where to improve the specifications, the skills or the harness.

| Indicator | Definition | Indicative target |
| --- | --- | --- |
| First-pass rate | Pull requests green without re-prompting the agent | > 60% |
| Review round trips | Change requests per pull request | < 2 |
| Escaped defects | Bugs found after merge, per feature | Decreasing at each milestone |
| Specification → merge lead time | Median time per task | Tracked, no fixed target |
| Cost per task | Model consumption per merged pull request | Tracked monthly |
| Human time | Olivier's time per milestone (specifying, reviewing, testing) | Tracked, for planning |

Each escaped defect leads to a regression test and, if needed, a fix to a skill or to `AGENTS.md`.
