package spout

import "strings"

// Item is one line of command output: the command to run when it is picked,
// the text to show, and the arguments to pass.
type Item struct {
	Command string
	Display string
	Args    []string
}

var labelSanitizer = strings.NewReplacer("\t", " ", "\n", " ", "\r", " ")

// Label is the single-line text shown in the picker.
func (it Item) Label() string {
	label := it.Display
	if label == "" && len(it.Args) > 0 {
		label = it.Args[0]
	}
	if label == "" {
		label = it.Command
	}
	return labelSanitizer.Replace(label)
}

// ParseLine parses `command<TAB>display<TAB>arg1…`. It reports false when the
// line has no command or no display field.
func ParseLine(line string) (Item, bool) {
	fields := strings.Split(line, "\t")
	if len(fields) < 2 || fields[0] == "" {
		return Item{}, false
	}
	it := Item{Command: Decode(fields[0]), Display: Decode(fields[1])}
	for _, f := range fields[2:] {
		it.Args = append(it.Args, Decode(f))
	}
	return it, true
}

// ParseOutput splits command output into items. Blank lines are skipped; every
// other line that is not an item is returned in invalid.
func ParseOutput(out string) (items []Item, invalid []string) {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if it, ok := ParseLine(line); ok {
			items = append(items, it)
		} else {
			invalid = append(invalid, line)
		}
	}
	return items, invalid
}

var encoder = strings.NewReplacer(`\`, `\\`, "\t", `\t`, "\n", `\n`)

// Encode is the inverse of Decode, so the result is safe to use as one field.
func Encode(field string) string { return encoder.Replace(field) }

// Line formats the item as `command<TAB>display<TAB>arg1…`, the form ParseLine reads.
func (it Item) Line() string {
	fields := []string{Encode(it.Command), Encode(it.Display)}
	for _, a := range it.Args {
		fields = append(fields, Encode(a))
	}
	return strings.Join(fields, "\t")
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
