# Project template

What a new site built on Rubrel starts with (F-IA-08, ADR 0021): the rules for code agents and the developer
skills.

| File | Purpose |
| --- | --- |
| `AGENTS.md` | The rules of the project, for agents and people. Fill in its first paragraph. |
| `CLAUDE.md` | Points Claude Code to `AGENTS.md`. |
| `../../.agents/skills/` | The developer skills (the Agent Skills format). This repository's own `.agents` is the template's: there is one copy. |

To start a project, copy the three into its root:

```sh
cp templates/project/AGENTS.md templates/project/CLAUDE.md /path/to/site/
cp -R .agents /path/to/site/
```

A Go test (`project_test.go`) keeps the skills honest: each `SKILL.md` has valid front matter, and every file
path a skill or `AGENTS.md` names exists in this repository.
