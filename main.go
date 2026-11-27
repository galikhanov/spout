// Command spout is a keyboard launcher whose plugins are plain executables.
// See SPEC.md for the item format and the rules for running commands.
package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"spout/internal/spout"
	"spout/internal/tui"
)

// step is one screen in the navigation stack: a picker when items is non-nil,
// otherwise a text screen.
type step struct {
	title string
	// command and args produced this step, so it can be run again after an
	// action. An empty command means the root screen.
	command string
	args    []string
	menu    bool
	// hint is shown below the list when there is no toast.
	hint     string
	items    []spout.Item
	preview  string
	text     string
	exitCode int
}

// previewArg is the hidden first argument that makes spout render one preview
// for fzf instead of starting the launcher. See previewCommand.
const previewArg = "__preview"

func main() {
	os.Exit(run())
}

func run() int {
	if len(os.Args) == 4 && os.Args[1] == previewArg {
		return runPreview(os.Args[2], os.Args[3])
	}
	dir, err := spout.CommandsDir()
	if err != nil {
		return fail(err)
	}
	reg, err := spout.Discover(dir)
	if err != nil {
		return fail(err)
	}

	stack := []step{rootStep(reg, dir)}
	// toast is a result message shown on the next screen only.
	toast := ""
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		header := breadcrumb(stack)
		footer := top.hint
		if toast != "" {
			footer = "\x1b[32m✓\x1b[0m " + toast
			toast = ""
		}

		if top.items == nil {
			back, err := tui.ShowText(header, top.text, footer)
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
		preview, cleanup, err := previewCommand(top)
		if err != nil {
			return fail(err)
		}
		idx, status, err := tui.Pick("> ", header, footer, labels, preview)
		cleanup()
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
		out := execute(reg, picked.Command, picked.Args)
		if out.Kind != spout.Finish {
			stack = append(stack, newStep(reg, picked.Label(), picked.Command, picked.Args, out))
			continue
		}

		switch out.Then {
		case spout.Return:
			// The picked item came from the top step; land on the nearest list
			// at or below it that is not a menu about one item.
			target := len(stack) - 1
			for target > 0 && stack[target].menu {
				target--
			}
			stack = stack[:target+1]
		default:
			if out.Message != "" {
				fmt.Println(out.Message)
			}
			return 0
		}
		last := len(stack) - 1
		stack[last] = rerun(reg, dir, stack[last])
		toast = out.Message
	}
	// Leaving the root screen with Esc exits like fzf does.
	return 130
}

func execute(reg *spout.Registry, name string, args []string) spout.Outcome {
	tui.Status("running " + name + "…")
	defer tui.ClearStatus()
	return spout.Execute(reg, name, args)
}

// newStep turns the outcome of running command into a screen titled title.
func newStep(reg *spout.Registry, title, command string, args []string, out spout.Outcome) step {
	s := step{title: title, command: command, args: args, menu: reg.IsMenu(command)}
	if c := reg.Commands[command]; c != nil {
		s.preview = c.Preview
	}
	if command == spout.ConfirmCommand {
		s.hint = "\x1b[2mesc cancel\x1b[0m"
	}
	if out.Kind == spout.ShowItems {
		s.items = out.Items
	} else {
		s.text, s.exitCode = out.Text, out.ExitCode
	}
	return s
}

// rerun runs the command behind s again, because an action has probably
// changed what it lists.
func rerun(reg *spout.Registry, dir string, s step) step {
	if s.command == "" {
		return rootStep(reg, dir)
	}
	return newStep(reg, s.title, s.command, s.args, execute(reg, s.command, s.args))
}

// previewCommand returns the shell command fzf runs to preview the highlighted
// item of s, or "" when s has no preview. fzf only knows the item's index, so
// the step's items are written to a temporary file that a second spout process
// reads back; cleanup removes it once the picker has closed.
func previewCommand(s step) (cmd string, cleanup func(), err error) {
	cleanup = func() {}
	if s.preview == "" {
		return "", cleanup, nil
	}
	self, err := os.Executable()
	if err != nil {
		return "", cleanup, err
	}
	f, err := os.CreateTemp("", "spout-preview-*")
	if err != nil {
		return "", cleanup, err
	}
	cleanup = func() { os.Remove(f.Name()) }
	fmt.Fprintln(f, s.preview)
	for _, it := range s.items {
		fmt.Fprintln(f, it.Line())
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return shellQuote(self) + " " + previewArg + " " + shellQuote(f.Name()) + " {1}", cleanup, nil
}

// runPreview prints the preview for item number index in the file written by
// previewCommand. Its first line is the preview command's name.
func runPreview(file, index string) int {
	data, err := os.ReadFile(file)
	if err != nil {
		return fail(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	i, err := strconv.Atoi(index)
	if err != nil || i < 0 || i+1 >= len(lines) {
		return fail(fmt.Errorf("no item %s", index))
	}
	it, ok := spout.ParseLine(lines[i+1])
	if !ok {
		return fail(fmt.Errorf("bad item line %q", lines[i+1]))
	}
	dir, err := spout.CommandsDir()
	if err != nil {
		return fail(err)
	}
	reg, err := spout.Discover(dir)
	if err != nil {
		return fail(err)
	}
	fmt.Print(spout.Preview(reg, lines[0], it))
	return 0
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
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
