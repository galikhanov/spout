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
	// ShowDetail opens a Detail showing Outcome.Text, Markdown.
	ShowDetail
	// ShowError opens a Detail showing Outcome.Text, an error, as plain
	// text, so that output quoted in it shows as it is.
	ShowError
	// ShowToast shows Outcome.Text in a Toast on the List the action was
	// run from, after running that List's command again.
	ShowToast
	// ShowHUD closes Spout and shows Outcome.Text in a HUD.
	ShowHUD
	// Canceled means the run was stopped before the command finished.
	Canceled
)

// Outcome is the result of running one command.
type Outcome struct {
	Kind  OutcomeKind
	Items []Item
	// Text is a Detail's Markdown, an error, or a Toast's or HUD's message.
	Text string
	// Dir is the folder of the command that printed Items or Text, which
	// relative image paths in their Markdown are read from.
	Dir string
	// Clipboard is text for the terminal to put on the clipboard with OSC
	// 52, when no clipboard tool could.
	Clipboard string
	// Reload says that the installed commands changed, so the registry is
	// out of date.
	Reload bool
}

// maxBadLinesShown bounds the lines that are not Items an error shows.
const maxBadLinesShown = 10

// Execute runs the named command with args and interprets its result.
// Canceling ctx kills the command.
func Execute(ctx context.Context, reg *Registry, name string, args []string) Outcome {
	cmd, ok := reg.Commands[name]
	if !ok {
		return failure("no command %s", name)
	}
	if cmd.run != nil {
		return runBuiltin(ctx, reg, cmd, args)
	}
	return runCommand(ctx, cmd, args)
}

// runBuiltin runs a built-in in Spout's own process. What it returns is
// read as a command's stdout would be.
func runBuiltin(ctx context.Context, reg *Registry, cmd *Command, args []string) Outcome {
	p, err := cmd.run(ctx, reg, args)
	if ctx.Err() != nil {
		return Outcome{Kind: Canceled}
	}
	if err != nil {
		return failure("%s failed: %v", cmd.Name, err)
	}
	out := interpret(cmd, p.text, "")
	out.Clipboard, out.Reload = p.clipboard, p.reload
	return out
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
		return Outcome{Kind: ShowError, Text: text}
	}
	return interpret(cmd, stdout.String(), c.Dir)
}

// interpret turns what cmd printed, running in folder dir, into the outcome
// its @spout.output says.
func interpret(cmd *Command, stdout, dir string) Outcome {
	switch cmd.Output {
	case Toast:
		return Outcome{Kind: ShowToast, Text: strings.TrimSpace(stdout)}
	case HUD:
		return Outcome{Kind: ShowHUD, Text: strings.TrimSpace(stdout)}
	case Detail:
		if !utf8.ValidString(stdout) {
			return failure("%s printed binary data, which a Detail cannot show. To show an image, print Markdown that links to it, such as ![](/path/to/image.png).", cmd.Name)
		}
		return Outcome{Kind: ShowDetail, Text: strings.TrimRight(stdout, "\n"), Dir: dir}
	}
	items, bad := parseOutput(stdout, cmd.Items)
	if len(bad) > 0 {
		return failure("%s", badLinesText(cmd, bad))
	}
	return Outcome{Kind: ShowList, Items: items, Dir: dir}
}

// badLinesText explains why the lines in bad, which cmd printed, are not
// Items: each line with its reason, and the kinds cmd declares.
func badLinesText(cmd *Command, bad []badLine) string {
	var b strings.Builder
	what := "a line that is not an Item"
	if len(bad) > 1 {
		what = fmt.Sprintf("%d lines that are not Items", len(bad))
	}
	fmt.Fprintf(&b, "%s printed %s:\n", cmd.Name, what)
	for _, l := range bad[:min(len(bad), maxBadLinesShown)] {
		fmt.Fprintf(&b, "\nLine %d: %v\n  %q\n", l.number, l.err, l.text)
	}
	if n := len(bad) - maxBadLinesShown; n > 0 {
		fmt.Fprintf(&b, "\nand %d more.\n", n)
	}
	b.WriteString("\nEach line is the kind, then one column for each name its @spout.item lists, separated by tabs.")
	if len(cmd.Items) > 0 {
		b.WriteString(" Its kinds:\n")
		for _, s := range cmd.Items {
			fmt.Fprintf(&b, "\n# @spout.item %s", s)
		}
	}
	return b.String()
}

func failure(format string, args ...any) Outcome {
	return Outcome{Kind: ShowError, Text: fmt.Sprintf(format, args...)}
}
