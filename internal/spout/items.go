package spout

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Item is one line of command output: the command to run when it is picked,
// the fields to show and match, and the arguments to pass.
type Item struct {
	Command     string
	Title       string
	Subtitle    string
	Keywords    string
	Accessories string
	Args        []string
}

// SameAs reports whether it and o run the same command with the same
// arguments, which is how an Item is found again after its List re-runs.
func (it Item) SameAs(o Item) bool {
	return it.Command == o.Command && slices.Equal(it.Args, o.Args)
}

// Fields an @spout.item declaration may list.
const (
	FieldTitle       = "title"
	FieldSubtitle    = "subtitle"
	FieldKeywords    = "keywords"
	FieldAccessories = "accessories"
)

var knownFields = []string{FieldTitle, FieldSubtitle, FieldKeywords, FieldAccessories}

// ItemSpec is one @spout.item declaration: the command an Item names and the
// fields that follow it, in column order.
type ItemSpec struct {
	Command string
	Fields  []string
}

// String formats the spec the way it is written in a header.
func (s ItemSpec) String() string {
	return strings.Join(append([]string{s.Command}, s.Fields...), " ")
}

var fieldSanitizer = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

// plainField turns a decoded column into text that fits on one line.
func plainField(s string) string {
	return strings.TrimSpace(fieldSanitizer.Replace(ansi.Strip(s)))
}

// parseLine reads one output line against the producer's declarations. It
// returns the command it names when that command is not declared, and ok=false
// when the line is not an Item.
func parseLine(line string, specs []ItemSpec) (it Item, undeclared string, ok bool) {
	cols := strings.Split(line, "\t")
	if len(cols) < 2 || cols[0] == "" {
		return Item{}, "", false
	}
	command := Decode(cols[0])
	i := slices.IndexFunc(specs, func(s ItemSpec) bool { return s.Command == command })
	if i < 0 {
		return Item{}, command, false
	}
	spec := specs[i]
	if len(cols) < 1+len(spec.Fields) {
		return Item{}, "", false
	}
	it.Command = command
	for j, f := range spec.Fields {
		v := plainField(Decode(cols[1+j]))
		switch f {
		case FieldTitle:
			it.Title = v
		case FieldSubtitle:
			it.Subtitle = v
		case FieldKeywords:
			it.Keywords = v
		case FieldAccessories:
			it.Accessories = v
		}
	}
	if it.Title == "" {
		return Item{}, "", false
	}
	for _, a := range cols[1+len(spec.Fields):] {
		it.Args = append(it.Args, Decode(a))
	}
	return it, "", true
}

// parseOutput splits command output into Items. Blank lines are skipped.
// Lines naming a command missing from specs are reported in undeclared, by
// command and in order of first use; any other line that is not an Item is
// returned in invalid.
func parseOutput(out string, specs []ItemSpec) (items []Item, invalid, undeclared []string) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		it, missing, ok := parseLine(line, specs)
		switch {
		case ok:
			items = append(items, it)
		case missing != "":
			if !slices.Contains(undeclared, missing) {
				undeclared = append(undeclared, missing)
			}
		default:
			invalid = append(invalid, line)
		}
	}
	return items, invalid, undeclared
}

// Decode turns the escapes \t, \n and \\ into the characters they stand for.
// Any other backslash is kept as is.
func Decode(field string) string {
	if !strings.Contains(field, `\`) {
		return field
	}
	var b strings.Builder
	for i := 0; i < len(field); i++ {
		c := field[i]
		if c == '\\' && i+1 < len(field) {
			switch field[i+1] {
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}
