package spout

import (
	"strings"
	"testing"
)

func TestExecute(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "t/items/main.sh", "# @spout.items spout/show\n"+`printf 'spout/show\tHello %s\tworld\n' "$1"`+"\n")
	writeScript(t, dir, "t/undeclared/main.sh", "# @spout.items spout/show\n"+`printf 'spout/show\ta\nt/other\tb\nt/other\tc\n'`+"\n")
	writeScript(t, dir, "t/confirm-ok/main.sh", "# @spout.items spout/confirm t/done\n"+`printf 'spout/confirm\tDo it\tt/done\tx\n'`+"\n")
	writeScript(t, dir, "t/confirm-bad/main.sh", "# @spout.items spout/confirm\n"+`printf 'spout/confirm\tDo it\tt/done\tx\n'`+"\n")
	writeScript(t, dir, "t/empty/main.sh", "")
	writeScript(t, dir, "t/noisy/main.sh", "echo 'Switched to branch main'\n")
	writeScript(t, dir, "t/broken/main.sh", "echo oops >&2; exit 3\n")
	writeScript(t, dir, "t/done/main.sh", "# @spout.final return\necho '  Killed it  '\n")
	writeScript(t, dir, "t/quiet/main.sh", "# @spout.final\n")
	writeScript(t, dir, "t/stdin/main.sh", "# @spout.final\nread x && exit 1 || exit 0\n")
	reg, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}

	out := Execute(reg, "t/items", []string{"there"})
	if out.Kind != ShowItems || len(out.Items) != 1 || out.Items[0].Display != "Hello there" {
		t.Errorf("items: %#v", out)
	}

	if out := Execute(reg, "t/undeclared", nil); out.Kind != ShowText || out.ExitCode != 1 ||
		!strings.Contains(out.Text, "list in @spout.items: t/other\n") || !strings.Contains(out.Text, "# @spout.items spout/show t/other") {
		t.Errorf("undeclared: %#v", out)
	}

	if out := Execute(reg, "t/confirm-ok", nil); out.Kind != ShowItems {
		t.Errorf("confirm-ok: %#v", out)
	}
	if out := Execute(reg, "t/confirm-bad", nil); out.Kind != ShowText || !strings.Contains(out.Text, "@spout.items: t/done\n") {
		t.Errorf("confirm target must be declared: %#v", out)
	}

	if out := Execute(reg, "t/empty", nil); out.Kind != ShowText || out.Text != "No results" || out.ExitCode != 0 {
		t.Errorf("empty: %#v", out)
	}

	if out := Execute(reg, "t/noisy", nil); out.Kind != ShowText || out.ExitCode != 1 || !strings.Contains(out.Text, "Switched to branch") {
		t.Errorf("noisy: %#v", out)
	}

	if out := Execute(reg, "t/broken", nil); out.Kind != ShowText || !strings.Contains(out.Text, "exit status 3") || !strings.Contains(out.Text, "oops") {
		t.Errorf("broken: %#v", out)
	}

	if out := Execute(reg, "t/done", nil); out.Kind != Finish || out.Then != Return || out.Message != "Killed it" {
		t.Errorf("done: %#v", out)
	}

	if out := Execute(reg, "t/quiet", nil); out.Kind != Finish || out.Then != Hide || out.Message != "" {
		t.Errorf("quiet: %#v", out)
	}

	if out := Execute(reg, "t/stdin", nil); out.Kind != Finish {
		t.Errorf("stdin should be empty: %#v", out)
	}

	if out := Execute(reg, "t/missing", nil); out.Kind != ShowText || out.Text != "no command t/missing" {
		t.Errorf("missing: %#v", out)
	}
}

func TestBuiltins(t *testing.T) {
	reg := &Registry{Commands: map[string]*Command{}}
	if out := Execute(reg, "spout/show", []string{"a", "b"}); out.Kind != ShowText || out.Text != "a\nb" {
		t.Errorf("show: %#v", out)
	}
	if out := Execute(reg, "spout/open", nil); out.Kind != ShowText || out.ExitCode != 1 {
		t.Errorf("open without target: %#v", out)
	}
	out := Execute(reg, "spout/confirm", []string{"o/kill", "1", "KILL"})
	if out.Kind != ShowItems || len(out.Items) != 1 || out.Items[0].Command != "o/kill" || len(out.Items[0].Args) != 2 {
		t.Errorf("confirm: %#v", out)
	}
	if !reg.IsMenu("spout/confirm") {
		t.Error("spout/confirm should be a menu")
	}
	if out := Execute(reg, "spout/confirm", nil); out.Kind != ShowText || out.ExitCode != 1 {
		t.Errorf("confirm without command: %#v", out)
	}
	if out := Execute(reg, "spout/nope", nil); out.Kind != ShowText || out.ExitCode != 1 {
		t.Errorf("unknown built-in: %#v", out)
	}
}

func TestPreview(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "t/list/main.sh", "# @spout.preview t/describe\n")
	writeScript(t, dir, "t/describe/main.sh", `printf '%s|%s' "$1" "$2"`+"\n")
	writeScript(t, dir, "t/broken/main.sh", "echo oops >&2; exit 2\n")
	reg, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := reg.Commands["t/list"].Preview; p != "t/describe" {
		t.Errorf("Preview header = %q", p)
	}
	it := Item{Command: "spout/copy", Display: "x", Args: []string{"two\nlines"}}
	if got := Preview(reg, "t/describe", it); got != "spout/copy|two\nlines" {
		t.Errorf("Preview = %q", got)
	}
	if got := Preview(reg, "t/broken", it); !strings.Contains(got, "oops") {
		t.Errorf("failed preview = %q", got)
	}
	if got := Preview(reg, "t/missing", it); got != "no command t/missing" {
		t.Errorf("missing preview = %q", got)
	}
}
