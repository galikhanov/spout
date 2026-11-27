package spout

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Command is an executable found under the commands directory.
type Command struct {
	Name  string
	Path  string
	Title string
	Start bool
	Final bool
	// Then says where Spout goes after this command finishes. Only meaningful
	// when Final is set.
	Then FinalMode
	// Actions marks a List about a single Item, an ActionPanel. Going back
	// after an action skips it, because its Item has probably changed.
	Actions bool
	// Items are the @spout.item declarations: the kinds of Item this command prints.
	Items []ItemSpec
}

// FinalMode is the value of the @spout.final header.
type FinalMode string

const (
	// Hide closes Spout: the CLI exits, the macOS app hides its window.
	Hide FinalMode = "hide"
	// Return goes back to the list the item was picked from, skipping menus,
	// and runs it again.
	Return FinalMode = "return"
)

// Declares reports whether the command has an @spout.item declaration for name.
func (c *Command) Declares(name string) bool {
	return slices.ContainsFunc(c.Items, func(s ItemSpec) bool { return s.Command == name })
}

// Registry holds every usable command, plus warnings about files that were skipped.
type Registry struct {
	Commands map[string]*Command
	Warnings []string
}

const builtinOwner = "spout"

// entryName is the base name, before any extension, of the file that runs a command.
const entryName = "main"

var nameSegment = regexp.MustCompile(`^[a-z0-9-]+$`)

// ValidName reports whether name is `owner/command`, each part built from a-z, 0-9 and -.
func ValidName(name string) bool {
	owner, cmd, ok := strings.Cut(name, "/")
	return ok && nameSegment.MatchString(owner) && nameSegment.MatchString(cmd)
}

// CommandsDir returns $XDG_CONFIG_HOME/spout/commands, defaulting to ~/.config.
func CommandsDir() (string, error) {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "spout", "commands"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "spout", "commands"), nil
}

// Discover loads the commands in dir, laid out as <owner>/<command>/main.*.
// Problems with individual files become warnings rather than errors.
func Discover(dir string) (*Registry, error) {
	reg := &Registry{Commands: map[string]*Command{}}
	owners, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		reg.warn("commands directory %s does not exist", dir)
		return reg, nil
	}
	if err != nil {
		return nil, err
	}
	for _, o := range owners {
		if hidden(o.Name()) {
			continue
		}
		ownerPath := filepath.Join(dir, o.Name())
		if !isDir(ownerPath) {
			reg.warn("%s: commands live in <owner>/<command>/main.*, file ignored", o.Name())
			continue
		}
		if o.Name() == builtinOwner {
			reg.warn("%s/: the spout owner is reserved for built-ins, folder ignored", o.Name())
			continue
		}
		if !nameSegment.MatchString(o.Name()) {
			reg.warn("%s/: invalid owner name (use a-z, 0-9 and -), folder ignored", o.Name())
			continue
		}
		cmds, err := os.ReadDir(ownerPath)
		if err != nil {
			reg.warn("%s/: %v", o.Name(), err)
			continue
		}
		for _, c := range cmds {
			cmdPath := filepath.Join(ownerPath, c.Name())
			// Files next to command folders, such as a README, belong to the owner.
			if hidden(c.Name()) || !isDir(cmdPath) {
				continue
			}
			reg.add(o.Name()+"/"+c.Name(), cmdPath)
		}
	}
	reg.checkReferences()
	return reg, nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// StartCommands returns the commands marked @spout.start, ordered by title.
func (r *Registry) StartCommands() []*Command {
	var out []*Command
	for _, c := range r.Commands {
		if c.Start {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ti, tj := strings.ToLower(out[i].Title), strings.ToLower(out[j].Title)
		if ti != tj {
			return ti < tj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (r *Registry) add(name, dir string) {
	if !ValidName(name) {
		r.warn("%s/: invalid command name (use a-z, 0-9 and -), folder ignored", name)
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		r.warn("%s/: %v", name, err)
		return
	}
	var mains []string
	for _, e := range entries {
		base := e.Name()
		if !e.IsDir() && strings.TrimSuffix(base, filepath.Ext(base)) == entryName {
			mains = append(mains, base)
		}
	}
	switch len(mains) {
	case 0:
		r.warn("%s/: no %s file, skipped", name, entryName)
		return
	case 1:
	default:
		r.warn("%s/: several %s files (%s), skipped", name, entryName, strings.Join(mains, ", "))
		return
	}
	path := filepath.Join(dir, mains[0])
	info, err := os.Stat(path)
	if err != nil {
		r.warn("%s/%s: %v", name, mains[0], err)
		return
	}
	if info.Mode()&0o111 == 0 {
		r.warn("%s/%s: not executable, skipped", name, mains[0])
		return
	}
	headers, err := readHeaders(path)
	if err != nil {
		r.warn("%s/%s: %v", name, mains[0], err)
		return
	}
	cmd := &Command{Name: name, Path: path, Title: name, Then: Hide}
	for _, h := range headers {
		switch h.key {
		case "start":
			cmd.Start = true
		case "title":
			if h.value != "" {
				cmd.Title = h.value
			}
		case "actions":
			cmd.Actions = true
		case "final":
			cmd.Final = true
			switch mode := FinalMode(h.value); mode {
			case "", Hide:
			case Return:
				cmd.Then = mode
			default:
				r.warn("%s: unknown @spout.final value %q, using hide", name, h.value)
			}
		case "item":
			if spec, ok := r.parseItemSpec(name, h.value); ok {
				if cmd.Declares(spec.Command) {
					r.warn("%s: @spout.item %s is declared twice, the first one is used", name, spec.Command)
					continue
				}
				cmd.Items = append(cmd.Items, spec)
			}
		default:
			r.warn("%s: unknown header @spout.%s", name, h.key)
		}
	}
	switch {
	case cmd.Final && len(cmd.Items) > 0:
		r.warn("%s: a final command prints no Items, its @spout.item headers are ignored", name)
		cmd.Items = nil
	case !cmd.Final && len(cmd.Items) == 0:
		r.warn("%s: declares no @spout.item, so any Item it prints is an error", name)
	}
	r.Commands[name] = cmd
}

// parseItemSpec reads the value of an @spout.item header, `<command> <field>…`.
// A malformed declaration is reported as a warning and ignored.
func (r *Registry) parseItemSpec(name, value string) (ItemSpec, bool) {
	words := strings.Fields(value)
	if len(words) == 0 || !ValidName(words[0]) {
		r.warn("%s: @spout.item %q must start with a command name, ignored", name, value)
		return ItemSpec{}, false
	}
	spec := ItemSpec{Command: words[0], Fields: words[1:]}
	for i, f := range spec.Fields {
		if !slices.Contains(knownFields, f) {
			r.warn("%s: @spout.item %s: unknown field %q (use %s), ignored", name, spec.Command, f, strings.Join(knownFields, ", "))
			return ItemSpec{}, false
		}
		if slices.Contains(spec.Fields[:i], f) {
			r.warn("%s: @spout.item %s lists %s twice, ignored", name, spec.Command, f)
			return ItemSpec{}, false
		}
	}
	if !slices.Contains(spec.Fields, FieldTitle) {
		r.warn("%s: @spout.item %s must list the title field, ignored", name, spec.Command)
		return ItemSpec{}, false
	}
	return spec, true
}

// checkReferences warns about commands named in @spout.item that are not
// installed, so a broken chain shows up before anyone picks it.
func (r *Registry) checkReferences() {
	for _, c := range r.Commands {
		for _, s := range c.Items {
			if !r.Exists(s.Command) {
				r.warn("%s refers to %s, which is not installed", c.Name, s.Command)
			}
		}
	}
	sort.Strings(r.Warnings)
}

// IsActions reports whether the view name shows is about one Item, an
// ActionPanel or an Alert, which @spout.final return skips.
func (r *Registry) IsActions(name string) bool {
	if name == ConfirmAlertCommand {
		return true
	}
	c := r.Commands[name]
	return c != nil && c.Actions
}

// Exists reports whether name is a built-in or an installed command.
func (r *Registry) Exists(name string) bool {
	if _, ok := builtins[name]; ok {
		return true
	}
	_, ok := r.Commands[name]
	return ok
}

func (r *Registry) warn(format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

func hidden(name string) bool { return strings.HasPrefix(name, ".") }

const (
	headerLines    = 20
	headerMaxBytes = 64 << 10
)

var headerPattern = regexp.MustCompile(`@spout\.([a-z]+)(?:[ \t]+(.*?))?[ \t]*$`)

type header struct{ key, value string }

// readHeaders collects `@spout.<key> <value>` markers from the first lines of a
// file, in order, whatever comment syntax surrounds them.
func readHeaders(path string) ([]header, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var headers []header
	r := bufio.NewReader(io.LimitReader(f, headerMaxBytes))
	for range headerLines {
		line, err := r.ReadString('\n')
		if m := headerPattern.FindStringSubmatch(strings.TrimRight(line, "\r\n")); m != nil {
			headers = append(headers, header{m[1], m[2]})
		}
		if err != nil {
			break
		}
	}
	return headers, nil
}
