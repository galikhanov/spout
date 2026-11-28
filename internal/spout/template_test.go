package spout

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitWords(t *testing.T) {
	tests := map[string][]string{
		`a b  c`:                    {"a", "b", "c"},
		`"Quit {title}" o/kill {1}`: {"Quit {title}", "o/kill", "{1}"},
		`'it''s' "a \"b\"" c\ d`:    {"its", `a "b"`, "c d"},
		`'no \escape' ""`:           {`no \escape`, ""},
		"tab\tseparated":            {"tab", "separated"},
		``:                          nil,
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
	it := Item{Title: "sleep", Subtitle: "pid 7", Args: []string{"7", "/bin/sleep"}}
	tests := map[string]string{
		"Quit {title} ({1})":     "Quit sleep (7)",
		"{2}":                    "/bin/sleep",
		"{{literal}} {subtitle}": "{literal} pid 7",
		"{keywords}":             "",
		"plain":                  "plain",
	}
	for in, want := range tests {
		tm, err := parseTemplate(in)
		if err != nil {
			t.Fatalf("parseTemplate(%q): %v", in, err)
		}
		if got := tm.render(it); got != want {
			t.Errorf("render(%q) = %q, want %q", in, got, want)
		}
	}
	if tm, _ := parseTemplate("{1}-{3}"); tm.maxArg() != 3 {
		t.Errorf("maxArg = %d", tm.maxArg())
	}
	if tm, _ := parseTemplate("{@}"); !tm.allArgs {
		t.Error("{@} alone stands for all arguments")
	}
	for in, want := range map[string]string{
		"a{@}":     "whole argument",
		"{0}":      "unknown placeholder",
		"{01}":     "unknown placeholder",
		"{colour}": "unknown placeholder",
		"{title":   "unclosed {",
		"title}":   "unmatched }",
	} {
		if _, err := parseTemplate(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("parseTemplate(%q) error = %v, want %q", in, err, want)
		}
	}
}
