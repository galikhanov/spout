// Command spout-index builds the Store's index: it finds every public
// repository named spout-commands on GitHub and writes index.json, the root
// commands that install cleanly, and report.json, what it left out and why.
// The index workflow runs it every day and publishes both on the repository's
// index branch.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"spout/internal/spout"
)

func main() {
	out := flag.String("out", "site", "folder to write index.json and report.json to")
	denylist := flag.String("denylist", "index/denylist.txt", "file of owners to leave out, one per line")
	flag.Parse()
	if err := run(*out, *denylist); err != nil {
		fmt.Fprintln(os.Stderr, "spout-index:", err)
		os.Exit(1)
	}
}

func run(out, denylist string) error {
	deny, err := readDenylist(denylist)
	if err != nil {
		return err
	}
	gh := *spout.DefaultGitHub
	// The search API allows far more requests with a token, which the
	// workflow has.
	gh.Token = os.Getenv("GITHUB_TOKEN")
	idx, report, err := spout.BuildIndex(context.Background(), &gh, deny)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(out, "index.json"), idx); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(out, "report.json"), report); err != nil {
		return err
	}
	n := 0
	for _, o := range idx.Owners {
		n += len(o.Commands)
	}
	fmt.Printf("%d root commands from %d repositories, %d left out\n", n, len(idx.Owners), len(report.Skipped))
	return nil
}

// readDenylist reads owner names, one per line. Blank lines and lines
// starting with # are skipped.
func readDenylist(path string) ([]string, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var owners []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line != "" && !strings.HasPrefix(line, "#") {
			owners = append(owners, strings.ToLower(line))
		}
	}
	return owners, s.Err()
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}
