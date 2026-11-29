package tui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"

	"spout/internal/spout"
)

const (
	// maxImageSide bounds the size, in pixels, of the image drawn with half
	// blocks. Each cell shows two pixels, one above the other, so this is
	// more than a whole screen shows, and it keeps a large screenshot cheap
	// to draw again at another size.
	maxImageSide = 512
	// maxKittySide bounds the size of the PNG sent to a terminal that draws
	// images itself: sharp on a high-density screen at the widest Detail,
	// yet small enough to send through the pty in a moment.
	maxKittySide = 1280
	// Image IDs go in a placeholder's foreground colour as a 256-colour
	// index. Indexes below 16 are left out because Bubble Tea writes them as
	// the basic SGR colours, which do not name an image.
	firstKittyID = 16
	lastKittyID  = 255
	// kittyQueryID is the image ID of the startup query that asks whether
	// the terminal has the kitty graphics protocol.
	kittyQueryID = 1
)

// kittyQuery asks whether the terminal draws kitty images: one that does
// answers OK for a 1×1 image, and one that does not ignores it. It is sent
// with a cell size query, which the placeholders' layout needs.
var kittyQuery = ansi.KittyGraphics([]byte("AAAA"), "i="+strconv.Itoa(kittyQueryID), "s=1", "v=1", "a=q", "t=d", "f=24") + cellSizeQuery

// cellSizeQuery asks for the size of a cell in pixels.
const cellSizeQuery = "\x1b[16t"

// prepare reads the image of a Detail outcome into a picture, off the UI
// goroutine. With kitty set, it also encodes the PNG the terminal is sent.
func prepare(out spout.Outcome, kitty bool) (spout.Outcome, *picture) {
	if out.Image == nil {
		return out, nil
	}
	src := out.Image
	p := &picture{img: scale(src, fitSize(src.Bounds(), maxImageSide, maxImageSide, false))}
	out.Image = nil
	if kitty {
		size := fitSize(src.Bounds(), maxKittySide, maxKittySide, false)
		img := src
		if size != src.Bounds().Size() {
			img = scale(src, size)
		}
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if enc.Encode(&buf, img) == nil {
			p.png, p.size = buf.Bytes(), size
		}
	}
	return out, p
}

// fitSize is the largest size with img's proportions that fits in w×h
// pixels. Unless grow is set, an image that fits already keeps its size.
func fitSize(img image.Rectangle, w, h int, grow bool) image.Point {
	iw, ih := img.Dx(), img.Dy()
	if iw == 0 || ih == 0 || w <= 0 || h <= 0 {
		return image.Point{}
	}
	if !grow && iw <= w && ih <= h {
		return image.Pt(iw, ih)
	}
	if iw*h > ih*w {
		return image.Pt(w, max(1, ih*w/iw))
	}
	return image.Pt(max(1, iw*h/ih), h)
}

// scale resizes img to size. Each new pixel is the average of the pixels it
// covers, so shrinking a screenshot keeps thin lines and text as a blur
// rather than dropping them.
func scale(img image.Image, size image.Point) *image.NRGBA {
	b := img.Bounds()
	w, h := size.X, size.Y
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	// at returns a pixel with its colour premultiplied by its alpha, 8 bits a
	// channel, so averages weigh transparent pixels less. Reading the common
	// decoded types straight from their bytes is several times faster than
	// going through At.
	var at func(x, y int) (r, g, b, a uint32)
	switch src := img.(type) {
	case *image.RGBA:
		at = func(x, y int) (uint32, uint32, uint32, uint32) {
			p := src.Pix[src.PixOffset(x, y):]
			return uint32(p[0]), uint32(p[1]), uint32(p[2]), uint32(p[3])
		}
	case *image.NRGBA:
		at = func(x, y int) (uint32, uint32, uint32, uint32) {
			p := src.Pix[src.PixOffset(x, y):]
			a := uint32(p[3])
			return uint32(p[0]) * a / 255, uint32(p[1]) * a / 255, uint32(p[2]) * a / 255, a
		}
	default:
		at = func(x, y int) (uint32, uint32, uint32, uint32) {
			r, g, b, a := img.At(x, y).RGBA()
			return r >> 8, g >> 8, b >> 8, a >> 8
		}
	}
	for y := 0; y < h; y++ {
		y0 := b.Min.Y + y*b.Dy()/h
		y1 := max(b.Min.Y+(y+1)*b.Dy()/h, y0+1)
		for x := 0; x < w; x++ {
			x0 := b.Min.X + x*b.Dx()/w
			x1 := max(b.Min.X+(x+1)*b.Dx()/w, x0+1)
			var r, g, bl, a, n uint32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					pr, pg, pb, pa := at(sx, sy)
					r, g, bl, a, n = r+pr, g+pg, bl+pb, a+pa, n+1
				}
			}
			c := color.NRGBA{A: uint8(a / n)}
			if a > 0 {
				c.R, c.G, c.B = uint8(r*255/a), uint8(g*255/a), uint8(bl*255/a)
			}
			dst.SetNRGBA(x, y, c)
		}
	}
	return dst
}

// picture is an image a view shows. A terminal with the kitty graphics
// protocol is sent png once and draws it in place of placeholder cells;
// anywhere else it is drawn with half blocks from img, remembered for the
// last size it was drawn at.
type picture struct {
	img         image.Image
	cols, rows  int
	dark, color bool
	lines       []string

	png  []byte
	size image.Point
	// id is the image ID the terminal holds png under, or 0 while it holds
	// none, and placed is the size in cells of its placement.
	id     int
	placed image.Point
}

// cellsFor is the size in cells of the largest box with p's proportions
// that fits in cols×rows cells of cell pixels each.
func (p *picture) cellsFor(cols, rows int, cell image.Point) image.Point {
	if p.size.X == 0 || p.size.Y == 0 || cols <= 0 || rows <= 0 {
		return image.Point{}
	}
	w, h := float64(p.size.X), float64(p.size.Y)
	s := math.Min(float64(cols*cell.X)/w, float64(rows*cell.Y)/h)
	c := int(math.Round(w * s / float64(cell.X)))
	r := int(math.Round(h * s / float64(cell.Y)))
	return image.Pt(min(max(c, 1), cols), min(max(r, 1), rows))
}

// placeholders are the lines of cells a terminal draws image id in. Each
// cell is the kitty placeholder character with two diacritics that number
// its row and column, coloured with the image ID.
func placeholders(id int, size image.Point) []string {
	lines := make([]string, size.Y)
	for r := range lines {
		var b strings.Builder
		b.WriteString("\x1b[38;5;" + strconv.Itoa(id) + "m")
		for c := 0; c < size.X; c++ {
			b.WriteRune(kitty.Placeholder)
			b.WriteRune(kitty.Diacritic(r))
			b.WriteRune(kitty.Diacritic(c))
		}
		b.WriteString("\x1b[39m")
		lines[r] = b.String()
	}
	return lines
}

// kittyTransmit sends png to the terminal as image id with a virtual
// placement of size cells, which placeholder cells show. The data goes in
// chunks, as the protocol requires.
func kittyTransmit(id int, data []byte, size image.Point) string {
	const chunk = 4096
	enc := base64.StdEncoding.EncodeToString(data)
	var b strings.Builder
	for i := 0; i < len(enc) || i == 0; i += chunk {
		end := min(i+chunk, len(enc))
		more := "m=0"
		if end < len(enc) {
			more = "m=1"
		}
		opts := []string{more}
		if i == 0 {
			opts = []string{"a=T", "U=1", "f=100", "q=2", "i=" + strconv.Itoa(id), "p=1",
				"c=" + strconv.Itoa(size.X), "r=" + strconv.Itoa(size.Y), more}
		}
		b.WriteString(ansi.KittyGraphics([]byte(enc[i:end]), opts...))
	}
	return b.String()
}

// kittyPlace moves image id's virtual placement to a new size in cells.
func kittyPlace(id int, size image.Point) string {
	return ansi.KittyGraphics(nil, "a=p", "U=1", "q=2", "i="+strconv.Itoa(id), "p=1",
		"c="+strconv.Itoa(size.X), "r="+strconv.Itoa(size.Y))
}

// kittyDelete frees image id and its placements in the terminal.
func kittyDelete(id int) string {
	return ansi.KittyGraphics(nil, "a=d", "d=I", "q=2", "i="+strconv.Itoa(id))
}

// draw returns the image as lines of at most cols cells, at most rows lines,
// as large as fits. Each cell is a ▀ whose foreground is the upper pixel and
// whose background is the lower one, so a cell, about twice as tall as it is
// wide, shows two square pixels. Transparent pixels are blended with black
// or white to match the terminal. Without colour, a line describing the
// image stands in for it.
func (p *picture) draw(cols, rows int, dark, color bool) []string {
	if p.lines != nil && p.cols == cols && p.rows == rows && p.dark == dark && p.color == color {
		return p.lines
	}
	p.cols, p.rows, p.dark, p.color = cols, rows, dark, color
	b := p.img.Bounds()
	if !color {
		p.lines = []string{fmt.Sprintf("Image, %d × %d", b.Dx(), b.Dy())}
		return p.lines
	}
	size := fitSize(b, cols, rows*2, true)
	if size.X == 0 {
		p.lines = []string{}
		return p.lines
	}
	img := scale(p.img, size)
	var bg uint32
	if !dark {
		bg = 0xff
	}
	pixel := func(x, y int) [3]uint32 {
		if y >= size.Y {
			return [3]uint32{bg, bg, bg}
		}
		c := img.NRGBAAt(x, y)
		a := uint32(c.A)
		mix := func(v uint8) uint32 { return (uint32(v)*a + bg*(255-a)) / 255 }
		return [3]uint32{mix(c.R), mix(c.G), mix(c.B)}
	}
	p.lines = make([]string, 0, (size.Y+1)/2)
	for y := 0; y < size.Y; y += 2 {
		var line strings.Builder
		var last [2][3]uint32
		for x := 0; x < size.X; x++ {
			cell := [2][3]uint32{pixel(x, y), pixel(x, y+1)}
			if x == 0 || cell != last {
				up, down := cell[0], cell[1]
				fmt.Fprintf(&line, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm", up[0], up[1], up[2], down[0], down[1], down[2])
				last = cell
			}
			line.WriteString("▀")
		}
		line.WriteString("\x1b[m")
		p.lines = append(p.lines, line.String())
	}
	return p.lines
}
