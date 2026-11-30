package spout

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// GitHub is where owners' repositories and the Store's index are read from.
// Its URLs are fields so tests can point them at a local server.
type GitHub struct {
	Client *http.Client
	// Web serves repositories over git's HTTP protocol, Codeload their
	// archives, and API their metadata.
	Web, Codeload, API string
	// Index is the URL of the Store's index.
	Index string
	// Token, when set, authenticates API requests, which raises their rate
	// limit. Spout leaves it empty; the index builder sets it.
	Token string
}

// DefaultGitHub is github.com, with the index this repository publishes.
var DefaultGitHub = &GitHub{
	Client:   &http.Client{Timeout: time.Minute},
	Web:      "https://github.com",
	Codeload: "https://codeload.github.com",
	API:      "https://api.github.com",
	Index:    "https://raw.githubusercontent.com/galikhanov/spout/index/index.json",
}

// repoName is the name of the repository every owner publishes in.
const repoName = "spout-commands"

// maxArchiveBytes bounds the archive of a repository Spout downloads.
const maxArchiveBytes = 50 << 20

func (g *GitHub) RepoURL(owner string) string { return g.Web + "/" + owner + "/" + repoName }

// TreeURL is the page of one command's folder at a commit.
func (g *GitHub) TreeURL(owner, commit, command string) string {
	return g.RepoURL(owner) + "/tree/" + commit + "/" + command
}

// CompareURL is the page that compares two commits of an owner's repository.
func (g *GitHub) CompareURL(owner, from, to string) string {
	return g.RepoURL(owner) + "/compare/" + from + "..." + to
}

func noRepo(owner string) error {
	return fmt.Errorf("github.com/%s/%s does not exist or is not public", owner, repoName)
}

func (g *GitHub) get(ctx context.Context, url, accept string, api bool) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "spout")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	if api && g.Token != "" {
		req.Header.Set("Authorization", "Bearer "+g.Token)
	}
	return g.Client.Do(req)
}

// Head is the commit at the head of the default branch of owner's
// repository. It reads git's own ref advertisement, which the API's rate
// limit does not cover.
func (g *GitHub) Head(ctx context.Context, owner string) (string, error) {
	resp, err := g.get(ctx, g.RepoURL(owner)+".git/info/refs?service=git-upload-pack", "", false)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	// GitHub answers 401 for a repository that does not exist, as for a
	// private one.
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusUnauthorized {
		return "", noRepo(owner)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("reading the head of github.com/%s/%s: %s", owner, repoName, resp.Status)
	}
	r := bufio.NewReader(io.LimitReader(resp.Body, 1<<20))
	for {
		line, err := readPktLine(r)
		if errors.Is(err, io.EOF) {
			return "", fmt.Errorf("github.com/%s/%s has no commits", owner, repoName)
		}
		if err != nil {
			return "", err
		}
		sha, ref, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		ref, _, _ = strings.Cut(ref, "\x00")
		if ref == "HEAD" && commitPattern.MatchString(sha) {
			return sha, nil
		}
	}
}

// readPktLine reads one line of git's pkt-line format: four hex digits of
// length, counting themselves, then the data. A flush packet, 0000, is
// skipped.
func readPktLine(r *bufio.Reader) (string, error) {
	for {
		var size [4]byte
		if _, err := io.ReadFull(r, size[:]); err != nil {
			return "", err
		}
		n, err := strconv.ParseUint(string(size[:]), 16, 16)
		if err != nil {
			return "", fmt.Errorf("unexpected ref advertisement: %w", err)
		}
		if n == 0 {
			continue
		}
		if n < 4 {
			return "", errors.New("unexpected ref advertisement")
		}
		data := make([]byte, n-4)
		if _, err := io.ReadFull(r, data); err != nil {
			return "", err
		}
		return string(data), nil
	}
}

// Stage downloads owner's repository at ref, a commit or HEAD, into
// dir/<owner>/ and returns the commit it is. Only folders and regular files
// are extracted.
func (g *GitHub) Stage(ctx context.Context, owner, ref, dir string) (string, error) {
	resp, err := g.get(ctx, g.Codeload+"/"+owner+"/"+repoName+"/tar.gz/"+ref, "", false)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", noRepo(owner)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("downloading github.com/%s/%s: %s", owner, repoName, resp.Status)
	}
	gz, err := gzip.NewReader(&capped{r: resp.Body, left: maxArchiveBytes})
	if err != nil {
		return "", err
	}
	root := filepath.Join(dir, owner)
	commit := ""
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("reading the archive of github.com/%s/%s: %w", owner, repoName, err)
		}
		if hdr.Typeflag == tar.TypeXGlobalHeader {
			// git archive names the commit it was made from here.
			if c := hdr.PAXRecords["comment"]; commitPattern.MatchString(c) {
				commit = c
			}
			continue
		}
		// Every entry is in one top folder named after the repository and ref.
		_, rel, _ := strings.Cut(path.Clean(hdr.Name), "/")
		if rel == "" {
			continue
		}
		if rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel) {
			return "", fmt.Errorf("the archive of github.com/%s/%s has a path outside it: %s", owner, repoName, hdr.Name)
		}
		target := filepath.Join(root, filepath.FromSlash(rel))
		switch hdr.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, 0o755)
		case tar.TypeReg:
			err = writeFile(target, tr, hdr.FileInfo().Mode().Perm()|0o600)
		}
		if err != nil {
			return "", err
		}
	}
	if commit == "" {
		if !commitPattern.MatchString(ref) {
			return "", fmt.Errorf("the archive of github.com/%s/%s does not name its commit", owner, repoName)
		}
		commit = ref
	}
	return commit, nil
}

func writeFile(path string, r io.Reader, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// capped reads at most left bytes, and fails past them.
type capped struct {
	r    io.Reader
	left int64
}

func (c *capped) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if c.left -= int64(n); c.left < 0 {
		return n, fmt.Errorf("the archive is larger than %d MB", maxArchiveBytes>>20)
	}
	return n, err
}

// repo is what the API says about an owner's repository.
type repo struct {
	ID      int64 `json:"id"`
	Private bool  `json:"private"`
	Fork    bool  `json:"fork"`
	Stars   int   `json:"stargazers_count"`
	Owner   struct {
		Login string `json:"login"`
	} `json:"owner"`
	Name string `json:"name"`
}

// RepoID is the numeric ID of owner's repository, which stays the same when
// an account is renamed and changes when its name is taken by another.
func (g *GitHub) RepoID(ctx context.Context, owner string) (int64, error) {
	var r repo
	if err := g.apiJSON(ctx, "/repos/"+owner+"/"+repoName, &r); err != nil {
		if errors.Is(err, errAPINotFound) {
			return 0, noRepo(owner)
		}
		return 0, err
	}
	if r.Private {
		return 0, noRepo(owner)
	}
	return r.ID, nil
}

var errAPINotFound = errors.New("not found")

// apiJSON decodes the API's answer for path into v.
func (g *GitHub) apiJSON(ctx context.Context, path string, v any) error {
	resp, err := g.get(ctx, g.API+path, "application/vnd.github+json", true)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return errAPINotFound
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return errors.New("GitHub's API rate limit is reached, try again in an hour")
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("GitHub's API: %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(v)
}

// FetchIndex downloads the Store's index.
func (g *GitHub) FetchIndex(ctx context.Context) (*Index, error) {
	resp, err := g.get(ctx, g.Index, "application/json", false)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", g.Index, resp.Status)
	}
	var idx Index
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&idx); err != nil {
		return nil, fmt.Errorf("reading the index: %w", err)
	}
	if idx.Version != indexVersion {
		return nil, fmt.Errorf("the index has format %d, and this Spout reads format %d: update Spout", idx.Version, indexVersion)
	}
	return &idx, nil
}
