package spout

import (
	"reflect"
	"strings"
	"testing"
)

// action parses one @spout.action title and arguments, failing the test on error.
func action(t *testing.T, title, command string, args ...string) ActionSpec {
	t.Helper()
	a := ActionSpec{Command: command}
	var err error
	if a.Title, err = parseTemplate(title); err != nil {
		t.Fatal(err)
	}
	for _, s := range args {
		tm, err := parseTemplate(s)
		if err != nil {
			t.Fatal(err)
		}
		a.Args = append(a.Args, tm)
	}
	return a
}

func TestParseLine(t *testing.T) {
	specs := []ItemSpec{
		{Kind: "app", Fields: []string{"title"}, Actions: []ActionSpec{action(t, "Open", "spout/open", "{1}")}},
		{Kind: "proc", Fields: []string{"title", "subtitle", "keywords", "accessories"}, Actions: []ActionSpec{
			action(t, "Quit {title}", "o/kill", "{1}", "TERM"),
			action(t, "Copy {subtitle}", "spout/copy-to-clipboard", "{@}"),
		}},
		{Kind: "note", Fields: []string{"title"}, Actions: []ActionSpec{action(t, "Show", "spout/detail", "{title}")}},
		{Kind: "doc", Fields: []string{"title", "detail"}, Actions: []ActionSpec{action(t, "Show", "spout/detail", "{detail}")}},
	}
	// A two-byte rune straddles the limit, so the cut falls before it.
	long := strings.Repeat("é", maxDetailBytes)
	cut := long[:maxDetailBytes-len("…")-1] + "…"
	open := Action{Title: "Open", Command: "spout/open", Args: []string{"/Applications/Safari.app"}}
	tests := []struct {
		line       string
		want       Item
		undeclared string
		ok         bool
	}{
		{"app\tSafari\t/Applications/Safari.app", Item{Kind: "app", Title: "Safari", Args: []string{"/Applications/Safari.app"},
			Actions: []Action{open}}, "", true},
		{"proc\tsleep\tpid 1\t1\t0% CPU\t1\tsleep", Item{Kind: "proc", Title: "sleep", Subtitle: "pid 1", Keywords: "1", Accessories: "0% CPU",
			Args: []string{"1", "sleep"}, Actions: []Action{
				{Title: "Quit sleep", Command: "o/kill", Args: []string{"1", "TERM"}},
				{Title: "Copy pid 1", Command: "spout/copy-to-clipboard", Args: []string{"1", "sleep"}},
			}}, "", true},
		{"note\tmsg\tline one\\nline two\\ttab\\\\n", Item{Kind: "note", Title: "msg", Args: []string{"line one\nline two\ttab\\n"},
			Actions: []Action{{Title: "Show", Command: "spout/detail", Args: []string{"msg"}}}}, "", true},
		{"note\t\x1b[2mdim\x1b[0m two\\nlines", Item{Kind: "note", Title: "dim two lines",
			Actions: []Action{{Title: "Show", Command: "spout/detail", Args: []string{"dim two lines"}}}}, "", true},
		{"doc\tREADME\t# Title\r\\n\\n\x1b[1mbold\x1b[0m\\tcell  ", Item{Kind: "doc", Title: "README", Detail: "# Title\n\nbold\tcell",
			Actions: []Action{{Title: "Show", Command: "spout/detail", Args: []string{"# Title\n\nbold\tcell"}}}}, "", true},
		{"doc\tlong\t" + long, Item{Kind: "doc", Title: "long", Detail: cut,
			Actions: []Action{{Title: "Show", Command: "spout/detail", Args: []string{cut}}}}, "", true},
		{"proc\tsleep\t\t\t", Item{}, "", false}, // every field, but no argument for Quit's {1}
		{"proc\tsleep\tpid 1\t1\t0%", Item{}, "", false},
		{"app\tSafari", Item{}, "", false},
		{"app\t\t/x", Item{}, "", false},
		{"other\tx", Item{}, "other", false},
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
	specs := []ItemSpec{{Kind: "a", Fields: []string{"title"}, Actions: []ActionSpec{action(t, "Show", "spout/detail")}}}
	items, invalid, undeclared := parseOutput("a\tA\r\n\n  \na\tB\tx\nb\tB\nb\tC\nSwitched to branch main\n", specs)
	if len(items) != 2 || items[0].Kind != "a" || items[1].Args[0] != "x" {
		t.Errorf("items = %#v", items)
	}
	if !reflect.DeepEqual(invalid, []string{"Switched to branch main"}) {
		t.Errorf("invalid = %#v", invalid)
	}
	if !reflect.DeepEqual(undeclared, []string{"b"}) {
		t.Errorf("undeclared = %#v", undeclared)
	}
}

func TestSameAs(t *testing.T) {
	a := Item{Kind: "proc", Title: "Quit", Args: []string{"1", "TERM"}}
	if !a.SameAs(Item{Kind: "proc", Title: "Other title", Args: []string{"1", "TERM"}}) {
		t.Error("titles should not matter")
	}
	if a.SameAs(Item{Kind: "proc", Args: []string{"2", "TERM"}}) || a.SameAs(Item{Kind: "other", Args: a.Args}) {
		t.Error("kind and args should matter")
	}
}
