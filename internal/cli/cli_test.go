package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dahep/skill-log/internal/store"
)

func TestRunReturnsExitCodeInProcess(t *testing.T) {
	// Redirect stdout/stderr to avoid noisy test output while proving Run returns
	// exit codes without terminating the process via os.Exit.
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer devNull.Close()

	origOut, origErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = devNull, devNull
	defer func() {
		os.Stdout, os.Stderr = origOut, origErr
	}()

	if got := Run(nil); got != ExitUsage {
		t.Fatalf("Run(nil) = %d, want %d", got, ExitUsage)
	}
	if got := Run([]string{"not-a-verb"}); got != ExitUsage {
		t.Fatalf("Run(unknown verb) = %d, want %d", got, ExitUsage)
	}
	if got := Run([]string{"skills", "audit", "--force"}); got != ExitUsage {
		t.Fatalf("Run(invalid skills flag) = %d, want %d", got, ExitUsage)
	}
	if got := Run([]string{"--version"}); got != ExitOK {
		t.Fatalf("Run(--version) = %d, want %d", got, ExitOK)
	}
}

func TestUnknownVerbHint(t *testing.T) {
	outcome := run([]string{"bogus"})
	if !outcome.Failed || outcome.Failure.Code != ExitUsage {
		t.Fatalf("unexpected outcome: %+v", outcome)
	}
	want := "unknown verb: bogus (run 'skill-log --help' for available verbs)"
	if outcome.Failure.Message != want {
		t.Fatalf("message = %q, want %q", outcome.Failure.Message, want)
	}
}

func TestFlagEqualsSyntax(t *testing.T) {
	var gotSkill, gotProblem, gotSince string
	flags := &flagSet{}
	flags.value("--skill", "a name", func(v string) error { gotSkill = v; return nil })
	flags.value("--problem", "a text", func(v string) error { gotProblem = v; return nil })
	flags.value("--since", "a revision", func(v string) error { gotSince = v; return nil })

	err := flags.parse([]string{"--skill=diagnosing-bugs", "--problem=--help", "--since=HEAD~1"})
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if gotSkill != "diagnosing-bugs" {
		t.Errorf("skill = %q, want %q", gotSkill, "diagnosing-bugs")
	}
	if gotProblem != "--help" {
		t.Errorf("problem = %q, want %q", gotProblem, "--help")
	}
	if gotSince != "HEAD~1" {
		t.Errorf("since = %q, want %q", gotSince, "HEAD~1")
	}

	// Ensure --problem=--help is not mistaken for a help request during dispatch.
	outcome := run([]string{"add", "--skill=demo", "--problem=--help", "--dry-run"})
	if outcome.Failed {
		t.Fatalf("add --problem=--help failed: %+v", outcome)
	}
	if strings.Contains(outcome.Text, "\nusage:\n") {
		t.Fatalf("add --problem=--help triggered help text instead of running add")
	}
}

func TestSkillsSubcommandFlagValidation(t *testing.T) {
	invalidCases := [][]string{
		{"template", "show", "--force"},
		{"template", "show", "--dry-run"},
		{"template", "show", "--dir", "/tmp/x"},
		{"template", "show", "--include-vendored"},
		{"audit", "--force"},
		{"template", "seed", "--dir", "/tmp/x"},
		{"template", "seed", "--dir=/tmp/x"},
		{"template", "seed", "--include-vendored"},
		{"template", "reset", "--template-dir", "/tmp/x"},
		{"template", "reset", "--template-dir=/tmp/x"},
		{"template", "reset", "--include-vendored"},
	}
	for _, args := range invalidCases {
		if _, err := parseSkillsOptions(args); err == nil {
			t.Errorf("parseSkillsOptions(%v) succeeded, want usage error", args)
		}
		outcome := run(append([]string{"skills"}, args...))
		if !outcome.Failed || outcome.Failure.Code != ExitUsage {
			t.Errorf("run(skills %v) = %+v, want exit %d", args, outcome, ExitUsage)
		}
	}

	validCases := []struct {
		args                []string
		wantSub             string
		wantDir             string
		wantTmplDir         string
		wantDryRun          bool
		wantForce           bool
		wantJSON            bool
		wantIncludeVendored bool
	}{
		{
			args:                []string{"audit", "--dir=/tmp/skills", "--template-dir=/tmp/tmpl", "--include-vendored", "--dry-run", "--json"},
			wantSub:             "audit",
			wantDir:             "/tmp/skills",
			wantTmplDir:         "/tmp/tmpl",
			wantDryRun:          true,
			wantJSON:            true,
			wantIncludeVendored: true,
		},
		{
			args:                []string{"adopt", "--dir", "/tmp/skills", "--template-dir", "/tmp/tmpl", "--include-vendored", "--force", "--dry-run", "--json"},
			wantSub:             "adopt",
			wantDir:             "/tmp/skills",
			wantTmplDir:         "/tmp/tmpl",
			wantForce:           true,
			wantDryRun:          true,
			wantJSON:            true,
			wantIncludeVendored: true,
		},
		{
			args:        []string{"template", "show", "--template-dir=/tmp/tmpl", "--json"},
			wantSub:     "template show",
			wantTmplDir: "/tmp/tmpl",
			wantJSON:    true,
		},
		{
			args:       []string{"template", "seed", "--force", "--dry-run", "--json"},
			wantSub:    "template seed",
			wantForce:  true,
			wantDryRun: true,
			wantJSON:   true,
		},
		{
			args:       []string{"template", "reset", "--force", "--dry-run", "--json"},
			wantSub:    "template reset",
			wantForce:  true,
			wantDryRun: true,
			wantJSON:   true,
		},
	}
	for _, tc := range validCases {
		opts, err := parseSkillsOptions(tc.args)
		if err != nil {
			t.Errorf("parseSkillsOptions(%v) failed: %v", tc.args, err)
			continue
		}
		if opts.sub != tc.wantSub || opts.dir != tc.wantDir || opts.templateDir != tc.wantTmplDir ||
			opts.dryRun != tc.wantDryRun || opts.force != tc.wantForce || opts.json != tc.wantJSON ||
			opts.includeVendored != tc.wantIncludeVendored {
			t.Errorf("parseSkillsOptions(%v) = %+v, unexpected fields", tc.args, opts)
		}
	}
}

func TestSkillDirsReturnsErrorOnMissingDir(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := skillDirs(missing); err == nil {
		t.Fatalf("skillDirs(%q) returned nil error, want error", missing)
	}
	outcome := run([]string{"skills", "audit", "--dir=" + missing})
	if !outcome.Failed || outcome.Failure.Code != ExitFailure {
		t.Fatalf("audit missing dir = %+v, want exit %d", outcome, ExitFailure)
	}
	if !strings.Contains(outcome.Failure.Message, "cannot read") {
		t.Fatalf("audit missing dir message = %q, want 'cannot read'", outcome.Failure.Message)
	}
}

func TestShowEmptyMessageUnresolved(t *testing.T) {
	got := showEmptyMessage(store.Filters{Unresolved: true})
	if got != "no invocations match --unresolved" {
		t.Fatalf("showEmptyMessage(unresolved) = %q, want %q", got, "no invocations match --unresolved")
	}

	gotBoth := showEmptyMessage(store.Filters{Skill: "diagnosing-bugs", Unresolved: true})
	wantBoth := "no invocations match --skill diagnosing-bugs and --unresolved"
	if gotBoth != wantBoth {
		t.Fatalf("showEmptyMessage(skill+unresolved) = %q, want %q", gotBoth, wantBoth)
	}

	gotEmpty := showEmptyMessage(store.Filters{})
	if gotEmpty != "no invocations logged yet" {
		t.Fatalf("showEmptyMessage(empty) = %q, want %q", gotEmpty, "no invocations logged yet")
	}
}

func TestTopLevelHelpAlignmentAndExamples(t *testing.T) {
	verbs := buildVerbs()
	help := TopLevelHelp(verbs)

	// Every verb line should align its summary at the same column.
	var summaryCol int
	inVerbs := false
	for _, line := range strings.Split(help, "\n") {
		if line == "verbs:" {
			inVerbs = true
			continue
		}
		if inVerbs {
			if line == "" {
				break
			}
			// Find the start of the summary by matching each verb's summary.
			for _, verb := range verbs {
				if idx := strings.Index(line, verb.Summary); idx >= 0 {
					if summaryCol == 0 {
						summaryCol = idx
					} else if idx != summaryCol {
						t.Errorf("verb %q summary starts at col %d, want %d (line: %q)", verb.Name, idx, summaryCol, line)
					}
					break
				}
			}
		}
	}
	if summaryCol == 0 {
		t.Fatalf("did not find aligned verb lines in TopLevelHelp:\n%s", help)
	}

	for _, want := range []string{
		"  skill-log add --skill ",
		"  skill-log show\n",
		"  skill-log stats\n",
		"  skill-log show --help\n",
		"  skill-log --version\n",
		"  skill-log --help\n",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("TopLevelHelp missing %q", want)
		}
	}
}

func TestMergedNotesDistinguishesArtifactAndTrailer(t *testing.T) {
	artifactNotes := mergedNotes(mergedOutcome{
		artifact: true,
		scan:     mergedScan{malformed: []string{".skill-log/reports/bad.md: bogus"}},
	}, store.MergedResult{}, false)
	if !strings.Contains(artifactNotes, "not a report marker (machine#row): .skill-log/reports/bad.md: bogus") {
		t.Errorf("artifact notes = %q, want report marker wording", artifactNotes)
	}

	trailerNotes := mergedNotes(mergedOutcome{
		artifact: false,
		scan:     mergedScan{malformed: []string{"bogus"}},
	}, store.MergedResult{}, false)
	if !strings.Contains(trailerNotes, "not a Skill-log-Fix marker (machine#row): bogus") {
		t.Errorf("trailer notes = %q, want Skill-log-Fix marker wording", trailerNotes)
	}
}

func TestEmptyHomeRefusedForTemplatesAndStore(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("SKILL_LOG_DB", "")

	for _, args := range [][]string{
		{"skills", "template", "seed", "--dry-run"},
		{"skills", "template", "reset", "--force", "--dry-run"},
		{"show"},
		{"add", "--skill", "demo"},
	} {
		out := run(args)
		if !out.Failed || out.Failure.Code != ExitFailure {
			t.Errorf("run(%v) = %+v, want Failed with ExitFailure", args, out)
		}
	}
}

func TestParseReportLogHandlesMergeCommits(t *testing.T) {
	// `git log -c --name-only -z --format=%x1e%H%x00%ct` emits an extra NUL
	// before paths on merge commits that modified a file.
	raw := "\x1e31cc0e48\x00200\x00\x00.skill-log/reports/a.md\x00" +
		"\x1efb045b71\x00100\x00\n.skill-log/reports/a.md\x00.skill-log/reports/b.md\x00"
	present := map[string]bool{
		".skill-log/reports/a.md": true,
		".skill-log/reports/b.md": true,
	}
	got := parseReportLog(raw, present)
	if got[".skill-log/reports/a.md"].commit != "31cc0e48" {
		t.Errorf("a.md commit = %q, want merge commit 31cc0e48", got[".skill-log/reports/a.md"].commit)
	}
	if got[".skill-log/reports/b.md"].commit != "fb045b71" {
		t.Errorf("b.md commit = %q, want parent commit fb045b71", got[".skill-log/reports/b.md"].commit)
	}
}

func TestSkillsAuditAndAdoptExpandTildeDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	skillDir := filepath.Join(home, "my-skills", "demo")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: demo\n---\n\n# Demo\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	auditOut := run([]string{"skills", "audit", "--dir", "~/my-skills"})
	if !strings.Contains(auditOut.Text, "missing  demo") {
		t.Fatalf("audit --dir ~/my-skills text = %q, want missing demo", auditOut.Text)
	}

	adoptOut := run([]string{"skills", "adopt", "--dir", "~/my-skills", "--dry-run"})
	if adoptOut.Failed {
		t.Fatalf("adopt --dir ~/my-skills failed: %+v", adoptOut)
	}
	if !strings.Contains(adoptOut.Text, "appended  missing  demo") {
		t.Errorf("adopt --dir ~/my-skills text = %q, want appended missing demo", adoptOut.Text)
	}
}
