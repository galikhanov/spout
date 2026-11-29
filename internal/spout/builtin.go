package spout

import (
	"bytes"
	"embed"
	"io/fs"
	"path"
)

// builtinFiles holds the built-in commands, owned by the reserved spout
// owner. They are ordinary commands, laid out as <owner>/<command>/main.sh,
// whose scripts ship inside the binary.
//
//go:embed builtins
var builtinFiles embed.FS

// addBuiltins registers the commands of the spout owner.
func (r *Registry) addBuiltins() {
	dir := path.Join("builtins", builtinOwner)
	cmds, err := fs.ReadDir(builtinFiles, dir)
	if err != nil {
		r.warn("built-in commands are unavailable: %v", err)
		return
	}
	for _, c := range cmds {
		name := builtinOwner + "/" + c.Name()
		script, err := builtinFiles.ReadFile(path.Join(dir, c.Name(), "main.sh"))
		if err != nil {
			r.warn("%s: %v", name, err)
			continue
		}
		headers, err := readHeaders(bytes.NewReader(script))
		if err != nil {
			r.warn("%s: %v", name, err)
			continue
		}
		r.define(&Command{Name: name, Script: string(script)}, headers)
	}
}
