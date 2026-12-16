package project

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// F-IA-08, ADR 0021: the project template ships an AGENTS.md and developer skills. A skill that names a file
// that does not exist misleads the agent that reads it, so this test is the accuracy gate of the skills: front
// matter in the Agent Skills format, and every repository path they name exists.

const root = "../.."

// notYet are paths a skill names on purpose although they are not in this repository yet; the skill says so.
var notYet = []string{"core/extension"}

var (
	ticked    = regexp.MustCompile("`([^`\n]+)`")
	repoPath  = regexp.MustCompile(`^(core|admin|themes|docs|tools|harness|cmd|api|testdata|templates)/|^(Makefile|README\.md|AGENTS\.md)$`)
	placehold = regexp.MustCompile(`[<{$]|NNNN`)
	name      = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
)

func read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, path)) //nolint:gosec // a fixed path of this repository
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func skills(t *testing.T) []string {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(root, ".agents", "skills", "*", "SKILL.md"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no skill found: %v", err)
	}
	return dirs
}

func TestSkillsHaveValidFrontMatter(t *testing.T) {
	for _, file := range skills(t) {
		dir := filepath.Base(filepath.Dir(file))
		text := read(t, strings.TrimPrefix(file, root+"/"))
		head, _, found := strings.Cut(strings.TrimPrefix(text, "---\n"), "\n---\n")
		if !strings.HasPrefix(text, "---\n") || !found {
			t.Errorf("%s: no front matter", dir)
			continue
		}
		fields := map[string]string{}
		for _, line := range strings.Split(head, "\n") {
			key, value, _ := strings.Cut(line, ": ")
			fields[key] = value
		}
		if fields["name"] != dir || !name.MatchString(dir) || len(dir) > 64 {
			t.Errorf("%s: name %q must equal the folder name, lowercase with hyphens, at most 64 characters", dir, fields["name"])
		}
		if d := fields["description"]; len(d) < 40 || len(d) > 1024 {
			t.Errorf("%s: the description has %d characters, want 40 to 1024", dir, len(d))
		}
		if len(fields) != 2 {
			t.Errorf("%s: front matter has %v, want name and description only", dir, fields)
		}
	}
}

func TestFilesNamedBySkillsExist(t *testing.T) {
	files := append(skills(t), filepath.Join(root, "templates", "project", "AGENTS.md"), filepath.Join(root, "templates", "project", "README.md"))
	for _, file := range files {
		for _, m := range ticked.FindAllStringSubmatch(read(t, strings.TrimPrefix(file, root+"/")), -1) {
			path := strings.TrimRight(m[1], ".,:;")
			if !repoPath.MatchString(path) || placehold.MatchString(path) || slices.ContainsFunc(notYet, func(n string) bool { return strings.HasPrefix(path, n) }) {
				continue
			}
			matches, err := filepath.Glob(filepath.Join(root, path))
			if err != nil || len(matches) == 0 {
				t.Errorf("%s names %q, which is not in the repository", strings.TrimPrefix(file, root+"/"), path)
			}
		}
	}
}

func TestEverySkillIsListedInAGENTS(t *testing.T) {
	agents := read(t, "templates/project/AGENTS.md")
	for _, file := range skills(t) {
		if dir := filepath.Base(filepath.Dir(file)); !strings.Contains(agents, "`"+dir+"`") {
			t.Errorf("templates/project/AGENTS.md does not list the skill %s", dir)
		}
	}
}
