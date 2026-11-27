package spout

import (
	"os"
	"path/filepath"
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
	writeScript(t, dir, "jane/apps/main.sh", "# @spout.start\n# @spout.title Applications\n# @spout.item spout/open title subtitle\n")
	writeScript(t, dir, "jane/gh-repo/main.py", "# @spout.start\n# @spout.item jane/gh-pr title\n")
	writeScript(t, dir, "jane/gh-pr/main", "// @spout.actions\n// @spout.item jane/gone title\n// @spout.item spout/copy-to-clipboard title\n"+
		"// @spout.item spout/copy-to-clipboard title keywords\n// @spout.item spout/open subtitle\n// @spout.item spout/detail title colour\n"+
		"// @spout.item nope title\n// @spout.items spout/open\n")
	writeScript(t, dir, "jane/silent/main.sh", "")
	writeScript(t, dir, "jane/loud/main.sh", "# @spout.final\n# @spout.item spout/open title\n")
	writeScript(t, dir, "jane/kill/main.sh", "# @spout.final return\n")
	writeScript(t, dir, "jane/odd/main.sh", "# @spout.final sideways\n")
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

	reg, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}

	apps := reg.Commands["jane/apps"]
	if apps == nil || !apps.Start || apps.Title != "Applications" || filepath.Base(apps.Path) != "main.sh" || !apps.Declares("spout/open") ||
		apps.Items[0].String() != "spout/open title subtitle" {
		t.Errorf("jane/apps = %#v", apps)
	}
	if c := reg.Commands["jane/gh-pr"]; c == nil || !c.Actions || len(c.Items) != 2 || c.Items[1].String() != "spout/copy-to-clipboard title" {
		t.Errorf("jane/gh-pr = %#v", c)
	}
	if c := reg.Commands["jane/loud"]; c == nil || len(c.Items) != 0 {
		t.Errorf("jane/loud = %#v", c)
	}
	if c := reg.Commands["jane/kill"]; c == nil || !c.Final || c.Then != Return {
		t.Errorf("jane/kill = %#v", c)
	}
	if c := reg.Commands["jane/odd"]; c == nil || !c.Final || c.Then != Hide {
		t.Errorf("jane/odd = %#v", c)
	}
	if len(reg.Commands) != 7 {
		t.Errorf("commands = %v", reg.Commands)
	}

	warnings := strings.Join(reg.Warnings, "\n")
	for _, want := range []string{
		"unknown @spout.final value", "several main files", "jane/empty/: no main file",
		"invalid command name", "reserved", "loose.sh: commands live in", "not executable",
		"jane/gh-pr refers to jane/gone",
		"@spout.item spout/copy-to-clipboard is declared twice",
		"@spout.item spout/open must list the title field",
		`unknown field "colour"`,
		`@spout.item "nope title" must start with a command name`,
		"unknown header @spout.items",
		"jane/silent: declares no @spout.item",
		"jane/loud: a final command prints no Items",
	} {
		if !strings.Contains(warnings, want) {
			t.Errorf("warnings missing %q:\n%s", want, warnings)
		}
	}
	if strings.Contains(warnings, "README") || strings.Contains(warnings, "data") {
		t.Errorf("files outside command folders should be ignored:\n%s", warnings)
	}

	starts := reg.StartCommands()
	if len(starts) != 2 || starts[0].Name != "jane/apps" || starts[1].Name != "jane/gh-repo" {
		t.Errorf("StartCommands = %v", starts)
	}
}

func TestDiscoverMissingDir(t *testing.T) {
	reg, err := Discover(filepath.Join(t.TempDir(), "missing"))
	if err != nil || len(reg.Warnings) != 1 {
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

func TestHeadersOnlyInFirstLines(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "o/late/main.sh", strings.Repeat("echo\n", 25)+"# @spout.start\n")
	reg, _ := Discover(dir)
	if reg.Commands["o/late"].Start {
		t.Error("header after line 20 should be ignored")
	}
}
