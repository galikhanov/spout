package spout

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitWords(t *testing.T) {
	tests := map[string][]string{
		`a b  c`:                      {"a", "b", "c"},
		`"Quit {title}" o/kill {pid}`: {"Quit {title}", "o/kill", "{pid}"},
		`'it''s' "a \"b\"" c\ d`:      {"its", `a "b"`, "c d"},
		`'no \escape' ""`:             {`no \escape`, ""},
		"tab\tseparated":              {"tab", "separated"},
		``:                            nil,
	}
	for in, want := range tests {
		got, err := splitWords(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("splitWords(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{`"open`, `'open`, `trailing\`} {
		if _, err := splitWords(in); err == nil {
			t.Errorf("splitWords(%q) should fail", in)
		}
	}
}

func TestTemplate(t *testing.T) {
	columns := map[string]string{"title": "sleep", "subtitle": "pid 7", "keywords": "", "pid": "7", "path": "/bin/sleep"}
	value := func(c string) string { return columns[c] }
	tests := map[string]string{
		"Quit {title} ({pid})":   "Quit sleep (7)",
		"{path}":                 "/bin/sleep",
		"{{literal}} {subtitle}": "{literal} pid 7",
		"{keywords}":             "",
		"plain":                  "plain",
	}
	for in, want := range tests {
		tm, err := parseTemplate(in)
		if err != nil {
			t.Fatalf("parseTemplate(%q): %v", in, err)
		}
		if got := tm.render(value); got != want {
			t.Errorf("render(%q) = %q, want %q", in, got, want)
		}
	}
	if tm, _ := parseTemplate("{pid}-{title}-{pid}"); !reflect.DeepEqual(tm.columns(), []string{"pid", "title", "pid"}) {
		t.Errorf("columns = %q", tm.columns())
	}
	for in, want := range map[string]string{
		"{}":      "is not a column name",
		"{Title}": "is not a column name",
		"{a b}":   "is not a column name",
		"{title":  "unclosed {",
		"title}":  "unmatched }",
	} {
		if _, err := parseTemplate(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("parseTemplate(%q) error = %v, want %q", in, err, want)
		}
	}
}
