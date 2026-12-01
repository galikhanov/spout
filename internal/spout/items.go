package spout

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Item is one line of command output: its kind, the fields to show and
// match, the values of its argument columns, and the actions it offers,
// filled in.
type Item struct {
	Kind        string
	Title       string
	Subtitle    string
	Keywords    string
	Accessories string
	// Detail is Markdown that describes the Item in the pane next to its
	// List. Unlike the other fields it keeps its line breaks.
	Detail string
	// Args are the values of the Item's argument columns, in column order.
	Args    []string
	Actions []Action
}

// Action is one thing an Item can do: run Command with Args. When Confirm is
// set, an Alert asks it first.
type Action struct {
	Title   string
	Command string
	Args    []string
	Confirm string
}

// SameAs reports whether it and o are of the same kind with the same
// arguments, which is how an Item is found again after its List re-runs.
func (it Item) SameAs(o Item) bool {
	return it.Kind == o.Kind && slices.Equal(it.Args, o.Args)
}

// Fields are the columns Spout shows and matches. Any other column an
// @spout.item declaration names is an argument column, which only actions use.
const (
	FieldTitle       = "title"
	FieldSubtitle    = "subtitle"
	FieldKeywords    = "keywords"
	FieldAccessories = "accessories"
	FieldDetail      = "detail"
)

var knownFields = []string{FieldTitle, FieldSubtitle, FieldKeywords, FieldAccessories, FieldDetail}

func isField(name string) bool { return slices.Contains(knownFields, name) }

// maxDetailBytes bounds an Item's detail. The pane does not scroll, so a
// longer text belongs in a Detail an action opens; the limit keeps a List of
// thousands of Items cheap to hold.
const maxDetailBytes = 8 << 10

// ItemSpec is one kind of Item a producer prints: its @spout.item declaration
// and the @spout.action declarations of that kind.
type ItemSpec struct {
	Kind string
	// Columns name the columns that follow the kind on each line, in order.
	Columns []string
	Actions []ActionSpec
}

// String formats the declaration the way it is written in a header.
func (s ItemSpec) String() string {
	return strings.Join(append([]string{s.Kind}, s.Columns...), " ")
}

func (s ItemSpec) declares(column string) bool { return slices.Contains(s.Columns, column) }

// ActionSpec is one @spout.action declaration, with its title and arguments
// still templates.
type ActionSpec struct {
	Title   template
	Command string
	Args    []template
	// Confirm is the question of the action's Alert, or nil when it runs
	// straight away.
	Confirm *template
}

// columns are the names of the columns the action's templates use.
func (a ActionSpec) columns() []string {
	out := a.Title.columns()
	if a.Confirm != nil {
		out = append(out, a.Confirm.columns()...)
	}
	for _, t := range a.Args {
		out = append(out, t.columns()...)
	}
	return out
}

// fill turns the declaration into the action of an Item of kind spec whose
// columns hold values.
func (a ActionSpec) fill(spec ItemSpec, values []string) Action {
	value := func(column string) string { return values[slices.Index(spec.Columns, column)] }
	act := Action{Title: plainField(a.Title.render(value)), Command: a.Command}
	if a.Confirm != nil {
		// An action marked --confirm always asks, even when its question's
		// columns are empty.
		if act.Confirm = plainField(a.Confirm.render(value)); act.Confirm == "" {
			act.Confirm = act.Title + "?"
		}
	}
	for _, t := range a.Args {
		act.Args = append(act.Args, t.render(value))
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

// parseLine reads one output line against the producer's kinds. The error
// says why a line is not an Item.
func parseLine(line string, specs []ItemSpec) (Item, error) {
	cols := strings.Split(line, "\t")
	if len(cols) < 2 {
		return Item{}, errors.New("it has no tab")
	}
	kind := cols[0]
	i := slices.IndexFunc(specs, func(s ItemSpec) bool { return s.Kind == kind })
	if i < 0 {
		return Item{}, fmt.Errorf("kind %q is not declared with @spout.item", kind)
	}
	spec := specs[i]
	if n := len(cols) - 1; n != len(spec.Columns) {
		return Item{}, fmt.Errorf("it has %d columns after the kind, but @spout.item %s declares %d", n, spec, len(spec.Columns))
	}
	it := Item{Kind: kind}
	values := make([]string, len(spec.Columns))
	for j, name := range spec.Columns {
		v := decode(cols[1+j])
		switch name {
		case FieldTitle:
			v = plainField(v)
			it.Title = v
		case FieldSubtitle:
			v = plainField(v)
			it.Subtitle = v
		case FieldKeywords:
			v = plainField(v)
			it.Keywords = v
		case FieldAccessories:
			v = plainField(v)
			it.Accessories = v
		case FieldDetail:
			v = detailField(v)
			it.Detail = v
		default:
			it.Args = append(it.Args, v)
		}
		values[j] = v
	}
	if it.Title == "" {
		return Item{}, errors.New("its title is empty")
	}
	for _, a := range spec.Actions {
		it.Actions = append(it.Actions, a.fill(spec, values))
	}
	return it, nil
}

// badLine is an output line that is not an Item, and why.
type badLine struct {
	number int
	text   string
	err    error
}

// parseOutput splits command output into Items, skipping blank lines, and
// returns the lines that are not Items.
func parseOutput(out string, specs []ItemSpec) (items []Item, bad []badLine) {
	for i, line := range strings.Split(out, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		it, err := parseLine(line, specs)
		if err != nil {
			bad = append(bad, badLine{i + 1, line, err})
			continue
		}
		items = append(items, it)
	}
	return items, bad
}

var encoder = strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`, "\r", "")

// encode escapes a column's value as a command prints it, so decode gives
// the value back.
func encode(value string) string { return encoder.Replace(value) }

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
