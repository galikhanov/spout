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
	// Finish ends the chain and exits with status 0.
	Finish
)

// Outcome is the result of running one command.
type Outcome struct {
	Kind     OutcomeKind
	Items    []Item
	Text     string
	ExitCode int
}

const maxInvalidLinesShown = 10

// Execute runs the named command, or built-in, with args and interprets its result.
func Execute(reg *Registry, name string, args []string) Outcome {
	if strings.HasPrefix(name, builtinNamespace+"/") {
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
		return Outcome{Kind: Finish}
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
	return Outcome{Kind: ShowItems, Items: items}
}

func failure(format string, args ...any) Outcome {
	return Outcome{Kind: ShowText, Text: fmt.Sprintf(format, args...), ExitCode: 1}
}
