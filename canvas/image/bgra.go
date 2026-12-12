// Package image provides some optimised image code that is useful in improving performance for some apps.
package image

import (
	"image"
	"image/color"
)

// BGRA is an in-memory image whose pixels are held in blue, green, red, alpha
// order with the colors alpha-premultiplied. That is the layout of most screen
// captures and video frames, so they can be shown in an [Image] as they are.
//
// Since: 2.9
type BGRA struct {
	// Pix holds the image's pixels, in B, G, R, A order. The pixel at (x, y)
	// starts at Pix[(y-Rect.Min.Y)*Stride + (x-Rect.Min.X)*4].
	Pix []uint8
	// Stride is the Pix stride (in bytes) between vertically adjacent pixels.
	Stride int
	// Rect is the image's bounds.
	Rect image.Rectangle
	// Opaque states that the alpha bytes of Pix are to be ignored (no transparency).
	Opaque bool
}

// At returns the color of the pixel at (x, y).
func (b *BGRA) At(x, y int) color.Color {
	if !(image.Point{X: x, Y: y}.In(b.Rect)) {
		return color.RGBA{}
	}
	i := (y-b.Rect.Min.Y)*b.Stride + (x-b.Rect.Min.X)*4
	pix := b.Pix[i : i+4 : i+4]
	if b.Opaque {
		return color.RGBA{R: pix[2], G: pix[1], B: pix[0], A: 0xff}
	}
	return color.RGBA{R: pix[2], G: pix[1], B: pix[0], A: pix[3]}
}

// Bounds returns the domain for which At can return non-zero color.
func (b *BGRA) Bounds() image.Rectangle {
	return b.Rect
}

// ColorModel returns the image's color model.
func (*BGRA) ColorModel() color.Model {
	return color.RGBAModel
}
