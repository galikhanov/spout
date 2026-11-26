// Command spout is a keyboard launcher whose plugins are plain executables.
// See SPEC.md for the item format and the rules for running commands.
package main

import (
	"fmt"
	"os"
	"strings"

	"spout/internal/spout"
	"spout/internal/tui"
)

// step is one screen in the navigation stack: a picker when items is non-nil,
// otherwise a text screen.
type step struct {
	title    string
	items    []spout.Item
	text     string
	exitCode int
}

func main() {
	os.Exit(run())
}

func run() int {
	dir, err := spout.CommandsDir()
	if err != nil {
		return fail(err)
	}
	reg, err := spout.Discover(dir)
	if err != nil {
		return fail(err)
	}

	stack := []step{rootStep(reg, dir)}
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		header := breadcrumb(stack)

		if top.items == nil {
			back, err := tui.ShowText(header, top.text)
			if err != nil {
				return fail(err)
			}
			if !back {
				return top.exitCode
			}
			stack = stack[:len(stack)-1]
			continue
		}

		if len(stack) == 1 && len(reg.Warnings) > 0 {
			header += "\n\x1b[2m" + strings.Join(reg.Warnings, "\n") + "\x1b[0m"
		}
		labels := make([]string, len(top.items))
		for i, it := range top.items {
			labels[i] = it.Label()
		}
		idx, status, err := tui.Pick("> ", header, labels)
		if err != nil {
			return fail(err)
		}
		switch status {
		case tui.Back:
			stack = stack[:len(stack)-1]
			continue
		case tui.NoMatch:
			continue
		}

		picked := top.items[idx]
		tui.Status("running " + picked.Command + "…")
		out := spout.Execute(reg, picked.Command, picked.Args)
		tui.ClearStatus()

		switch out.Kind {
		case spout.Finish:
			return 0
		case spout.ShowItems:
			stack = append(stack, step{title: picked.Label(), items: out.Items})
		case spout.ShowText:
			stack = append(stack, step{title: picked.Label(), text: out.Text, exitCode: out.ExitCode})
		}
	}
	// Leaving the root screen with Esc exits like fzf does.
	return 130
}

func rootStep(reg *spout.Registry, dir string) step {
	starts := reg.StartCommands()
	if len(starts) == 0 {
		text := fmt.Sprintf("No start commands in %s.\n\nAdd an executable file there with a line containing @spout.start.", dir)
		if len(reg.Warnings) > 0 {
			text += "\n\nWarnings:\n" + strings.Join(reg.Warnings, "\n")
		}
		return step{title: "spout", text: text, exitCode: 1}
	}
	items := make([]spout.Item, len(starts))
	for i, c := range starts {
		items[i] = spout.Item{Command: c.Name, Display: c.Title}
	}
	return step{title: "spout", items: items}
}

func breadcrumb(stack []step) string {
	titles := make([]string, len(stack))
	for i, s := range stack {
		titles[i] = s.title
	}
	return strings.Join(titles, " › ")
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "spout:", err)
	return 2
}
