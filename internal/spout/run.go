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
	return runCommand(ctx, cmd, args)
}

func runCommand(ctx context.Context, cmd *Command, args []string) Outcome {
	var c *exec.Cmd
	if cmd.Script != "" {
		// sh names the script by its $0, which here is the command's name.
		c = exec.CommandContext(ctx, "/bin/sh", append([]string{"-c", cmd.Script, cmd.Name}, args...)...)
	} else {
		c = exec.CommandContext(ctx, cmd.Path, args...)
		c.Dir = filepath.Dir(cmd.Path)
	}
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
	switch cmd.Output {
	case Toast:
		return Outcome{Kind: ShowToast, Text: strings.TrimSpace(stdout.String())}
	case HUD:
		return Outcome{Kind: ShowHUD, Text: strings.TrimSpace(stdout.String())}
	case Detail:
		if !utf8.Valid(stdout.Bytes()) {
			return failure("%s printed binary data, which a Detail cannot show. To show an image, print Markdown that links to it, such as ![](/path/to/image.png).", cmd.Name)
		}
		return Outcome{Kind: ShowDetail, Text: strings.TrimRight(stdout.String(), "\n"), Dir: c.Dir}
	}
	items, bad := parseOutput(stdout.String(), cmd.Items)
	if len(bad) > 0 {
		return failure("%s", badLinesText(cmd, bad))
	}
	return Outcome{Kind: ShowList, Items: items, Dir: c.Dir}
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
