package spout

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Built-in commands, owned by the reserved spout owner.
const (
	OpenCommand = "spout/open"
	CopyCommand = "spout/copy-to-clipboard"
	// DetailCommand shows its arguments, one per line, in a Detail.
	DetailCommand = "spout/detail"
	// ConfirmAlertCommand asks before running another command. Its arguments
	// are that command's name and arguments.
	ConfirmAlertCommand = "spout/confirm-alert"
)

var builtins = map[string]bool{OpenCommand: true, CopyCommand: true, DetailCommand: true, ConfirmAlertCommand: true}

func runBuiltin(name string, args []string) Outcome {
	switch name {
	case OpenCommand:
		if len(args) == 0 || args[0] == "" {
			return failure("%s needs a target argument", name)
		}
		if err := openTarget(args[0]); err != nil {
			return failure("%s %s: %v", name, args[0], err)
		}
		return Outcome{Kind: Finish, Then: Hide}
	case CopyCommand:
		if len(args) == 0 {
			return failure("%s needs a text argument", name)
		}
		if err := copyText(args[0]); err != nil {
			return failure("%s: %v", name, err)
		}
		return Outcome{Kind: Finish, Then: Hide, Message: "Copied to the clipboard"}
	case ConfirmAlertCommand:
		if len(args) == 0 || args[0] == "" {
			return failure("%s needs the command to run as its first argument", name)
		}
		return Outcome{Kind: ShowAlert, Confirm: Item{Command: args[0], Args: args[1:]}}
	case DetailCommand:
		return Outcome{Kind: ShowDetail, Text: strings.Join(args, "\n")}
	}
	return failure("no built-in command %s", name)
}

func openTarget(target string) error {
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	out, err := exec.Command(opener, target).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}

func copyText(text string) error {
	for _, argv := range clipboardCommands() {
		if _, err := exec.LookPath(argv[0]); err != nil {
			continue
		}
		c := exec.Command(argv[0], argv[1:]...)
		c.Stdin = strings.NewReader(text)
		if out, err := c.CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %w: %s", argv[0], err, strings.TrimSpace(string(out)))
		}
		return nil
	}
	return copyOSC52(text)
}

func clipboardCommands() [][]string {
	if runtime.GOOS == "darwin" {
		return [][]string{{"pbcopy"}}
	}
	var cmds [][]string
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		cmds = append(cmds, []string{"wl-copy"})
	}
	if os.Getenv("DISPLAY") != "" {
		cmds = append(cmds, []string{"xclip", "-selection", "clipboard"})
	}
	return cmds
}

// copyOSC52 asks the terminal itself to set the clipboard, which also works over SSH.
func copyOSC52(text string) error {
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("no clipboard tool found and no terminal for OSC 52: %w", err)
	}
	defer tty.Close()
	_, err = fmt.Fprintf(tty, "\x1b]52;c;%s\a", base64.StdEncoding.EncodeToString([]byte(text)))
	return err
}
