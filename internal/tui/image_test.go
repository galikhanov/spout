package tui

import (
	"image"
	"strings"
	"testing"
)

func TestCellsFor(t *testing.T) {
	cell := image.Pt(8, 16)
	for _, c := range []struct {
		size, want image.Point
		cols, rows int
	}{
		{image.Pt(1600, 800), image.Pt(40, 10), 40, 30},
		{image.Pt(1600, 800), image.Pt(20, 5), 40, 5},
		{image.Pt(160, 80), image.Pt(20, 5), 40, 30},
		{image.Pt(10, 10), image.Pt(1, 1), 40, 30},
		{image.Pt(1, 1000), image.Pt(1, 30), 40, 30},
		{image.Pt(0, 0), image.Point{}, 40, 30},
	} {
		p := &picture{natural: c.size}
		if got := p.cellsFor(c.cols, c.rows, cell); got != c.want {
			t.Errorf("%v in %d×%d cells = %v, want %v", c.size, c.cols, c.rows, got, c.want)
		}
	}
}

func TestKittyTransmitChunks(t *testing.T) {
	seq := kittyTransmit(20, make([]byte, 5000), image.Pt(3, 2))
	chunks := strings.Split(strings.TrimSuffix(seq, "\x1b\\"), "\x1b\\")
	if len(chunks) != 2 {
		t.Fatalf("5000 bytes go in two chunks of base64, got %d", len(chunks))
	}
	if !strings.HasPrefix(chunks[0], "\x1b_Ga=T,U=1,f=100,q=2,i=20,p=1,c=3,r=2,m=1;") || !strings.HasPrefix(chunks[1], "\x1b_Gm=0;") {
		t.Errorf("the first chunk carries the options and the last ends the image: %q, %q", chunks[0][:60], chunks[1][:10])
	}
}

func TestPlaceholders(t *testing.T) {
	lines := placeholders(16, image.Pt(2, 2))
	want := "\x1b[38;5;16m\U0010EEEE\u030d\u0305\U0010EEEE\u030d\u030d\x1b[39m"
	if len(lines) != 2 || lines[1] != want {
		t.Errorf("placeholders = %q, want the second row as %q", lines, want)
	}
	if width(lines[0]) != 2 {
		t.Errorf("each placeholder is one cell, width = %d", width(lines[0]))
	}
}
