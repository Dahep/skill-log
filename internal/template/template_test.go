package template

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Dahep/skill-log/internal/assets"
	"github.com/Dahep/skill-log/internal/format"
)

func TestResolveDir(t *testing.T) {
	t.Setenv("HOME", "/home/alice")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("SKILL_LOG_TEMPLATE_DIR", "")

	if got, want := ResolveDir(""), "/home/alice/.config/skill-log/templates"; got != want {
		t.Errorf("ResolveDir default = %q, want %q", got, want)
	}

	t.Setenv("SKILL_LOG_TEMPLATE_DIR", "  ~/env-templates  ")
	if got, want := ResolveDir(""), "/home/alice/env-templates"; got != want {
		t.Errorf("ResolveDir env with tilde = %q, want %q", got, want)
	}

	if got, want := ResolveDir(" ~/flag-templates "), "/home/alice/flag-templates"; got != want {
		t.Errorf("ResolveDir flag with tilde = %q, want %q", got, want)
	}

	if got, want := ResolveDir("~"), "/home/alice"; got != want {
		t.Errorf("ResolveDir bare tilde = %q, want %q", got, want)
	}
}

func TestResolvedCommand(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	want := format.ResolvePath(exe)
	if want == "" {
		want = exe
	}

	// Even when os.Args[0] is a bogus relative name, ResolvedCommand should
	// resolve via os.Executable().
	origArgs0 := os.Args[0]
	os.Args[0] = "not-a-real-binary-name"
	t.Cleanup(func() { os.Args[0] = origArgs0 })

	if got := ResolvedCommand(); got != want {
		t.Errorf("ResolvedCommand() = %q, want %q", got, want)
	}
}

func TestLoadValidated(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_STATE_HOME", filepath.Join(tmp, "state"))
	t.Setenv("HOME", tmp)

	t.Run("shipped fallback", func(t *testing.T) {
		emptyDir := filepath.Join(tmp, "empty-templates")
		tpl, err := LoadValidated("usage-log.md", emptyDir)
		if err != nil {
			t.Fatalf("LoadValidated shipped failed: %v", err)
		}
		if tpl.Source != "shipped" {
			t.Errorf("Source = %q, want shipped", tpl.Source)
		}
		if tpl.Content == "" || tpl.Hash == "" {
			t.Errorf("expected non-empty Content and Hash")
		}
		if tpl.Moved {
			t.Errorf("expected Moved=false for shipped template")
		}
	})

	t.Run("valid user override and seeded moved detection", func(t *testing.T) {
		overrideDir := filepath.Join(tmp, "user-templates")
		if err := os.MkdirAll(overrideDir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		shipped, err := assets.Shipped("usage-log.md")
		if err != nil {
			t.Fatalf("assets.Shipped: %v", err)
		}
		overridePath := filepath.Join(overrideDir, "usage-log.md")
		if err := os.WriteFile(overridePath, []byte(shipped+"\n"), 0o644); err != nil {
			t.Fatalf("write override: %v", err)
		}
		if err := WriteSeeded("usage-log.md", "stale-hash"); err != nil {
			t.Fatalf("WriteSeeded: %v", err)
		}
		t.Cleanup(func() { ClearSeeded("usage-log.md") })

		tpl, err := LoadValidated("usage-log.md", overrideDir)
		if err != nil {
			t.Fatalf("LoadValidated override failed: %v", err)
		}
		if tpl.Source != overridePath {
			t.Errorf("Source = %q, want %q", tpl.Source, overridePath)
		}
		if !tpl.Moved {
			t.Errorf("expected Moved=true when seeded hash differs from shipped hash")
		}
	})

	t.Run("invalid override fails validation", func(t *testing.T) {
		badDir := filepath.Join(tmp, "bad-templates")
		if err := os.MkdirAll(badDir, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(badDir, "usage-log.md"), []byte("broken template without placeholders\n"), 0o644); err != nil {
			t.Fatalf("write bad template: %v", err)
		}
		if _, err := LoadValidated("usage-log.md", badDir); err == nil {
			t.Fatalf("expected validation error for broken template override")
		}
	})

	t.Run("unknown template fails", func(t *testing.T) {
		if _, err := LoadValidated("does-not-exist.md", ""); err == nil {
			t.Fatalf("expected error for unknown template name")
		}
	})
}
