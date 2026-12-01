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

// Command is an executable found in a commands folder, or a built-in.
type Command struct {
	Name string
	// Path is the command's main file. A built-in has none: run is the Go
	// function that runs it instead.
	Path string
	run  builtinFunc
	// Root lists the command on the root List, as an Item titled Title and
	// matched by Keywords too.
	Root     bool
	Title    string
	Keywords string
	// Confirm is the question an Alert asks before the command runs from the
	// root List, or empty. Other Lists' actions ask only when they are marked
	// --confirm themselves.
	Confirm string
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

// final reports whether a command of this output finishes the chain with a
// message rather than opening a view.
func (o Output) final() bool { return o == Toast || o == HUD }

// Kind returns the command's declaration of the named kind, or nil.
func (c *Command) Kind(name string) *ItemSpec {
	i := slices.IndexFunc(c.Items, func(s ItemSpec) bool { return s.Kind == name })
	if i < 0 {
		return nil
	}
	return &c.Items[i]
}

// Registry holds every usable command, plus warnings about files that were
// skipped. Paths are where it was loaded from, and GitHub is where the
// Store's built-ins install commands from.
type Registry struct {
	Commands map[string]*Command
	Warnings []string
	Paths    Paths
	GitHub   *GitHub
	// local are the owners in Paths.Commands, whose commands are your own
	// and never installed.
	local map[string]bool
}

// Paths are where Spout reads commands from and records what it installed.
type Paths struct {
	// Commands holds your own commands and Installed those installed from
	// the Store. An owner folder in Commands hides the one of the same name
	// in Installed.
	Commands, Installed string
	// Lockfile records the installed root commands and the commit of each
	// owner they come from.
	Lockfile string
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

// DefaultPaths are $XDG_CONFIG_HOME/spout/commands for your own commands,
// $XDG_DATA_HOME/spout/commands for installed ones and
// $XDG_CONFIG_HOME/spout/installed for the lockfile, defaulting to ~/.config
// and ~/.local/share.
func DefaultPaths() (Paths, error) {
	config, data := os.Getenv("XDG_CONFIG_HOME"), os.Getenv("XDG_DATA_HOME")
	if config == "" || data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Paths{}, err
		}
		if config == "" {
			config = filepath.Join(home, ".config")
		}
		if data == "" {
			data = filepath.Join(home, ".local", "share")
		}
	}
	return Paths{
		Commands:  filepath.Join(config, "spout", "commands"),
		Installed: filepath.Join(data, "spout", "commands"),
		Lockfile:  filepath.Join(config, "spout", "installed"),
	}, nil
}

// Discover loads the built-in commands, your own commands and the installed
// ones, each folder laid out as <owner>/<command>/main.*, and compares the
// installed commands with the lockfile. Problems with individual files
// become warnings rather than errors. An empty path is skipped.
func Discover(p Paths) (*Registry, error) {
	reg := &Registry{Commands: map[string]*Command{}, Paths: p, GitHub: DefaultGitHub}
	reg.addBuiltins()
	local, err := reg.addFolder(p.Commands, nil)
	if err != nil {
		return nil, err
	}
	reg.local = local
	if _, err := reg.addFolder(p.Installed, local); err != nil {
		return nil, err
	}
	if p.Lockfile != "" {
		if lock, err := ReadLock(p.Lockfile); err != nil {
			reg.warn("%v", err)
		} else {
			reg.warnMissing(lock)
		}
	}
	reg.checkReferences()
	return reg, nil
}

// loadFolder loads the commands in dir alone, without the built-ins, as
// they are about to be installed or were installed.
func loadFolder(dir string) (*Registry, error) {
	reg := &Registry{Commands: map[string]*Command{}}
	_, err := reg.addFolder(dir, nil)
	return reg, err
}

// addFolder adds the commands in dir, laid out as <owner>/<command>/main.*,
// except those of the owners in skip, and returns the owners it found. A
// folder that does not exist has no commands.
func (r *Registry) addFolder(dir string, skip map[string]bool) (map[string]bool, error) {
	found := map[string]bool{}
	if dir == "" {
		return found, nil
	}
	// Each command runs in its own folder, so its path must not depend on
	// the folder Spout runs in.
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	owners, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return found, nil
	}
	if err != nil {
		return nil, err
	}
	for _, o := range owners {
		if hidden(o.Name()) || skip[o.Name()] {
			continue
		}
		ownerPath := filepath.Join(dir, o.Name())
		if !isDir(ownerPath) {
			r.warn("%s: commands live in <owner>/<command>/main.*, file ignored", o.Name())
			continue
		}
		if o.Name() == builtinOwner {
			r.warn("%s/: the spout owner is reserved for built-ins, folder ignored", o.Name())
			continue
		}
		if !nameSegment.MatchString(o.Name()) {
			r.warn("%s/: invalid owner name (use a-z, 0-9 and -), folder ignored", o.Name())
			continue
		}
		found[o.Name()] = true
		cmds, err := os.ReadDir(ownerPath)
		if err != nil {
			r.warn("%s/: %v", o.Name(), err)
			continue
		}
		for _, c := range cmds {
			cmdPath := filepath.Join(ownerPath, c.Name())
			// Files next to command folders, such as a README, belong to the owner.
			if hidden(c.Name()) || !isDir(cmdPath) {
				continue
			}
			r.add(o.Name()+"/"+c.Name(), cmdPath)
		}
	}
	return found, nil
}

// warnMissing warns when the lockfile lists root commands that are not
// installed, or that reach commands which are not, as on a new machine.
func (r *Registry) warnMissing(lock Lock) {
	switch missing := r.MissingRoots(lock); len(missing) {
	case 0:
	case 1:
		r.warn("the lockfile lists %s, which is not installed: open the Store to install it", missing[0])
	default:
		r.warn("%d commands in the lockfile are not installed: open the Store to install them", len(missing))
	}
}

// MissingRoots are the lockfile's root commands that are not loaded, or
// that reach a command which is not. Those of your own owners are not
// installed, so they are never missing.
func (r *Registry) MissingRoots(lock Lock) []string {
	var missing []string
	for _, root := range lock.Roots {
		if r.local[ownerOf(root)] {
			continue
		}
		if slices.ContainsFunc(r.reach(root), func(n string) bool { return !r.Exists(n) }) {
			missing = append(missing, root)
		}
	}
	return missing
}

// reach is name and every command it reaches through its actions, as far as
// the loaded commands tell.
func (r *Registry) reach(name string) []string {
	seen := []string{name}
	for i := 0; i < len(seen); i++ {
		c := r.Commands[seen[i]]
		if c == nil {
			continue
		}
		for _, s := range c.Items {
			for _, a := range s.Actions {
				if !slices.Contains(seen, a.Command) {
					seen = append(seen, a.Command)
				}
			}
		}
	}
	return seen
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// RootItems are the Items of the root List, one for each command marked
// @spout.root, ordered by title. Each is of a kind of its own, named after
// its command, and its one action runs the command with no arguments: Open
// for a command that opens a view, and Run for a final one.
func (r *Registry) RootItems() []Item {
	var cmds []*Command
	for _, c := range r.Commands {
		if c.Root {
			cmds = append(cmds, c)
		}
	}
	sort.Slice(cmds, func(i, j int) bool {
		ti, tj := strings.ToLower(cmds[i].Title), strings.ToLower(cmds[j].Title)
		if ti != tj {
			return ti < tj
		}
		return cmds[i].Name < cmds[j].Name
	})
	items := make([]Item, len(cmds))
	for i, c := range cmds {
		verb := "Open"
		if c.Output.final() {
			verb = "Run"
		}
		items[i] = Item{Kind: c.Name, Title: c.Title, Keywords: c.Keywords, Actions: []Action{{Title: verb, Command: c.Name, Confirm: c.Confirm}}}
	}
	return items
}

// add registers the command in folder dir, named name, from its main file.
func (r *Registry) add(name, dir string) {
	if !ValidName(name) {
		r.warn("%s/: invalid command name (use a-z, 0-9 and -), folder ignored", name)
		return
	}
	path, ok := r.mainFile(name, dir)
	if !ok {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		r.warn("%s/%s: %v", name, filepath.Base(path), err)
		return
	}
	defer f.Close()
	headers, err := readHeaders(f)
	if err != nil {
		r.warn("%s/%s: %v", name, filepath.Base(path), err)
		return
	}
	r.define(&Command{Name: name, Path: path}, headers)
}

// mainFile finds the one executable main file in dir, the folder of the
// command name, and warns when there is none.
func (r *Registry) mainFile(name, dir string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		r.warn("%s/: %v", name, err)
		return "", false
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
		return "", false
	case 1:
	default:
		r.warn("%s/: several %s files (%s), skipped", name, entryName, strings.Join(mains, ", "))
		return "", false
	}
	path := filepath.Join(dir, mains[0])
	info, err := os.Stat(path)
	if err != nil {
		r.warn("%s/%s: %v", name, mains[0], err)
		return "", false
	}
	if info.Mode()&0o111 == 0 {
		r.warn("%s/%s: not executable, skipped", name, mains[0])
		return "", false
	}
	return path, true
}

// define fills cmd in from its headers and registers it. Problems become
// warnings, and the declarations they are about are ignored.
func (r *Registry) define(cmd *Command, headers []header) {
	name := cmd.Name
	cmd.Title, cmd.Output = name, List
	outputSeen, keywordsSeen := false, false
	var actions []string
	for _, h := range headers {
		switch h.key {
		case "root":
			if cmd.Root {
				r.warn("%s: @spout.root is declared twice, the first one is used", name)
				continue
			}
			r.parseRoot(cmd, h.value)
		case "keywords":
			if keywordsSeen {
				r.warn("%s: @spout.keywords is declared twice, the first one is used", name)
				continue
			}
			keywordsSeen = true
			r.parseKeywords(cmd, h.value)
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
		default:
			r.warn("%s: unknown header @spout.%s", name, h.key)
		}
	}
	for _, v := range actions {
		r.parseAction(cmd, v)
	}
	for _, s := range cmd.Items {
		r.warnUnusedColumns(name, s)
	}
	if cmd.Keywords != "" && !cmd.Root {
		r.warn("%s: @spout.keywords needs @spout.root, ignored", name)
		cmd.Keywords = ""
	}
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

// parseItemSpec reads the value of an @spout.item header, `<kind> <column>…`.
// A malformed declaration is reported as a warning and ignored.
func (r *Registry) parseItemSpec(name, value string) (ItemSpec, bool) {
	words := strings.Fields(value)
	if len(words) == 0 || !nameSegment.MatchString(words[0]) {
		r.warn("%s: @spout.item %q must start with a kind name (use a-z, 0-9 and -), ignored", name, value)
		return ItemSpec{}, false
	}
	spec := ItemSpec{Kind: words[0], Columns: words[1:]}
	for i, c := range spec.Columns {
		if !nameSegment.MatchString(c) {
			r.warn("%s: @spout.item %s: %q is not a column name (use a-z, 0-9 and -), ignored", name, spec.Kind, c)
			return ItemSpec{}, false
		}
		if slices.Contains(spec.Columns[:i], c) {
			r.warn("%s: @spout.item %s lists %s twice, ignored", name, spec.Kind, c)
			return ItemSpec{}, false
		}
	}
	if !spec.declares(FieldTitle) {
		r.warn("%s: @spout.item %s must list the title column, ignored", name, spec.Kind)
		return ItemSpec{}, false
	}
	return spec, true
}

// warnUnusedColumns warns about the argument columns of spec that none of
// its actions use, which is usually a misspelt field name.
func (r *Registry) warnUnusedColumns(name string, spec ItemSpec) {
	var used []string
	for _, a := range spec.Actions {
		used = append(used, a.columns()...)
	}
	for _, c := range spec.Columns {
		if !isField(c) && !slices.Contains(used, c) {
			r.warn("%s: @spout.item %s: no action uses column %s, which is not a field (%s)", name, spec.Kind, c, strings.Join(knownFields, ", "))
		}
	}
}

// parseAction reads the value of an @spout.action header,
// `<kind> [--confirm <question>] <title> <command> [<arg>…]`, and adds it to
// its kind.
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
	question, confirm, words, err := parseFlags(words[1:])
	if err != nil {
		bad("%v", err)
		return
	}
	if confirm {
		q, err := parseTemplate(question)
		if err != nil {
			bad("%v", err)
			return
		}
		a.Confirm = &q
	}
	if len(words) < 2 {
		bad("needs a title and a command")
		return
	}
	if a.Title, err = parseTemplate(words[0]); err != nil {
		bad("%v", err)
		return
	}
	if err := parseRun(&a, spec, words[1:]); err != nil {
		bad("%v", err)
		return
	}
	spec.Actions = append(spec.Actions, a)
}

// parseRun reads the `<command> [<arg>…]` words of an @spout.action value
// into a, checking every placeholder against spec.
func parseRun(a *ActionSpec, spec *ItemSpec, words []string) error {
	if a.Command = words[0]; !ValidName(a.Command) {
		return fmt.Errorf("%q is not a command name", a.Command)
	}
	for _, w := range words[1:] {
		t, err := parseTemplate(w)
		if err != nil {
			return err
		}
		a.Args = append(a.Args, t)
	}
	for _, c := range a.columns() {
		if !spec.declares(c) {
			return fmt.Errorf("uses {%s}, which @spout.item %s does not declare", c, spec.Kind)
		}
	}
	return nil
}

// parseRoot reads the value of an @spout.root header,
// `[--confirm <question>] [<title>]`.
// A malformed declaration is reported as a warning and ignored, which leaves
// the command off the root List.
func (r *Registry) parseRoot(cmd *Command, value string) {
	bad := func(format string, args ...any) {
		r.warn("%s: @spout.root %s: %s, ignored", cmd.Name, value, fmt.Sprintf(format, args...))
	}
	words, err := splitWords(value)
	if err != nil {
		bad("%v", err)
		return
	}
	question, _, words, err := parseFlags(words)
	if err != nil {
		bad("%v", err)
		return
	}
	if len(words) > 1 {
		bad("takes one title, quote a title with spaces")
		return
	}
	title := cmd.Name
	if len(words) == 1 && plainField(words[0]) != "" {
		title = plainField(words[0])
	}
	cmd.Root, cmd.Confirm, cmd.Title = true, plainField(question), title
}

// parseKeywords reads the value of an @spout.keywords header, `<word>…`,
// split into words like the other header values.
func (r *Registry) parseKeywords(cmd *Command, value string) {
	words, err := splitWords(value)
	if err != nil {
		r.warn("%s: @spout.keywords %s: %v, ignored", cmd.Name, value, err)
		return
	}
	cmd.Keywords = plainField(strings.Join(words, " "))
}

// parseFlags reads the flags at the start of an @spout.action or @spout.root
// value and returns the words after them. Its one flag, --confirm, takes the
// question its Alert asks.
func parseFlags(words []string) (question string, confirm bool, rest []string, err error) {
	for len(words) > 0 && strings.HasPrefix(words[0], "--") {
		switch {
		case words[0] != "--confirm":
			return "", false, nil, fmt.Errorf("unknown flag %s", words[0])
		case confirm:
			return "", false, nil, errors.New("--confirm is given twice")
		case len(words) < 2 || strings.TrimSpace(words[1]) == "":
			return "", false, nil, errors.New("--confirm needs a question, such as --confirm \"Empty the Trash?\"")
		}
		question, confirm = words[1], true
		words = words[2:]
	}
	return question, confirm, words, nil
}

// checkReferences warns about commands that actions run but that are not
// installed, so a broken chain shows up before anyone picks it.
func (r *Registry) checkReferences() {
	for _, c := range r.Commands {
		var missing []string
		for _, s := range c.Items {
			for _, a := range s.Actions {
				if !r.Exists(a.Command) && !slices.Contains(missing, a.Command) {
					missing = append(missing, a.Command)
					r.warn("%s refers to %s, which is not installed", c.Name, a.Command)
				}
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
func readHeaders(file io.Reader) ([]header, error) {
	var headers []header
	r := bufio.NewReader(io.LimitReader(file, headerMaxBytes))
	for {
		line, err := r.ReadString('\n')
		line = strings.TrimRight(line, "\r\n")
		if m := headerPattern.FindStringSubmatch(line); m != nil {
			// A one-line /* … */ comment closes after the value.
			headers = append(headers, header{m[1], strings.TrimSpace(strings.TrimSuffix(m[2], "*/"))})
		} else if !inHeaderBlock(line) {
			break
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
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
