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
	Name string
	Path string
	// Root lists the command on the root List, as an Item titled Title whose
	// one action is titled ActionTitle.
	Root        bool
	Title       string
	ActionTitle string
	// Confirm asks, with an Alert titled by ActionTitle, before the command
	// runs from the root List. Other Lists' actions ask only when they are
	// marked --confirm themselves.
	Confirm bool
	// Output says where Spout shows what the command prints.
	Output Output
	// Items are the kinds of Item this command prints, from its @spout.item
	// and @spout.action declarations.
	Items []ItemSpec
}

// Output is the value of the @spout.output header: where Spout shows what a
// command prints.
type Output string

const (
	// List pushes a List of the Items the command prints.
	List Output = "list"
	// Detail pushes a Detail showing the command's stdout.
	Detail Output = "detail"
	// Toast shows the message in a Toast on the List the action was run
	// from, after running that List's command again.
	Toast Output = "toast"
	// HUD shows the message in a HUD and closes Spout: the CLI prints it and
	// exits, the macOS app hides its window.
	HUD Output = "hud"
)

var outputs = []Output{List, Detail, Toast, HUD}

// Kind returns the command's declaration of the named kind, or nil.
func (c *Command) Kind(name string) *ItemSpec {
	i := slices.IndexFunc(c.Items, func(s ItemSpec) bool { return s.Kind == name })
	if i < 0 {
		return nil
	}
	return &c.Items[i]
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

// Discover loads the built-in commands and the commands in dir, laid out as
// <owner>/<command>/main.*. Problems with individual files become warnings
// rather than errors.
func Discover(dir string) (*Registry, error) {
	reg := &Registry{Commands: map[string]*Command{}}
	reg.addBuiltins()
	owners, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		reg.warn("commands directory %s does not exist", dir)
		reg.checkReferences()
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

// RootCommands returns the commands marked @spout.root, ordered by title.
func (r *Registry) RootCommands() []*Command {
	var out []*Command
	for _, c := range r.Commands {
		if c.Root {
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
	cmd := &Command{Name: name, Path: path, Title: name, Output: List}
	outputSeen := false
	var actions, details []string
	for _, h := range headers {
		switch h.key {
		case "root":
			if cmd.Root {
				r.warn("%s: @spout.root is declared twice, the first one is used", name)
				continue
			}
			r.parseRoot(cmd, h.value)
		case "output":
			if outputSeen {
				r.warn("%s: @spout.output is declared twice, the first one is used", name)
				continue
			}
			outputSeen = true
			if o := Output(h.value); slices.Contains(outputs, o) {
				cmd.Output = o
			} else {
				r.warn("%s: unknown @spout.output value %q (use %s), using list", name, h.value, outputNames())
			}
		case "item":
			if spec, ok := r.parseItemSpec(name, h.value); ok {
				if cmd.Kind(spec.Kind) != nil {
					r.warn("%s: @spout.item %s is declared twice, the first one is used", name, spec.Kind)
					continue
				}
				cmd.Items = append(cmd.Items, spec)
			}
		case "action":
			// Actions may come before the kind they belong to, so they are
			// read once every kind is known.
			actions = append(actions, h.value)
		case "detail":
			details = append(details, h.value)
		default:
			r.warn("%s: unknown header @spout.%s", name, h.key)
		}
	}
	for _, v := range actions {
		r.parseAction(cmd, v)
	}
	for _, v := range details {
		r.parseDetail(cmd, v)
	}
	kinds := cmd.Items[:0]
	for _, s := range cmd.Items {
		if len(s.Actions) == 0 {
			r.warn("%s: @spout.item %s has no @spout.action, ignored", name, s.Kind)
			continue
		}
		kinds = append(kinds, s)
	}
	cmd.Items = kinds
	switch {
	case cmd.Output != List && len(cmd.Items) > 0:
		r.warn("%s: a @spout.output %s command prints no Items, its @spout.item headers are ignored", name, cmd.Output)
		cmd.Items = nil
	case cmd.Output == List && len(cmd.Items) == 0:
		r.warn("%s: declares no @spout.item, so any Item it prints is an error", name)
	}
	r.Commands[name] = cmd
}

func outputNames() string {
	names := make([]string, len(outputs))
	for i, o := range outputs {
		names[i] = string(o)
	}
	return strings.Join(names, ", ")
}

// parseItemSpec reads the value of an @spout.item header, `<kind> <field>…`.
// A malformed declaration is reported as a warning and ignored.
func (r *Registry) parseItemSpec(name, value string) (ItemSpec, bool) {
	words := strings.Fields(value)
	if len(words) == 0 || !nameSegment.MatchString(words[0]) {
		r.warn("%s: @spout.item %q must start with a kind name (use a-z, 0-9 and -), ignored", name, value)
		return ItemSpec{}, false
	}
	spec := ItemSpec{Kind: words[0], Fields: words[1:]}
	for i, f := range spec.Fields {
		if !slices.Contains(knownFields, f) {
			r.warn("%s: @spout.item %s: unknown field %q (use %s), ignored", name, spec.Kind, f, strings.Join(knownFields, ", "))
			return ItemSpec{}, false
		}
		if slices.Contains(spec.Fields[:i], f) {
			r.warn("%s: @spout.item %s lists %s twice, ignored", name, spec.Kind, f)
			return ItemSpec{}, false
		}
	}
	if !spec.declares(FieldTitle) {
		r.warn("%s: @spout.item %s must list the title field, ignored", name, spec.Kind)
		return ItemSpec{}, false
	}
	return spec, true
}

// parseAction reads the value of an @spout.action header,
// `<kind> [--confirm] <title> <command> [<arg>…]`, and adds it to its kind.
// A malformed declaration is reported as a warning and ignored.
func (r *Registry) parseAction(cmd *Command, value string) {
	bad := func(format string, args ...any) {
		r.warn("%s: @spout.action %s: %s, ignored", cmd.Name, value, fmt.Sprintf(format, args...))
	}
	words, err := splitWords(value)
	if err != nil {
		bad("%v", err)
		return
	}
	if len(words) == 0 {
		bad("missing kind")
		return
	}
	spec := cmd.Kind(words[0])
	if spec == nil {
		bad("no @spout.item %s", words[0])
		return
	}
	var a ActionSpec
	if a.Confirm, words, err = parseFlags(words[1:]); err != nil {
		bad("%v", err)
		return
	}
	if len(words) < 2 {
		bad("needs a title and a command")
		return
	}
	if a.Title, err = parseTemplate(words[0]); err != nil {
		bad("%v", err)
		return
	}
	if a.Title.allArgs {
		bad("{@} cannot be used in the title")
		return
	}
	if err := parseRun(&a, spec, words[1:]); err != nil {
		bad("%v", err)
		return
	}
	spec.Actions = append(spec.Actions, a)
}

// parseRun reads the `<command> [<arg>…]` words of an @spout.action or
// @spout.detail value into a, checking every placeholder against spec.
func parseRun(a *ActionSpec, spec *ItemSpec, words []string) error {
	if a.Command = words[0]; !ValidName(a.Command) {
		return fmt.Errorf("%q is not a command name", a.Command)
	}
	fields := a.Title.fields()
	for _, w := range words[1:] {
		t, err := parseTemplate(w)
		if err != nil {
			return err
		}
		a.Args = append(a.Args, t)
		fields = append(fields, t.fields()...)
	}
	for _, f := range fields {
		if !spec.declares(f) {
			return fmt.Errorf("uses {%s}, which @spout.item %s does not declare", f, spec.Kind)
		}
	}
	return nil
}

// parseDetail reads the value of an @spout.detail header,
// `<kind> <command> [<arg>…]`, and sets it as its kind's detail. A malformed
// or repeated declaration is reported as a warning and ignored.
func (r *Registry) parseDetail(cmd *Command, value string) {
	bad := func(format string, args ...any) {
		r.warn("%s: @spout.detail %s: %s, ignored", cmd.Name, value, fmt.Sprintf(format, args...))
	}
	words, err := splitWords(value)
	if err != nil {
		bad("%v", err)
		return
	}
	if len(words) == 0 {
		bad("missing kind")
		return
	}
	spec := cmd.Kind(words[0])
	if spec == nil {
		bad("no @spout.item %s", words[0])
		return
	}
	if len(words) < 2 {
		bad("needs a command")
		return
	}
	if strings.HasPrefix(words[1], "--") {
		bad("unknown flag %s", words[1])
		return
	}
	if spec.Detail != nil {
		bad("@spout.item %s already has a detail", spec.Kind)
		return
	}
	var d ActionSpec
	if err := parseRun(&d, spec, words[1:]); err != nil {
		bad("%v", err)
		return
	}
	spec.Detail = &d
}

// rootActionTitle is the title of a root Item's action when @spout.root
// does not give one.
const rootActionTitle = "Open"

// parseRoot reads the value of an @spout.root header,
// `[--confirm] [<title> [<action title>]]`. A malformed declaration is
// reported as a warning and ignored, which leaves the command off the root
// List.
func (r *Registry) parseRoot(cmd *Command, value string) {
	bad := func(format string, args ...any) {
		r.warn("%s: @spout.root %s: %s, ignored", cmd.Name, value, fmt.Sprintf(format, args...))
	}
	words, err := splitWords(value)
	if err != nil {
		bad("%v", err)
		return
	}
	confirm, words, err := parseFlags(words)
	if err != nil {
		bad("%v", err)
		return
	}
	if len(words) > 2 {
		bad("takes a title and an action title, quote any title with spaces")
		return
	}
	titles := []string{cmd.Name, rootActionTitle}
	for i, w := range words {
		t, err := parseTemplate(w)
		if err != nil {
			bad("%v", err)
			return
		}
		if t.allArgs || t.maxArg() > 0 || len(t.fields()) > 0 {
			bad("a root command has no Item, so its titles cannot use placeholders")
			return
		}
		if s := plainField(t.render(Item{})); s != "" {
			titles[i] = s
		}
	}
	if confirm && titles[1] == rootActionTitle {
		bad("--confirm needs an action title for its Alert to ask with")
		return
	}
	cmd.Root, cmd.Confirm, cmd.Title, cmd.ActionTitle = true, confirm, titles[0], titles[1]
}

// parseFlags reads the flags at the start of an @spout.action or @spout.root
// value and returns the words after them.
func parseFlags(words []string) (confirm bool, rest []string, err error) {
	for len(words) > 0 && strings.HasPrefix(words[0], "--") {
		if words[0] != "--confirm" {
			return false, nil, fmt.Errorf("unknown flag %s", words[0])
		}
		confirm = true
		words = words[1:]
	}
	return confirm, words, nil
}

// checkReferences warns about commands that actions run but that are not
// installed, so a broken chain shows up before anyone picks it.
func (r *Registry) checkReferences() {
	for _, c := range r.Commands {
		var missing, notDetail []string
		for _, s := range c.Items {
			runs := s.Actions
			if s.Detail != nil {
				runs = append(slices.Clip(runs), *s.Detail)
			}
			for _, a := range runs {
				if !r.Exists(a.Command) && !slices.Contains(missing, a.Command) {
					missing = append(missing, a.Command)
					r.warn("%s refers to %s, which is not installed", c.Name, a.Command)
				}
			}
			if s.Detail == nil {
				continue
			}
			if d, ok := r.Commands[s.Detail.Command]; ok && d.Output != Detail && !slices.Contains(notDetail, d.Name) {
				notDetail = append(notDetail, d.Name)
				r.warn("%s shows %s as an Item detail, but its @spout.output is %s, not detail", c.Name, d.Name, d.Output)
			}
		}
	}
	sort.Strings(r.Warnings)
}

// Exists reports whether name is a built-in or an installed command.
func (r *Registry) Exists(name string) bool {
	_, ok := r.Commands[name]
	return ok
}

func (r *Registry) warn(format string, args ...any) {
	r.Warnings = append(r.Warnings, fmt.Sprintf(format, args...))
}

func hidden(name string) bool { return strings.HasPrefix(name, ".") }

// headerMaxBytes bounds how much of a file is read looking for headers.
const headerMaxBytes = 64 << 10

var headerPattern = regexp.MustCompile(`@spout\.([a-z]+)(?:[ \t]+(.*?))?[ \t]*$`)

// commentPrefixes start the comment lines a header block may contain.
var commentPrefixes = []string{"#", "//", "--", ";", "/*", "*"}

type header struct{ key, value string }

// readHeaders collects `@spout.<key> <value>` markers from the header block
// at the top of a file, in order, whatever comment syntax surrounds them. The
// block ends at the first line that is not blank, not a comment and has no
// marker, which is where the code starts.
func readHeaders(path string) ([]header, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var headers []header
	r := bufio.NewReader(io.LimitReader(f, headerMaxBytes))
	for {
		line, err := r.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if m := headerPattern.FindStringSubmatch(line); m != nil {
			headers = append(headers, header{m[1], m[2]})
		} else if !inHeaderBlock(line) {
			break
		}
		if err != nil {
			break
		}
	}
	return headers, nil
}

func inHeaderBlock(line string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return true
	}
	for _, p := range commentPrefixes {
		if strings.HasPrefix(trimmed, p) {
			return true
		}
	}
	return false
}
