package spout

import (
	"reflect"
	"testing"
)

func TestParseLine(t *testing.T) {
	specs := []ItemSpec{
		{Command: "spout/open", Fields: []string{"title"}},
		{Command: "o/proc", Fields: []string{"title", "subtitle", "keywords", "accessories"}},
		{Command: "spout/detail", Fields: []string{"title"}},
	}
	tests := []struct {
		line       string
		want       Item
		undeclared string
		ok         bool
	}{
		{"spout/open\tSafari\t/Applications/Safari.app", Item{Command: "spout/open", Title: "Safari", Args: []string{"/Applications/Safari.app"}}, "", true},
		{"o/proc\tsleep\tpid 1\t1\t0% CPU\t1\tsleep", Item{Command: "o/proc", Title: "sleep", Subtitle: "pid 1", Keywords: "1", Accessories: "0% CPU", Args: []string{"1", "sleep"}}, "", true},
		{"o/proc\tsleep\t\t\t", Item{Command: "o/proc", Title: "sleep"}, "", true},
		{"spout/detail\tmsg\tline one\\nline two\\ttab\\\\n", Item{Command: "spout/detail", Title: "msg", Args: []string{"line one\nline two\ttab\\n"}}, "", true},
		{"spout/open\t\x1b[2mdim\x1b[0m two\\nlines", Item{Command: "spout/open", Title: "dim two lines"}, "", true},
		{"o/proc\tsleep\tpid 1", Item{}, "", false},
		{"spout/open\t\t/x", Item{}, "", false},
		{"o/other\tx", Item{}, "o/other", false},
		{"no tabs here", Item{}, "", false},
		{"\ttitle\targ", Item{}, "", false},
	}
	for _, tt := range tests {
		got, undeclared, ok := parseLine(tt.line, specs)
		if ok != tt.ok || undeclared != tt.undeclared || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseLine(%q) = %#v, %q, %v; want %#v, %q, %v", tt.line, got, undeclared, ok, tt.want, tt.undeclared, tt.ok)
		}
	}
}

func TestParseOutput(t *testing.T) {
	specs := []ItemSpec{{Command: "a/a", Fields: []string{"title"}}}
	items, invalid, undeclared := parseOutput("a/a\tA\r\n\n  \na/a\tB\tx\nb/b\tB\nb/b\tC\nSwitched to branch main\n", specs)
	if len(items) != 2 || items[0].Command != "a/a" || items[1].Args[0] != "x" {
		t.Errorf("items = %#v", items)
	}
	if !reflect.DeepEqual(invalid, []string{"Switched to branch main"}) {
		t.Errorf("invalid = %#v", invalid)
	}
	if !reflect.DeepEqual(undeclared, []string{"b/b"}) {
		t.Errorf("undeclared = %#v", undeclared)
	}
}

func TestSameAs(t *testing.T) {
	a := Item{Command: "o/kill", Title: "Quit", Args: []string{"1", "TERM"}}
	if !a.SameAs(Item{Command: "o/kill", Title: "Other title", Args: []string{"1", "TERM"}}) {
		t.Error("titles should not matter")
	}
	if a.SameAs(Item{Command: "o/kill", Args: []string{"2", "TERM"}}) || a.SameAs(Item{Command: "o/other", Args: a.Args}) {
		t.Error("command and args should matter")
	}
}
