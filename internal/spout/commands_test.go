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
	writeScript(t, dir, "apps.sh", "# @spout.start\n# @spout.title Applications\n")
	writeScript(t, dir, "gh/repos.sh", "# @spout.start\n")
	writeScript(t, dir, "gh/checkout.py", "// @spout.final\n")
	writeScript(t, dir, "apps.zsh", "")
	writeScript(t, dir, "Bad_Name.sh", "")
	writeScript(t, dir, "spout/open.sh", "")
	writeScript(t, dir, "gh/deep/x.sh", "")
	writeScript(t, dir, ".hidden.sh", "")
	if err := os.WriteFile(filepath.Join(dir, "plain.sh"), []byte("echo"), 0o644); err != nil {
		t.Fatal(err)
	}

	reg, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}

	apps := reg.Commands["apps"]
	if apps == nil || !apps.Start || apps.Title != "Applications" || filepath.Base(apps.Path) != "apps.sh" {
		t.Errorf("apps = %#v", apps)
	}
	if c := reg.Commands["gh/repos"]; c == nil || !c.Start || c.Title != "gh/repos" {
		t.Errorf("gh/repos = %#v", c)
	}
	if c := reg.Commands["gh/checkout"]; c == nil || !c.Final || c.Start {
		t.Errorf("gh/checkout = %#v", c)
	}
	if len(reg.Commands) != 3 {
		t.Errorf("commands = %v", reg.Commands)
	}

	warnings := strings.Join(reg.Warnings, "\n")
	for _, want := range []string{"already defined", "invalid command name", "reserved", "one namespace level", "not executable"} {
		if !strings.Contains(warnings, want) {
			t.Errorf("warnings missing %q:\n%s", want, warnings)
		}
	}

	starts := reg.StartCommands()
	if len(starts) != 2 || starts[0].Name != "apps" || starts[1].Name != "gh/repos" {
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
		"apps": true, "gh/prs": true, "a-1": true,
		"": false, "Gh": false, "a_b": false, "a/b/c": false, "/a": false, "!x": false,
	} {
		if got := ValidName(name); got != want {
			t.Errorf("ValidName(%q) = %v", name, got)
		}
	}
}

func TestHeadersOnlyInFirstLines(t *testing.T) {
	dir := t.TempDir()
	writeScript(t, dir, "late.sh", strings.Repeat("echo\n", 25)+"# @spout.start\n")
	reg, _ := Discover(dir)
	if reg.Commands["late"].Start {
		t.Error("header after line 20 should be ignored")
	}
}
