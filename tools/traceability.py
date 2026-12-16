#!/usr/bin/env python3
"""Requirements traceability report (docs/specs/Harness.md, "Documentation": every requirement covered by a test).

A requirement is a line of docs/specs starting with `- **F-XXX-NN**`. It is covered when its identifier
appears in a test file: Go tests, Playwright specs and Vitest tests cite it ("Spec: F-CONT-01"). The report is
Markdown on stdout; the exit status is 1 only with --fail-below PERCENT and a lower coverage, because the
gate is a Release one: the nightly run publishes the report, the release checklist reads it.

Usage: tools/traceability.py [--root DIR] [--fail-below PERCENT]
"""
import argparse
import re
import sys
from pathlib import Path

DEFINITION = re.compile(r"^\s*[-*|]\s*\**(F-[A-Z]+-\d+)\**")
CITATION = re.compile(r"F-[A-Z]+-\d+")
TEST_FILES = ("_test.go", ".spec.ts", ".test.ts", ".test.tsx", "_test.py")
SKIPPED_DIRS = {"node_modules", ".git", "bin", "dist", "vendor", ".worktrees", "worktrees"}


def requirements(root: Path) -> dict[str, str]:
    """Identifier -> first words of its definition, from the specifications."""
    found: dict[str, str] = {}
    for spec in sorted((root / "docs" / "specs").glob("*.md")):
        for line in spec.read_text(encoding="utf-8").splitlines():
            match = DEFINITION.match(line)
            if match and match.group(1) not in found:
                text = line.split("**", 2)[-1].strip(" |-*")
                found[match.group(1)] = text[:90]
    return found


def citations(root: Path) -> dict[str, list[str]]:
    """Identifier -> the test files citing it."""
    cited: dict[str, set[str]] = {}
    stack = [root]
    while stack:
        directory = stack.pop()
        for entry in sorted(directory.iterdir()):
            if entry.is_dir():
                if entry.name not in SKIPPED_DIRS and not entry.name.startswith(".claude"):
                    stack.append(entry)
            elif entry.name.endswith(TEST_FILES):
                for identifier in set(CITATION.findall(entry.read_text(encoding="utf-8", errors="replace"))):
                    cited.setdefault(identifier, set()).add(str(entry.relative_to(root)))
    return {identifier: sorted(files) for identifier, files in cited.items()}


def report(root: Path) -> tuple[str, float]:
    defined, cited = requirements(root), citations(root)
    covered = [identifier for identifier in defined if identifier in cited]
    percent = 100.0 * len(covered) / len(defined) if defined else 100.0
    lines = [
        "# Requirements traceability",
        "",
        f"{len(covered)} of {len(defined)} requirements are cited by a test ({percent:.1f}%).",
        "",
        "| Requirement | Tests | Requirement text |",
        "| --- | --- | --- |",
    ]
    for identifier, text in defined.items():
        files = cited.get(identifier, [])
        lines.append(f"| {identifier} | {len(files)} | {text.replace('|', '/')} |")
    uncited = sorted(set(cited) - set(defined))
    if uncited:
        lines += ["", "Cited by tests but not defined in docs/specs: " + ", ".join(uncited) + "."]
    return "\n".join(lines) + "\n", percent


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--root", type=Path, default=Path(__file__).resolve().parent.parent)
    parser.add_argument("--fail-below", type=float, default=0.0)
    args = parser.parse_args(argv)
    text, percent = report(args.root)
    sys.stdout.write(text)
    return 1 if percent < args.fail_below else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
