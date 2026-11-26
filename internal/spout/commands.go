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
}

// Registry holds every usable command, plus warnings about files that were skipped.
type Registry struct {
	Commands map[string]*Command
	Warnings []string
}

const builtinNamespace = "spout"

var nameSegment = regexp.MustCompile(`^[a-z0-9-]+$`)

// ValidName reports whether name is `name` or `namespace/name` built from a-z, 0-9 and -.
func ValidName(name string) bool {
	parts := strings.Split(name, "/")
	if len(parts) > 2 {
		return false
	}
	for _, p := range parts {
		if !nameSegment.MatchString(p) {
			return false
		}
	}
	return true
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

// Discover loads the commands in dir and one level of namespace folders below it.
// Problems with individual files become warnings rather than errors.
func Discover(dir string) (*Registry, error) {
	reg := &Registry{Commands: map[string]*Command{}}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		reg.warn("commands directory %s does not exist", dir)
		return reg, nil
	}
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if hidden(e.Name()) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		info, err := os.Stat(path)
		if err != nil {
			reg.warn("%s: %v", e.Name(), err)
			continue
		}
		if !info.IsDir() {
			reg.add("", path, info)
			continue
		}
		ns := e.Name()
		if ns == builtinNamespace {
			reg.warn("%s/: the spout namespace is reserved for built-ins, folder ignored", ns)
			continue
		}
		if !nameSegment.MatchString(ns) {
			reg.warn("%s/: invalid namespace name, folder ignored", ns)
			continue
		}
		subs, err := os.ReadDir(path)
		if err != nil {
			reg.warn("%s/: %v", ns, err)
			continue
		}
		for _, s := range subs {
			if hidden(s.Name()) {
				continue
			}
			subPath := filepath.Join(path, s.Name())
			subInfo, err := os.Stat(subPath)
			if err != nil {
				reg.warn("%s/%s: %v", ns, s.Name(), err)
				continue
			}
			if subInfo.IsDir() {
				reg.warn("%s/%s/: only one namespace level is allowed, folder ignored", ns, s.Name())
				continue
			}
			reg.add(ns+"/", subPath, subInfo)
		}
	}
	return reg, nil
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

func (r *Registry) add(prefix, path string, info fs.FileInfo) {
	base := filepath.Base(path)
	rel := prefix + base
	name := prefix + strings.TrimSuffix(base, filepath.Ext(base))
	if !ValidName(name) {
		r.warn("%s: invalid command name %q (use a-z, 0-9 and -)", rel, name)
		return
	}
	if info.Mode()&0o111 == 0 {
		r.warn("%s: not executable, skipped", rel)
		return
	}
	if existing, ok := r.Commands[name]; ok {
		r.warn("%s: command %s is already defined by %s, skipped", rel, name, filepath.Base(existing.Path))
		return
	}
	headers, err := readHeaders(path)
	if err != nil {
		r.warn("%s: %v", rel, err)
		return
	}
	cmd := &Command{Name: name, Path: path, Title: name}
	if t := headers["title"]; t != "" {
		cmd.Title = t
	}
	_, cmd.Start = headers["start"]
	_, cmd.Final = headers["final"]
	r.Commands[name] = cmd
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

// readHeaders collects `@spout.<key> <value>` markers from the first lines of a
// file, whatever comment syntax surrounds them.
func readHeaders(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	headers := map[string]string{}
	r := bufio.NewReader(io.LimitReader(f, headerMaxBytes))
	for range headerLines {
		line, err := r.ReadString('\n')
		if m := headerPattern.FindStringSubmatch(strings.TrimRight(line, "\r\n")); m != nil {
			headers[m[1]] = m[2]
		}
		if err != nil {
			break
		}
	}
	return headers, nil
}
