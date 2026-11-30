package spout

import (
	"context"
	"strings"
)

// builtinFunc runs a built-in with its arguments. What it returns stands for
// what a command would print to stdout, and an error for what it would print
// to stderr before failing.
type builtinFunc func(ctx context.Context, reg *Registry, args []string) (printed, error)

// printed is what a built-in prints, and what it asks of the UI besides.
type printed struct {
	text string
	// clipboard is text for the terminal to put on the clipboard, when no
	// clipboard tool could.
	clipboard string
	// reload says that the installed commands changed.
	reload bool
}

// builtin is one command of the spout owner: its header block, written as a
// main file would declare it, and the Go function that runs it.
type builtin struct {
	name    string
	headers string
	run     builtinFunc
}

// builtins are part of Spout itself. They declare headers like any command,
// so the startup checks cover them and actions name them as any command.
var builtins = []builtin{
	{"open", "# @spout.output hud", openTarget},
	{"copy", "# @spout.output hud", copyText},
	{"copy-file", "# @spout.output hud", copyFile},
	{"reveal", "# @spout.output hud", reveal},
	{"detail", "# @spout.output detail", detail},
	{"store", storeHeaders, store},
	{"install", "# @spout.output toast", install},
	{"review-install", reviewInstallHeaders, reviewInstall},
	{"update", "# @spout.output toast", update},
	{"review-update", reviewUpdateHeaders, reviewUpdate},
	{"uninstall", "# @spout.output toast", uninstall},
}

// addBuiltins registers the commands of the spout owner.
func (r *Registry) addBuiltins() {
	for _, b := range builtins {
		name := builtinOwner + "/" + b.name
		headers, err := readHeaders(strings.NewReader(b.headers))
		if err != nil {
			r.warn("%s: %v", name, err)
			continue
		}
		r.define(&Command{Name: name, run: b.run}, headers)
	}
}
