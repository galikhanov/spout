package spout

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// ConfirmCommand asks before running another command. Its arguments are that
// command's name and arguments.
const ConfirmCommand = "spout/confirm"

// builtins are the commands of the reserved spout owner.
var builtins = map[string]bool{"spout/open": true, "spout/copy": true, "spout/show": true, ConfirmCommand: true}

func runBuiltin(name string, args []string) Outcome {
	switch name {
	case "spout/open":
		if len(args) == 0 || args[0] == "" {
			return failure("spout/open needs a target argument")
		}
		if err := openTarget(args[0]); err != nil {
			return failure("spout/open %s: %v", args[0], err)
		}
		return Outcome{Kind: Finish, Then: Hide}
	case "spout/copy":
		if len(args) == 0 {
			return failure("spout/copy needs a text argument")
		}
		if err := copyText(args[0]); err != nil {
			return failure("spout/copy: %v", err)
		}
		return Outcome{Kind: Finish, Then: Hide, Message: "Copied to the clipboard"}
	case ConfirmCommand:
		if len(args) == 0 || args[0] == "" {
			return failure("spout/confirm needs the command to run as its first argument")
		}
		return Outcome{Kind: ShowItems, Items: []Item{{Command: args[0], Display: "Yes, continue", Args: args[1:]}}}
	case "spout/show":
		return Outcome{Kind: ShowText, Text: strings.Join(args, "\n")}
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
