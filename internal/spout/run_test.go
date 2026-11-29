package spout

import (
	"bytes"
	"context"
	"image"
	pngenc "image/png"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecute(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "t/items/main.sh", "# @spout.item note title subtitle word\n# @spout.action note Show spout/detail {word}\n"+
		`printf 'note\tHello %s\tsub\tworld\n' "$1"`+"\n")
	writeScript(t, dir, "t/undeclared/main.sh", "# @spout.item note title\n# @spout.action note Show spout/detail\n"+
		`printf 'note\ta\nother\tb\nother\tc\n'`+"\n")
	writeScript(t, dir, "t/short/main.sh", "# @spout.item note title subtitle\n# @spout.action note Show spout/detail\n"+`printf 'note\ta\n'`+"\n")
	writeScript(t, dir, "t/empty/main.sh", "# @spout.item note title\n# @spout.action note Show spout/detail\n")
	writeScript(t, dir, "t/noisy/main.sh", "# @spout.item note title\n# @spout.action note Show spout/detail\necho 'Switched to branch main'\n")
	writeScript(t, dir, "t/readme/main.sh", "# @spout.output detail\nprintf 'About %s\\n\\n' \"$1\"\n")
	writeScript(t, dir, "t/image/main.sh", "# @spout.output detail\ncat \"$1\"\n")
	writeScript(t, dir, "t/detailed/main.sh", "# @spout.item note title detail\n# @spout.action note Show spout/detail {detail}\n"+
		`printf 'note\ta\t# One\\n\\n![](<two.png>)\n'`+"\n")
	writeScript(t, dir, "t/broken/main.sh", "echo oops >&2; exit 3\n")
	writeScript(t, dir, "t/own-data/main.sh", "# @spout.output hud\ncat data/message.txt\n")
	if err := os.MkdirAll(filepath.Join(dir, "t", "own-data", "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "t", "own-data", "data", "message.txt"), []byte("from my folder"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeScript(t, dir, "t/done/main.sh", "# @spout.output toast\necho '  Killed it  '\n")
	writeScript(t, dir, "t/quiet/main.sh", "# @spout.output hud\n")
	writeScript(t, dir, "t/stdin/main.sh", "# @spout.output hud\nread x && exit 1 || exit 0\n")
	writeScript(t, dir, "t/slow/main.sh", "# @spout.output hud\nsleep 5\n")
	reg, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	out := Execute(ctx, reg, "t/items", []string{"there"})
	if out.Kind != ShowList || len(out.Items) != 1 || out.Items[0].Title != "Hello there" || out.Items[0].Subtitle != "sub" || out.Items[0].Args[0] != "world" ||
		len(out.Items[0].Actions) != 1 || out.Items[0].Actions[0].Args[0] != "world" {
		t.Errorf("items: %#v", out)
	}

	if out := Execute(ctx, reg, "t/undeclared", nil); out.Kind != ShowError ||
		!strings.Contains(out.Text, "printed 2 lines that are not Items") ||
		!strings.Contains(out.Text, "Line 2: kind \"other\" is not declared with @spout.item\n  \"other\\tb\"") ||
		!strings.Contains(out.Text, "# @spout.item note title") {
		t.Errorf("undeclared: %#v", out)
	}

	if out := Execute(ctx, reg, "t/short", nil); out.Kind != ShowError || !strings.Contains(out.Text, "printed a line that is not an Item") ||
		!strings.Contains(out.Text, "Line 1: it has 1 columns after the kind, but @spout.item note title subtitle declares 2") {
		t.Errorf("short line: %#v", out)
	}

	if out := Execute(ctx, reg, "t/empty", nil); out.Kind != ShowList || len(out.Items) != 0 {
		t.Errorf("empty: %#v", out)
	}

	if out := Execute(ctx, reg, "t/noisy", nil); out.Kind != ShowError || !strings.Contains(out.Text, "Switched to branch") {
		t.Errorf("noisy: %#v", out)
	}

	if out := Execute(ctx, reg, "t/readme", []string{"sleep"}); out.Kind != ShowDetail || out.Text != "About sleep" {
		t.Errorf("detail: %#v", out)
	}

	if out := Execute(ctx, reg, "t/detailed", nil); out.Kind != ShowList || len(out.Items) != 1 || out.Items[0].Detail != "# One\n\n![](<two.png>)" ||
		out.Items[0].Actions[0].Args[0] != out.Items[0].Detail {
		t.Errorf("an Item's detail keeps its line breaks and fills {detail}: %#v", out)
	}

	png := filepath.Join(dir, "dot.png")
	var buf bytes.Buffer
	if err := pngenc.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(png, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := Execute(ctx, reg, "t/image", []string{png}); out.Kind != ShowError || !strings.Contains(out.Text, "![](/path/to/image.png)") {
		t.Errorf("a Detail that prints binary data is an error that says how to show an image: %#v", out)
	}

	if out := Execute(ctx, reg, "t/broken", nil); out.Kind != ShowError || !strings.Contains(out.Text, "exit status 3") || !strings.Contains(out.Text, "oops") {
		t.Errorf("broken: %#v", out)
	}

	if out := Execute(ctx, reg, "t/own-data", nil); out.Kind != ShowHUD || out.Text != "from my folder" {
		t.Errorf("a command runs in its own folder: %#v", out)
	}

	if out := Execute(ctx, reg, "t/readme", nil); out.Dir != filepath.Join(dir, "t", "readme") {
		t.Errorf("a Detail's images are read from its command's folder, Dir = %q", out.Dir)
	}

	if out := Execute(ctx, reg, "t/done", nil); out.Kind != ShowToast || out.Text != "Killed it" {
		t.Errorf("done: %#v", out)
	}

	if out := Execute(ctx, reg, "t/quiet", nil); out.Kind != ShowHUD || out.Text != "" {
		t.Errorf("quiet: %#v", out)
	}

	if out := Execute(ctx, reg, "t/stdin", nil); out.Kind != ShowHUD {
		t.Errorf("stdin should be empty: %#v", out)
	}

	if out := Execute(ctx, reg, "t/missing", nil); out.Kind != ShowError || out.Text != "no command t/missing" {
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
	reg, err := Discover(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range reg.Warnings {
		t.Errorf("warning: %s", w)
	}
	ctx := context.Background()
	if out := Execute(ctx, reg, "spout/detail", []string{"a", "b c"}); out.Kind != ShowDetail || out.Text != "a\nb c" {
		t.Errorf("detail: %#v", out)
	}
	if out := Execute(ctx, reg, "spout/open", nil); out.Kind != ShowError || !strings.Contains(out.Text, "needs a target") {
		t.Errorf("open without target: %#v", out)
	}
	if out := Execute(ctx, reg, "spout/copy", nil); out.Kind != ShowError || !strings.Contains(out.Text, "needs a text") {
		t.Errorf("copy without text: %#v", out)
	}
	if c := reg.Commands["spout/open"]; c == nil || c.Output != HUD {
		t.Errorf("spout/open = %#v", c)
	}

	// Built-ins run with /bin/sh from the binary, so each must be one shell
	// script with nothing beside it.
	err = fs.WalkDir(builtinFiles, "builtins", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, _ := builtinFiles.ReadFile(p)
		if path.Base(p) != "main.sh" || !strings.HasPrefix(string(data), "#!/bin/sh\n") {
			t.Errorf("%s: a built-in is a main.sh file for /bin/sh", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
