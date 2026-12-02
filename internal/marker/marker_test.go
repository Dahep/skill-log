package marker

import "testing"

func TestFormatAndLabels(t *testing.T) {
	tests := []struct {
		m     Marker
		text  string
		label string
	}{
		{Marker{Machine: "box", Kind: Invocation, ID: 7}, "box#7", "invocation"},
		{Marker{Machine: "box", Kind: Error, ID: 12}, "box#e12", "error"},
		{Marker{Machine: "box", Kind: Signature, ID: 3}, "box#s3", "signature"},
	}
	for _, tc := range tests {
		if got := Format(tc.m.Machine, tc.m.Kind, tc.m.ID); got != tc.text {
			t.Errorf("Format(%+v) = %q, want %q", tc.m, got, tc.text)
		}
		if got := tc.m.Text(); got != tc.text {
			t.Errorf("Marker.Text() = %q, want %q", got, tc.text)
		}
		if got := tc.m.Kind.Label(); got != tc.label {
			t.Errorf("Kind.Label() = %q, want %q", got, tc.label)
		}
	}
}

func TestParse(t *testing.T) {
	valid := []struct {
		in   string
		want Marker
	}{
		{"host#1", Marker{Machine: "host", Kind: Invocation, ID: 1}},
		{"host#e42", Marker{Machine: "host", Kind: Error, ID: 42}},
		{"host#s99", Marker{Machine: "host", Kind: Signature, ID: 99}},
		{"  my-box #2000000000  ", Marker{Machine: "my-box", Kind: Invocation, ID: 2_000_000_000}},
	}
	for _, tc := range valid {
		got, ok := Parse(tc.in)
		if !ok || got != tc.want {
			t.Errorf("Parse(%q) = (%+v, %v), want (%+v, true)", tc.in, got, ok, tc.want)
		}
	}

	invalid := []string{
		"",
		"host",
		"#1",
		"   #1",
		"host#",
		"host#0",
		"host#e0",
		"host#s0",
		"host#e",
		"host#s",
		"host#x5",
		"host#-1",
		"host#1a",
		"host#2000000001",
		"host#999999999999999999999",
	}
	for _, in := range invalid {
		if got, ok := Parse(in); ok {
			t.Errorf("Parse(%q) = (%+v, true), want (_, false)", in, got)
		}
	}
}

func TestParseRef(t *testing.T) {
	valid := []struct {
		in   string
		kind Kind
		id   int64
	}{
		{"1", Invocation, 1},
		{"e7", Error, 7},
		{"s15", Signature, 15},
		{"  e2000000000 ", Error, 2_000_000_000},
	}
	for _, tc := range valid {
		kind, id, ok := ParseRef(tc.in)
		if !ok || kind != tc.kind || id != tc.id {
			t.Errorf("ParseRef(%q) = (%v, %d, %v), want (%v, %d, true)", tc.in, kind, id, ok, tc.kind, tc.id)
		}
	}

	invalid := []string{"", "0", "e0", "s0", "e", "s", "x5", "-1", "2000000001", "host#1"}
	for _, in := range invalid {
		if kind, id, ok := ParseRef(in); ok {
			t.Errorf("ParseRef(%q) = (%v, %d, true), want (_, _, false)", in, kind, id)
		}
	}
}

func TestScanLines(t *testing.T) {
	input := "\nbox#1\n  \nnot-a-marker\nbox#e2\nbox#x3\nbox#s4\n"
	markers, bad := ScanLines(input)

	wantMarkers := []Marker{
		{Machine: "box", Kind: Invocation, ID: 1},
		{Machine: "box", Kind: Error, ID: 2},
		{Machine: "box", Kind: Signature, ID: 4},
	}
	if len(markers) != len(wantMarkers) {
		t.Fatalf("markers = %+v, want %+v", markers, wantMarkers)
	}
	for i := range wantMarkers {
		if markers[i] != wantMarkers[i] {
			t.Errorf("markers[%d] = %+v, want %+v", i, markers[i], wantMarkers[i])
		}
	}

	wantBad := []BadLine{
		{Line: 4, Text: "not-a-marker"},
		{Line: 6, Text: "box#x3"},
	}
	if len(bad) != len(wantBad) {
		t.Fatalf("bad = %+v, want %+v", bad, wantBad)
	}
	for i := range wantBad {
		if bad[i] != wantBad[i] {
			t.Errorf("bad[%d] = %+v, want %+v", i, bad[i], wantBad[i])
		}
	}
}
