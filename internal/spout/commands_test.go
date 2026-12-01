package spout

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeScript(t *testing.T, dir, rel, body string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDiscover(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "jane/apps/main.sh", "# @spout.root Applications\n"+
		"# @spout.action app \"Open {title}\" spout/open {path}\n# @spout.item app title subtitle detail path\n# @spout.detail app jane/gh-close {1}\n")
	writeScript(t, dir, "jane/gh-repo/main.py", "# @spout.root\n# @spout.item repo title owner name\n# @spout.action repo PRs jane/gh-pr {owner} {name}\n")
	writeScript(t, dir, "jane/gh-pr/main", "// @spout.item pr title number author\n// @spout.item pr title keywords\n"+
		"// @spout.item draft subtitle\n// @spout.item odd title Colour\n// @spout.item Bad title\n// @spout.item lonely title\n"+
		"// @spout.action pr --confirm 'Close #{number}, {title}?' 'Close #{number}' jane/gh-close {number} \"by {title}\"\n"+
		"// @spout.action pr Gone jane/gone\n"+
		"// @spout.action pr Again jane/gone\n"+
		"// @spout.action ghost Show spout/detail\n"+
		"// @spout.action pr --loud Show spout/detail\n"+
		"// @spout.action pr Show\n"+
		"// @spout.action pr {@} spout/detail\n"+
		"// @spout.action pr Show spout/detail {colour}\n"+
		"// @spout.action pr Show spout/detail {subtitle}\n"+
		"// @spout.action pr \"Show spout/detail\n"+
		"// @spout.action pr Show gh-pr\n"+
		"// @spout.actions\n")
	writeScript(t, dir, "jane/gh-close/main.sh", "# @spout.output toast\n")
	writeScript(t, dir, "jane/silent/main.sh", "")
	writeScript(t, dir, "jane/trash/main.sh", "# @spout.root --confirm \"Empty the Trash?\" \"Empty Trash\"\n# @spout.root Again\n# @spout.output hud\n")
	writeScript(t, dir, "jane/root-flag/main.sh", "# @spout.root --loud\n# @spout.output hud\n")
	writeScript(t, dir, "jane/root-words/main.sh", "# @spout.root One two three\n# @spout.output hud\n")
	writeScript(t, dir, "jane/root-ask/main.sh", "# @spout.root --confirm Sure? Ask\n# @spout.output hud\n")
	writeScript(t, dir, "jane/root-unasked/main.sh", "# @spout.root --confirm\n# @spout.output hud\n")
	writeScript(t, dir, "jane/root-twice/main.sh", "# @spout.root --confirm One? --confirm Two? Twice\n# @spout.output hud\n")
	writeScript(t, dir, "jane/root-braces/main.sh", "# @spout.root \"{x}\"\n# @spout.output hud\n")
	writeScript(t, dir, "jane/old/main.sh", "# @spout.start\n# @spout.title Old\n# @spout.confirm\n# @spout.final\n")
	writeScript(t, dir, "jane/loud/main.sh", "# @spout.output hud\n# @spout.item x title\n# @spout.action x Show spout/detail\n")
	writeScript(t, dir, "jane/odd/main.sh", "# @spout.output sideways\n")
	writeScript(t, dir, "jane/readme/main.sh", "# @spout.output detail\n")
	writeScript(t, dir, "jane/both/main.sh", "# @spout.output hud\n# @spout.output detail\n")
	writeScript(t, dir, "jane/wordy/main.sh", "# @spout.output detail\n# @spout.item x title\n# @spout.action x Show spout/detail\n")
	writeScript(t, dir, "jane/two/main.sh", "")
	writeScript(t, dir, "jane/two/main.py", "")
	writeScript(t, dir, "jane/empty/helper.sh", "")
	writeScript(t, dir, "jane/Bad_Name/main.sh", "")
	writeScript(t, dir, "jane/apps/data/helper.sh", "")
	writeScript(t, dir, "spout/open/main.sh", "")
	writeScript(t, dir, "loose.sh", "")
	writeScript(t, dir, ".hidden/x/main.sh", "")
	if err := os.WriteFile(filepath.Join(dir, "jane", "README.md"), []byte("notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "jane", "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "jane", "plain", "main.sh"), []byte("echo"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg, err := Discover(Paths{Commands: dir})
	if err != nil {
		t.Fatal(err)
	}

	apps := reg.Commands["jane/apps"]
	if apps == nil || !apps.Root || apps.Confirm != "" || apps.Title != "Applications" || filepath.Base(apps.Path) != "main.sh" ||
		len(apps.Items) != 1 || apps.Items[0].String() != "app title subtitle detail path" || len(apps.Items[0].Actions) != 1 {
		t.Errorf("jane/apps = %#v", apps)
	}
	pr := reg.Commands["jane/gh-pr"]
	if pr == nil || len(pr.Items) != 2 || pr.Kind("pr") == nil || len(pr.Kind("pr").Actions) != 3 ||
		pr.Kind("lonely") == nil || len(pr.Kind("lonely").Actions) != 0 {
		t.Fatalf("jane/gh-pr = %#v", pr)
	}
	if a := pr.Kind("pr").Actions[0]; a.Confirm == nil || a.Command != "jane/gh-close" || len(a.Args) != 2 {
		t.Errorf("jane/gh-pr's first action = %#v", a)
	}
	spec := *pr.Kind("pr")
	if a := spec.Actions[0].fill(spec, []string{"Fix it", "42", "jane"}); a.Confirm != "Close #42, Fix it?" || a.Title != "Close #42" {
		t.Errorf("a --confirm question is filled in like the title: %#v", a)
	}
	if c := reg.Commands["jane/loud"]; c == nil || len(c.Items) != 0 {
		t.Errorf("jane/loud = %#v", c)
	}
	if c := reg.Commands["jane/gh-close"]; c == nil || c.Output != Toast || c.Root {
		t.Errorf("jane/gh-close = %#v", c)
	}
	if c := reg.Commands["jane/trash"]; c == nil || !c.Root || c.Confirm != "Empty the Trash?" || c.Title != "Empty Trash" {
		t.Errorf("jane/trash = %#v", c)
	}
	if c := reg.Commands["jane/gh-repo"]; c == nil || !c.Root || c.Title != "jane/gh-repo" {
		t.Errorf("a root command without a title is titled by its name: %#v", c)
	}
	if c := reg.Commands["jane/root-ask"]; c == nil || !c.Root || c.Confirm != "Sure?" || c.Title != "Ask" {
		t.Errorf("jane/root-ask = %#v", c)
	}
	for _, n := range []string{"jane/root-flag", "jane/root-words", "jane/old", "jane/root-unasked", "jane/root-twice"} {
		if c := reg.Commands[n]; c == nil || c.Root {
			t.Errorf("%s should be left off the root List: %#v", n, c)
		}
	}
	if c := reg.Commands["jane/root-braces"]; c == nil || c.Title != "{x}" {
		t.Errorf("jane/root-braces = %#v", c)
	}
	if c := reg.Commands["jane/odd"]; c == nil || c.Output != List {
		t.Errorf("jane/odd = %#v", c)
	}
	if c := reg.Commands["jane/readme"]; c == nil || c.Output != Detail {
		t.Errorf("jane/readme = %#v", c)
	}
	if c := reg.Commands["jane/both"]; c == nil || c.Output != HUD {
		t.Errorf("jane/both = %#v", c)
	}
	if c := reg.Commands["jane/wordy"]; c == nil || c.Output != Detail || len(c.Items) != 0 {
		t.Errorf("jane/wordy = %#v", c)
	}
	for _, b := range []string{"spout/open", "spout/copy", "spout/copy-file", "spout/reveal", "spout/detail"} {
		if reg.Commands[b] == nil {
			t.Errorf("built-in %s is missing", b)
		}
	}
	if len(reg.Commands) != 18+len(builtins) {
		t.Errorf("commands = %v", reg.Commands)
	}

	warnings := strings.Join(reg.Warnings, "\n")
	for _, want := range []string{
		`unknown @spout.output value "sideways"`, "several main files", "jane/empty/: no main file",
		"invalid command name", "reserved", "loose.sh: commands live in", "not executable",
		"jane/gh-pr refers to jane/gone",
		"@spout.item pr is declared twice",
		"@spout.item draft must list the title column",
		`@spout.item odd: "Colour" is not a column name`,
		"@spout.item pr: no action uses column author, which is not a field",
		`@spout.item "Bad title" must start with a kind name`,
		"no @spout.item ghost",
		"unknown flag --loud",
		"needs a title and a command",
		`{@} in "{@}" is not a column name`,
		"uses {colour}, which @spout.item pr does not declare",
		"uses {subtitle}, which @spout.item pr does not declare",
		"unclosed quote",
		`"gh-pr" is not a command name`,
		"unknown header @spout.actions",
		"jane/trash: @spout.root is declared twice",
		"jane/root-flag: @spout.root --loud: unknown flag --loud",
		"jane/root-words: @spout.root One two three: takes one title",
		"jane/root-unasked: @spout.root --confirm: --confirm needs a question",
		"jane/root-twice: @spout.root --confirm One? --confirm Two? Twice: --confirm is given twice",
		"jane/old: unknown header @spout.start",
		"jane/old: unknown header @spout.title",
		"jane/old: unknown header @spout.confirm",
		"jane/silent: declares no @spout.item",
		"jane/loud: a @spout.output hud command prints no Items",
		"jane/both: @spout.output is declared twice",
		"jane/wordy: a @spout.output detail command prints no Items",
		"jane/old: unknown header @spout.final",
		"jane/apps: unknown header @spout.detail",
	} {
		if !strings.Contains(warnings, want) {
			t.Errorf("warnings missing %q:\n%s", want, warnings)
		}
	}
	if n := strings.Count(warnings, "refers to jane/gone"); n != 1 {
		t.Errorf("a missing command is reported once per producer, got %d:\n%s", n, warnings)
	}
	if strings.Contains(warnings, "README") || strings.Contains(warnings, "data") {
		t.Errorf("files outside command folders should be ignored:\n%s", warnings)
	}

	var roots []string
	for _, it := range reg.RootItems() {
		a := it.Actions[0]
		roots = append(roots, fmt.Sprintf("%s %s %s %q", it.Title, a.Title, a.Command, a.Confirm))
	}
	if want := []string{`Applications Open jane/apps ""`, `Ask Run jane/root-ask "Sure?"`, `Empty Trash Run jane/trash "Empty the Trash?"`,
		`jane/gh-repo Open jane/gh-repo ""`, `Store Open spout/store ""`, `{x} Run jane/root-braces ""`}; !reflect.DeepEqual(roots, want) {
		t.Errorf("RootItems = %q, want %q", roots, want)
	}
}

func TestDiscoverMissingDir(t *testing.T) {
	reg, err := Discover(Paths{Commands: filepath.Join(t.TempDir(), "missing")})
	if err != nil || len(reg.Warnings) != 0 {
		t.Errorf("reg = %#v, err = %v", reg, err)
	}
}

func TestValidName(t *testing.T) {
	for name, want := range map[string]bool{
		"jane/apps": true, "a-1/b-2": true,
		"": false, "apps": false, "Jane/apps": false, "a_b/c": false, "a/b/c": false, "/a": false, "a/": false, "!x/y": false,
	} {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v", name, got)
		}
	}
}

func TestHeaderBlock(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "o/long/main.sh", strings.Repeat("# a comment\n\n", 30)+"// @spout.root Long\n")
	writeScript(t, dir, "o/late/main.sh", "# @spout.output hud\necho hi\n# @spout.root\n")
	writeScript(t, dir, "o/block/main.c", "/* @spout.root \"Block Comment\" */\n/* @spout.output hud */\nint main() {}\n")
	reg, _ := Discover(Paths{Commands: dir})
	if c := reg.Commands["o/long"]; !c.Root || c.Title != "Long" {
		t.Errorf("headers after many comment lines are read: %#v", c)
	}
	if reg.Commands["o/late"].Root {
		t.Error("a header after the first line of code should be ignored")
	}
	if c := reg.Commands["o/block"]; !c.Root || c.Title != "Block Comment" || c.Output != HUD {
		t.Errorf("the */ that closes a one-line comment is not part of the value: %#v", c)
	}
}

func TestKeywords(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "o/kill/main.sh", "# @spout.root \"Kill Process\"\n# @spout.keywords pkill \"force quit\"\n# @spout.output hud\n")
	writeScript(t, dir, "o/twice/main.sh", "# @spout.root\n# @spout.keywords a\n# @spout.keywords b\n# @spout.output hud\n")
	writeScript(t, dir, "o/helper/main.sh", "# @spout.keywords lost\n# @spout.output hud\n")
	reg, err := Discover(Paths{Commands: dir})
	if err != nil {
		t.Fatal(err)
	}
	keywords := map[string]string{}
	for _, it := range reg.RootItems() {
		keywords[it.Kind] = it.Keywords
	}
	if keywords["o/kill"] != "pkill force quit" || keywords["o/twice"] != "a" {
		t.Errorf("root Items' keywords = %q", keywords)
	}
	if c := reg.Commands["o/helper"]; c.Keywords != "" {
		t.Errorf("keywords without @spout.root are ignored: %#v", c)
	}
	warnings := strings.Join(reg.Warnings, "\n")
	for _, want := range []string{"o/twice: @spout.keywords is declared twice", "o/helper: @spout.keywords needs @spout.root"} {
		if !strings.Contains(warnings, want) {
			t.Errorf("warnings missing %q:\n%s", want, warnings)
		}
	}
}
