package spout

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// splitWords splits a header value into words the way a shell would, without
// expanding anything: spaces separate words, "…" and '…' quote, and a
// backslash outside single quotes escapes the next character.
func splitWords(s string) ([]string, error) {
	var words []string
	var cur strings.Builder
	inWord := false
	var quote rune
	escaped := false
	for _, r := range s {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\\':
			escaped, inWord = true, true
		case quote == '"':
			if r == '"' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ' || r == '\t':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, errors.New("unclosed quote")
	}
	if escaped {
		return nil, errors.New("trailing backslash")
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words, nil
}

// templatePart is a piece of a template: literal text, an argument by its
// 1-based position, or a field by name.
type templatePart struct {
	text  string
	arg   int
	field string
}

// template is an action's title or one of its arguments, filled in from an
// Item. A template that is exactly {@} stands for all of the Item's arguments.
type template struct {
	parts   []templatePart
	allArgs bool
}

// parseTemplate reads {N}, {@}, {field}, {{ and }} in s.
func parseTemplate(s string) (template, error) {
	if s == "{@}" {
		return template{allArgs: true}, nil
	}
	var t template
	var lit strings.Builder
	flush := func() {
		if lit.Len() > 0 {
			t.parts = append(t.parts, templatePart{text: lit.String()})
			lit.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '{' && strings.HasPrefix(s[i:], "{{"):
			lit.WriteByte('{')
			i++
		case c == '}' && strings.HasPrefix(s[i:], "}}"):
			lit.WriteByte('}')
			i++
		case c == '}':
			return template{}, fmt.Errorf("unmatched } in %q (write }} for a literal one)", s)
		case c == '{':
			end := strings.IndexByte(s[i:], '}')
			if end < 0 {
				return template{}, fmt.Errorf("unclosed { in %q (write {{ for a literal one)", s)
			}
			name := s[i+1 : i+end]
			flush()
			switch {
			case name == "@":
				return template{}, fmt.Errorf("{@} must be a whole argument, in %q", s)
			case slices.Contains(knownFields, name):
				t.parts = append(t.parts, templatePart{field: name})
			default:
				n, err := strconv.Atoi(name)
				if err != nil || n < 1 || strconv.Itoa(n) != name {
					return template{}, fmt.Errorf("unknown placeholder {%s} in %q", name, s)
				}
				t.parts = append(t.parts, templatePart{arg: n})
			}
			i += end
		default:
			lit.WriteByte(c)
		}
	}
	flush()
	return t, nil
}

// maxArg is the highest argument position t uses, or 0.
func (t template) maxArg() int {
	n := 0
	for _, p := range t.parts {
		n = max(n, p.arg)
	}
	return n
}

// fields are the field names t uses.
func (t template) fields() []string {
	var out []string
	for _, p := range t.parts {
		if p.field != "" {
			out = append(out, p.field)
		}
	}
	return out
}

// render fills t in from it. The Item must have every argument t uses.
func (t template) render(it Item) string {
	var b strings.Builder
	for _, p := range t.parts {
		switch {
		case p.arg > 0:
			b.WriteString(it.Args[p.arg-1])
		case p.field != "":
			b.WriteString(it.field(p.field))
		default:
			b.WriteString(p.text)
		}
	}
	return b.String()
}
