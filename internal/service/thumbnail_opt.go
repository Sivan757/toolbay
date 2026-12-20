package service

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"math"

	xdraw "golang.org/x/image/draw"
)

const (
	thumbnailOptimizeThresholdBytes = 120 * 1024
	thumbnailOptimizeMaxWidth       = 960
	thumbnailOptimizeJPEGQuality    = 82
)

// optimizeThumbnailImage performs pure-Go size optimization for large PNG/JPEG thumbnails (> 120 KB).
// WebP images and images at or below the threshold are returned untouched.
// Transparent PNGs are composited onto a warm porcelain (#FAF8F5) background before JPEG encoding.
// If the re-encoded JPEG is not strictly smaller than the original, the original bytes and MIME are kept.
func optimizeThumbnailImage(data []byte, mimeType string) ([]byte, string) {
	if mimeType == "image/webp" || len(data) <= thumbnailOptimizeThresholdBytes {
		return data, mimeType
	}
	if mimeType != "image/png" && mimeType != "image/jpeg" {
		return data, mimeType
	}

	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return data, mimeType
	}
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return data, mimeType
	}

	dstW, dstH := w, h
	if w > thumbnailOptimizeMaxWidth {
		dstW = thumbnailOptimizeMaxWidth
		dstH = int(math.Round(float64(h) * float64(dstW) / float64(w)))
		if dstH < 1 {
			dstH = 1
		}
	}

	var target image.Image
	if dstW != w || dstH != h {
		scaled := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
		// Pre-fill warm porcelain background so alpha-channel PNGs never turn black in JPEG.
		bg := image.NewUniform(color.RGBA{R: 0xFA, G: 0xF8, B: 0xF5, A: 0xFF})
		draw.Draw(scaled, scaled.Bounds(), bg, image.Point{}, draw.Src)
		xdraw.CatmullRom.Scale(scaled, scaled.Bounds(), src, bounds, xdraw.Over, nil)
		target = scaled
	} else if mimeType == "image/png" {
		flat := image.NewRGBA(image.Rect(0, 0, w, h))
		bg := image.NewUniform(color.RGBA{R: 0xFA, G: 0xF8, B: 0xF5, A: 0xFF})
		draw.Draw(flat, flat.Bounds(), bg, image.Point{}, draw.Src)
		draw.Draw(flat, flat.Bounds(), src, bounds.Min, draw.Over)
		target = flat
	} else {
		target = src
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, target, &jpeg.Options{Quality: thumbnailOptimizeJPEGQuality}); err != nil {
		return data, mimeType
	}
	if buf.Len() > 0 && buf.Len() < len(data) {
		return buf.Bytes(), "image/jpeg"
	}
	return data, mimeType
}
