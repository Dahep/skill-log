// Package format holds the small pieces every verb prints: the sanitizer that
// keeps one problem one line, the JSON writer, the file replacement, the tables.
package format

import "strings"

// isControl reports whether a code point is one the tool replaces: C0 below 0x20
// except tab, DEL, and C1 (0x80-0x9F, 8-bit terminal escape controls).
func isControl(code rune) bool {
	if code == 9 {
		return false
	}
	if code < 0x20 {
		return true
	}
	return code == 0x7F || (code >= 0x80 && code <= 0x9F)
}

// ShellQuote returns text as one single-quoted shell word: the one quoting a
// POSIX shell always reads back literally. A value that reaches a shell is a
// word, not text, whatever it carries.
func ShellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

// Sanitize turns every control character into a space, so one problem stays one
// line and cannot inject a terminal escape.
func Sanitize(text string) string {
	var out strings.Builder
	out.Grow(len(text))
	for _, c := range text {
		if isControl(c) {
			out.WriteByte(' ')
			continue
		}
		out.WriteRune(c)
	}
	return out.String()
}
