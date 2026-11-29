package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// describe writes parts as plain lines, with each image as [image dest].
func describe(parts []part) string {
	var lines []string
	for _, p := range parts {
		if p.image != "" {
			lines = append(lines, strings.Repeat(" ", p.indent)+"[image "+p.image+"]")
			continue
		}
		lines = append(lines, strings.TrimRight(ansi.Strip(p.text), " "))
	}
	return strings.Join(lines, "\n")
}

func TestMarkdownImagesAreBlocks(t *testing.T) {
	src := "first line\nsecond line\n\n![](</a b.png>)\n\nLogo: ![logo](l.png) by Acme\n\n| a | b |\n|---|---|\n| ![cell](c.png) | 2 |"
	got := describe(markdownParts(src, 40, true))
	for _, want := range []string{
		"first line\nsecond line\n",
		"\n[image /a b.png]\n",
		"\nLogo:\n[image l.png]\nby Acme\n",
		" cell ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("rendered Markdown lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "c.png") || strings.Contains(got, markerScheme) {
		t.Errorf("an image in a table cell shows its alt text, and no marker is left:\n%s", got)
	}
}

func TestPlainDocument(t *testing.T) {
	d := newDocument("# not a heading\n**not bold**", true)
	if got := describe(d.layout(40, true, false)); got != "# not a heading\n**not bold**" {
		t.Errorf("plain text is shown as it is: %q", got)
	}
	if d.images(40, true, false) != nil {
		t.Error("plain text has no images")
	}
}
