package spout

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
)

// detailImage reports whether out, a Detail's stdout, is an image Spout can
// draw, and decodes it.
func detailImage(out []byte) (img image.Image, isImage bool, err error) {
	switch http.DetectContentType(out) {
	case "image/png", "image/jpeg", "image/gif":
	default:
		return nil, false, nil
	}
	src, _, err := image.Decode(bytes.NewReader(out))
	if err != nil {
		return nil, true, err
	}
	return src, true, nil
}
