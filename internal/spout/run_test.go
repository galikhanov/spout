package spout

import (
	"strings"
	"testing"
)

func TestExecute(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "items.sh", `printf 'spout/show\tHello %s\tworld\n' "$1"`+"\n")
	writeScript(t, dir, "empty.sh", "")
	writeScript(t, dir, "noisy.sh", "echo 'Switched to branch main'\n")
	writeScript(t, dir, "broken.sh", "echo oops >&2; exit 3\n")
	writeScript(t, dir, "done.sh", "# @spout.final\necho ignored\n")
	writeScript(t, dir, "stdin.sh", "# @spout.final\nread x && exit 1 || exit 0\n")
	reg, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}

	out := Execute(reg, "items", []string{"there"})
	if out.Kind != ShowItems || len(out.Items) != 1 || out.Items[0].Display != "Hello there" {
		t.Errorf("items: %#v", out)
	}

	if out := Execute(reg, "empty", nil); out.Kind != ShowText || out.Text != "No results" || out.ExitCode != 0 {
		t.Errorf("empty: %#v", out)
	}

	if out := Execute(reg, "noisy", nil); out.Kind != ShowText || out.ExitCode != 1 || !strings.Contains(out.Text, "Switched to branch") {
		t.Errorf("noisy: %#v", out)
	}

	if out := Execute(reg, "broken", nil); out.Kind != ShowText || !strings.Contains(out.Text, "exit status 3") || !strings.Contains(out.Text, "oops") {
		t.Errorf("broken: %#v", out)
	}

	if out := Execute(reg, "done", nil); out.Kind != Finish {
		t.Errorf("done: %#v", out)
	}

	if out := Execute(reg, "stdin", nil); out.Kind != Finish {
		t.Errorf("stdin should be empty: %#v", out)
	}

	if out := Execute(reg, "missing", nil); out.Kind != ShowText || out.Text != "no command missing" {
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
	if out := Execute(reg, "spout/nope", nil); out.Kind != ShowText || out.ExitCode != 1 {
		t.Errorf("unknown built-in: %#v", out)
	}
}
