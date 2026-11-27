package spout

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
)

// OutcomeKind says which view should show the result of a command.
type OutcomeKind int

const (
	// ShowList opens a List over Outcome.Items, which may be empty.
	ShowList OutcomeKind = iota
	// ShowDetail shows Outcome.Text. Closing it exits with Outcome.ExitCode.
	ShowDetail
	// ShowAlert asks whether to run Outcome.Confirm.
	ShowAlert
	// Finish ends the chain. Outcome.Then says where to go next, and
	// Outcome.Message is the command's result message.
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
	Confirm  Item
	Then     FinalMode
	Message  string
}

const maxInvalidLinesShown = 10

// Execute runs the named command, or built-in, with args and interprets its
// result. Canceling ctx kills the command.
func Execute(ctx context.Context, reg *Registry, name string, args []string) Outcome {
	if strings.HasPrefix(name, builtinOwner+"/") {
		return runBuiltin(name, args)
	}
	cmd, ok := reg.Commands[name]
	if !ok {
		return failure("no command %s", name)
	}
	return runCommand(ctx, cmd, args)
}

func runCommand(ctx context.Context, cmd *Command, args []string) Outcome {
	c := exec.CommandContext(ctx, cmd.Path, args...)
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
	if cmd.Final {
		return Outcome{Kind: Finish, Then: cmd.Then, Message: strings.TrimSpace(stdout.String())}
	}
	items, invalid, undeclared := parseOutput(stdout.String(), cmd.Items)
	undeclared = appendConfirmTargets(undeclared, cmd, items)
	if len(undeclared) > 0 {
		var example strings.Builder
		for _, n := range undeclared {
			fmt.Fprintf(&example, "\n# @spout.item %s title", n)
		}
		text := fmt.Sprintf("%s printed Items for commands it does not declare: %s\n\nDeclare each one in its header, for example:\n%s",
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
		text := fmt.Sprintf("%s printed %d line(s) that are not Items:\n\n%s\n\nEach line must be the command, the fields its declaration lists, with a non-empty title, then the arguments, separated by tabs. Its declarations:\n%s",
			cmd.Name, len(invalid), strings.Join(shown, "\n"), decls.String())
		return Outcome{Kind: ShowDetail, Text: text, ExitCode: 1}
	}
	return Outcome{Kind: ShowList, Items: items}
}

// appendConfirmTargets adds to undeclared the commands that spout/confirm-alert
// Items would run but cmd does not declare.
func appendConfirmTargets(undeclared []string, cmd *Command, items []Item) []string {
	for _, it := range items {
		if it.Command != ConfirmAlertCommand || len(it.Args) == 0 {
			continue
		}
		if target := it.Args[0]; !cmd.Declares(target) && !slices.Contains(undeclared, target) {
			undeclared = append(undeclared, target)
		}
	}
	return undeclared
}

func failure(format string, args ...any) Outcome {
	return Outcome{Kind: ShowDetail, Text: fmt.Sprintf(format, args...), ExitCode: 1}
}
