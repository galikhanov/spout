package spout

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// copied is the message of the built-ins that copy.
const copied = "Copied to the clipboard"

func openTarget(ctx context.Context, _ *Registry, args []string) (printed, error) {
	if len(args) == 0 || args[0] == "" {
		return printed{}, errors.New("needs a target argument")
	}
	return printed{}, runTool(ctx, nil, opener(), args[0])
}

// opener is the platform's tool that opens a file, app or URL.
func opener() string {
	if runtime.GOOS == "darwin" {
		return "open"
	}
	return "xdg-open"
}

func copyText(ctx context.Context, _ *Registry, args []string) (printed, error) {
	if len(args) == 0 {
		return printed{}, errors.New("needs a text argument")
	}
	text := args[0]
	var err error
	switch {
	case have("pbcopy"):
		err = runTool(ctx, strings.NewReader(text), "pbcopy")
	case os.Getenv("WAYLAND_DISPLAY") != "" && have("wl-copy"):
		err = runTool(ctx, strings.NewReader(text), "wl-copy")
	case os.Getenv("DISPLAY") != "" && have("xclip"):
		err = runTool(ctx, strings.NewReader(text), "xclip", "-selection", "clipboard")
	default:
		// OSC 52 asks the terminal itself, which also works over SSH. Spout
		// sends it through its own output, which owns the terminal.
		return printed{text: copied, clipboard: text}, nil
	}
	return printed{text: copied}, err
}

// appleImageClasses are the AppleScript classes macOS copies image files
// as, by extension, so they paste into chats and editors as images.
var appleImageClasses = map[string]string{
	".png": "«class PNGf»", ".jpg": "JPEG picture", ".jpeg": "JPEG picture",
	".gif": "GIF picture", ".tif": "TIFF picture", ".tiff": "TIFF picture",
}

func copyFile(ctx context.Context, _ *Registry, args []string) (printed, error) {
	if len(args) == 0 || args[0] == "" {
		return printed{}, errors.New("needs a path argument")
	}
	path, err := filepath.Abs(args[0])
	if err != nil {
		return printed{}, err
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return printed{}, fmt.Errorf("no file %s", args[0])
	}
	if runtime.GOOS == "darwin" {
		script := "set the clipboard to (POSIX file (item 1 of argv))"
		if class := appleImageClasses[strings.ToLower(filepath.Ext(path))]; class != "" {
			script = "set the clipboard to (read (POSIX file (item 1 of argv)) as " + class + ")"
		}
		return printed{text: copied}, runTool(ctx, nil, "osascript", "-e", "on run argv", "-e", script, "-e", "end run", path)
	}
	// Other files are copied as a list of URIs, which file managers paste.
	mime, data := "text/uri-list", []byte(fileURI(path)+"\n")
	if t := sniff(path); strings.HasPrefix(t, "image/") {
		if data, err = os.ReadFile(path); err != nil {
			return printed{}, err
		}
		mime = t
	}
	switch {
	case os.Getenv("WAYLAND_DISPLAY") != "" && have("wl-copy"):
		err = runTool(ctx, bytes.NewReader(data), "wl-copy", "--type", mime)
	case os.Getenv("DISPLAY") != "" && have("xclip"):
		err = runTool(ctx, bytes.NewReader(data), "xclip", "-selection", "clipboard", "-t", mime)
	default:
		err = errors.New("copying a file needs wl-copy or xclip")
	}
	return printed{text: copied}, err
}

// sniff is the media type of the file at path, from its first bytes.
func sniff(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	return http.DetectContentType(head[:n])
}

func fileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func reveal(ctx context.Context, _ *Registry, args []string) (printed, error) {
	if len(args) == 0 || args[0] == "" {
		return printed{}, errors.New("needs a path argument")
	}
	path, err := filepath.Abs(args[0])
	if err != nil {
		return printed{}, err
	}
	if _, err := os.Stat(path); err != nil {
		return printed{}, fmt.Errorf("no file %s", args[0])
	}
	if runtime.GOOS == "darwin" {
		return printed{}, runTool(ctx, nil, "open", "-R", path)
	}
	// Most Linux file managers select a file through this D-Bus interface;
	// the others can at least open its folder.
	err = runTool(ctx, nil, "dbus-send", "--session", "--print-reply", "--dest=org.freedesktop.FileManager1",
		"/org/freedesktop/FileManager1", "org.freedesktop.FileManager1.ShowItems",
		"array:string:"+fileURI(path), "string:")
	if err != nil {
		err = runTool(ctx, nil, "xdg-open", filepath.Dir(path))
	}
	return printed{}, err
}

func detail(_ context.Context, _ *Registry, args []string) (printed, error) {
	return printed{text: strings.Join(args, "\n")}, nil
}

func have(tool string) bool {
	_, err := exec.LookPath(tool)
	return err == nil
}

// runTool runs a platform tool with stdin, and fails with what it wrote to
// stderr. Its stdout is dropped, as it would otherwise become the result
// message.
func runTool(ctx context.Context, stdin io.Reader, name string, args ...string) error {
	c := exec.CommandContext(ctx, name, args...)
	killGroupOnCancel(c)
	c.Stdin = stdin
	var stderr bytes.Buffer
	c.Stderr = &stderr
	if err := c.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("%s: %s", name, msg)
		}
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}
