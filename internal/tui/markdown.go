package tui

import (
	"bytes"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	xansi "github.com/charmbracelet/x/ansi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	astext "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// document is the text of a Detail or an Item's detail, laid out for the
// width it was last drawn at. Markdown is rendered with its images as blocks
// of their own; plain text, which errors are shown as, is only wrapped.
type document struct {
	src   string
	plain bool
	// dir is the folder relative image paths start from.
	dir string

	width           int
	dark, graphemes bool
	parts           []part
}

// part is one line of a laid-out document, or one of its images.
type part struct {
	text string
	// image is the destination of an image, which takes the place of a line
	// of text, indent cells from the left.
	image  string
	alt    string
	indent int
}

func newDocument(src string, plain bool, dir string) *document {
	return &document{src: src, plain: plain, dir: dir}
}

// layout returns d's parts at width cells, for a dark or light background
// and measuring text by grapheme clusters or not (see clean). It renders d
// again only when one of them has changed.
func (d *document) layout(width int, dark, graphemes bool) []part {
	if d.parts != nil && d.width == width && d.dark == dark && d.graphemes == graphemes {
		return d.parts
	}
	d.width, d.dark, d.graphemes = width, dark, graphemes
	src := clean(d.src, graphemes)
	if d.plain {
		d.parts = plainParts(src, width)
	} else {
		d.parts = markdownParts(src, d.dir, width, dark)
	}
	return d.parts
}

// images are the destinations of d's images at width cells, in order.
func (d *document) images(width int, dark, graphemes bool) []string {
	if d.plain {
		return nil
	}
	var out []string
	for _, p := range d.layout(width, dark, graphemes) {
		if p.image != "" {
			out = append(out, p.image)
		}
	}
	return out
}

var tabs = strings.NewReplacer("\r\n", "\n", "\r", "", "\t", "    ")

func plainParts(src string, width int) []part {
	var out []part
	for _, l := range strings.Split(xansi.Wrap(tabs.Replace(src), width, ""), "\n") {
		out = append(out, part{text: l})
	}
	return out
}

// Each image is rendered as a marker that numbers it, so the image can be
// put back where its marker ended up after word wrapping. The marker takes
// the place of the image's destination, which Glamour prints: an absolute
// URL, so Glamour prints it as it is, without spaces or hyphens, where lines
// break, and with private-use characters that keep it apart from any text.
const markerScheme = "spoutimage:"

var (
	markerOpen, markerClose = string(rune(0xE000)), string(rune(0xE001))

	markerPattern = regexp.MustCompile(markerScheme + markerOpen + "([0-9]+)" + markerClose)
	// Glamour links an image's text to its destination with an OSC 8
	// hyperlink, which for a marker is noise.
	markerLink = regexp.MustCompile("\x1b\\]8;[^;\x07\x1b]*;" + markerScheme + "[^\x07\x1b]*(?:\x07|\x1b\\\\)")
)

func marker(i int) string { return markerScheme + markerOpen + strconv.Itoa(i) + markerClose }

type docImage struct{ dest, alt string }

// markImages swaps each image for a marker and collects it, with a relative
// path made absolute from dir, except in table cells, which are one line
// high and keep the image's alt text instead.
type markImages struct {
	dir   string
	found *[]docImage
}

func (t markImages) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	src := reader.Source()
	var imgs []*ast.Image
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if img, ok := n.(*ast.Image); ok && entering {
			imgs = append(imgs, img)
		}
		return ast.WalkContinue, nil
	})
	for _, img := range imgs {
		parent := img.Parent()
		if inTable(img) {
			for c := img.FirstChild(); c != nil; {
				next := c.NextSibling()
				parent.InsertBefore(parent, img, c)
				c = next
			}
			parent.RemoveChild(parent, img)
			continue
		}
		*t.found = append(*t.found, docImage{dest: resolveImage(t.dir, string(img.Destination)), alt: string(img.Text(src))}) //nolint:staticcheck
		img.Destination = []byte(marker(len(*t.found) - 1))
		img.Title = nil
		img.RemoveChildren(img)
	}
}

// resolveImage makes dest, an image's destination, a path from dir when it
// is a relative path rather than a URL.
func resolveImage(dir, dest string) string {
	if dir == "" || filepath.IsAbs(dest) || strings.HasPrefix(dest, "data:") {
		return dest
	}
	if u, err := url.Parse(dest); err == nil && len(u.Scheme) > 1 {
		return dest
	}
	return filepath.Join(dir, dest)
}

func inTable(n ast.Node) bool {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if p.Kind() == astext.KindTableCell {
			return true
		}
	}
	return false
}

func uintPtr(u uint) *uint { return &u }

// markdownStyle is Glamour's style for the background, with text in the
// terminal's own colour like the rest of Spout, without the margins around
// the document, which the views draw themselves, and with an image rendered
// as its bare destination, which is its marker.
func markdownStyle(dark bool) ansi.StyleConfig {
	s := styles.LightStyleConfig
	if dark {
		s = styles.DarkStyleConfig
	}
	s.Document.Color = nil
	s.Document.Margin = uintPtr(0)
	s.Document.BlockPrefix, s.Document.BlockSuffix = "", ""
	s.Image, s.ImageText = ansi.StylePrimitive{}, ansi.StylePrimitive{}
	return s
}

// markdownParts renders src as Markdown width cells wide, reading relative
// image paths from dir. Every line break in a paragraph is kept, as in a
// GitHub comment, so text that was not written as Markdown keeps its lines.
func markdownParts(src, dir string, width int, dark bool) []part {
	var imgs []docImage
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.DefinitionList),
		goldmark.WithParserOptions(parser.WithASTTransformers(util.Prioritized(markImages{dir, &imgs}, 0))),
	)
	// The renderer is set after the extensions, which register HTML renderers
	// of their own.
	md.SetRenderer(renderer.NewRenderer(renderer.WithNodeRenderers(util.Prioritized(
		ansi.NewRenderer(ansi.Options{WordWrap: width, PreserveNewLines: true, Styles: markdownStyle(dark)}), 1000))))
	var buf bytes.Buffer
	if err := md.Convert([]byte(tabs.Replace(src)), &buf); err != nil {
		return plainParts(src, width)
	}
	out := markerLink.ReplaceAllString(buf.String(), "")
	var parts []part
	for _, line := range strings.Split(out, "\n") {
		parts = append(parts, splitImages(trimRight(line), imgs)...)
	}
	return trimBlank(parts)
}

// splitImages turns a rendered line into its text and the images whose
// markers it holds. Text around an image goes on lines of its own, indented
// like the line; an image alone on its line keeps the line's indent.
func splitImages(line string, imgs []docImage) []part {
	plain := xansi.Strip(line)
	found := markerPattern.FindAllStringSubmatchIndex(plain, -1)
	if found == nil {
		return []part{{text: line}}
	}
	// Glamour puts a space before an image's destination, which is not part
	// of the line's indent.
	lead := strings.TrimSuffix(plain[:found[0][0]], " ")
	indent := xansi.StringWidth(lead) - xansi.StringWidth(strings.TrimLeft(lead, " "))
	pad := strings.Repeat(" ", indent)
	var out []part
	// text adds the line's cells from col to end, without the spaces they
	// start with unless they start the line.
	text := func(col, end int) {
		piece := plain[byteAt(plain, col):byteAt(plain, end)]
		if strings.TrimSpace(piece) == "" {
			return
		}
		if col > 0 {
			col += len(piece) - len(strings.TrimLeft(piece, " "))
			out = append(out, part{text: pad + xansi.Cut(line, col, end)})
			return
		}
		out = append(out, part{text: xansi.Cut(line, col, end)})
	}
	col := 0
	for _, f := range found {
		text(col, xansi.StringWidth(plain[:f[0]]))
		if i, _ := strconv.Atoi(plain[f[2]:f[3]]); i < len(imgs) {
			out = append(out, part{image: imgs[i].dest, alt: imgs[i].alt, indent: indent})
		}
		col = xansi.StringWidth(plain[:f[1]])
	}
	text(col, xansi.StringWidth(plain))
	return out
}

// byteAt is the byte offset of cell col of plain text s.
func byteAt(s string, col int) int {
	w := 0
	for i, r := range s {
		if w >= col {
			return i
		}
		w += xansi.StringWidth(string(r))
	}
	return len(s)
}

// trimRight drops the spaces Glamour pads a line with to its full width.
func trimRight(line string) string {
	plain := xansi.Strip(line)
	trimmed := strings.TrimRight(plain, " ")
	if len(trimmed) == len(plain) {
		return line
	}
	line = xansi.Cut(line, 0, xansi.StringWidth(trimmed))
	if strings.Contains(line, "\x1b") {
		line += xansi.ResetStyle
	}
	return line
}

// trimBlank drops the blank lines at the start and end of parts.
func trimBlank(parts []part) []part {
	blank := func(p part) bool { return p.image == "" && strings.TrimSpace(xansi.Strip(p.text)) == "" }
	for len(parts) > 0 && blank(parts[0]) {
		parts = parts[1:]
	}
	for len(parts) > 0 && blank(parts[len(parts)-1]) {
		parts = parts[:len(parts)-1]
	}
	return parts
}
