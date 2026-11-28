package tui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"spout/internal/spout"
)

// maxImageSide bounds the size, in pixels, of an image a view keeps. Each
// cell shows two pixels, one above the other, so this is more than a whole
// screen shows, and it keeps a large screenshot cheap to draw again at
// another size.
const maxImageSide = 512

// prepare shrinks the image of a Detail outcome, off the UI goroutine.
func prepare(out spout.Outcome) spout.Outcome {
	if out.Image != nil {
		out.Image = scale(out.Image, fitSize(out.Image.Bounds(), maxImageSide, maxImageSide, false))
	}
	return out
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

// picture is an image drawn as text, remembered for the last size it was
// drawn at.
type picture struct {
	img         image.Image
	cols, rows  int
	dark, color bool
	lines       []string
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
