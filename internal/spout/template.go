package spout

import (
	"errors"
	"fmt"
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

// templatePart is a piece of a template: literal text, or the column it
// names.
type templatePart struct {
	text   string
	column string
}

// template is an action's title or one of its arguments, filled in from the
// columns of an Item.
type template struct{ parts []templatePart }

// parseTemplate reads {column}, {{ and }} in s.
func parseTemplate(s string) (template, error) {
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
			if !nameSegment.MatchString(name) {
				return template{}, fmt.Errorf("{%s} in %q is not a column name (use a-z, 0-9 and -)", name, s)
			}
			flush()
			t.parts = append(t.parts, templatePart{column: name})
			i += end
		default:
			lit.WriteByte(c)
		}
	}
	flush()
	return t, nil
}

// columns are the names of the columns t uses.
func (t template) columns() []string {
	var out []string
	for _, p := range t.parts {
		if p.column != "" {
			out = append(out, p.column)
		}
	}
	return out
}

// render fills t in, taking each column's text from value.
func (t template) render(value func(column string) string) string {
	var b strings.Builder
	for _, p := range t.parts {
		if p.column != "" {
			b.WriteString(value(p.column))
		} else {
			b.WriteString(p.text)
		}
	}
	return b.String()
}
