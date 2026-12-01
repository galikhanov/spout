package spout

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// The Store's built-ins print Items as any command does. Install, Update
// and Uninstall pass lists, such as several names, as one argument of words
// separated by spaces, because a column holds one value.
//
// A kind ending in -new is the same Item as the kind without it, for one
// that brings in code from owners you have not allowed: its Install or
// Update asks first, and passes those owners on as allowed. Every kind of
// installed command keeps Uninstall first and Open on GitHub second, so
// Enter and Ctrl-Enter do the same on all of them.

const storeHeaders = `# @spout.root Store
# @spout.keywords install update uninstall commands
# @spout.item missing title subtitle names
# @spout.item missing-new title subtitle names authors allow
# @spout.item updates title subtitle owners
# @spout.item updates-new title subtitle owners authors allow
# @spout.item available title subtitle keywords accessories detail name url
# @spout.item available-new title subtitle keywords accessories detail name url authors allow
# @spout.item installed title subtitle keywords accessories detail name url
# @spout.item outdated title subtitle keywords accessories detail name url owner changes
# @spout.item outdated-new title subtitle keywords accessories detail name url owner changes authors allow
# @spout.item offline title subtitle
# @spout.action missing Install spout/install {names}
# @spout.action missing-new --confirm "Allow commands from {authors}?" Install spout/install {names} {allow}
# @spout.action updates Update spout/update {owners}
# @spout.action updates-new --confirm "Allow commands from {authors}?" Update spout/update {owners} {allow}
# @spout.action available Install spout/install {name}
# @spout.action available "Open on GitHub" spout/open {url}
# @spout.action available "Copy name" spout/copy {name}
# @spout.action available-new --confirm "Allow commands from {authors}?" Install spout/install {name} {allow}
# @spout.action available-new "Open on GitHub" spout/open {url}
# @spout.action available-new "Copy name" spout/copy {name}
# @spout.action installed --confirm "Uninstall {title}?" Uninstall spout/uninstall {name}
# @spout.action installed "Open on GitHub" spout/open {url}
# @spout.action installed "Copy name" spout/copy {name}
# @spout.action outdated --confirm "Uninstall {title}?" Uninstall spout/uninstall {name}
# @spout.action outdated "Open on GitHub" spout/open {url}
# @spout.action outdated Update spout/update {owner}
# @spout.action outdated "View changes on GitHub" spout/open {changes}
# @spout.action outdated "Copy name" spout/copy {name}
# @spout.action outdated-new --confirm "Uninstall {title}?" Uninstall spout/uninstall {name}
# @spout.action outdated-new "Open on GitHub" spout/open {url}
# @spout.action outdated-new --confirm "Allow commands from {authors}?" Update spout/update {owner} {allow}
# @spout.action outdated-new "View changes on GitHub" spout/open {changes}
# @spout.action outdated-new "Copy name" spout/copy {name}`

// maxREADMEBytes bounds a README read for the Store; the detail pane shows
// far less.
const maxREADMEBytes = 64 << 10

// lines builds a command's output, one Item per line.
type lines struct{ b strings.Builder }

func (l *lines) add(kind string, columns ...string) {
	l.b.WriteString(kind)
	for _, c := range columns {
		l.b.WriteByte('\t')
		l.b.WriteString(encode(c))
	}
	l.b.WriteByte('\n')
}

// addAsking adds an Item of kind, or of kind-new, which asks before it
// installs code from strangers, the owners you have not allowed.
func (l *lines) addAsking(kind string, strangers []string, columns ...string) {
	if len(strangers) > 0 {
		l.add(kind+"-new", append(columns, joinNames(strangers), strings.Join(strangers, " "))...)
		return
	}
	l.add(kind, columns...)
}

func (l *lines) String() string { return l.b.String() }

// catalog is what the Store knows when it opens.
type catalog struct {
	reg  *Registry
	gh   *GitHub
	lock Lock
	// idx is nil when the index could not be fetched, and idxErr says why.
	idx    *Index
	idxErr error
	// listed are the index's commands, by name.
	listed map[string]listed
	// heads are the heads of installed owners' repositories, read from the
	// repositories themselves, or else from the index.
	heads map[string]string
}

type listed struct {
	owner IndexOwner
	cmd   IndexCommand
}

// openCatalog reads the lockfile, and fetches the index and the head of every
// installed owner at once, so that an update shows as soon as it is pushed
// rather than once the index has it.
func openCatalog(ctx context.Context, reg *Registry) (*catalog, error) {
	c := &catalog{reg: reg, gh: reg.github(), listed: map[string]listed{}, heads: map[string]string{}}
	var err error
	if c.lock, err = ReadLock(reg.Paths.Lockfile); err != nil {
		return nil, err
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	wg.Add(1)
	go func() {
		defer wg.Done()
		c.idx, c.idxErr = c.gh.FetchIndex(ctx)
	}()
	for o := range c.lock.Owners {
		if reg.local[o] {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if h, err := c.gh.Head(ctx, o); err == nil {
				mu.Lock()
				c.heads[o] = h
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if c.idx != nil {
		for _, o := range c.idx.Owners {
			for _, cmd := range o.Commands {
				c.listed[cmd.Name] = listed{o, cmd}
			}
			if _, ok := c.lock.Owners[o.Owner]; ok && c.heads[o.Owner] == "" {
				c.heads[o.Owner] = o.Head
			}
		}
	}
	return c, nil
}

// outdated are the installed owners whose repositories have moved on.
func (c *catalog) outdated() []string {
	var out []string
	for o, l := range c.lock.Owners {
		if h := c.heads[o]; h != "" && h != l.Commit && !c.reg.local[o] {
			out = append(out, o)
		}
	}
	sort.Strings(out)
	return out
}

// strangers are the owners of names that you have not allowed.
func (c *catalog) strangers(names []string) []string {
	var out []string
	for _, n := range names {
		o := ownerOf(n)
		if o != builtinOwner && !c.reg.local[o] && !c.lock.Allowed(o) && !slices.Contains(out, o) {
			out = append(out, o)
		}
	}
	sort.Strings(out)
	return out
}

// reach is what installing the root command name brings in, as the index
// knows it.
func (c *catalog) reach(name string) []string {
	return append([]string{name}, c.listed[name].cmd.Reaches...)
}

// updateReach is what the installed root commands of owners reach at their
// heads. The index only knows a repository at the head it read, so a head
// pushed since then counts only its own owner.
func (c *catalog) updateReach(owners []string) []string {
	var out []string
	for _, r := range c.lock.Roots {
		o := ownerOf(r)
		if !slices.Contains(owners, o) {
			continue
		}
		if l, ok := c.listed[r]; ok && l.owner.Head == c.heads[o] {
			out = append(out, c.reach(r)...)
		}
	}
	return out
}

func store(ctx context.Context, reg *Registry, _ []string) (printed, error) {
	c, err := openCatalog(ctx, reg)
	if err != nil {
		return printed{}, err
	}
	var out lines

	if missing := reg.MissingRoots(c.lock); len(missing) > 0 {
		var reach []string
		for _, n := range missing {
			reach = append(reach, c.reach(n)...)
		}
		out.addAsking("missing", c.strangers(reach),
			count(len(missing), "Install %d missing command", "Install %d missing commands"),
			joinNames(missing), strings.Join(missing, " "))
	}

	installed := reg.installedRoots()
	if outdated := c.outdated(); len(outdated) > 0 {
		n := 0
		for _, cmd := range installed {
			if slices.Contains(outdated, ownerOf(cmd.Name)) {
				n++
			}
		}
		out.addAsking("updates", c.strangers(c.updateReach(outdated)),
			count(n, "Update %d command", "Update %d commands"), "from "+joinNames(outdated), strings.Join(outdated, " "))
	}

	// Every command keeps its place whether it is installed or not, so the
	// one an action ran on stays under the cursor when the Store runs again.
	isInstalled := map[string]*Command{}
	for _, cmd := range installed {
		isInstalled[cmd.Name] = cmd
	}
	if c.idx != nil {
		var entries []listed
		for _, o := range c.idx.Owners {
			if reg.local[o.Owner] {
				continue
			}
			for _, cmd := range o.Commands {
				entries = append(entries, listed{o, cmd})
			}
		}
		sort.SliceStable(entries, func(i, j int) bool {
			a, b := entries[i], entries[j]
			if a.owner.Stars != b.owner.Stars {
				return a.owner.Stars > b.owner.Stars
			}
			return strings.ToLower(a.cmd.Title) < strings.ToLower(b.cmd.Title)
		})
		for _, e := range entries {
			if cmd := isInstalled[e.cmd.Name]; cmd != nil {
				c.addInstalled(&out, cmd)
				continue
			}
			out.addAsking("available", c.strangers(c.reach(e.cmd.Name)),
				e.cmd.Title, e.cmd.Name, strings.TrimSpace(e.cmd.Name+" "+e.cmd.Keywords),
				"★ "+strconv.Itoa(e.owner.Stars), e.cmd.README, e.cmd.Name,
				c.gh.TreeURL(e.owner.Owner, e.owner.Head, strings.TrimPrefix(e.cmd.Name, e.owner.Owner+"/")))
		}
	}
	for _, cmd := range installed {
		if _, ok := c.listed[cmd.Name]; !ok {
			c.addInstalled(&out, cmd)
		}
	}
	if c.idx == nil {
		out.add("offline", "Couldn't reach the Store index", c.idxErr.Error())
	}
	return printed{text: out.String()}, nil
}

// addInstalled adds the Item of an installed root command.
func (c *catalog) addInstalled(out *lines, cmd *Command) {
	owner := ownerOf(cmd.Name)
	locked := c.lock.Owners[owner].Commit
	readme := readREADME(filepath.Dir(cmd.Path))
	if readme == "" {
		readme = c.listed[cmd.Name].cmd.README
	}
	// "installed" and "update" are keywords, so typing them lists those
	// commands.
	keywords := strings.TrimSpace(cmd.Name + " " + cmd.Keywords + " installed")
	url := c.gh.TreeURL(owner, locked, strings.TrimPrefix(cmd.Name, owner+"/"))
	head := c.heads[owner]
	if head == "" || head == locked {
		out.add("installed", cmd.Title, cmd.Name, keywords, "installed", readme, cmd.Name, url)
		return
	}
	out.addAsking("outdated", c.strangers(c.updateReach([]string{owner})),
		cmd.Title, cmd.Name, keywords+" update", "update available", readme, cmd.Name, url,
		owner, c.gh.CompareURL(owner, locked, head))
}

// installedRoots are the root commands loaded from the installed folder, in
// order of title.
func (r *Registry) installedRoots() []*Command {
	var out []*Command
	if r.Paths.Installed == "" {
		return out
	}
	dir, err := filepath.Abs(r.Paths.Installed)
	if err != nil {
		return out
	}
	for _, c := range r.Commands {
		if c.Root && strings.HasPrefix(c.Path, dir+string(filepath.Separator)) {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := strings.ToLower(out[i].Title), strings.ToLower(out[j].Title); a != b {
			return a < b
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func (r *Registry) github() *GitHub {
	if r.GitHub != nil {
		return r.GitHub
	}
	return DefaultGitHub
}

// readREADME is the README.md in a command's folder, or empty.
func readREADME(dir string) string {
	f, err := os.Open(filepath.Join(dir, "README.md"))
	if err != nil {
		return ""
	}
	defer f.Close()
	data, _ := io.ReadAll(io.LimitReader(f, maxREADMEBytes))
	return string(data)
}

// count formats n with the singular or plural format.
func count(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf(one, n)
	}
	return fmt.Sprintf(many, n)
}

// words splits the optional argument i of args into the words it lists.
func words(args []string, i int) []string {
	if i >= len(args) {
		return nil
	}
	return strings.Fields(args[i])
}

// checkRoots checks that names can be installed: valid names of commands
// whose owners are not your own.
func (in *installer) checkRoots(names []string) error {
	if len(names) == 0 {
		return errors.New("needs the names of the root commands to install")
	}
	for _, n := range names {
		if !ValidName(n) || ownerOf(n) == builtinOwner {
			return fmt.Errorf("%q is not the name of a command to install", n)
		}
		if in.local[ownerOf(n)] {
			return fmt.Errorf("%s is yours: the folder %s in %s has its owner's commands, so Spout runs those and installs none",
				n, ownerOf(n), in.paths.Commands)
		}
	}
	return nil
}

// with is roots with names added, each once.
func with(roots, names []string) []string {
	out := slices.Clone(roots)
	for _, n := range names {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// notAsked is the error of an install or update that brings in code from
// owners the Store did not ask about. The Store asks about the owners the
// index knows a command reaches, and the index can be a day behind.
func notAsked(left []string) error {
	return fmt.Errorf("this now also needs commands from %s, whom you have not allowed. The Store could not ask you, because its index, rebuilt every day, does not have this change yet: try again tomorrow", joinNames(left))
}

// install installs the root commands named by its first argument, allowing
// the owners named by its second.
func install(ctx context.Context, reg *Registry, args []string) (printed, error) {
	in, err := newInstaller(reg)
	if err != nil {
		return printed{}, err
	}
	defer in.close()
	names := words(args, 0)
	if err := in.checkRoots(names); err != nil {
		return printed{}, err
	}
	p, err := in.plan(ctx, with(in.lock.Roots, names), nil, false)
	if err != nil {
		return printed{}, err
	}
	if left := p.notAllowed(words(args, 1)); len(left) > 0 {
		return printed{}, notAsked(left)
	}
	if err := in.apply(p); err != nil {
		return printed{}, err
	}
	msg := count(len(names), "Installed %d command", "Installed %d commands")
	if len(names) == 1 {
		msg = "Installed " + p.title(names[0])
	}
	return printed{text: msg, reload: true}, nil
}

func uninstall(ctx context.Context, reg *Registry, args []string) (printed, error) {
	if len(args) == 0 || !ValidName(args[0]) {
		return printed{}, errors.New("needs the name of a root command to uninstall")
	}
	name := args[0]
	in, err := newInstaller(reg)
	if err != nil {
		return printed{}, err
	}
	defer in.close()
	if !slices.Contains(in.lock.Roots, name) {
		var by []string
		for _, r := range in.lock.Roots {
			if slices.Contains(in.installed.reach(r)[1:], name) {
				by = append(by, r)
			}
		}
		if len(by) > 0 {
			return printed{}, fmt.Errorf("%s came with %s, and is uninstalled with it", name, joinNames(by))
		}
		return printed{}, fmt.Errorf("%s is not installed from the Store", name)
	}
	title := name
	if c := in.installed.Commands[name]; c != nil && c.Root {
		title = c.Title
	}
	p, err := in.plan(ctx, slices.DeleteFunc(slices.Clone(in.lock.Roots), func(r string) bool { return r == name }), nil, false)
	if err != nil {
		return printed{}, err
	}
	if err := in.apply(p); err != nil {
		return printed{}, err
	}
	return printed{text: "Uninstalled " + title, reload: true}, nil
}

// update moves the owners named by its first argument to the heads of their
// repositories, allowing the owners named by its second.
func update(ctx context.Context, reg *Registry, args []string) (printed, error) {
	owners := words(args, 0)
	if len(owners) == 0 {
		return printed{}, errors.New("needs the owners to update")
	}
	in, err := newInstaller(reg)
	if err != nil {
		return printed{}, err
	}
	defer in.close()
	commits := map[string]string{}
	var changed []string
	for _, o := range owners {
		locked, ok := in.lock.Owners[o]
		if !ok || in.local[o] {
			return printed{}, fmt.Errorf("nothing from %s is installed from the Store", o)
		}
		head, err := in.gh.Head(ctx, o)
		if err != nil {
			return printed{}, err
		}
		if head != locked.Commit {
			commits[o] = head
			changed = append(changed, o)
		}
	}
	if len(changed) == 0 {
		return printed{text: "Everything is up to date"}, nil
	}
	p, err := in.plan(ctx, in.lock.Roots, commits, true)
	if err != nil {
		return printed{}, err
	}
	if left := p.notAllowed(words(args, 1)); len(left) > 0 {
		return printed{}, notAsked(left)
	}
	if err := in.apply(p); err != nil {
		return printed{}, err
	}
	var updated []string
	for _, r := range p.roots {
		if commits[ownerOf(r)] != "" {
			updated = append(updated, p.title(r))
		}
	}
	var msg string
	switch len(updated) {
	case 0:
		msg = "Updated " + joinNames(changed)
	case 1:
		msg = "Updated " + updated[0]
	default:
		msg = fmt.Sprintf("Updated %d commands", len(updated))
	}
	if len(p.gone) > 0 {
		msg += fmt.Sprintf(", and uninstalled %s, gone from its owner's repository", joinNames(p.gone))
	}
	return printed{text: msg, reload: true}, nil
}
