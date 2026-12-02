package settings

import (
	"testing"
)

func TestExpandHome(t *testing.T) {
	t.Setenv("HOME", "/home/alice")

	cases := []struct {
		in   string
		want string
	}{
		{"~", "/home/alice"},
		{"~/notes/log.db", "/home/alice/notes/log.db"},
		{"~bob/notes", "~bob/notes"},
		{"/var/tmp/x", "/var/tmp/x"},
		{"relative/path", "relative/path"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := ExpandHome(tc.in); got != tc.want {
			t.Errorf("ExpandHome(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}

	t.Setenv("HOME", "")
	if got := ExpandHome("~/notes"); got != "~/notes" {
		t.Errorf("ExpandHome with empty HOME = %q, want %q", got, "~/notes")
	}
}

func TestResolveDB(t *testing.T) {
	t.Setenv("HOME", "/home/alice")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("SKILL_LOG_DB", "")

	if got, want := ResolveDB(""), "/home/alice/.local/state/skill-log/skills.db"; got != want {
		t.Errorf("ResolveDB default = %q, want %q", got, want)
	}

	t.Setenv("XDG_STATE_HOME", "/state/xdg")
	if got, want := ResolveDB(""), "/state/xdg/skill-log/skills.db"; got != want {
		t.Errorf("ResolveDB with XDG_STATE_HOME = %q, want %q", got, want)
	}

	t.Setenv("SKILL_LOG_DB", "~/env.db")
	if got, want := ResolveDB(""), "/home/alice/env.db"; got != want {
		t.Errorf("ResolveDB with SKILL_LOG_DB = %q, want %q", got, want)
	}

	if got, want := ResolveDB("~/flag.db"), "/home/alice/flag.db"; got != want {
		t.Errorf("ResolveDB with flag = %q, want %q", got, want)
	}
}

func TestResolveSkillsDir(t *testing.T) {
	t.Setenv("HOME", "/home/alice")
	t.Setenv("SKILL_LOG_SKILLS_DIR", "")

	if got := ResolveSkillsDir(""); got != "" {
		t.Errorf("ResolveSkillsDir unset = %q, want empty", got)
	}

	t.Setenv("SKILL_LOG_SKILLS_DIR", "  ~/env-skills  ")
	if got, want := ResolveSkillsDir(""), "/home/alice/env-skills"; got != want {
		t.Errorf("ResolveSkillsDir from env = %q, want %q", got, want)
	}

	if got, want := ResolveSkillsDir("  ~/flag-skills "), "/home/alice/flag-skills"; got != want {
		t.Errorf("ResolveSkillsDir from flag = %q, want %q", got, want)
	}
}

func TestEmptyHomeGuard(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("T3CODE_HOME", "")

	if got := DefaultDB(); got != "" {
		t.Errorf("DefaultDB() with empty HOME = %q, want empty", got)
	}
	if got := StateDir(); got != "" {
		t.Errorf("StateDir() with empty HOME = %q, want empty", got)
	}
	if got := UserConfigDir(); got != "" {
		t.Errorf("UserConfigDir() with empty HOME = %q, want empty", got)
	}
	if got := TemplatesDir(); got != "" {
		t.Errorf("TemplatesDir() with empty HOME = %q, want empty", got)
	}
	if got := openCodeDBPath(); got != "" {
		t.Errorf("openCodeDBPath() with empty HOME = %q, want empty", got)
	}
	if got := t3Home(); got != "" {
		t.Errorf("t3Home() with empty HOME = %q, want empty", got)
	}
	if got := T3Project("/worktrees/proj/branch"); got != "" {
		t.Errorf("T3Project() with empty HOME = %q, want empty", got)
	}

	// Explicit XDG / T3CODE_HOME still work even when HOME is empty.
	t.Setenv("XDG_STATE_HOME", "/custom/state")
	t.Setenv("XDG_CONFIG_HOME", "/custom/config")
	t.Setenv("T3CODE_HOME", "/custom/t3")

	if got, want := DefaultDB(), "/custom/state/skill-log/skills.db"; got != want {
		t.Errorf("DefaultDB() with XDG_STATE_HOME = %q, want %q", got, want)
	}
	if got, want := TemplatesDir(), "/custom/config/skill-log/templates"; got != want {
		t.Errorf("TemplatesDir() with XDG_CONFIG_HOME = %q, want %q", got, want)
	}
	if got, want := T3Project("/custom/t3/worktrees/alpha/wt1"), "alpha"; got != want {
		t.Errorf("T3Project() with T3CODE_HOME = %q, want %q", got, want)
	}
}

func TestStripUserinfo(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://user:secret@github.com/org/repo.git", "github.com/org/repo.git"},
		{"http://token@example.com/repo.git", "example.com/repo.git"},
		{"ssh://git@github.com/org/repo.git", "github.com/org/repo.git"},
		{"https://github.com/org/repo.git", "https://github.com/org/repo.git"},
		{"https://example.com/path/@user/repo", "https://example.com/path/@user/repo"},
		{"git@github.com:org/repo.git", "git@github.com:org/repo.git"},
	}
	for _, tc := range cases {
		if got := StripUserinfo(tc.in); got != tc.want {
			t.Errorf("StripUserinfo(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRepoName(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://github.com/Dahep/skill-log.git", "skill-log"},
		{"https://github.com/Dahep/skill-log", "skill-log"},
		{"https://github.com/Dahep/skill-log/", "skill-log"},
		{"git@github.com:Dahep/skill-log.git", "skill-log"},
		{"git@github.com:skill-log.git", "skill-log"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := RepoName(tc.in); got != tc.want {
			t.Errorf("RepoName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestT3Project(t *testing.T) {
	t.Setenv("HOME", "/home/alice")
	t.Setenv("T3CODE_HOME", "")

	cases := []struct {
		worktree string
		want     string
	}{
		{"/home/alice/.t3/worktrees/my-proj/wt-1", "my-proj"},
		{"/home/alice/.t3/worktrees/my-proj", "my-proj"},
		{"/home/alice/.t3/worktrees/", ""},
		{"/home/alice/code/other", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := T3Project(tc.worktree); got != tc.want {
			t.Errorf("T3Project(%q) = %q, want %q", tc.worktree, got, tc.want)
		}
	}

	t.Setenv("T3CODE_HOME", "/srv/t3")
	if got, want := T3Project("/srv/t3/worktrees/beta/sub"), "beta"; got != want {
		t.Errorf("T3Project with T3CODE_HOME = %q, want %q", got, want)
	}
	if got := T3Project("/home/alice/.t3/worktrees/my-proj/wt-1"); got != "" {
		t.Errorf("T3Project should ignore HOME when T3CODE_HOME is set, got %q", got)
	}
}

func TestResolveContextPrecedence(t *testing.T) {
	// Clear all relevant env vars for a clean baseline.
	for _, key := range []string{
		"SKILL_LOG_WORKTREE", "SKILL_LOG_SESSION", "SKILL_LOG_REPO",
		"SKILL_LOG_HARNESS", "SKILL_LOG_MODEL", "SKILL_LOG_PROJECT",
		"SKILL_LOG_PARENT", "SKILL_LOG_T3_THREAD", "SKILL_LOG_MACHINE",
		"SKILL_LOG_ADAPTERS", "OPENCODE_SESSION_ID",
	} {
		t.Setenv(key, "")
	}
	t.Setenv("HOME", "/home/alice")
	t.Setenv("T3CODE_HOME", "/srv/t3")

	t.Run("flag beats env beats adapter beats detected", func(t *testing.T) {
		t.Setenv("SKILL_LOG_REPO", "env-repo")
		t.Setenv("SKILL_LOG_MODEL", "env/model")
		t.Setenv("SKILL_LOG_HARNESS", "env-harness")
		t.Setenv("SKILL_LOG_PARENT", "env-parent")
		t.Setenv("SKILL_LOG_T3_THREAD", "env-thread")
		t.Setenv("OPENCODE_SESSION_ID", "oc-sess-1")

		flags := map[string]string{
			"repo":    "flag-repo",
			"model":   "   ", // whitespace-only falls through to env
			"machine": "flag-host",
		}
		detected := Detected{
			Repo:     "detected-repo",
			Worktree: "/srv/t3/worktrees/proj-x/wt-1",
		}

		ctx, err := ResolveContext(flags, []string{"opencode,t3"}, detected)
		if err != nil {
			t.Fatalf("ResolveContext error: %v", err)
		}
		if ctx.Repo != "flag-repo" {
			t.Errorf("Repo = %q, want flag-repo", ctx.Repo)
		}
		if ctx.Model != "env/model" {
			t.Errorf("Model = %q, want env/model", ctx.Model)
		}
		if ctx.Harness != "env-harness" {
			t.Errorf("Harness = %q, want env-harness", ctx.Harness)
		}
		if ctx.Session != "oc-sess-1" {
			t.Errorf("Session = %q, want oc-sess-1", ctx.Session)
		}
		if ctx.Project != "proj-x" {
			t.Errorf("Project = %q, want proj-x", ctx.Project)
		}
		if ctx.Worktree != "/srv/t3/worktrees/proj-x/wt-1" {
			t.Errorf("Worktree = %q, want detected worktree", ctx.Worktree)
		}
		if ctx.Parent != "env-parent" {
			t.Errorf("Parent = %q, want env-parent", ctx.Parent)
		}
		if ctx.T3Thread != "env-thread" {
			t.Errorf("T3Thread = %q, want env-thread", ctx.T3Thread)
		}
		if ctx.Machine != "flag-host" {
			t.Errorf("Machine = %q, want flag-host", ctx.Machine)
		}
	})

	t.Run("adapters are opt-in and SKILL_LOG_MACHINE is inert", func(t *testing.T) {
		t.Setenv("OPENCODE_SESSION_ID", "oc-sess-ignored")
		t.Setenv("SKILL_LOG_MACHINE", "ignored-machine")

		detected := Detected{
			Repo:     "detected-repo",
			Worktree: "/srv/t3/worktrees/proj-x/wt-1",
		}
		ctx, err := ResolveContext(map[string]string{}, nil, detected)
		if err != nil {
			t.Fatalf("ResolveContext error: %v", err)
		}
		if ctx.Session != "" {
			t.Errorf("Session = %q, want empty without opencode adapter", ctx.Session)
		}
		if ctx.Harness != "" {
			t.Errorf("Harness = %q, want empty without adapter", ctx.Harness)
		}
		if ctx.Project != "" {
			t.Errorf("Project = %q, want empty without t3 adapter", ctx.Project)
		}
		if ctx.Repo != "detected-repo" {
			t.Errorf("Repo = %q, want detected-repo", ctx.Repo)
		}
		if ctx.Machine == "" || ctx.Machine == "ignored-machine" {
			t.Errorf("Machine = %q, want host's own hostname (not SKILL_LOG_MACHINE)", ctx.Machine)
		}
	})
}
