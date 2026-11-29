package spout

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Item is one line of command output: its kind, the fields to show and
// match, its hidden arguments, and the actions it offers, filled in.
type Item struct {
	Kind        string
	Title       string
	Subtitle    string
	Keywords    string
	Accessories string
	// Detail is Markdown that describes the Item in the pane next to its
	// List. Unlike the other fields it keeps its line breaks.
	Detail  string
	Args    []string
	Actions []Action
}

// Action is one thing an Item can do: run Command with Args. Confirm asks
// first, with an Alert titled Title.
type Action struct {
	Title   string
	Command string
	Args    []string
	Confirm bool
}

// SameAs reports whether it and o are of the same kind with the same
// arguments, which is how an Item is found again after its List re-runs.
func (it Item) SameAs(o Item) bool {
	return it.Kind == o.Kind && slices.Equal(it.Args, o.Args)
}

func (it Item) field(name string) string {
	switch name {
	case FieldTitle:
		return it.Title
	case FieldSubtitle:
		return it.Subtitle
	case FieldKeywords:
		return it.Keywords
	case FieldAccessories:
		return it.Accessories
	case FieldDetail:
		return it.Detail
	}
	return ""
}

// Fields an @spout.item declaration may list.
const (
	FieldTitle       = "title"
	FieldSubtitle    = "subtitle"
	FieldKeywords    = "keywords"
	FieldAccessories = "accessories"
	FieldDetail      = "detail"
)

var knownFields = []string{FieldTitle, FieldSubtitle, FieldKeywords, FieldAccessories, FieldDetail}

// maxDetailBytes bounds an Item's detail. The pane does not scroll, so a
// longer text belongs in a Detail an action opens; the limit keeps a List of
// thousands of Items cheap to hold.
const maxDetailBytes = 8 << 10

// ItemSpec is one kind of Item a producer prints: its @spout.item declaration
// and the @spout.action declarations of that kind.
type ItemSpec struct {
	Kind    string
	Fields  []string
	Actions []ActionSpec
}

// String formats the declaration the way it is written in a header.
func (s ItemSpec) String() string {
	return strings.Join(append([]string{s.Kind}, s.Fields...), " ")
}

// minArgs is how many arguments an Item of this kind needs for its actions.
func (s ItemSpec) minArgs() int {
	n := 0
	for _, a := range s.Actions {
		n = max(n, a.maxArg())
	}
	return n
}

func (s ItemSpec) declares(field string) bool { return slices.Contains(s.Fields, field) }

// ActionSpec is one @spout.action declaration, with its title and arguments
// still templates.
type ActionSpec struct {
	Title   template
	Command string
	Args    []template
	Confirm bool
}

func (a ActionSpec) maxArg() int {
	n := a.Title.maxArg()
	for _, t := range a.Args {
		n = max(n, t.maxArg())
	}
	return n
}

// fill turns the declaration into the action of Item it.
func (a ActionSpec) fill(it Item) Action {
	act := Action{Title: plainField(a.Title.render(it)), Command: a.Command, Confirm: a.Confirm}
	for _, t := range a.Args {
		if t.allArgs {
			act.Args = append(act.Args, it.Args...)
			continue
		}
		act.Args = append(act.Args, t.render(it))
	}
	return act
}

var fieldSanitizer = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

// plainField turns a decoded column into text that fits on one line.
func plainField(s string) string {
	return strings.TrimSpace(fieldSanitizer.Replace(ansi.Strip(s)))
}

// detailField turns a decoded detail column into Markdown: without ANSI
// escape sequences or carriage returns, and cut to maxDetailBytes with an
// ellipsis.
func detailField(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(ansi.Strip(s), "\r", ""))
	if len(s) <= maxDetailBytes {
		return s
	}
	cut := maxDetailBytes - len("…")
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// parseLine reads one output line against the producer's kinds. It returns
// the kind it names when that kind is not declared, and ok=false when the
// line is not an Item.
func parseLine(line string, specs []ItemSpec) (it Item, undeclared string, ok bool) {
	cols := strings.Split(line, "\t")
	if len(cols) < 2 || cols[0] == "" {
		return Item{}, "", false
	}
	kind := decode(cols[0])
	i := slices.IndexFunc(specs, func(s ItemSpec) bool { return s.Kind == kind })
	if i < 0 {
		return Item{}, kind, false
	}
	spec := specs[i]
	if len(cols) < 1+len(spec.Fields) {
		return Item{}, "", false
	}
	it.Kind = kind
	for j, f := range spec.Fields {
		if f == FieldDetail {
			it.Detail = detailField(decode(cols[1+j]))
			continue
		}
		v := plainField(decode(cols[1+j]))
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
		it.Args = append(it.Args, decode(a))
	}
	if len(it.Args) < spec.minArgs() {
		return Item{}, "", false
	}
	for _, a := range spec.Actions {
		it.Actions = append(it.Actions, a.fill(it))
	}
	return it, "", true
}

// parseOutput splits command output into Items. Blank lines are skipped.
// Lines of a kind missing from specs are reported in undeclared, by kind and
// in order of first use; any other line that is not an Item is returned in
// invalid.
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

// decode turns the escapes \t, \n and \\ into the characters they stand for.
// Any other backslash is kept as is.
func decode(field string) string {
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
