package document

import (
	"strings"
	"testing"
)

func TestSubstitute(t *testing.T) {
	name := "my skill"
	cmd := "/opt/my tools/skill-log"
	qName := "'my skill'"
	qCmd := "'/opt/my tools/skill-log'"

	tests := []struct {
		name     string
		template string
		want     string
	}{
		{
			name:     "prose stays unquoted",
			template: "Run <command> once for <name> when done.",
			want:     "Run " + cmd + " once for " + name + " when done.",
		},
		{
			name:     "line starting with command is quoted",
			template: "<command> add --skill <name>",
			want:     qCmd + " add --skill " + qName,
		},
		{
			name:     "list item label before command is quoted",
			template: "- **Input**: <command> stats --skill <name>",
			want:     "- **Input**: " + qCmd + " stats --skill " + qName,
		},
		{
			name:     "inline backtick span starting with command is quoted",
			template: "Run `<command> add --skill <name>` and mention <name> in prose.",
			want:     "Run `" + qCmd + " add --skill " + qName + "` and mention " + name + " in prose.",
		},
		{
			name: "fenced backtick code block quotes env var and shell keyword lines",
			template: strings.Join([]string{
				"Before <command> for <name>.",
				"```sh",
				"SKILL_LOG_ADAPTERS=opencode <command> add --skill <name>",
				"if [ -x <command> ]; then <command> add --skill <name>; fi",
				"```",
				"After <command> for <name>.",
			}, "\n"),
			want: strings.Join([]string{
				"Before " + cmd + " for " + name + ".",
				"```sh",
				"SKILL_LOG_ADAPTERS=opencode " + qCmd + " add --skill " + qName,
				"if [ -x " + qCmd + " ]; then " + qCmd + " add --skill " + qName + "; fi",
				"```",
				"After " + cmd + " for " + name + ".",
			}, "\n"),
		},
		{
			name: "fenced tilde code block quotes lines",
			template: strings.Join([]string{
				"~~~bash",
				"FOO=1 <command> add --skill <name>",
				"~~~",
				"Plain <name>.",
			}, "\n"),
			want: strings.Join([]string{
				"~~~bash",
				"FOO=1 " + qCmd + " add --skill " + qName,
				"~~~",
				"Plain " + name + ".",
			}, "\n"),
		},
		{
			name: "4-space indented code block quotes env var and shell keyword lines",
			template: strings.Join([]string{
				"Run:",
				"",
				"    SKILL_LOG_ADAPTERS=opencode <command> add --skill <name>",
				"    if [ -x <command> ]; then <command> add --skill <name>; fi",
				"",
				"When <command> does not exist, skip.",
			}, "\n"),
			want: strings.Join([]string{
				"Run:",
				"",
				"    SKILL_LOG_ADAPTERS=opencode " + qCmd + " add --skill " + qName,
				"    if [ -x " + qCmd + " ]; then " + qCmd + " add --skill " + qName + "; fi",
				"",
				"When " + cmd + " does not exist, skip.",
			}, "\n"),
		},
		{
			name:     "unknown placeholder preserved",
			template: "    <command> add --skill <name> --problem <other>",
			want:     "    " + qCmd + " add --skill " + qName + " --problem <other>",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Substitute(tc.template, name, cmd); got != tc.want {
				t.Fatalf("Substitute() =\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}

func TestValidateTemplate(t *testing.T) {
	if err := ValidateTemplate("usage-log.md", "    <command> add --skill <name>\n"); err != nil {
		t.Fatalf("expected valid usage-log.md, got: %v", err)
	}
	if err := ValidateTemplate("skill-friction-review.md", "Run <command> stats\n"); err != nil {
		t.Fatalf("expected valid skill-friction-review.md, got: %v", err)
	}

	bad := []struct {
		name string
		tpl  string
		want string
	}{
		{"usage-log.md", `run "<command>" add --skill <name>`, "quotes <command>"},
		{"usage-log.md", `run <command> add --skill '<name>'`, "quotes <name>"},
		{"usage-log.md", `run <command> add`, "no <name> placeholder"},
		{"usage-log.md", `for <name> only`, "no <command> add invocation"},
		{"skill-friction-review.md", `just prose`, "no <command> placeholder"},
	}
	for _, tc := range bad {
		err := ValidateTemplate(tc.name, tc.tpl)
		if err == nil {
			t.Errorf("ValidateTemplate(%q, %q) = nil, want error containing %q", tc.name, tc.tpl, tc.want)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("ValidateTemplate(%q, %q) = %q, want substring %q", tc.name, tc.tpl, err.Error(), tc.want)
		}
	}
}

func TestParseClassifyRewrite(t *testing.T) {
	tpl := "    <command> add --skill <name>"
	rendered := Render(tpl, "demo", "/usr/bin/skill-log")

	// Missing
	doc := "# Title\n\nBody text.\n"
	if got := Classify(doc, rendered.TemplateHash, rendered.ContentHash, false); got != StateMissing {
		t.Fatalf("Classify(missing) = %q, want %q", got, StateMissing)
	}
	if got := Classify(doc, rendered.TemplateHash, rendered.ContentHash, true); got != StateVendored {
		t.Fatalf("Classify(vendored) = %q, want %q", got, StateVendored)
	}

	// Rewrite appends when missing, then classifies as OK.
	withBlock := Rewrite(doc, rendered.Text)
	if got := Classify(withBlock, rendered.TemplateHash, rendered.ContentHash, false); got != StateOK {
		t.Fatalf("Classify(ok) = %q, want %q", got, StateOK)
	}

	// Stale when hashes differ from current render.
	other := Render("    <command> add --skill <name>\n# v2", "demo", "/usr/bin/skill-log")
	if got := Classify(withBlock, other.TemplateHash, other.ContentHash, false); got != StateStale {
		t.Fatalf("Classify(stale) = %q, want %q", got, StateStale)
	}

	// Edited when body inside fence changes.
	edited := strings.Replace(withBlock, "demo", "tampered", 1)
	if got := Classify(edited, rendered.TemplateHash, rendered.ContentHash, false); got != StateEdited {
		t.Fatalf("Classify(edited) = %q, want %q", got, StateEdited)
	}

	// Rewrite preserves surrounding text.
	surrounded := "before\n" + withBlock + "after\n"
	rewritten := Rewrite(surrounded, other.Text)
	if !strings.HasPrefix(rewritten, "before\n# Title\n\nBody text.\n") || !strings.HasSuffix(rewritten, "after\n") {
		t.Fatalf("Rewrite did not preserve surrounding text:\n%s", rewritten)
	}
	if got := Classify(rewritten, other.TemplateHash, other.ContentHash, false); got != StateOK {
		t.Fatalf("Classify(rewritten) = %q, want %q", got, StateOK)
	}
}

func TestParseOrphanAndCodeFence(t *testing.T) {
	tpl := "    <command> add --skill <name>"
	rendered := Render(tpl, "demo", "/usr/bin/skill-log")

	// Orphan opening fence: classified as edited, rewritten from fence start.
	orphan := "# Doc\n" + FenceOpen + " template=0000000000000000 hash=0000000000000000 -->\nbody without close\n"
	parsed := Parse(orphan)
	if !parsed.Orphan || parsed.Block != nil {
		t.Fatalf("expected orphan parse, got %+v", parsed)
	}
	if got := Classify(orphan, rendered.TemplateHash, rendered.ContentHash, false); got != StateEdited {
		t.Fatalf("Classify(orphan) = %q, want %q", got, StateEdited)
	}
	fixed := Rewrite(orphan, rendered.Text)
	if got := Classify(fixed, rendered.TemplateHash, rendered.ContentHash, false); got != StateOK {
		t.Fatalf("Classify(fixed orphan) = %q, want %q", got, StateOK)
	}

	// Fence inside a markdown code block is documentation, not a live fence.
	inCode := "# Doc\n```md\n" + rendered.Text + "```\n"
	if p := Parse(inCode); p.Block != nil || p.Orphan {
		t.Fatalf("fence inside code block must be ignored, got %+v", p)
	}
	if got := Classify(inCode, rendered.TemplateHash, rendered.ContentHash, false); got != StateMissing {
		t.Fatalf("Classify(inCode) = %q, want %q", got, StateMissing)
	}
}

func TestIsVendored(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want bool
	}{
		{
			name: "vendored via metadata.source",
			doc:  "---\nname: foo\nmetadata:\n  source: https://example.com\n---\nbody\n",
			want: true,
		},
		{
			name: "top-level source is not vendored",
			doc:  "---\nname: foo\nsource: https://example.com\n---\nbody\n",
			want: false,
		},
		{
			name: "metadata closed by next top-level key",
			doc:  "---\nmetadata:\n  author: alice\nother:\n  source: https://example.com\n---\n",
			want: false,
		},
		{
			name: "invalid opening delimiter ----",
			doc:  "----\nmetadata:\n  source: https://example.com\n---\n",
			want: false,
		},
		{
			name: "invalid opening delimiter ---foo",
			doc:  "---foo\nmetadata:\n  source: https://example.com\n---\n",
			want: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsVendored(tc.doc); got != tc.want {
				t.Fatalf("IsVendored() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFrontmatterName(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		want string
	}{
		{
			name: "unquoted top-level name",
			doc:  "---\nname: my-skill\n---\n",
			want: "my-skill",
		},
		{
			name: "double-quoted top-level name",
			doc:  "---\nname: \"my skill\"\n---\n",
			want: "my skill",
		},
		{
			name: "single-quoted top-level name",
			doc:  "---\nname: 'my skill'\n---\n",
			want: "my skill",
		},
		{
			name: "ignores nested metadata.name when no top-level name",
			doc:  "---\nmetadata:\n  name: nested-name\n---\n",
			want: "",
		},
		{
			name: "prefers top-level name over earlier nested metadata.name",
			doc:  "---\nmetadata:\n  name: nested-name\nname: top-level\n---\n",
			want: "top-level",
		},
		{
			name: "ignores tab-indented name",
			doc:  "---\nmetadata:\n\tname: tab-nested\n---\n",
			want: "",
		},
		{
			name: "rejects opening ----",
			doc:  "----\nname: bad\n---\n",
			want: "",
		},
		{
			name: "rejects opening ---foo",
			doc:  "---foo\nname: bad\n---\n",
			want: "",
		},
		{
			name: "rejects unclosed frontmatter",
			doc:  "---\nname: unclosed\n",
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := FrontmatterName(tc.doc); got != tc.want {
				t.Fatalf("FrontmatterName() = %q, want %q", got, tc.want)
			}
		})
	}
}
