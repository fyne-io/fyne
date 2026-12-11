//go:build !windows || !ci

package gl

import (
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2/canvas"
	image2 "fyne.io/fyne/v2/canvas/image"
	"fyne.io/fyne/v2/internal/cache"
)

// subImageContext records the pixels sent to replace part of a texture.
type subImageContext struct {
	context

	bound         Texture
	x, y          int
	width, height int
	data          []uint8
}

func (*subImageContext) ActiveTexture(uint32) {}

func (c *subImageContext) BindTexture(_ uint32, texture Texture) {
	c.bound = texture
}

func (*subImageContext) DeleteTexture(Texture) {}

func (*subImageContext) GetError() uint32 {
	return 0
}

func (c *subImageContext) TexSubImage2D(_ uint32, _, x, y, width, height int, _, _ uint32, data []uint8) {
	c.x, c.y, c.width, c.height = x, y, width, height
	c.data = append([]uint8{}, data...)
}

func TestPainter_updateImageTexture(t *testing.T) {
	pixels := image.NewRGBA(image.Rect(0, 0, 4, 3))
	for i := range pixels.Pix {
		pixels.Pix[i] = uint8(i)
	}
	img := canvas.NewImageFromImage(pixels)
	ctx := &subImageContext{}
	p := &painter{ctx: ctx, imageSizes: map[*canvas.Image]image.Point{img: image.Pt(4, 3)}}
	cache.SetTexture(img, cache.TextureType(testTexture()), nil)
	defer cache.DeleteTexture(img)

	t.Run("part of the rows", func(t *testing.T) {
		assert.True(t, p.updateImageTexture(img, image.Rect(1, 1, 3, 3)))
		assert.Equal(t, testTexture(), ctx.bound)
		assert.Equal(t, []int{1, 1, 2, 2}, []int{ctx.x, ctx.y, ctx.width, ctx.height})
		assert.Equal(t, []uint8{20, 21, 22, 23, 24, 25, 26, 27, 36, 37, 38, 39, 40, 41, 42, 43}, ctx.data)
	})

	t.Run("whole rows", func(t *testing.T) {
		assert.True(t, p.updateImageTexture(img, image.Rect(0, 2, 4, 3)))
		assert.Equal(t, []int{0, 2, 4, 1}, []int{ctx.x, ctx.y, ctx.width, ctx.height})
		assert.Equal(t, pixels.Pix[32:], ctx.data)
	})

	t.Run("beyond the image", func(t *testing.T) {
		assert.True(t, p.updateImageTexture(img, image.Rect(3, 2, 9, 9)))
		assert.Equal(t, []int{3, 2, 1, 1}, []int{ctx.x, ctx.y, ctx.width, ctx.height})
		assert.Equal(t, pixels.Pix[44:], ctx.data)
	})

	t.Run("other pixel formats", func(t *testing.T) {
		other := image.NewNRGBA(image.Rect(10, 10, 14, 13))
		other.SetNRGBA(12, 11, color.NRGBA{R: 0xff, A: 0x80})
		img.Image = other
		defer func() { img.Image = pixels }()

		assert.True(t, p.updateImageTexture(img, image.Rect(12, 11, 13, 12)))
		assert.Equal(t, []int{2, 1, 1, 1}, []int{ctx.x, ctx.y, ctx.width, ctx.height})
		assert.Equal(t, []uint8{0x80, 0, 0, 0x80}, ctx.data)
	})

	t.Run("image of another size", func(t *testing.T) {
		img.Image = image.NewRGBA(image.Rect(0, 0, 8, 3))
		defer func() { img.Image = pixels }()

		assert.False(t, p.updateImageTexture(img, image.Rect(1, 1, 3, 3)))
	})
}

// bgraSubImageContext is a context that takes pixels in blue, green, red,
// alpha order, recording those that it is given.
type bgraSubImageContext struct {
	subImageContext

	bgra   bool // the pixels last recorded were in that order
	opaque bool
}

func (*bgraSubImageContext) CreateTexture() Texture {
	return testTexture()
}

func (*bgraSubImageContext) TexParameteri(uint32, uint32, int32) {}

func (c *bgraSubImageContext) TexImage2D(_ uint32, _, width, height int, _, _ uint32, data []uint8) {
	c.bgra = false
	c.subImageContext.TexSubImage2D(0, 0, 0, 0, width, height, 0, 0, data)
}

func (c *bgraSubImageContext) TexSubImage2D(_ uint32, _, x, y, width, height int, _, _ uint32, data []uint8) {
	c.bgra = false
	c.subImageContext.TexSubImage2D(0, 0, x, y, width, height, 0, 0, data)
}

func (c *bgraSubImageContext) TexImageBGRA2D(_ uint32, _, width, height int, opaque bool, data []uint8) {
	c.bgra, c.opaque = true, opaque
	c.subImageContext.TexSubImage2D(0, 0, 0, 0, width, height, 0, 0, data)
}

func (c *bgraSubImageContext) TexSubImageBGRA2D(_ uint32, _, x, y, width, height int, data []uint8) {
	c.bgra = true
	c.subImageContext.TexSubImage2D(0, 0, x, y, width, height, 0, 0, data)
}

func testBGRA(stride int) *image2.BGRA {
	pixels := &image2.BGRA{Rect: image.Rect(10, 10, 14, 13), Stride: stride, Pix: make([]uint8, 3*stride)}
	for i := range pixels.Pix {
		pixels.Pix[i] = uint8(i)
	}
	return pixels
}

func TestPainter_imgToTexture_BGRA(t *testing.T) {
	t.Run("as it is", func(t *testing.T) {
		ctx := &bgraSubImageContext{}
		p := &painter{ctx: ctx}
		pixels := testBGRA(16)
		pixels.Opaque = true

		assert.Equal(t, testTexture(), p.imgToTexture(pixels, canvas.ImageScaleFastest))
		assert.True(t, ctx.bgra)
		assert.True(t, ctx.opaque)
		assert.Equal(t, []int{4, 3}, []int{ctx.width, ctx.height})
		assert.Equal(t, pixels.Pix, ctx.data)
	})

	t.Run("padded rows are converted", func(t *testing.T) {
		ctx := &bgraSubImageContext{}
		p := &painter{ctx: ctx}

		assert.Equal(t, testTexture(), p.imgToTexture(testBGRA(20), canvas.ImageScaleFastest))
		assert.False(t, ctx.bgra)
		assert.Equal(t, []int{4, 3}, []int{ctx.width, ctx.height})
		assert.Equal(t, []uint8{2, 1, 0, 3, 6, 5, 4, 7}, ctx.data[:8])
		assert.Equal(t, []uint8{22, 21, 20, 23}, ctx.data[16:20], "the second row starts after the padding")
	})
}

func TestPainter_updateImageTexture_BGRA(t *testing.T) {
	pixels := testBGRA(16)
	img := canvas.NewImageFromImage(pixels)
	sizes := map[*canvas.Image]image.Point{img: image.Pt(4, 3)}
	cache.SetTexture(img, cache.TextureType(testTexture()), nil)
	defer cache.DeleteTexture(img)

	ctx := &bgraSubImageContext{}
	p := &painter{ctx: ctx, imageSizes: sizes}

	t.Run("whole rows", func(t *testing.T) {
		assert.True(t, p.updateImageTexture(img, image.Rect(10, 11, 14, 13)))
		assert.True(t, ctx.bgra)
		assert.Equal(t, []int{0, 1, 4, 2}, []int{ctx.x, ctx.y, ctx.width, ctx.height})
		assert.Equal(t, pixels.Pix[16:], ctx.data)
	})

	t.Run("part of the rows", func(t *testing.T) {
		assert.True(t, p.updateImageTexture(img, image.Rect(11, 11, 13, 13)))
		assert.True(t, ctx.bgra)
		assert.Equal(t, []int{1, 1, 2, 2}, []int{ctx.x, ctx.y, ctx.width, ctx.height})
		assert.Equal(t, []uint8{20, 21, 22, 23, 24, 25, 26, 27, 36, 37, 38, 39, 40, 41, 42, 43}, ctx.data)
	})

	t.Run("padded rows", func(t *testing.T) {
		img.Image = testBGRA(20)
		defer func() { img.Image = pixels }()

		assert.True(t, p.updateImageTexture(img, image.Rect(10, 11, 14, 13)))
		assert.True(t, ctx.bgra)
		assert.Equal(t, []uint8{20, 21, 22, 23}, ctx.data[:4])
		assert.Equal(t, []uint8{40, 41, 42, 43}, ctx.data[16:20])
		assert.Len(t, ctx.data, 32)
	})

	t.Run("padded rows that are opaque", func(t *testing.T) {
		padded := testBGRA(20)
		padded.Opaque = true
		img.Image = padded
		defer func() { img.Image = pixels }()

		assert.True(t, p.updateImageTexture(img, image.Rect(11, 11, 13, 13)))
		assert.True(t, ctx.bgra)
		assert.Equal(t, []uint8{24, 25, 26, 0xff, 28, 29, 30, 0xff, 44, 45, 46, 0xff, 48, 49, 50, 0xff}, ctx.data)
		assert.Equal(t, uint8(27), padded.Pix[27], "the pixels of the image are left alone")
	})

	t.Run("converted for a context that cannot take them", func(t *testing.T) {
		plain := &subImageContext{}
		p := &painter{ctx: plain, imageSizes: sizes}

		assert.True(t, p.updateImageTexture(img, image.Rect(11, 12, 13, 13)))
		assert.Equal(t, []int{1, 2, 2, 1}, []int{plain.x, plain.y, plain.width, plain.height})
		assert.Equal(t, []uint8{38, 37, 36, 39, 42, 41, 40, 43}, plain.data)

		pixels.Opaque = true
		defer func() { pixels.Opaque = false }()
		assert.True(t, p.updateImageTexture(img, image.Rect(11, 12, 12, 13)))
		assert.Equal(t, []uint8{38, 37, 36, 0xff}, plain.data)
	})
}
