package image_test

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	image2 "fyne.io/fyne/v2/canvas/image"
	"github.com/stretchr/testify/assert"
)

func TestBGRA_At(t *testing.T) {
	img := &image2.BGRA{Rect: image.Rect(10, 20, 12, 22), Stride: 12, Pix: make([]uint8, 24)}
	copy(img.Pix[12+4:], []uint8{0x10, 0x20, 0x30, 0x80}) // (11, 21), past the padding of the row before

	assert.Equal(t, image.Rect(10, 20, 12, 22), img.Bounds())
	assert.Equal(t, color.RGBA{R: 0x30, G: 0x20, B: 0x10, A: 0x80}, img.At(11, 21))
	assert.Equal(t, color.RGBA{}, img.At(10, 20))
	assert.Equal(t, color.RGBA{}, img.At(12, 21), "outside the image")

	img.Opaque = true
	assert.Equal(t, color.RGBA{R: 0x30, G: 0x20, B: 0x10, A: 0xff}, img.At(11, 21))
	assert.Equal(t, color.RGBA{A: 0xff}, img.At(10, 20))
}

func TestBGRA_Draw(t *testing.T) {
	img := &image2.BGRA{Rect: image.Rect(0, 0, 1, 1), Stride: 4, Pix: []uint8{0x10, 0x20, 0x30, 0x80}}
	dst := image.NewRGBA(img.Rect)
	draw.Draw(dst, dst.Rect, img, image.Point{}, draw.Src)

	assert.Equal(t, []uint8{0x30, 0x20, 0x10, 0x80}, dst.Pix)
}
