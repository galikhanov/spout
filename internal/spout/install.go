package spout

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// installer works out and makes changes to the installed commands. Every
// change is the same operation: from the root commands that should be
// installed, it works out every command they reach, then replaces the
// installed folder with exactly those commands and rewrites the lockfile.
type installer struct {
	paths Paths
	gh    *GitHub
	lock  Lock
	// local are the owners of your own commands, which are never installed.
	local map[string]bool
	// installed are the commands installed now.
	installed *Registry
	// stage holds downloaded repositories and the next installed folder. It
	// is next to the installed folder, so the two can be swapped by renaming.
	stage   string
	sources map[string]*source
}

// source is where an owner's commands come from: its commit and repository
// ID, and the commands at that commit, which are the installed ones when the
// owner stays at its locked commit, or a downloaded archive.
type source struct {
	owner      string
	commit     string
	repoID     int64
	reg        *Registry
	downloaded bool
}

func newInstaller(reg *Registry) (*installer, error) {
	p := reg.Paths
	if p.Installed == "" || p.Lockfile == "" {
		return nil, errors.New("there is no folder for installed commands")
	}
	lock, err := ReadLock(p.Lockfile)
	if err != nil {
		return nil, err
	}
	installed, err := loadFolder(p.Installed)
	if err != nil {
		return nil, err
	}
	parent := filepath.Dir(p.Installed)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(parent, ".spout-stage-")
	if err != nil {
		return nil, err
	}
	gh := reg.GitHub
	if gh == nil {
		gh = DefaultGitHub
	}
	return &installer{
		paths: p, gh: gh, lock: lock, local: reg.local, installed: installed,
		stage: stage, sources: map[string]*source{},
	}, nil
}

func (in *installer) close() { os.RemoveAll(in.stage) }

// source is owner's source at commit, or, without one, at its locked
// commit, or at the head of its repository when it is not locked.
func (in *installer) source(ctx context.Context, owner, commit string) (*source, error) {
	if s := in.sources[owner]; s != nil {
		return s, nil
	}
	locked, approved := in.lock.Owners[owner]
	if commit == "" && approved {
		commit = locked.Commit
	}
	s := &source{owner: owner, commit: commit}
	if approved && commit == locked.Commit {
		s.reg, s.repoID = in.installed, locked.RepoID
	} else if err := in.download(ctx, s); err != nil {
		return nil, err
	}
	in.sources[owner] = s
	return s, nil
}

// download stages s's repository at its commit, or at its head when it has
// none, and checks that the repository is the one the lockfile names.
func (in *installer) download(ctx context.Context, s *source) error {
	id, err := in.gh.RepoID(ctx, s.owner)
	if err != nil {
		return err
	}
	if locked, ok := in.lock.Owners[s.owner]; ok && locked.RepoID != id {
		return fmt.Errorf("github.com/%s/%s is not the repository you installed from: its ID was %d and is now %d, as when an account is deleted and its name taken by someone else",
			s.owner, repoName, locked.RepoID, id)
	}
	ref := s.commit
	if ref == "" {
		ref = "HEAD"
	}
	dir := filepath.Join(in.stage, "repos", s.owner)
	commit, err := in.gh.Stage(ctx, s.owner, ref, dir)
	if err != nil {
		return err
	}
	reg, err := loadFolder(dir)
	if err != nil {
		return err
	}
	s.commit, s.repoID, s.reg, s.downloaded = commit, id, reg, true
	return nil
}

// errNotInRepo is wrapped by lookup's error when a command is not in its
// owner's repository.
var errNotInRepo = errors.New("not in its owner's repository")

// lookup finds the command name in its source, downloading the source's
// commit when the installed commands do not have it.
func (in *installer) lookup(ctx context.Context, s *source, name string) (*Command, error) {
	if c := s.reg.Commands[name]; c != nil {
		return c, nil
	}
	if !s.downloaded {
		if err := in.download(ctx, s); err != nil {
			return nil, err
		}
		if c := s.reg.Commands[name]; c != nil {
			return c, nil
		}
	}
	return nil, fmt.Errorf("%s is not in github.com/%s/%s at %s: %w", name, s.owner, repoName, short(s.commit), errNotInRepo)
}

// plan is a state of the installed commands: the root commands picked, every
// command they reach outside the built-ins and your own owners, and the
// source of each owner of those commands.
type plan struct {
	roots    []string
	commands []string
	sources  map[string]*source
	// newOwners are owners of commands that are not approved yet.
	newOwners []string
	// added are the commands that are not installed now.
	added []string
	// gone are root commands that are no longer in their owner's
	// repository, and are left out.
	gone []string
}

// plan works out the commands that roots reach, taking each owner at
// commits[owner], else at its locked commit, else at its head. With drop, a
// root command that is not in its owner's repository is left out rather
// than an error.
func (in *installer) plan(ctx context.Context, roots []string, commits map[string]string, drop bool) (*plan, error) {
	p := &plan{sources: map[string]*source{}}
	queue := slices.Clone(roots)
	for i := 0; i < len(queue); i++ {
		name := queue[i]
		owner := ownerOf(name)
		if owner == builtinOwner || in.local[owner] {
			continue
		}
		s, err := in.source(ctx, owner, commits[owner])
		if err != nil {
			return nil, err
		}
		cmd, err := in.lookup(ctx, s, name)
		if errors.Is(err, errNotInRepo) && drop && slices.Contains(roots, name) {
			p.gone = append(p.gone, name)
			continue
		}
		if err != nil {
			return nil, err
		}
		p.commands = append(p.commands, name)
		p.sources[owner] = s
		if in.installed.Commands[name] == nil || s.commit != in.lock.Owners[owner].Commit {
			p.added = append(p.added, name)
		}
		for _, spec := range cmd.Items {
			for _, a := range spec.Actions {
				if !slices.Contains(queue, a.Command) {
					queue = append(queue, a.Command)
				}
			}
		}
	}
	for _, r := range roots {
		if !slices.Contains(p.gone, r) {
			p.roots = append(p.roots, r)
		}
	}
	for o := range p.sources {
		if !in.lock.Approved(o) {
			p.newOwners = append(p.newOwners, o)
		}
	}
	sort.Strings(p.newOwners)
	return p, nil
}

// command is the planned command name, as its source has it.
func (p *plan) command(name string) *Command {
	if s := p.sources[ownerOf(name)]; s != nil {
		return s.reg.Commands[name]
	}
	return nil
}

// title names a planned command by its root title, or by its name.
func (p *plan) title(name string) string {
	if c := p.command(name); c != nil && c.Root {
		return c.Title
	}
	return name
}

// unapproved are the owners p installs code from that are neither approved
// nor in approve.
func (p *plan) unapproved(approve []string) []string {
	var out []string
	for _, o := range p.newOwners {
		if !slices.Contains(approve, o) {
			out = append(out, o)
		}
	}
	return out
}

// apply makes the installed commands exactly p's. It builds the next
// installed folder in the stage, swaps it with the current one, and then
// writes the lockfile, which approves every owner in p.
func (in *installer) apply(p *plan) error {
	next := filepath.Join(in.stage, "installed")
	if err := os.MkdirAll(next, 0o755); err != nil {
		return err
	}
	for _, name := range p.commands {
		owner, cmd, _ := strings.Cut(name, "/")
		if err := copyDir(filepath.Dir(p.command(name).Path), filepath.Join(next, owner, cmd)); err != nil {
			return err
		}
	}
	old := filepath.Join(in.stage, "old")
	hadOld := true
	if err := os.Rename(in.paths.Installed, old); errors.Is(err, fs.ErrNotExist) {
		hadOld = false
	} else if err != nil {
		return err
	}
	if err := os.Rename(next, in.paths.Installed); err != nil {
		if hadOld {
			os.Rename(old, in.paths.Installed)
		}
		return err
	}
	lock := Lock{Owners: map[string]LockedOwner{}, Roots: p.roots}
	for o, s := range p.sources {
		lock.Owners[o] = LockedOwner{Commit: s.commit, RepoID: s.repoID}
	}
	return lock.Write(in.paths.Lockfile)
}

// copyDir copies the folder src, with its files' modes, to dst.
func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		return writeFile(target, f, info.Mode().Perm())
	})
}

// short is the abbreviated form of a commit, as GitHub shows it.
func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// joinNames lists names as prose: "a", "a and b", "a, b and c".
func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
