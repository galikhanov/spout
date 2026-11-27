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
	writeScript(t, dir, "jane/apps/main.sh", "# @spout.start\n# @spout.title Applications\n# @spout.items spout/open\n")
	writeScript(t, dir, "jane/gh-repo/main.py", "# @spout.start\n# @spout.items jane/gh-pr\n")
	writeScript(t, dir, "jane/gh-pr/main", "// @spout.menu\n// @spout.items jane/gone spout/copy\n")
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
	if apps == nil || !apps.Start || apps.Title != "Applications" || filepath.Base(apps.Path) != "main.sh" || !apps.Lists("spout/open") {
		t.Errorf("jane/apps = %#v", apps)
	}
	if c := reg.Commands["jane/gh-pr"]; c == nil || !c.Menu || len(c.Items) != 2 {
		t.Errorf("jane/gh-pr = %#v", c)
	}
	if c := reg.Commands["jane/kill"]; c == nil || !c.Final || c.Then != Return {
		t.Errorf("jane/kill = %#v", c)
	}
	if c := reg.Commands["jane/odd"]; c == nil || !c.Final || c.Then != Hide {
		t.Errorf("jane/odd = %#v", c)
	}
	if len(reg.Commands) != 5 {
		t.Errorf("commands = %v", reg.Commands)
	}

	warnings := strings.Join(reg.Warnings, "\n")
	for _, want := range []string{
		"unknown @spout.final value", "several main files", "jane/empty/: no main file",
		"invalid command name", "reserved", "loose.sh: commands live in", "not executable",
		"jane/gh-pr refers to jane/gone",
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
