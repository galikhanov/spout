package tui

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/kitty"
)

const (
	// maxImageSide bounds the size, in pixels, of the image drawn with half
	// blocks. Each cell shows two pixels, one above the other, so this is
	// more than a whole screen shows, and it keeps a large screenshot cheap
	// to draw again at another size.
	maxImageSide = 512
	// maxPictures is how many images Spout keeps, decoded and in the
	// terminal, before it lets go of the one used longest ago.
	maxPictures = 32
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

// loadImage reads the image at src, the destination of a Markdown image: a
// data: URI, or a local file as a path or a file: URL. A relative path is
// relative to Spout's working directory, which is the commands' too.
func loadImage(src string) (image.Image, error) {
	var data []byte
	switch u, err := url.Parse(src); {
	case strings.HasPrefix(src, "data:"):
		meta, payload, ok := strings.Cut(src[len("data:"):], ",")
		if !ok {
			return nil, errors.New("a data: URI needs a comma before its data")
		}
		if strings.HasSuffix(meta, ";base64") {
			if data, err = base64.StdEncoding.DecodeString(strings.Join(strings.Fields(payload), "")); err != nil {
				return nil, err
			}
		} else {
			unescaped, err := url.PathUnescape(payload)
			if err != nil {
				return nil, err
			}
			data = []byte(unescaped)
		}
	case err == nil && u.Scheme == "file":
		if data, err = os.ReadFile(u.Path); err != nil {
			return nil, err
		}
	case err == nil && len(u.Scheme) > 1:
		return nil, fmt.Errorf("%s: only local files and data: URIs are shown", u.Scheme)
	default:
		if data, err = os.ReadFile(src); err != nil {
			return nil, err
		}
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("not a PNG, JPEG or GIF image")
	}
	return img, nil
}

// prepare turns src into a picture, off the UI goroutine. With kitty set,
// it also encodes the PNG the terminal is sent.
func prepare(src image.Image, kitty bool) *picture {
	p := &picture{img: scale(src, fitSize(src.Bounds(), maxImageSide, maxImageSide)), natural: src.Bounds().Size()}
	if kitty {
		size := fitSize(src.Bounds(), maxKittySide, maxKittySide)
		img := src
		if size != src.Bounds().Size() {
			img = scale(src, size)
		}
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestSpeed}
		if enc.Encode(&buf, img) == nil {
			p.png = buf.Bytes()
		}
	}
	return p
}

// fitSize is the size of img shrunk, keeping its proportions, to fit in
// w×h pixels. An image that fits already keeps its size.
func fitSize(img image.Rectangle, w, h int) image.Point {
	iw, ih := img.Dx(), img.Dy()
	if iw == 0 || ih == 0 || w <= 0 || h <= 0 {
		return image.Point{}
	}
	if iw <= w && ih <= h {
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

// picture is an image a document shows, or err when it cannot be read. A
// terminal with the kitty graphics protocol is sent png once and draws it in
// place of placeholder cells; anywhere else it is drawn with half blocks from
// img, remembered for the last size it was drawn at.
type picture struct {
	err error
	img image.Image
	// natural is the size of the image as read, in pixels.
	natural image.Point

	size        image.Point
	dark, color bool
	lines       []string

	png []byte
	// id is the image ID the terminal holds png under, or 0 while it holds
	// none, and placed is the size in cells of its placement.
	id     int
	placed image.Point
}

// cellsFor is the size in cells p is drawn at in cols×rows cells of cell
// pixels each: its own size, one image pixel to a screen pixel, or the
// largest box with its proportions that fits when that is too large.
func (p *picture) cellsFor(cols, rows int, cell image.Point) image.Point {
	if p.natural.X == 0 || p.natural.Y == 0 || cols <= 0 || rows <= 0 || cell.X <= 0 || cell.Y <= 0 {
		return image.Point{}
	}
	w, h := float64(p.natural.X), float64(p.natural.Y)
	s := math.Min(1, math.Min(float64(cols*cell.X)/w, float64(rows*cell.Y)/h))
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

// draw returns the image as lines of cells, size cells large. Each cell is a
// ▀ whose foreground is the upper pixel and whose background is the lower
// one, so a cell, about twice as tall as it is wide, shows two pixels.
// Transparent pixels are blended with black or white to match the terminal.
// Without colour, a line describing the image stands in for it.
func (p *picture) draw(cells image.Point, dark, color bool) []string {
	if p.lines != nil && p.size == cells && p.dark == dark && p.color == color {
		return p.lines
	}
	p.size, p.dark, p.color = cells, dark, color
	if !color {
		p.lines = []string{fmt.Sprintf("Image, %d × %d", p.natural.X, p.natural.Y)}
		return p.lines
	}
	if cells.X <= 0 || cells.Y <= 0 {
		p.lines = []string{}
		return p.lines
	}
	size := image.Pt(cells.X, cells.Y*2)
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
