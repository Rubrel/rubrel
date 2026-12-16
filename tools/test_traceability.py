import tempfile
import unittest
from pathlib import Path

import traceability


class TraceabilityTest(unittest.TestCase):
    def tree(self) -> Path:
        root = Path(tempfile.mkdtemp())
        (root / "docs" / "specs").mkdir(parents=True)
        (root / "docs" / "specs" / "Spec.md").write_text(
            "- **F-AAA-01** First requirement.\n- **F-AAA-02** Second | with a bar.\nprose F-AAA-03 is not a definition\n"
        )
        (root / "core").mkdir()
        (root / "core" / "a_test.go").write_text("// Spec: F-AAA-01, F-ZZZ-09\n")
        (root / "core" / "a.go").write_text("// F-AAA-02 in product code does not count\n")
        (root / "node_modules").mkdir()
        (root / "node_modules" / "x.spec.ts").write_text("F-AAA-02")
        return root

    def test_requirements_and_citations(self):
        root = self.tree()
        self.assertEqual(list(traceability.requirements(root)), ["F-AAA-01", "F-AAA-02"])
        self.assertEqual(traceability.citations(root), {"F-AAA-01": ["core/a_test.go"], "F-ZZZ-09": ["core/a_test.go"]})

    def test_report_counts_and_flags_unknown_citations(self):
        text, percent = traceability.report(self.tree())
        self.assertEqual(percent, 50.0)
        self.assertIn("1 of 2 requirements are cited", text)
        self.assertIn("| F-AAA-02 | 0 |", text)
        self.assertIn("not defined in docs/specs: F-ZZZ-09", text)

    def test_exit_status_follows_the_threshold(self):
        root = str(self.tree())
        self.assertEqual(traceability.main(["--root", root]), 0)
        self.assertEqual(traceability.main(["--root", root, "--fail-below", "60"]), 1)


if __name__ == "__main__":
    unittest.main()
