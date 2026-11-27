package tui

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
)

const (
	altScreenOn  = "\x1b[?1049h\x1b[H\x1b[2J\x1b[?25l"
	altScreenOff = "\x1b[?25h\x1b[?1049l"
	dim          = "\x1b[2m"
	reset        = "\x1b[0m"
)

// ShowText fills the terminal with text and waits for a single key press.
// footer, when not empty, is shown above the key hints. It reports whether
// the key was Esc.
func ShowText(header, text, footer string) (back bool, err error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false, err
	}
	defer tty.Close()

	var b strings.Builder
	b.WriteString(altScreenOn)
	if header != "" {
		b.WriteString(dim + header + reset + "\n\n")
	}
	b.WriteString(text)
	if footer != "" {
		b.WriteString("\n\n" + footer)
	}
	b.WriteString("\n\n" + dim + "esc back · any other key close" + reset)
	// Raw mode turns off newline translation, so lines need explicit carriage returns.
	fmt.Fprint(tty, strings.ReplaceAll(b.String(), "\n", "\r\n"))
	defer fmt.Fprint(tty, altScreenOff)

	state, err := term.MakeRaw(int(tty.Fd()))
	if err != nil {
		return false, err
	}
	defer term.Restore(int(tty.Fd()), state)

	// A lone Esc arrives as one byte; keys such as arrows arrive as a longer
	// escape sequence in the same read and count as "any other key".
	buf := make([]byte, 16)
	n, err := tty.Read(buf)
	if err != nil {
		return false, err
	}
	return n == 1 && buf[0] == 0x1b, nil
}

// Status prints a transient one-line message, such as "running gh/prs…", to stderr.
func Status(msg string) {
	if term.IsTerminal(int(os.Stderr.Fd())) {
		fmt.Fprint(os.Stderr, "\r\x1b[2K"+dim+msg+reset)
	}
}

// ClearStatus removes the message printed by Status.
func ClearStatus() {
	if term.IsTerminal(int(os.Stderr.Fd())) {
		fmt.Fprint(os.Stderr, "\r\x1b[2K")
	}
}
