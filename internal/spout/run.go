package spout

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// OutcomeKind says which view should show the result of a command.
type OutcomeKind int

const (
	// ShowList opens a List over Outcome.Items, which may be empty.
	ShowList OutcomeKind = iota
	// ShowDetail shows Outcome.Text: the Markdown a `@spout.output detail`
	// command printed or, when Outcome.ExitCode is not 0, an error in plain
	// text. Closing it exits with Outcome.ExitCode.
	ShowDetail
	// Finish ends the chain. Outcome.Output, Toast or HUD, says how to show
	// Outcome.Message, the command's result message.
	Finish
	// Canceled means the run was stopped before the command finished.
	Canceled
)

// Outcome is the result of running one command.
type Outcome struct {
	Kind     OutcomeKind
	Items    []Item
	Text     string
	ExitCode int
	Output   Output
	Message  string
	// Dir is the folder of the command that printed Items or Text, which
	// relative image paths in their Markdown are read from.
	Dir string
}

const maxInvalidLinesShown = 10

// Execute runs the named command with args and interprets its result.
// Canceling ctx kills the command.
func Execute(ctx context.Context, reg *Registry, name string, args []string) Outcome {
	cmd, ok := reg.Commands[name]
	if !ok {
		return failure("no command %s", name)
	}
	return runCommand(ctx, cmd, args)
}

func runCommand(ctx context.Context, cmd *Command, args []string) Outcome {
	c := exec.CommandContext(ctx, cmd.Path, args...)
	c.Dir = filepath.Dir(cmd.Path)
	killGroupOnCancel(c)
	var stdout, stderr bytes.Buffer
	c.Stdout = &stdout
	c.Stderr = &stderr
	err := c.Run()
	if ctx.Err() != nil {
		return Outcome{Kind: Canceled}
	}
	if err != nil {
		status := err.Error()
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() >= 0 {
			status = fmt.Sprintf("exit status %d", exitErr.ExitCode())
		}
		text := fmt.Sprintf("%s failed: %s", cmd.Name, status)
		if msg := strings.TrimRight(stderr.String(), "\n"); msg != "" {
			text += "\n\n" + msg
		}
		return Outcome{Kind: ShowDetail, Text: text, ExitCode: 1}
	}
	switch cmd.Output {
	case Toast, HUD:
		return Outcome{Kind: Finish, Output: cmd.Output, Message: strings.TrimSpace(stdout.String())}
	case Detail:
		if !utf8.Valid(stdout.Bytes()) {
			return failure("%s printed binary data, which a Detail cannot show. To show an image, print Markdown that links to it, such as ![](/path/to/image.png).", cmd.Name)
		}
		return Outcome{Kind: ShowDetail, Text: strings.TrimRight(stdout.String(), "\n"), Dir: c.Dir}
	}
	items, invalid, undeclared := parseOutput(stdout.String(), cmd.Items)
	if len(undeclared) > 0 {
		var example strings.Builder
		for _, n := range undeclared {
			fmt.Fprintf(&example, "\n# @spout.item %s title\n# @spout.action %s \"Show\" spout/detail {title}", n, n)
		}
		text := fmt.Sprintf("%s printed Items of kinds it does not declare: %s\n\nDeclare each one and its actions in its header, for example:\n%s",
			cmd.Name, strings.Join(undeclared, ", "), example.String())
		return Outcome{Kind: ShowDetail, Text: text, ExitCode: 1}
	}
	if len(invalid) > 0 {
		shown := invalid
		if len(shown) > maxInvalidLinesShown {
			shown = shown[:maxInvalidLinesShown]
		}
		var decls strings.Builder
		for _, s := range cmd.Items {
			fmt.Fprintf(&decls, "\n# @spout.item %s", s)
		}
		text := fmt.Sprintf("%s printed %d line(s) that are not Items:\n\n%s\n\nEach line must be the kind, then one column for each name its declaration lists, separated by tabs, with a non-empty title. Its kinds:\n%s",
			cmd.Name, len(invalid), strings.Join(shown, "\n"), decls.String())
		return Outcome{Kind: ShowDetail, Text: text, ExitCode: 1}
	}
	return Outcome{Kind: ShowList, Items: items, Dir: c.Dir}
}

func failure(format string, args ...any) Outcome {
	return Outcome{Kind: ShowDetail, Text: fmt.Sprintf(format, args...), ExitCode: 1}
}
