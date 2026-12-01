package format

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitize(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "plain text unchanged",
			in:   "hello world — café",
			want: "hello world — café",
		},
		{
			name: "tab preserved",
			in:   "a\tb\tc",
			want: "a\tb\tc",
		},
		{
			name: "C0 controls replaced with space",
			in:   "a\x00b\x07c\x0ad\x0de\x1b[31mf\x1fg",
			want: "a b c d e [31mf g",
		},
		{
			name: "DEL replaced with space",
			in:   "before\x7fafter",
			want: "before after",
		},
		{
			name: "C1 controls replaced with space",
			in:   "a\u0080b\u009b31mc\u009dtitle\u009fd",
			want: "a b 31mc title d",
		},
		{
			name: "code points just outside C1 preserved",
			in:   "a\u007eb\u00a0c",
			want: "a~b\u00a0c",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Sanitize(tc.in); got != tc.want {
				t.Fatalf("Sanitize(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestShellQuote(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", "''"},
		{"simple", "'simple'"},
		{"with space", "'with space'"},
		{"it's", `'it'\''s'`},
		{"$(rm -rf /)", "'$(rm -rf /)'"},
	}
	for _, tc := range tests {
		if got := ShellQuote(tc.in); got != tc.want {
			t.Errorf("ShellQuote(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFileURI(t *testing.T) {
	uri := FileURI("/tmp/dir with space/a?b#c%25d.md")
	want := "file:/tmp/dir%20with%20space/a%3Fb%23c%2525d.md"
	if uri != want {
		t.Fatalf("FileURI() = %q, want %q", uri, want)
	}
	if !strings.HasPrefix(FileURI("relative/path.txt"), "file:/") {
		t.Fatalf("expected absolute file: URI for relative path, got %q", FileURI("relative/path.txt"))
	}
}

func TestJSONObjectAndStrings(t *testing.T) {
	got := Object(
		Str("cmd", "a <b&c> \"q\" \\ \n\t\x01"),
		Int("count", 42),
		Bool("ok", true),
		Bool("fail", false),
		Raw("items", JSONStrings([]string{"one", "two\"three"})),
	)
	want := `{"cmd":"a <b&c> \"q\" \\ \n\t\u0001","count":42,"ok":true,"fail":false,"items":["one","two\"three"]}`
	if got != want {
		t.Fatalf("Object() = %s, want %s", got, want)
	}

	if empty := JSONStrings(nil); empty != "[]" {
		t.Fatalf("JSONStrings(nil) = %q, want %q", empty, "[]")
	}
}

func TestWriteTextModeDoesNotInheritSymlinkTargetMode(t *testing.T) {
	for _, targetMode := range []os.FileMode{0o777, 0o644} {
		t.Run(targetMode.String(), func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "target.txt")
			if err := os.WriteFile(target, []byte("original"), targetMode); err != nil {
				t.Fatalf("write target: %v", err)
			}
			// Explicit chmod so umask does not mask targetMode.
			if err := os.Chmod(target, targetMode); err != nil {
				t.Fatalf("chmod target: %v", err)
			}
			link := filepath.Join(dir, "planted.txt")
			if err := os.Symlink(target, link); err != nil {
				t.Fatalf("symlink: %v", err)
			}

			if err := WriteTextMode(link, "replaced", 0o600); err != nil {
				t.Fatalf("WriteTextMode: %v", err)
			}

			info, err := os.Lstat(link)
			if err != nil {
				t.Fatalf("lstat link: %v", err)
			}
			if info.Mode()&os.ModeSymlink != 0 {
				t.Fatalf("expected symlink to be replaced by regular file")
			}
			if got := info.Mode().Perm(); got != 0o600 {
				t.Fatalf("mode = %o, want 0600 (must not inherit target mode %o)", got, targetMode)
			}

			// Original symlink target must be untouched.
			orig, err := os.ReadFile(target)
			if err != nil {
				t.Fatalf("read target: %v", err)
			}
			if string(orig) != "original" {
				t.Fatalf("target content = %q, want %q", string(orig), "original")
			}
		})
	}
}

func TestWriteTextModePreservesRegularFileMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing.txt")
	if err := os.WriteFile(path, []byte("old"), 0o640); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatalf("chmod: %v", err)
	}

	if err := WriteTextMode(path, "new", 0o600); err != nil {
		t.Fatalf("WriteTextMode: %v", err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Fatalf("mode = %o, want 0640", got)
	}
}

func TestWriteTextThroughLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.md")
	if err := os.WriteFile(target, []byte("before"), 0o644); err != nil {
		t.Fatalf("write target: %v", err)
	}
	if err := os.Chmod(target, 0o644); err != nil {
		t.Fatalf("chmod target: %v", err)
	}
	link := filepath.Join(dir, "link.md")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	if err := WriteTextThroughLink(link, "after"); err != nil {
		t.Fatalf("WriteTextThroughLink: %v", err)
	}

	linkInfo, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("lstat link: %v", err)
	}
	if linkInfo.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected symlink at %s to be preserved", link)
	}

	targetInfo, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat target: %v", err)
	}
	if got := targetInfo.Mode().Perm(); got != 0o644 {
		t.Fatalf("target mode = %o, want 0644", got)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if string(data) != "after" {
		t.Fatalf("target content = %q, want %q", string(data), "after")
	}
}
