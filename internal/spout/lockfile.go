package spout

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Lock is the lockfile: the owners whose commands are installed, each locked
// at one commit of its repository, and the root commands that were picked.
// An owner in it is approved, so installing from it asks nothing.
type Lock struct {
	Owners map[string]LockedOwner
	Roots  []string
}

// LockedOwner is an owner's line in the lockfile: the commit its commands
// come from, and the numeric ID of its repository, which tells a deleted
// account whose name was taken again from the original.
type LockedOwner struct {
	Commit string
	RepoID int64
}

var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ReadLock reads the lockfile at path. A file that does not exist is an
// empty lockfile.
func ReadLock(path string) (Lock, error) {
	lock := Lock{Owners: map[string]LockedOwner{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return lock, nil
	}
	if err != nil {
		return lock, err
	}
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		cols := strings.Split(line, "\t")
		switch {
		case cols[0] == "owner" && len(cols) == 4 && nameSegment.MatchString(cols[1]) && commitPattern.MatchString(cols[2]):
			id, err := strconv.ParseInt(cols[3], 10, 64)
			if err != nil {
				return lock, fmt.Errorf("%s, line %d: %q is not a repository ID", path, i+1, cols[3])
			}
			lock.Owners[cols[1]] = LockedOwner{Commit: cols[2], RepoID: id}
		case cols[0] == "root" && len(cols) == 2 && ValidName(cols[1]):
			if !slices.Contains(lock.Roots, cols[1]) {
				lock.Roots = append(lock.Roots, cols[1])
			}
		default:
			return lock, fmt.Errorf("%s, line %d: %q is neither owner<TAB>name<TAB>commit<TAB>repository ID nor root<TAB>owner/command", path, i+1, line)
		}
	}
	return lock, nil
}

// Write replaces the lockfile at path with l, owners first, each part in
// order of name.
func (l Lock) Write(path string) error {
	var b strings.Builder
	owners := make([]string, 0, len(l.Owners))
	for o := range l.Owners {
		owners = append(owners, o)
	}
	sort.Strings(owners)
	for _, o := range owners {
		fmt.Fprintf(&b, "owner\t%s\t%s\t%d\n", o, l.Owners[o].Commit, l.Owners[o].RepoID)
	}
	roots := slices.Clone(l.Roots)
	sort.Strings(roots)
	for _, r := range roots {
		fmt.Fprintf(&b, "root\t%s\n", r)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".new"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Approved reports whether owner's code may be installed without asking.
func (l Lock) Approved(owner string) bool {
	_, ok := l.Owners[owner]
	return ok
}

// ownerOf is the owner part of a command name.
func ownerOf(name string) string {
	owner, _, _ := strings.Cut(name, "/")
	return owner
}
