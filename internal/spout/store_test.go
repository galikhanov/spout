package spout

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
)

// fakeGitHub serves owners' spout-commands repositories, their metadata,
// GitHub's search and the Store's index, the way github.com does.
type fakeGitHub struct {
	mu sync.Mutex
	// commits holds each owner's commits, oldest first: the files of each,
	// by path, a main file being executable.
	commits map[string][]fakeCommit
	ids     map[string]int64
	stars   map[string]int
	forks   []string
	index   []byte
	gh      *GitHub
}

type fakeCommit struct {
	sha   string
	files map[string]string
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	f := &fakeGitHub{commits: map[string][]fakeCommit{}, ids: map[string]int64{}, stars: map[string]int{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{owner}/spout-commands.git/info/refs", f.refs)
	mux.HandleFunc("GET /codeload/{owner}/spout-commands/tar.gz/{ref}", f.archive)
	mux.HandleFunc("GET /api/repos/{owner}/spout-commands", f.repo)
	mux.HandleFunc("GET /api/search/repositories", f.search)
	mux.HandleFunc("GET /index.json", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.index == nil {
			http.NotFound(w, r)
			return
		}
		w.Write(f.index)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	f.gh = &GitHub{Client: srv.Client(), Web: srv.URL, Codeload: srv.URL + "/codeload", API: srv.URL + "/api", Index: srv.URL + "/index.json"}
	return f
}

// push adds a commit to owner's repository, which becomes its head.
func (f *fakeGitHub) push(owner, sha string, files map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.ids[owner]; !ok {
		f.ids[owner] = int64(1000 + len(f.ids))
	}
	f.commits[owner] = append(f.commits[owner], fakeCommit{sha, files})
}

func (f *fakeGitHub) commit(owner, ref string) (fakeCommit, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cs := f.commits[owner]
	if len(cs) == 0 {
		return fakeCommit{}, false
	}
	if ref == "HEAD" {
		return cs[len(cs)-1], true
	}
	for _, c := range cs {
		if c.sha == ref {
			return c, true
		}
	}
	return fakeCommit{}, false
}

func (f *fakeGitHub) refs(w http.ResponseWriter, r *http.Request) {
	c, ok := f.commit(r.PathValue("owner"), "HEAD")
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	pkt := func(s string) string { return fmt.Sprintf("%04x%s", len(s)+4, s) }
	fmt.Fprint(w, pkt("# service=git-upload-pack\n")+"0000"+
		pkt(c.sha+" HEAD\x00multi_ack symref=HEAD:refs/heads/main\n")+pkt(c.sha+" refs/heads/main\n")+"0000")
}

func (f *fakeGitHub) archive(w http.ResponseWriter, r *http.Request) {
	ref := r.PathValue("ref")
	c, ok := f.commit(r.PathValue("owner"), ref)
	if !ok {
		http.NotFound(w, r)
		return
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": c.sha}})
	top := "spout-commands-" + ref + "/"
	tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: top, Mode: 0o755})
	paths := make([]string, 0, len(c.files))
	for p := range c.files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		mode := int64(0o644)
		if strings.HasPrefix(filepath.Base(p), "main") {
			mode = 0o755
		}
		tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: top + p, Mode: mode, Size: int64(len(c.files[p]))})
		tw.Write([]byte(c.files[p]))
	}
	tw.Close()
	gz.Close()
	w.Write(buf.Bytes())
}

func (f *fakeGitHub) repo(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.ids[r.PathValue("owner")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"id": id, "private": false})
}

func (f *fakeGitHub) search(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var items []map[string]any
	for owner, id := range f.ids {
		items = append(items, map[string]any{"id": id, "name": repoName, "stargazers_count": f.stars[owner],
			"owner": map[string]any{"login": owner}})
	}
	for _, owner := range f.forks {
		items = append(items, map[string]any{"id": 1, "name": repoName, "fork": true, "owner": map[string]any{"login": owner}})
	}
	items = append(items, map[string]any{"id": 2, "name": "spout-commands-old", "owner": map[string]any{"login": "jane"}})
	json.NewEncoder(w).Encode(map[string]any{"total_count": len(items), "items": items})
}

// publishIndex builds the index from the repositories, as the workflow does.
func (f *fakeGitHub) publishIndex(t *testing.T) *Report {
	t.Helper()
	idx, report, err := BuildIndex(context.Background(), f.gh, []string{"mallory"})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(idx)
	f.mu.Lock()
	f.index = data
	f.mu.Unlock()
	return report
}

func sha(c byte) string { return strings.Repeat(string(c), 40) }

const (
	janeRepo = "#!/bin/sh\n# @spout.root \"GitHub Repos\"\n# @spout.keywords github repositories\n" +
		"# @spout.item repo title name\n# @spout.action repo PRs jane/gh-pr {name}\n# @spout.action repo Mark bob/mark {name}\n" +
		"printf 'repo\\tspout\\tspout\\n'\n"
	janePR  = "#!/bin/sh\n# @spout.item pr title\n# @spout.action pr Show spout/detail {title}\nprintf 'pr\\t#1\\n'\n"
	bobMark = "#!/bin/sh\n# @spout.output toast\necho marked\n"
)

func janeAt1() map[string]string {
	return map[string]string{
		"README.md": "jane's commands", "gh-repo/main.sh": janeRepo, "gh-repo/README.md": "Lists your repositories.",
		"gh-pr/main.sh": janePR, "notes/main.sh": "#!/bin/sh\n# @spout.root Notes\n# @spout.output detail\necho notes\n",
	}
}

// storeSetup is a fake GitHub with three owners, and empty folders for
// Spout's commands.
func storeSetup(t *testing.T) (*fakeGitHub, Paths) {
	f := newFakeGitHub(t)
	f.push("jane", sha('a'), janeAt1())
	f.push("bob", sha('b'), map[string]string{"mark/main.sh": bobMark,
		"why/main.sh": "#!/bin/sh\n# @spout.root Why\n# @spout.output hud\necho why\n"})
	f.push("carol", sha('c'), map[string]string{"broken/main.sh": "#!/bin/sh\n# @spout.root Broken\n# @spout.item a title\n# @spout.action a Go carol/missing\n"})
	f.push("mallory", sha('d'), map[string]string{"evil/main.sh": "#!/bin/sh\n# @spout.root Evil\n# @spout.output hud\n"})
	f.stars["jane"], f.stars["bob"] = 12, 3
	f.forks = []string{"dave"}
	dir := t.TempDir()
	return f, Paths{
		Commands:  filepath.Join(dir, "config", "commands"),
		Installed: filepath.Join(dir, "data", "commands"),
		Lockfile:  filepath.Join(dir, "config", "installed"),
	}
}

// load is the registry Spout would load from p, installing from f.
func load(t *testing.T, f *fakeGitHub, p Paths) *Registry {
	t.Helper()
	reg, err := Discover(p)
	if err != nil {
		t.Fatal(err)
	}
	reg.GitHub = f.gh
	return reg
}

// items runs a List command and returns its Items as "kind: title | subtitle | accessories".
func items(t *testing.T, reg *Registry, name string, args ...string) []string {
	t.Helper()
	out := Execute(context.Background(), reg, name, args)
	if out.Kind != ShowList {
		t.Fatalf("%s %q: %#v", name, args, out)
	}
	var got []string
	for _, it := range out.Items {
		got = append(got, fmt.Sprintf("%s: %s | %s | %s", it.Kind, it.Title, it.Subtitle, it.Accessories))
	}
	return got
}

// run runs a command that is not a List and returns its outcome.
func run(reg *Registry, name string, args ...string) Outcome {
	return Execute(context.Background(), reg, name, args)
}

func installedNames(t *testing.T, p Paths) []string {
	t.Helper()
	reg, err := loadFolder(p.Installed)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for n := range reg.Commands {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func TestIndex(t *testing.T) {
	f, _ := storeSetup(t)
	report := f.publishIndex(t)
	var idx Index
	if err := json.Unmarshal(f.index, &idx); err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, o := range idx.Owners {
		for _, c := range o.Commands {
			listed = append(listed, fmt.Sprintf("%s %q %q reaches %v", c.Name, c.Title, c.Keywords, c.Reaches))
		}
	}
	want := []string{
		`bob/why "Why" "" reaches []`,
		`jane/gh-repo "GitHub Repos" "github repositories" reaches [jane/gh-pr bob/mark]`,
		`jane/notes "Notes" "" reaches []`,
	}
	if !slices.Equal(listed, want) {
		t.Errorf("listed:\n%s\nwant:\n%s", strings.Join(listed, "\n"), strings.Join(want, "\n"))
	}
	if len(idx.Owners) != 3 || idx.Owners[2].Owner != "jane" || idx.Owners[2].Head != sha('a') || idx.Owners[2].Stars != 12 {
		t.Errorf("owners = %+v", idx.Owners)
	}
	if c := idx.Owners[2].Commands[0]; c.README != "Lists your repositories." {
		t.Errorf("README = %q", c.README)
	}
	if len(report.Skipped) != 1 || report.Skipped[0].Name != "carol/broken" || !strings.Contains(report.Skipped[0].Reason, "carol/missing") {
		t.Errorf("skipped = %+v", report.Skipped)
	}
}

func TestStoreInstallUpdateUninstall(t *testing.T) {
	f, p := storeSetup(t)
	f.publishIndex(t)
	reg := load(t, f, p)

	got := items(t, reg, "spout/store")
	want := []string{
		"available-new: GitHub Repos | jane/gh-repo | ★ 12",
		"available-new: Notes | jane/notes | ★ 12",
		"available-new: Why | bob/why | ★ 3",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("store:\n%s", strings.Join(got, "\n"))
	}

	// Installing straight away refuses owners that are not approved.
	if out := run(reg, "spout/install", "jane/gh-repo"); out.Kind != ShowError || !strings.Contains(out.Text, "bob and jane") {
		t.Errorf("install without approval: %#v", out)
	}
	got = items(t, reg, "spout/review-install", "jane/gh-repo")
	want = []string{
		"install: Install 3 commands | from jane and bob | ",
		"command: GitHub Repos | jane/gh-repo | new author",
		"command: jane/gh-pr | jane/gh-pr | new author",
		"command: bob/mark | bob/mark | new author",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("review-install:\n%s", strings.Join(got, "\n"))
	}
	review := Execute(context.Background(), reg, "spout/review-install", []string{"jane/gh-repo"})
	install := review.Items[0].Actions[0]
	if install.Command != "spout/install" || !slices.Equal(install.Args, []string{"jane/gh-repo", "bob jane"}) {
		t.Errorf("install action = %#v", install)
	}
	out := run(reg, install.Command, install.Args...)
	if out.Kind != ShowToast || out.Text != "Installed GitHub Repos, now on the root List" || !out.Reload {
		t.Fatalf("install: %#v", out)
	}
	if names := installedNames(t, p); !slices.Equal(names, []string{"bob/mark", "jane/gh-pr", "jane/gh-repo"}) {
		t.Errorf("installed = %v", names)
	}
	lock, _ := ReadLock(p.Lockfile)
	if !slices.Equal(lock.Roots, []string{"jane/gh-repo"}) || lock.Owners["jane"].Commit != sha('a') || lock.Owners["bob"].RepoID != f.ids["bob"] {
		t.Errorf("lock = %+v", lock)
	}

	reg = load(t, f, p)
	if len(reg.Warnings) != 0 {
		t.Errorf("warnings: %v", reg.Warnings)
	}
	if c := reg.Commands["jane/gh-repo"]; c == nil || !c.Root || c.Keywords != "github repositories" {
		t.Errorf("jane/gh-repo = %#v", c)
	}
	got = items(t, reg, "spout/store")
	want = []string{
		"installed: GitHub Repos | jane/gh-repo | installed",
		"available: Notes | jane/notes | ★ 12",
		"available: Why | bob/why | ★ 3",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("store after install:\n%s", strings.Join(got, "\n"))
	}
	if out := run(reg, "spout/install", "jane/notes"); out.Kind != ShowToast || out.Text != "Installed Notes, now on the root List" {
		t.Fatalf("install from an approved owner: %#v", out)
	}
	reg = load(t, f, p)
	if out := run(reg, "spout/uninstall", "jane/gh-pr"); out.Kind != ShowError || !strings.Contains(out.Text, "came with jane/gh-repo") {
		t.Errorf("uninstall a command that came along: %#v", out)
	}

	// jane drops notes and pushes; the Store learns of it from the index.
	files := janeAt1()
	delete(files, "notes/main.sh")
	files["gh-repo/main.sh"] = strings.Replace(janeRepo, "GitHub Repos", "Repositories", 1)
	f.push("jane", sha('e'), files)
	f.publishIndex(t)
	got = items(t, reg, "spout/store")
	if got[0] != "updates: Update 1 owner | jane | " || got[2] != "installed: Notes | jane/notes | update available" {
		t.Fatalf("store with an update:\n%s", strings.Join(got, "\n"))
	}
	got = items(t, reg, "spout/review-update")
	want = []string{
		"update: Update 1 owner | jane | ",
		"owner: jane | github.com/jane/spout-commands | aaaaaaa → eeeeeee",
		"note: Uninstalls jane/notes | gone from jane's repository | ",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("review-update:\n%s", strings.Join(got, "\n"))
	}
	if out := run(reg, "spout/update", "jane="+sha('a')); out.Kind != ShowError || !strings.Contains(out.Text, "changed since you reviewed") {
		t.Errorf("update to a commit that is not the head: %#v", out)
	}
	out = run(reg, "spout/update", "jane="+sha('e'), "")
	if out.Kind != ShowToast || out.Text != "Updated jane, and uninstalled jane/notes, gone from its owner's repository" {
		t.Fatalf("update: %#v", out)
	}
	reg = load(t, f, p)
	if c := reg.Commands["jane/gh-repo"]; c == nil || c.Title != "Repositories" || reg.Commands["jane/notes"] != nil {
		t.Errorf("after update: %#v", reg.Commands["jane/gh-repo"])
	}
	if got := items(t, reg, "spout/review-update"); !slices.Equal(got, []string{"done: Everything is up to date |  | "}) {
		t.Errorf("review-update when up to date: %v", got)
	}

	if out := run(reg, "spout/uninstall", "jane/gh-repo"); out.Kind != ShowToast || out.Text != "Uninstalled Repositories" {
		t.Fatalf("uninstall: %#v", out)
	}
	if names := installedNames(t, p); len(names) != 0 {
		t.Errorf("installed after uninstall = %v", names)
	}
	lock, _ = ReadLock(p.Lockfile)
	if len(lock.Owners) != 0 || len(lock.Roots) != 0 {
		t.Errorf("an owner's approval leaves with its last command: %+v", lock)
	}
}

func TestInstallMissing(t *testing.T) {
	f, p := storeSetup(t)
	f.publishIndex(t)
	// A lockfile from another machine, with an owner approved and a root
	// added by hand.
	lock := Lock{Owners: map[string]LockedOwner{"bob": {sha('b'), f.ids["bob"]}}, Roots: []string{"bob/why", "jane/notes"}}
	if err := lock.Write(p.Lockfile); err != nil {
		t.Fatal(err)
	}
	reg := load(t, f, p)
	if !slices.ContainsFunc(reg.Warnings, func(w string) bool { return strings.Contains(w, "2 commands in the lockfile are not installed") }) {
		t.Errorf("warnings = %v", reg.Warnings)
	}
	got := items(t, reg, "spout/store")
	if got[0] != "missing-new: Install 2 missing commands | bob/why and jane/notes | " {
		t.Fatalf("store:\n%s", strings.Join(got, "\n"))
	}
	review := Execute(context.Background(), reg, "spout/review-install", []string{"bob/why jane/notes"})
	a := review.Items[0].Actions[0]
	if out := run(reg, a.Command, a.Args...); out.Kind != ShowToast || out.Text != "Installed 2 commands" {
		t.Fatalf("install missing: %#v", out)
	}
	reg = load(t, f, p)
	if len(reg.Warnings) != 0 || reg.Commands["bob/why"] == nil || reg.Commands["jane/notes"] == nil {
		t.Errorf("warnings = %v", reg.Warnings)
	}
	if got := items(t, reg, "spout/review-install", "jane/notes"); !slices.Equal(got, []string{"done: Nothing left to install |  | "}) {
		t.Errorf("review when nothing is left: %v", got)
	}
}

func TestYourOwnOwnerWins(t *testing.T) {
	f, p := storeSetup(t)
	f.publishIndex(t)
	reg := load(t, f, p)
	a := Execute(context.Background(), reg, "spout/review-install", []string{"jane/gh-repo"}).Items[0].Actions[0]
	if out := run(reg, a.Command, a.Args...); out.Kind != ShowToast {
		t.Fatal(out.Text)
	}
	writeScript(t, p.Commands, "jane/gh-repo/main.sh", "# @spout.root Mine\n# @spout.output hud\n")
	reg = load(t, f, p)
	if c := reg.Commands["jane/gh-repo"]; c.Title != "Mine" || reg.Commands["jane/gh-pr"] != nil {
		t.Errorf("your jane folder hides the installed one: %#v", c)
	}
	if out := run(reg, "spout/install", "jane/notes"); out.Kind != ShowError || !strings.Contains(out.Text, "jane/notes is yours") {
		t.Errorf("installing from your own owner: %#v", out)
	}
	if got := items(t, reg, "spout/store"); slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, "jane/") }) {
		t.Errorf("the Store leaves out your own owners:\n%s", strings.Join(got, "\n"))
	}
}

func TestRepositoryReplaced(t *testing.T) {
	f, p := storeSetup(t)
	f.publishIndex(t)
	reg := load(t, f, p)
	if out := run(reg, "spout/install", "bob/why", "bob"); out.Kind != ShowToast {
		t.Fatal(out.Text)
	}
	// bob's account is deleted, and someone else takes the name.
	f.mu.Lock()
	f.ids["bob"] = 9999
	f.mu.Unlock()
	f.push("bob", sha('f'), map[string]string{"why/main.sh": "#!/bin/sh\n# @spout.root Why\n# @spout.output hud\necho gotcha\n"})
	reg = load(t, f, p)
	out := run(reg, "spout/update", "bob="+sha('f'))
	if out.Kind != ShowError || !strings.Contains(out.Text, "not the repository you installed from") {
		t.Errorf("update from a replaced repository: %#v", out)
	}
}

func TestStoreOffline(t *testing.T) {
	f, p := storeSetup(t)
	reg := load(t, f, p)
	got := items(t, reg, "spout/store")
	if len(got) != 1 || !strings.HasPrefix(got[0], "offline: Couldn't reach the Store index") {
		t.Errorf("store without an index: %v", got)
	}
}

func TestLockfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spout", "installed")
	lock, err := ReadLock(path)
	if err != nil || len(lock.Owners) != 0 || len(lock.Roots) != 0 {
		t.Fatalf("a missing lockfile is empty: %+v, %v", lock, err)
	}
	lock = Lock{Owners: map[string]LockedOwner{"jane": {sha('a'), 7}, "bob": {sha('b'), 8}}, Roots: []string{"jane/x", "bob/y"}}
	if err := lock.Write(path); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	want := "owner\tbob\t" + sha('b') + "\t8\nowner\tjane\t" + sha('a') + "\t7\nroot\tbob/y\nroot\tjane/x\n"
	if string(data) != want {
		t.Errorf("lockfile:\n%s", data)
	}
	back, err := ReadLock(path)
	if err != nil || back.Owners["jane"].RepoID != 7 || !slices.Equal(back.Roots, []string{"bob/y", "jane/x"}) {
		t.Errorf("read back: %+v, %v", back, err)
	}
	os.WriteFile(path, []byte("root\tjane/x\nowner\tjane\tnope\t1\n"), 0o644)
	if _, err := ReadLock(path); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("a bad line is an error naming it: %v", err)
	}
}
