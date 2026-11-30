// Command spout is a keyboard launcher whose plugins are plain executables.
// See SPEC.md for the Item format and the rules for running commands.
package main

import (
	"errors"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"spout/internal/spout"
	"spout/internal/tui"
)

func main() {
	os.Exit(run())
}

func run() int {
	paths, err := spout.DefaultPaths()
	if err != nil {
		return fail(err)
	}
	reg, err := spout.Discover(paths)
	if err != nil {
		return fail(err)
	}
	final, err := tea.NewProgram(tui.New(reg, paths.Commands)).Run()
	if errors.Is(err, tea.ErrInterrupted) {
		return tui.ExitBack
	}
	if err != nil {
		return fail(err)
	}
	m := final.(*tui.Model)
	fmt.Print(m.ReleaseImages())
	if msg := m.Message(); msg != "" {
		fmt.Println(msg)
	}
	return m.ExitCode()
}

func fail(err error) int {
	fmt.Fprintln(os.Stderr, "spout:", err)
	return 2
}
