package spout

import (
	"reflect"
	"testing"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		line string
		want Item
		ok   bool
	}{
		{"spout/open\tSafari\t/Applications/Safari.app", Item{"spout/open", "Safari", []string{"/Applications/Safari.app"}}, true},
		{"gh/prs\t\towner/repo", Item{"gh/prs", "", []string{"owner/repo"}}, true},
		{"spout/show\tmsg\tline one\\nline two\\ttab\\\\n", Item{"spout/show", "msg", []string{"line one\nline two\ttab\\n"}}, true},
		{"cmd\tonly display", Item{"cmd", "only display", nil}, true},
		{"no tabs here", Item{}, false},
		{"\tdisplay\targ", Item{}, false},
	}
	for _, tt := range tests {
		got, ok := ParseLine(tt.line)
		if ok != tt.ok || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("ParseLine(%q) = %#v, %v; want %#v, %v", tt.line, got, ok, tt.want, tt.ok)
		}
	}
}

func TestParseOutput(t *testing.T) {
	items, invalid := ParseOutput("a\tA\r\n\n  \nb\tB\tx\nSwitched to branch main\n")
	if len(items) != 2 || items[0].Command != "a" || items[1].Args[0] != "x" {
		t.Errorf("items = %#v", items)
	}
	if !reflect.DeepEqual(invalid, []string{"Switched to branch main"}) {
		t.Errorf("invalid = %#v", invalid)
	}
}

func TestLabel(t *testing.T) {
	tests := []struct {
		item Item
		want string
	}{
		{Item{"c", "Shown", []string{"arg"}}, "Shown"},
		{Item{"c", "", []string{"arg"}}, "arg"},
		{Item{"c", "", nil}, "c"},
		{Item{"c", "two\nlines\tand tab", nil}, "two lines and tab"},
	}
	for _, tt := range tests {
		if got := tt.item.Label(); got != tt.want {
			t.Errorf("%#v.Label() = %q; want %q", tt.item, got, tt.want)
		}
	}
}

func TestLineRoundTrip(t *testing.T) {
	in := Item{Command: "a/b", Display: "x\ty", Args: []string{`back\slash`, "two\nlines", ""}}
	out, ok := ParseLine(in.Line())
	if !ok || out.Command != in.Command || out.Display != in.Display || len(out.Args) != 3 ||
		out.Args[0] != in.Args[0] || out.Args[1] != in.Args[1] || out.Args[2] != "" {
		t.Errorf("round trip: %#v", out)
	}
}
