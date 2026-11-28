package spout

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// Built-in commands, owned by the reserved spout owner. They are ordinary
// commands whose files ship inside the binary.
const (
	OpenCommand     = "spout/open"
	CopyCommand     = "spout/copy-to-clipboard"
	CopyFileCommand = "spout/copy-file-to-clipboard"
	RevealCommand   = "spout/reveal"
	DetailCommand   = "spout/detail"
)

//go:embed builtins
var builtinFiles embed.FS

// CacheDir returns $XDG_CACHE_HOME/spout, defaulting to the system cache
// folder, such as ~/Library/Caches on macOS.
func CacheDir() (string, error) {
	if x := os.Getenv("XDG_CACHE_HOME"); x != "" {
		return filepath.Join(x, "spout"), nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "spout"), nil
}

// builtinsDir writes the embedded built-ins to the cache, once per version of
// their files, and returns the folder that holds the spout owner. Each version
// gets its own folder, named by a hash of the files, so a newer binary never
// runs an older copy and a copy in use is never rewritten.
func builtinsDir() (string, error) {
	cache, err := CacheDir()
	if err != nil {
		return "", err
	}
	sum, err := builtinsHash()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cache, "builtins", sum)
	if isDir(dir) {
		return dir, nil
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", err
	}
	// Write to a fresh folder and rename it into place, so another Spout
	// starting at the same moment never sees a half-written copy.
	tmp, err := os.MkdirTemp(filepath.Dir(dir), sum+".tmp-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	err = fs.WalkDir(builtinFiles, "builtins", func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == "builtins" {
			return err
		}
		target := filepath.Join(tmp, filepath.FromSlash(p[len("builtins/"):]))
		if d.IsDir() {
			return os.Mkdir(target, 0o755)
		}
		data, err := builtinFiles.ReadFile(p)
		if err != nil {
			return err
		}
		// Embedded files lose their mode, and every built-in file is a script.
		return os.WriteFile(target, data, 0o755)
	})
	if err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dir); err != nil && !isDir(dir) {
		return "", err
	}
	return dir, nil
}

// builtinsHash identifies this version of the embedded files.
func builtinsHash() (string, error) {
	h := sha256.New()
	err := fs.WalkDir(builtinFiles, "builtins", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := builtinFiles.ReadFile(p)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", p, len(data))
		h.Write(data)
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

// addBuiltins registers the commands of the spout owner from the cache.
func (r *Registry) addBuiltins() {
	dir, err := builtinsDir()
	if err != nil {
		r.warn("built-in commands are unavailable: %v", err)
		return
	}
	cmds, err := fs.ReadDir(builtinFiles, path.Join("builtins", builtinOwner))
	if err != nil {
		r.warn("built-in commands are unavailable: %v", err)
		return
	}
	for _, c := range cmds {
		r.add(builtinOwner+"/"+c.Name(), filepath.Join(dir, builtinOwner, c.Name()))
	}
}
