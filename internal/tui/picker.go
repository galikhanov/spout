package tui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// PickStatus says how the picker ended.
type PickStatus int

const (
	Picked PickStatus = iota
	// Back means the user pressed Esc or Ctrl-C.
	Back
	// NoMatch means the user pressed Enter while nothing matched the query.
	NoMatch
)

// Pick shows labels in fzf and returns the index of the chosen one.
//
// fzf receives `index<TAB>label` lines and only displays the label, so the
// chosen line maps back to its item without parsing the label again.
//
// footer, when not empty, is shown below the list. preview, when not empty,
// is a shell command fzf runs for the highlighted line; `{1}` in it is
// replaced with that line's index.
func Pick(prompt, header, footer string, labels []string, preview string) (int, PickStatus, error) {
	var in bytes.Buffer
	for i, l := range labels {
		fmt.Fprintf(&in, "%d\t%s\n", i, l)
	}
	// The reverse layout puts the prompt at the top, matching ShowText, which draws from the top down.
	args := []string{"--layout=reverse", "--delimiter", "\t", "--with-nth", "2..", "--ansi", "--prompt", prompt}
	if header != "" {
		args = append(args, "--header", header)
	}
	if footer != "" {
		args = append(args, "--footer", footer)
	}
	if preview != "" {
		args = append(args, "--preview", preview, "--preview-window", "right,50%,wrap")
	}
	c := exec.Command("fzf", args...)
	c.Stdin = &in
	c.Stderr = os.Stderr
	out, err := c.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			switch exitErr.ExitCode() {
			case 1:
				return 0, NoMatch, nil
			case 130:
				return 0, Back, nil
			}
		}
		if errors.Is(err, exec.ErrNotFound) {
			return 0, 0, errors.New("fzf not found on PATH; install it from https://github.com/junegunn/fzf")
		}
		return 0, 0, fmt.Errorf("fzf: %w", err)
	}
	idx, _, _ := strings.Cut(strings.TrimRight(string(out), "\n"), "\t")
	i, err := strconv.Atoi(idx)
	if err != nil || i < 0 || i >= len(labels) {
		return 0, 0, fmt.Errorf("fzf returned an unexpected line: %q", out)
	}
	return i, Picked, nil
}
