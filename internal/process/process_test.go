package process

import (
	"os"
	"path/filepath"
	"testing"
)

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	res := Git(dir, "init")
	if res.Cause != GitOk {
		t.Fatalf("git init failed: cause=%v status=%d stderr=%q", res.Cause, res.Status, res.Stderr)
	}
	return dir
}

func TestGitNotARepository(t *testing.T) {
	dir := t.TempDir()

	for _, tc := range []struct {
		name  string
		lcAll string
		lang  string
	}{
		{name: "default"},
		{name: "german-lc-all", lcAll: "de_DE.UTF-8", lang: "de_DE.UTF-8"},
		{name: "portuguese-lang", lcAll: "pt_BR.UTF-8", lang: "pt_BR.UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.lcAll != "" {
				t.Setenv("LC_ALL", tc.lcAll)
			}
			if tc.lang != "" {
				t.Setenv("LANG", tc.lang)
			}
			res := Git(dir, "rev-parse", "--show-toplevel")
			if res.Cause != GitNotARepository {
				t.Fatalf("expected GitNotARepository, got %v (status=%d stderr=%q)", res.Cause, res.Status, res.Stderr)
			}
		})
	}
}

func TestGitNoCommits(t *testing.T) {
	dir := initRepo(t)

	for _, tc := range []struct {
		name  string
		lcAll string
		lang  string
	}{
		{name: "default"},
		{name: "german-lc-all", lcAll: "de_DE.UTF-8", lang: "de_DE.UTF-8"},
		{name: "portuguese-lang", lcAll: "pt_BR.UTF-8", lang: "pt_BR.UTF-8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.lcAll != "" {
				t.Setenv("LC_ALL", tc.lcAll)
			}
			if tc.lang != "" {
				t.Setenv("LANG", tc.lang)
			}
			res := Git(dir, "log", "-1")
			if res.Cause != GitNoCommits {
				t.Fatalf("git log -1: expected GitNoCommits, got %v (status=%d stderr=%q)", res.Cause, res.Status, res.Stderr)
			}
			res = Git(dir, "rev-parse", "HEAD")
			if res.Cause != GitNoCommits {
				t.Fatalf("git rev-parse HEAD: expected GitNoCommits, got %v (status=%d stderr=%q)", res.Cause, res.Status, res.Stderr)
			}
		})
	}
}

func TestGitOk(t *testing.T) {
	dir := initRepo(t)
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if res := Git(dir, "add", "README.md"); res.Cause != GitOk {
		t.Fatalf("git add failed: %+v", res)
	}
	if res := Git(dir, "-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-m", "init"); res.Cause != GitOk {
		t.Fatalf("git commit failed: %+v", res)
	}

	t.Setenv("LC_ALL", "de_DE.UTF-8")
	t.Setenv("LANG", "pt_BR.UTF-8")

	res := Git(dir, "rev-parse", "--verify", "HEAD")
	if res.Cause != GitOk {
		t.Fatalf("expected GitOk, got %v (status=%d stderr=%q)", res.Cause, res.Status, res.Stderr)
	}
	if res.Out == "" {
		t.Fatalf("expected non-empty commit SHA")
	}
}

func TestGitFailed(t *testing.T) {
	dir := t.TempDir()
	res := Git(dir, "definitely-not-a-git-subcommand")
	if res.Cause != GitFailed {
		t.Fatalf("expected GitFailed, got %v (status=%d stderr=%q)", res.Cause, res.Status, res.Stderr)
	}
}

func TestRunMissingCommand(t *testing.T) {
	res := Run("", "skill-log-nonexistent-binary-for-test")
	if res.Status != -1 {
		t.Fatalf("expected status -1, got %d", res.Status)
	}
	if res.Stderr == "" {
		t.Fatalf("expected non-empty stderr on missing command")
	}
}
