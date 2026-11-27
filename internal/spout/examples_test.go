package spout

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"
)

// TestExamples checks that the example commands follow the spec: they load
// without warnings, and the ones that do not change the system print Items.
func TestExamples(t *testing.T) {
	reg, err := Discover(filepath.Join("..", "..", "examples", "commands"))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range reg.Warnings {
		t.Errorf("warning: %s", w)
	}
	runs := map[string][]string{
		"example/demo":            nil,
		"example/demo-colors":     nil,
		"example/emoji":           nil,
		"example/process-actions": {"1", "launchd", "/sbin/launchd"},
	}
	if runtime.GOOS == "darwin" {
		runs["example/process-list"] = nil
		runs["example/system"] = nil
	}
	for name, args := range runs {
		out := Execute(context.Background(), reg, name, args)
		if out.Kind != ShowList || len(out.Items) == 0 {
			t.Errorf("%s: %#v", name, out)
		}
	}
}
