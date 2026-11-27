package spout

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestExecute(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "t/items/main.sh", "# @spout.item spout/detail title subtitle\n"+`printf 'spout/detail\tHello %s\tsub\tworld\n' "$1"`+"\n")
	writeScript(t, dir, "t/undeclared/main.sh", "# @spout.item spout/detail title\n"+`printf 'spout/detail\ta\nt/other\tb\nt/other\tc\n'`+"\n")
	writeScript(t, dir, "t/short/main.sh", "# @spout.item spout/detail title subtitle\n"+`printf 'spout/detail\ta\n'`+"\n")
	writeScript(t, dir, "t/confirm-ok/main.sh", "# @spout.item spout/confirm-alert title\n# @spout.item t/done title\n"+`printf 'spout/confirm-alert\tDo it\tt/done\tx\n'`+"\n")
	writeScript(t, dir, "t/confirm-bad/main.sh", "# @spout.item spout/confirm-alert title\n"+`printf 'spout/confirm-alert\tDo it\tt/done\tx\n'`+"\n")
	writeScript(t, dir, "t/empty/main.sh", "# @spout.item spout/detail title\n")
	writeScript(t, dir, "t/noisy/main.sh", "# @spout.item spout/detail title\necho 'Switched to branch main'\n")
	writeScript(t, dir, "t/broken/main.sh", "echo oops >&2; exit 3\n")
	writeScript(t, dir, "t/done/main.sh", "# @spout.final return\necho '  Killed it  '\n")
	writeScript(t, dir, "t/quiet/main.sh", "# @spout.final\n")
	writeScript(t, dir, "t/stdin/main.sh", "# @spout.final\nread x && exit 1 || exit 0\n")
	writeScript(t, dir, "t/slow/main.sh", "# @spout.final\nsleep 5\n")
	reg, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	out := Execute(ctx, reg, "t/items", []string{"there"})
	if out.Kind != ShowList || len(out.Items) != 1 || out.Items[0].Title != "Hello there" || out.Items[0].Subtitle != "sub" || out.Items[0].Args[0] != "world" {
		t.Errorf("items: %#v", out)
	}

	if out := Execute(ctx, reg, "t/undeclared", nil); out.Kind != ShowDetail || out.ExitCode != 1 ||
		!strings.Contains(out.Text, "does not declare: t/other\n") || !strings.Contains(out.Text, "# @spout.item t/other title") {
		t.Errorf("undeclared: %#v", out)
	}

	if out := Execute(ctx, reg, "t/short", nil); out.Kind != ShowDetail || !strings.Contains(out.Text, "# @spout.item spout/detail title subtitle") {
		t.Errorf("short line: %#v", out)
	}

	if out := Execute(ctx, reg, "t/confirm-ok", nil); out.Kind != ShowList {
		t.Errorf("confirm-ok: %#v", out)
	}
	if out := Execute(ctx, reg, "t/confirm-bad", nil); out.Kind != ShowDetail || !strings.Contains(out.Text, "does not declare: t/done\n") {
		t.Errorf("confirm target must be declared: %#v", out)
	}

	if out := Execute(ctx, reg, "t/empty", nil); out.Kind != ShowList || len(out.Items) != 0 {
		t.Errorf("empty: %#v", out)
	}

	if out := Execute(ctx, reg, "t/noisy", nil); out.Kind != ShowDetail || out.ExitCode != 1 || !strings.Contains(out.Text, "Switched to branch") {
		t.Errorf("noisy: %#v", out)
	}

	if out := Execute(ctx, reg, "t/broken", nil); out.Kind != ShowDetail || !strings.Contains(out.Text, "exit status 3") || !strings.Contains(out.Text, "oops") {
		t.Errorf("broken: %#v", out)
	}

	if out := Execute(ctx, reg, "t/done", nil); out.Kind != Finish || out.Then != Return || out.Message != "Killed it" {
		t.Errorf("done: %#v", out)
	}

	if out := Execute(ctx, reg, "t/quiet", nil); out.Kind != Finish || out.Then != Hide || out.Message != "" {
		t.Errorf("quiet: %#v", out)
	}

	if out := Execute(ctx, reg, "t/stdin", nil); out.Kind != Finish {
		t.Errorf("stdin should be empty: %#v", out)
	}

	if out := Execute(ctx, reg, "t/missing", nil); out.Kind != ShowDetail || out.Text != "no command t/missing" {
		t.Errorf("missing: %#v", out)
	}

	short, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	began := time.Now()
	if out := Execute(short, reg, "t/slow", nil); out.Kind != Canceled || time.Since(began) > 2*time.Second {
		t.Errorf("canceled: %#v after %v", out, time.Since(began))
	}
}

func TestBuiltins(t *testing.T) {
	reg := &Registry{Commands: map[string]*Command{}}
	ctx := context.Background()
	if out := Execute(ctx, reg, DetailCommand, []string{"a", "b"}); out.Kind != ShowDetail || out.Text != "a\nb" {
		t.Errorf("detail: %#v", out)
	}
	if out := Execute(ctx, reg, OpenCommand, nil); out.Kind != ShowDetail || out.ExitCode != 1 {
		t.Errorf("open without target: %#v", out)
	}
	out := Execute(ctx, reg, ConfirmAlertCommand, []string{"o/kill", "1", "KILL"})
	if out.Kind != ShowAlert || out.Confirm.Command != "o/kill" || len(out.Confirm.Args) != 2 {
		t.Errorf("confirm-alert: %#v", out)
	}
	if !reg.IsActions(ConfirmAlertCommand) {
		t.Error("spout/confirm-alert should count as actions")
	}
	if out := Execute(ctx, reg, ConfirmAlertCommand, nil); out.Kind != ShowDetail || out.ExitCode != 1 {
		t.Errorf("confirm-alert without command: %#v", out)
	}
	if out := Execute(ctx, reg, "spout/nope", nil); out.Kind != ShowDetail || out.ExitCode != 1 {
		t.Errorf("unknown built-in: %#v", out)
	}
}
