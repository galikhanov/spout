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
)

// The Store's built-ins print Items as any command does. Install, Update
// and Uninstall pass lists, such as several names, as one argument of words
// separated by spaces, because a column holds one value.

const storeHeaders = `# @spout.root Store
# @spout.keywords install update uninstall commands
# @spout.item missing title subtitle names
# @spout.item missing-new title subtitle names
# @spout.item updates title subtitle owners
# @spout.item installed title subtitle keywords accessories detail name owner url
# @spout.item available title subtitle keywords accessories detail name url
# @spout.item available-new title subtitle keywords accessories detail name url
# @spout.item offline title subtitle
# @spout.action missing Install spout/install {names}
# @spout.action missing-new Install spout/review-install {names}
# @spout.action updates "Review updates" spout/review-update {owners}
# @spout.action installed Update spout/review-update {owner}
# @spout.action installed Uninstall spout/uninstall {name}
# @spout.action installed "Open on GitHub" spout/open {url}
# @spout.action installed "Copy name" spout/copy {name}
# @spout.action available Install spout/install {name}
# @spout.action available "Open on GitHub" spout/open {url}
# @spout.action available "Copy name" spout/copy {name}
# @spout.action available-new Install spout/review-install {name}
# @spout.action available-new "Open on GitHub" spout/open {url}
# @spout.action available-new "Copy name" spout/copy {name}`

const reviewInstallHeaders = `# @spout.item install title subtitle names approve
# @spout.item command title subtitle accessories url
# @spout.item done title
# @spout.action install Install spout/install {names} {approve}
# @spout.action command "Open on GitHub" spout/open {url}`

const reviewUpdateHeaders = `# @spout.item update title subtitle plan approve
# @spout.item owner title subtitle accessories url
# @spout.item command title subtitle accessories url
# @spout.item note title subtitle
# @spout.item done title
# @spout.action update Update spout/update {plan} {approve}
# @spout.action owner "Open the comparison on GitHub" spout/open {url}
# @spout.action command "Open on GitHub" spout/open {url}`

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

func (l *lines) String() string { return l.b.String() }

func store(ctx context.Context, reg *Registry, _ []string) (printed, error) {
	gh := reg.github()
	lock, err := ReadLock(reg.Paths.Lockfile)
	if err != nil {
		return printed{}, err
	}
	idx, idxErr := gh.FetchIndex(ctx)
	if ctx.Err() != nil {
		return printed{}, ctx.Err()
	}
	var out lines

	if missing := reg.MissingRoots(lock); len(missing) > 0 {
		kind := "missing"
		if slices.ContainsFunc(missing, func(n string) bool { return !lock.Approved(ownerOf(n)) }) {
			kind = "missing-new"
		}
		out.add(kind, count(len(missing), "Install %d missing command", "Install %d missing commands"),
			joinNames(missing), strings.Join(missing, " "))
	}

	heads := map[string]string{}
	if idx != nil {
		for _, o := range idx.Owners {
			heads[o.Owner] = o.Head
		}
	}
	var outdated []string
	for o, l := range lock.Owners {
		if h := heads[o]; h != "" && h != l.Commit && !reg.local[o] {
			outdated = append(outdated, o)
		}
	}
	sort.Strings(outdated)
	if len(outdated) > 0 {
		out.add("updates", count(len(outdated), "Update %d owner", "Update %d owners"),
			joinNames(outdated), strings.Join(outdated, " "))
	}

	readmes := map[string]string{}
	if idx != nil {
		for _, o := range idx.Owners {
			for _, c := range o.Commands {
				readmes[c.Name] = c.README
			}
		}
	}
	installed := reg.installedRoots()
	for _, c := range installed {
		owner := ownerOf(c.Name)
		state := "installed"
		if slices.Contains(outdated, owner) {
			state = "update available"
		}
		readme := readREADME(filepath.Dir(c.Path))
		if readme == "" {
			readme = readmes[c.Name]
		}
		out.add("installed", c.Title, c.Name, strings.TrimSpace(c.Name+" "+c.Keywords), state, readme,
			c.Name, owner, gh.TreeURL(owner, lock.Owners[owner].Commit, strings.TrimPrefix(c.Name, owner+"/")))
	}

	if idxErr != nil {
		out.add("offline", "Couldn't reach the Store index", idxErr.Error())
		return printed{text: out.String()}, nil
	}
	type entry struct {
		owner IndexOwner
		cmd   IndexCommand
	}
	var available []entry
	for _, o := range idx.Owners {
		if reg.local[o.Owner] {
			continue
		}
		for _, c := range o.Commands {
			if !slices.ContainsFunc(installed, func(i *Command) bool { return i.Name == c.Name }) {
				available = append(available, entry{o, c})
			}
		}
	}
	sort.SliceStable(available, func(i, j int) bool {
		a, b := available[i], available[j]
		if a.owner.Stars != b.owner.Stars {
			return a.owner.Stars > b.owner.Stars
		}
		return strings.ToLower(a.cmd.Title) < strings.ToLower(b.cmd.Title)
	})
	for _, e := range available {
		kind := "available"
		owners := []string{e.owner.Owner}
		for _, r := range e.cmd.Reaches {
			owners = append(owners, ownerOf(r))
		}
		if slices.ContainsFunc(owners, func(o string) bool { return o != builtinOwner && !reg.local[o] && !lock.Approved(o) }) {
			kind = "available-new"
		}
		out.add(kind, e.cmd.Title, e.cmd.Name, strings.TrimSpace(e.cmd.Name+" "+e.cmd.Keywords),
			"★ "+strconv.Itoa(e.owner.Stars), e.cmd.README, e.cmd.Name,
			gh.TreeURL(e.owner.Owner, e.owner.Head, strings.TrimPrefix(e.cmd.Name, e.owner.Owner+"/")))
	}
	return printed{text: out.String()}, nil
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
	if left := p.unapproved(words(args, 1)); len(left) > 0 {
		return printed{}, fmt.Errorf("this would install code from %s, whom you have not approved: install it from the Store, which asks first", joinNames(left))
	}
	if err := in.apply(p); err != nil {
		return printed{}, err
	}
	msg := count(len(names), "Installed %d command", "Installed %d commands")
	if len(names) == 1 {
		msg = fmt.Sprintf("Installed %s, now on the root List", p.title(names[0]))
	}
	return printed{text: msg, reload: true}, nil
}

func reviewInstall(ctx context.Context, reg *Registry, args []string) (printed, error) {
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
	var out lines
	if len(p.added) == 0 {
		out.add("done", "Nothing left to install")
		return printed{text: out.String()}, nil
	}
	var owners []string
	for _, n := range p.added {
		if o := ownerOf(n); !slices.Contains(owners, o) {
			owners = append(owners, o)
		}
	}
	out.add("install", count(len(p.added), "Install %d command", "Install %d commands"), "from "+joinNames(owners),
		strings.Join(names, " "), strings.Join(p.newOwners, " "))
	addCommands(&out, in, p, p.added)
	return printed{text: out.String()}, nil
}

// addCommands adds an Item for each of names, planned in p, marking those
// from owners that are not approved.
func addCommands(out *lines, in *installer, p *plan, names []string) {
	for _, n := range names {
		owner, cmd, _ := strings.Cut(n, "/")
		note := ""
		if slices.Contains(p.newOwners, owner) {
			note = "new author"
		}
		out.add("command", p.title(n), n, note, in.gh.TreeURL(owner, p.sources[owner].commit, cmd))
	}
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

func reviewUpdate(ctx context.Context, reg *Registry, args []string) (printed, error) {
	in, err := newInstaller(reg)
	if err != nil {
		return printed{}, err
	}
	defer in.close()
	owners := words(args, 0)
	if len(owners) == 0 {
		for o := range in.lock.Owners {
			owners = append(owners, o)
		}
		sort.Strings(owners)
	}
	commits := map[string]string{}
	var changed []string
	for _, o := range owners {
		locked, ok := in.lock.Owners[o]
		if !ok || in.local[o] {
			continue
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
	var out lines
	if len(changed) == 0 {
		out.add("done", "Everything is up to date")
		return printed{text: out.String()}, nil
	}
	p, err := in.plan(ctx, in.lock.Roots, commits, true)
	if err != nil {
		return printed{}, err
	}
	var pairs []string
	for _, o := range changed {
		pairs = append(pairs, o+"="+commits[o])
	}
	out.add("update", count(len(changed), "Update %d owner", "Update %d owners"), joinNames(changed),
		strings.Join(pairs, " "), strings.Join(p.newOwners, " "))
	for _, o := range changed {
		old := in.lock.Owners[o].Commit
		out.add("owner", o, "github.com/"+o+"/"+repoName, short(old)+" → "+short(commits[o]), in.gh.CompareURL(o, old, commits[o]))
	}
	var fromNew []string
	for _, n := range p.added {
		if slices.Contains(p.newOwners, ownerOf(n)) {
			fromNew = append(fromNew, n)
		}
	}
	addCommands(&out, in, p, fromNew)
	for _, g := range p.gone {
		out.add("note", "Uninstalls "+g, "gone from "+ownerOf(g)+"'s repository")
	}
	return printed{text: out.String()}, nil
}

func update(ctx context.Context, reg *Registry, args []string) (printed, error) {
	commits := map[string]string{}
	var owners []string
	for _, pair := range words(args, 0) {
		o, c, ok := strings.Cut(pair, "=")
		if !ok || !nameSegment.MatchString(o) || !commitPattern.MatchString(c) {
			return printed{}, fmt.Errorf("%q is not owner=commit", pair)
		}
		commits[o] = c
		owners = append(owners, o)
	}
	if len(owners) == 0 {
		return printed{}, errors.New("needs the owners to update, as owner=commit")
	}
	in, err := newInstaller(reg)
	if err != nil {
		return printed{}, err
	}
	defer in.close()
	for _, o := range owners {
		head, err := in.gh.Head(ctx, o)
		if err != nil {
			return printed{}, err
		}
		if head != commits[o] {
			return printed{}, fmt.Errorf("github.com/%s/%s has changed since you reviewed it: review the update again", o, repoName)
		}
	}
	p, err := in.plan(ctx, in.lock.Roots, commits, true)
	if err != nil {
		return printed{}, err
	}
	if left := p.unapproved(words(args, 1)); len(left) > 0 {
		return printed{}, fmt.Errorf("this would install code from %s, whom you have not approved: review the update again", joinNames(left))
	}
	if err := in.apply(p); err != nil {
		return printed{}, err
	}
	msg := "Updated " + joinNames(owners)
	if len(p.gone) > 0 {
		msg += fmt.Sprintf(", and uninstalled %s, gone from its owner's repository", joinNames(p.gone))
	}
	return printed{text: msg, reload: true}, nil
}
