package format

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repoFiles lists the repository's Thunky sources (git ls-files), from the
// repository root.
func repoFiles(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("git", "-C", "../..", "-c", "core.quotepath=off", "ls-files", "*.þ", "*.th").Output()
	if err != nil {
		t.Skipf("git ls-files: %v", err)
	}
	var files []string
	for _, f := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if f != "" {
			files = append(files, filepath.Join("../..", f))
		}
	}
	return files
}

// TestCorpus formats every source of the repository: each one that parses
// must format (the safety check passes), and formatting must be idempotent.
func TestCorpus(t *testing.T) {
	for _, path := range repoFiles(t) {
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		out, err := Source(path, string(text))
		if err == ErrSyntax {
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		again, err := Source(path, out)
		if err != nil {
			t.Errorf("%s: formatting the output: %v", path, err)
			continue
		}
		if again != out {
			t.Errorf("%s: not idempotent", path)
		}
		for i, line := range strings.Split(out, "\n") {
			if strings.HasSuffix(line, " ") || strings.HasSuffix(line, "\t") {
				t.Errorf("%s:%d: trailing whitespace", path, i+1)
			}
		}
	}
}

// TestGolden formats each testdata/<name>.in.þ and compares it with
// testdata/<name>.out.þ. Run with THUNKY_BLESS=1 to rewrite the outputs.
func TestGolden(t *testing.T) {
	inputs, _ := filepath.Glob("testdata/*.in.þ")
	for _, in := range inputs {
		text, err := os.ReadFile(in)
		if err != nil {
			t.Fatal(err)
		}
		out, err := Source(in, string(text))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		want := strings.TrimSuffix(in, ".in.þ") + ".out.þ"
		if os.Getenv("THUNKY_BLESS") != "" {
			os.WriteFile(want, []byte(out), 0o644)
			continue
		}
		expected, err := os.ReadFile(want)
		if err != nil {
			t.Errorf("%s: %v", want, err)
			continue
		}
		if out != string(expected) {
			t.Errorf("%s: output differs from %s:\n%s", in, want, out)
		}
	}
}
