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
		{Kind: "app", Columns: []string{"title", "path"}, Actions: []ActionSpec{action(t, "Open", "spout/open", "{path}")}},
		{Kind: "proc", Columns: []string{"title", "subtitle", "keywords", "accessories", "pid", "name"}, Actions: []ActionSpec{
			action(t, "Quit {title}", "o/kill", "{pid}", "TERM"),
			action(t, "Copy {subtitle}", "spout/copy-to-clipboard", "{name}"),
		}},
		{Kind: "note", Columns: []string{"text", "title"}, Actions: []ActionSpec{action(t, "Show", "spout/detail", "{text}", "{title}")}},
		{Kind: "doc", Columns: []string{"title", "detail"}, Actions: []ActionSpec{action(t, "Show", "spout/detail", "{detail}")}},
	}
	// A two-byte rune straddles the limit, so the cut falls before it.
	long := strings.Repeat("é", maxDetailBytes)
	cut := long[:maxDetailBytes-len("…")-1] + "…"
	open := Action{Title: "Open", Command: "spout/open", Args: []string{"/Applications/Safari.app"}}
	tests := []struct {
		line string
		want Item
		// err is part of the reason the line is not an Item, if it is not.
		err string
	}{
		{"app\tSafari\t/Applications/Safari.app", Item{Kind: "app", Title: "Safari", Args: []string{"/Applications/Safari.app"},
			Actions: []Action{open}}, ""},
		{"proc\tsleep\tpid 1\t1\t0% CPU\t1\tsleep", Item{Kind: "proc", Title: "sleep", Subtitle: "pid 1", Keywords: "1", Accessories: "0% CPU",
			Args: []string{"1", "sleep"}, Actions: []Action{
				{Title: "Quit sleep", Command: "o/kill", Args: []string{"1", "TERM"}},
				{Title: "Copy pid 1", Command: "spout/copy-to-clipboard", Args: []string{"sleep"}},
			}}, ""},
		{"note\tline one\\nline two\\ttab\\\\n\tmsg", Item{Kind: "note", Title: "msg", Args: []string{"line one\nline two\ttab\\n"},
			Actions: []Action{{Title: "Show", Command: "spout/detail", Args: []string{"line one\nline two\ttab\\n", "msg"}}}}, ""},
		{"note\t\t\x1b[2mdim\x1b[0m two\\nlines", Item{Kind: "note", Title: "dim two lines", Args: []string{""},
			Actions: []Action{{Title: "Show", Command: "spout/detail", Args: []string{"", "dim two lines"}}}}, ""},
		{"doc\tREADME\t# Title\r\\n\\n\x1b[1mbold\x1b[0m\\tcell  ", Item{Kind: "doc", Title: "README", Detail: "# Title\n\nbold\tcell",
			Actions: []Action{{Title: "Show", Command: "spout/detail", Args: []string{"# Title\n\nbold\tcell"}}}}, ""},
		{"doc\tlong\t" + long, Item{Kind: "doc", Title: "long", Detail: cut,
			Actions: []Action{{Title: "Show", Command: "spout/detail", Args: []string{cut}}}}, ""},
		{"proc\tsleep\tpid 1\t1\t0%\t1", Item{}, "it has 5 columns after the kind, but @spout.item proc title subtitle keywords accessories pid name declares 6"},
		{"app\tSafari\t/Applications/Safari.app\textra", Item{}, "it has 3 columns after the kind, but @spout.item app title path declares 2"},
		{"app\tSafari", Item{}, "declares 2"},
		{"app\t\t/x", Item{}, "its title is empty"},
		{"other\tx", Item{}, `kind "other" is not declared`},
		{"no tabs here", Item{}, "it has no tab"},
		{"\ttitle\targ", Item{}, `kind "" is not declared`},
	}
	for _, tt := range tests {
		got, err := parseLine(tt.line, specs)
		if (err == nil) != (tt.err == "") || (err != nil && !strings.Contains(err.Error(), tt.err)) || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseLine(%q) = %#v, %v; want %#v, %q", tt.line, got, err, tt.want, tt.err)
		}
	}
}

func TestParseOutput(t *testing.T) {
	specs := []ItemSpec{{Kind: "a", Columns: []string{"title", "x"}, Actions: []ActionSpec{action(t, "Show", "spout/detail", "{x}")}}}
	items, bad := parseOutput("a\tA\t\r\n\n  \na\tB\tx\nb\tB\nSwitched to branch main\n", specs)
	if len(items) != 2 || items[0].Kind != "a" || items[1].Args[0] != "x" {
		t.Errorf("items = %#v", items)
	}
	if len(bad) != 2 || bad[0].number != 5 || bad[0].text != "b\tB" || bad[1].number != 6 || bad[1].text != "Switched to branch main" {
		t.Errorf("bad = %#v", bad)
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
