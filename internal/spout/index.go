package spout

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// indexVersion is the format of the index this Spout reads and builds.
const indexVersion = 1

// Index is what the Store lists: every owner's repository named
// spout-commands, and the root commands in it that install cleanly. It holds
// what the Store shows, never code.
type Index struct {
	Version   int          `json:"version"`
	Generated time.Time    `json:"generated"`
	Owners    []IndexOwner `json:"owners"`
}

// IndexOwner is one owner's repository: its ID, the head of its default
// branch, its stars and its root commands.
type IndexOwner struct {
	Owner    string         `json:"owner"`
	RepoID   int64          `json:"repoID"`
	Head     string         `json:"head"`
	Stars    int            `json:"stars"`
	Commands []IndexCommand `json:"commands"`
}

// IndexCommand is a root command, with the commands installed along with it.
type IndexCommand struct {
	Name     string   `json:"name"`
	Title    string   `json:"title"`
	Keywords string   `json:"keywords,omitempty"`
	README   string   `json:"readme,omitempty"`
	Reaches  []string `json:"reaches,omitempty"`
}

// Report is published next to the index, so authors can see why a command
// is not listed.
type Report struct {
	Version   int       `json:"version"`
	Generated time.Time `json:"generated"`
	// Skipped are root commands, or whole repositories, left out.
	Skipped []Skipped `json:"skipped"`
	// Warnings are every startup warning about the repositories' commands.
	Warnings []string `json:"warnings"`
}

// Skipped is a root command or repository the index leaves out, and why.
type Skipped struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// BuildIndex finds every public repository named spout-commands, except
// those of the owners in deny, and lists each root command that loads
// without a startup warning, together with every command it reaches.
func BuildIndex(ctx context.Context, gh *GitHub, deny []string) (*Index, *Report, error) {
	repos, err := gh.searchRepos(ctx)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now().UTC()
	idx := &Index{Version: indexVersion, Generated: now, Owners: []IndexOwner{}}
	report := &Report{Version: indexVersion, Generated: now, Skipped: []Skipped{}, Warnings: []string{}}
	stage, err := os.MkdirTemp("", "spout-index-")
	if err != nil {
		return nil, nil, err
	}
	defer os.RemoveAll(stage)

	owners := map[string]*IndexOwner{}
	for _, r := range repos {
		owner := strings.ToLower(r.Owner.Login)
		switch {
		case slices.Contains(deny, owner):
			continue
		case !nameSegment.MatchString(owner) || owner == builtinOwner:
			report.Skipped = append(report.Skipped, Skipped{owner, "the account's name cannot be an owner"})
			continue
		}
		head, err := gh.Stage(ctx, owner, "HEAD", stage)
		if err != nil {
			report.Skipped = append(report.Skipped, Skipped{owner, err.Error()})
			continue
		}
		owners[owner] = &IndexOwner{Owner: owner, RepoID: r.ID, Head: head, Stars: r.Stars, Commands: []IndexCommand{}}
	}

	// One registry holds every repository, with the built-ins, so actions
	// that name other owners' commands resolve as they would once installed.
	reg, err := Discover(Paths{Commands: stage})
	if err != nil {
		return nil, nil, err
	}
	for _, w := range reg.Warnings {
		if owners[ownerOf(w)] != nil {
			report.Warnings = append(report.Warnings, w)
		}
	}
	names := make([]string, 0, len(reg.Commands))
	for n := range reg.Commands {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		c := reg.Commands[n]
		o := owners[ownerOf(n)]
		if o == nil || !c.Root {
			continue
		}
		if reason := reg.problem(n); reason != "" {
			report.Skipped = append(report.Skipped, Skipped{n, reason})
			continue
		}
		var reaches []string
		for _, r := range reg.reach(n)[1:] {
			if ownerOf(r) != builtinOwner {
				reaches = append(reaches, r)
			}
		}
		o.Commands = append(o.Commands, IndexCommand{
			Name: n, Title: c.Title, Keywords: c.Keywords, Reaches: reaches,
			README: readREADME(filepath.Dir(c.Path)),
		})
	}
	for _, o := range owners {
		idx.Owners = append(idx.Owners, *o)
	}
	sort.Slice(idx.Owners, func(i, j int) bool { return idx.Owners[i].Owner < idx.Owners[j].Owner })
	return idx, report, nil
}

// problem is why the root command name would not install cleanly: the first
// startup warning about it or a command it reaches, or a command it reaches
// that no repository has. It is empty when there is none.
func (r *Registry) problem(name string) string {
	for _, n := range r.reach(name) {
		if !r.Exists(n) {
			return fmt.Sprintf("reaches %s, which no spout-commands repository has", n)
		}
		for _, w := range r.Warnings {
			if strings.HasPrefix(w, n+":") || strings.HasPrefix(w, n+" ") {
				return w
			}
		}
	}
	return ""
}

// searchRepos finds the public repositories named spout-commands, leaving
// out forks, as GitHub's search does unless asked.
func (g *GitHub) searchRepos(ctx context.Context) ([]repo, error) {
	var out []repo
	// The search API returns at most 1000 results, 100 to a page.
	for page := 1; page <= 10; page++ {
		var res struct {
			Total int    `json:"total_count"`
			Items []repo `json:"items"`
		}
		path := fmt.Sprintf("/search/repositories?q=%s+in:name&per_page=100&page=%d", repoName, page)
		if err := g.apiJSON(ctx, path, &res); err != nil {
			return nil, fmt.Errorf("searching GitHub: %w", err)
		}
		for _, r := range res.Items {
			if strings.EqualFold(r.Name, repoName) && !r.Private && !r.Fork {
				out = append(out, r)
			}
		}
		if len(res.Items) < 100 {
			break
		}
	}
	return out, nil
}
