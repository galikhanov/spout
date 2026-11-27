package spout

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// OutcomeKind says what the screen should do after a command has run.
type OutcomeKind int

const (
	// ShowItems opens a picker over Outcome.Items.
	ShowItems OutcomeKind = iota
	// ShowText shows Outcome.Text until a key is pressed. Esc goes back; any
	// other key exits with Outcome.ExitCode.
	ShowText
	// Finish ends the chain. Outcome.Then says where to go next, and
	// Outcome.Message is the command's result message.
	Finish
)

// Outcome is the result of running one command.
type Outcome struct {
	Kind     OutcomeKind
	Items    []Item
	Text     string
	ExitCode int
	Then     FinalMode
	Message  string
}

const maxInvalidLinesShown = 10

// Execute runs the named command, or built-in, with args and interprets its result.
func Execute(reg *Registry, name string, args []string) Outcome {
	if strings.HasPrefix(name, builtinOwner+"/") {
		return runBuiltin(name, args)
	}
	cmd, ok := reg.Commands[name]
	if !ok {
		return failure("no command %s", name)
	}
	return runCommand(cmd, args)
}

func runCommand(cmd *Command, args []string) Outcome {
	c := exec.Command(cmd.Path, args...)
	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		status := err.Error()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() >= 0 {
			status = fmt.Sprintf("exit status %d", exitErr.ExitCode())
		}
		text := fmt.Sprintf("%s failed: %s", cmd.Name, status)
		if msg := strings.TrimRight(stderr.String(), "\n"); msg != "" {
			text += "\n\n" + msg
		}
		return Outcome{Kind: ShowText, Text: text, ExitCode: 1}
	}
	if cmd.Final {
		return Outcome{Kind: Finish, Then: cmd.Then, Message: strings.TrimSpace(stdout.String())}
	}
	items, invalid := ParseOutput(stdout.String())
	if len(invalid) > 0 {
		shown := invalid
		if len(shown) > maxInvalidLinesShown {
			shown = shown[:maxInvalidLinesShown]
		}
		text := fmt.Sprintf("%s printed %d line(s) that are not items (expected command<TAB>display<TAB>args…):\n\n%s",
			cmd.Name, len(invalid), strings.Join(shown, "\n"))
		return Outcome{Kind: ShowText, Text: text, ExitCode: 1}
	}
	if len(items) == 0 {
		return Outcome{Kind: ShowText, Text: "No results"}
	}
	if undeclared := undeclaredCommands(cmd, items); len(undeclared) > 0 {
		text := fmt.Sprintf("%s printed items for commands it does not list in @spout.items: %s\n\nAdd them to its header, for example:\n\n# @spout.items %s",
			cmd.Name, strings.Join(undeclared, ", "), strings.Join(append(cmd.Items[:len(cmd.Items):len(cmd.Items)], undeclared...), " "))
		return Outcome{Kind: ShowText, Text: text, ExitCode: 1}
	}
	return Outcome{Kind: ShowItems, Items: items}
}

// undeclaredCommands returns, in order of first use, the commands named by
// items that cmd does not list in @spout.items. An item for spout/confirm
// names two commands: spout/confirm itself and the one it will run.
func undeclaredCommands(cmd *Command, items []Item) []string {
	var out []string
	seen := map[string]bool{}
	check := func(name string) {
		if !cmd.Lists(name) && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	for _, it := range items {
		check(it.Command)
		if it.Command == ConfirmCommand && len(it.Args) > 0 {
			check(it.Args[0])
		}
	}
	return out
}

func failure(format string, args ...any) Outcome {
	return Outcome{Kind: ShowText, Text: fmt.Sprintf(format, args...), ExitCode: 1}
}

// Preview runs the preview command name for it, passing the item's command
// followed by its arguments, and returns the text to show in the preview pane.
// A failure is described in the returned text rather than reported as an error,
// because the pane is the only place the user would see it.
func Preview(reg *Registry, name string, it Item) string {
	cmd, ok := reg.Commands[name]
	if !ok {
		return "no command " + name
	}
	c := exec.Command(cmd.Path, append([]string{it.Command}, it.Args...)...)
	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		return fmt.Sprintf("%s failed: %v\n\n%s", name, err, stderr.String())
	}
	return stdout.String()
}
