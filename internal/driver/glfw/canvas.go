package glfw

import (
	"image"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/internal"
	"fyne.io/fyne/v2/internal/app"
	"fyne.io/fyne/v2/internal/build"
	"fyne.io/fyne/v2/internal/driver"
	"fyne.io/fyne/v2/internal/driver/common"
	"fyne.io/fyne/v2/theme"
)

// Declare conformity with Canvas interface
var _ fyne.Canvas = (*glCanvas)(nil)

type glCanvas struct {
	common.Canvas

	content fyne.CanvasObject
	menu    fyne.CanvasObject
	padded  bool
	size    fyne.Size

	onTypedRune func(rune)
	onTypedKey  func(*fyne.KeyEvent)
	onKeyDown   func(*fyne.KeyEvent)
	onKeyUp     func(*fyne.KeyEvent)
	// shortcut    fyne.ShortcutHandler

	scale, detectedScale, texScale float32

	context         driver.WithContext
	webExtraWindows *container.MultipleWindows
}

func (c *glCanvas) Capture() image.Image {
	var img image.Image
	c.context.(*window).RunWithContext(func() {
		img = c.Painter().Capture(c)
	})
	return img
}

func (c *glCanvas) Content() fyne.CanvasObject {
	return c.content
}

func (c *glCanvas) DismissMenu() bool {
	if c.menu != nil && c.menu.(*MenuBar).IsActive() {
		c.menu.(*MenuBar).Toggle()
		return true
	}
	return false
}

func (c *glCanvas) InteractiveArea() (fyne.Position, fyne.Size) {
	return fyne.Position{}, c.Size()
}

func (c *glCanvas) MinSize() fyne.Size {
	return c.canvasSize(c.content.MinSize())
}

func (c *glCanvas) OnKeyDown() func(*fyne.KeyEvent) {
	return c.onKeyDown
}

func (c *glCanvas) OnKeyUp() func(*fyne.KeyEvent) {
	return c.onKeyUp
}

func (c *glCanvas) OnTypedKey() func(*fyne.KeyEvent) {
	return c.onTypedKey
}

func (c *glCanvas) OnTypedRune() func(rune) {
	return c.onTypedRune
}

func (c *glCanvas) Padded() bool {
	return c.padded
}

func (c *glCanvas) PixelCoordinateForPosition(pos fyne.Position) (x, y int) {
	multiple := c.scale * c.texScale
	scaleInt := func(x float32) int {
		return int(math.Round(float64(x * multiple)))
	}

	return scaleInt(pos.X), scaleInt(pos.Y)
}

func (c *glCanvas) Resize(size fyne.Size) {
	// This might not be the ideal solution, but it effectively avoid the first frame to be blurry due to the
	// rounding of the size to the loower integer when scale == 1. It does not affect the other cases as far as we tested.
	// This can easily be seen with fyne/cmd/hello and a scale == 1 as the text will happear blurry without the following line.
	var nearestSize fyne.Size
	if c.scale == 1 {
		nearestSize = fyne.NewSize(float32(math.Ceil(float64(size.Width))), float32(math.Ceil(float64(size.Height))))
	} else {
		nearestSize = size
	}

	c.size = nearestSize

	if c.webExtraWindows != nil {
		c.webExtraWindows.Resize(size)
	}
	for _, overlay := range c.Overlays().List() {
		overlay.Resize(nearestSize)
	}

	content := c.content
	contentSize := c.contentSize(nearestSize)
	contentPos := c.contentPos()

	content.Resize(contentSize)
	content.Move(contentPos)

	c.layoutMenu(nearestSize)
}

// layoutMenu places the main menu bar. With client-side decorations it must be
// drawn inside the opaque body, under the title bar; otherwise it is the usual
// full-width bar at the top of the canvas. The decorated window reserves the
// same height with a spacer, so the application content stays below it.
func (c *glCanvas) layoutMenu(size fyne.Size) {
	menu := c.menu
	if menu == nil {
		return
	}
	menu.Refresh()

	if w, ok := c.context.(*window); ok && w.needsDecorations() {
		if pos, area, ok := w.canvasMenuArea(); ok {
			menu.Move(pos)
			menu.Resize(area)
			return
		}
	}

	menu.Move(fyne.NewPos(0, 0))
	menu.Resize(fyne.NewSize(size.Width, c.menuBarHeight()))
}

func (c *glCanvas) Scale() float32 {
	return c.scale
}

func (c *glCanvas) SetContent(content fyne.CanvasObject) {
	newSize := internal.MaxSizes(c.size, c.canvasSize(content.MinSize()))

	c.applyContent(content)

	c.Resize(newSize)
	c.SetDirty()
}

func (c *glCanvas) SetOnKeyDown(typed func(*fyne.KeyEvent)) {
	c.onKeyDown = typed
}

func (c *glCanvas) SetOnKeyUp(typed func(*fyne.KeyEvent)) {
	c.onKeyUp = typed
}

func (c *glCanvas) SetOnTypedKey(typed func(*fyne.KeyEvent)) {
	c.onTypedKey = typed
}

func (c *glCanvas) SetOnTypedRune(typed func(rune)) {
	c.onTypedRune = typed
}

func (c *glCanvas) SetPadded(padded bool) {
	c.padded = padded

	c.content.Move(c.contentPos())
}

func (c *glCanvas) reloadScale() {
	w, _ := c.context.(*window)
	windowVisible := w.visible
	if !windowVisible {
		return
	}

	c.scale = w.calculatedScale()
	c.SetDirty()

	c.context.RescaleContext()
}

func (c *glCanvas) Size() fyne.Size {
	return c.size
}

func (c *glCanvas) ToggleMenu() {
	if c.menu != nil {
		c.menu.(*MenuBar).Toggle()
	}
}

func (c *glCanvas) applyContent(content fyne.CanvasObject) {
	c.content = content
	c.SetContentTreeAndFocusMgr(content)
}

func (c *glCanvas) buildMenu(w *window, m *fyne.MainMenu) {
	c.setMenuOverlay(nil)
	if m == nil {
		if w.needsDecorations() {
			w.SetContent(w.appContent) // drop the menu spacer from the decorated body
		}
		return
	}
	if build.HasNativeMenu {
		setupNativeMenu(w, m)
		return
	}

	c.setMenuOverlay(buildMenuOverlay(m, w))
	if w.needsDecorations() {
		// Rebuild the decorated body so the menu spacer appears (or changes
		// height) under the title bar. The menu object itself is still rendered
		// by the canvas menu tree.
		w.SetContent(w.appContent)
	}
}

// canvasSize computes the needed canvas size for the given content size
func (c *glCanvas) canvasSize(contentSize fyne.Size) fyne.Size {
	canvasSize := contentSize.Add(fyne.NewSize(0, c.menuHeight()))
	if c.Padded() {
		return canvasSize.Add(fyne.NewSquareSize(theme.Padding() * 2))
	}
	return canvasSize
}

func (c *glCanvas) contentPos() fyne.Position {
	contentPos := fyne.NewPos(0, c.menuHeight())
	if c.Padded() {
		return contentPos.Add(fyne.NewSquareOffsetPos(theme.Padding()))
	}
	return contentPos
}

func (c *glCanvas) contentSize(canvasSize fyne.Size) fyne.Size {
	contentSize := fyne.NewSize(canvasSize.Width, canvasSize.Height-c.menuHeight())
	if c.Padded() {
		return contentSize.Subtract(fyne.NewSquareSize(theme.Padding() * 2))
	}
	return contentSize
}

func (c *glCanvas) menuBarHeight() float32 {
	if c.menu == nil {
		return 0
	}
	return c.menu.MinSize().Height
}

func (c *glCanvas) menuHeight() float32 {
	if c.menu == nil {
		return 0 // no menu or native menu -> does not consume space on the canvas
	}
	if w, ok := c.context.(*window); ok && w.needsDecorations() {
		// The menu is inside the decorated body: its height is already part of
		// the decoration's MinSize and must not be added a second time.
		return 0
	}
	return c.menuBarHeight()
}

func (c *glCanvas) overlayChanged() {
	c.SetDirty()
}

func (c *glCanvas) paint(size fyne.Size) {
	clips := &internal.ClipStack{}
	if c.Content() == nil {
		return
	}
	c.Painter().Clear()

	bodyPos, bodyArea, bodyRadius, decorated := c.decoratedBody()
	var decoratedBody, decoratedOverlay fyne.CanvasObject
	if decorated {
		if w, ok := c.context.(*window); ok {
			decoratedBody, decoratedOverlay = w.decoratedBodyParts()
		}
	}
	rounded := false
	paint := func(node *common.RenderCacheNode, pos fyne.Position) {
		obj := node.Obj()
		if decoratedBody != nil && obj == decoratedBody {
			// Everything inside the body must stay inside the rounded shape:
			// title bar, menu spacer, application content and the resize zones.
			// Some widgets (a Scroll with ScrollNone, a background image larger
			// than the window) paint outside their own bounds, so clipping only
			// the application content node is not enough.
			if c.Painter().StartRoundedClip(bodyPos, bodyArea, bodyRadius) {
				rounded = true
			}
		}
		if node.IsClip() {
			inner := clips.Push(pos, obj.Size())
			c.Painter().StartClipping(inner.Rect())
		}
		if size.Width <= 0 || size.Height <= 0 { // iconifying on Windows can do bad things
			return
		}
		c.Painter().Paint(obj, pos, size, clips.Top())
	}
	afterPaint := func(node *common.RenderCacheNode, pos fyne.Position) {
		if node.IsClip() {
			clips.Pop()
			if top := clips.Top(); top != nil {
				c.Painter().StartClipping(top.Rect())
			} else {
				c.Painter().StopClipping()
			}
		}

		if rounded {
			stop := decoratedOverlay
			if stop == nil {
				stop = decoratedBody
			}
			if node.Obj() == stop {
				c.Painter().StopRoundedClip()
				rounded = false
			}
		}

		if build.Mode == fyne.BuildDebug {
			c.DrawDebugOverlay(node.Obj(), pos, size, clips.Top())
		}
	}
	c.WalkContentTrees(paint, afterPaint)
	if decorated {
		c.paintDecoratedOverlays(paint, afterPaint, bodyPos, bodyArea, bodyRadius)
	} else {
		c.WalkOverlayTrees(paint, afterPaint)
	}
	// The painter batches text and plain rectangles, so the tail of the tree can
	// still be sitting in a queue when the walk ends.
	if p, ok := c.Painter().(interface{ FlushGlyphs() }); ok {
		p.FlushGlyphs()
	}
	// The body of a client-side decorated window is opaque even when what is
	// painted on it is not: its surface has an alpha channel only for the
	// shadow in the margin, and a translucent backdrop would let the desktop
	// show through the window itself.
	if decorated {
		c.Painter().PaintOpaque(bodyPos, bodyArea, bodyRadius)
	}
}

// decoratedBody returns the visible part of a window drawn with client-side
// decorations, in canvas coordinates, with the radius of its corners.
func (c *glCanvas) decoratedBody() (fyne.Position, fyne.Size, float32, bool) {
	w, ok := c.context.(*window)
	if !ok {
		return fyne.Position{}, fyne.Size{}, 0, false
	}
	return w.decoratedBody()
}

// paintOverlays draws the overlay trees, such as dialogs and popups. For a
// client-side decorated window they are clipped to the visible body: the
// transparent margin only holds the shadow, and the blurred backdrop of a modal
// dialog would otherwise flatten it and wash the alpha of the window.
func (c *glCanvas) paintDecoratedOverlays(paint, afterPaint func(*common.RenderCacheNode, fyne.Position), pos fyne.Position, area fyne.Size, radius float32) {
	if c.Painter().StartRoundedClip(pos, area, radius) {
		c.WalkOverlayTrees(paint, afterPaint)
		c.Painter().StopRoundedClip()
		return
	}

	// No stencil buffer: the rounded corners will not be kept, but the overlays
	// still stay out of the margin.
	c.Painter().StartClipping(pos, area)
	c.WalkOverlayTrees(paint, afterPaint)
	c.Painter().StopClipping()
}

func (c *glCanvas) setMenuOverlay(b fyne.CanvasObject) {
	c.menu = b
	c.SetMenuTreeAndFocusMgr(b)

	if c.menu != nil && !c.size.IsZero() {
		c.content.Resize(c.contentSize(c.size))
		c.content.Move(c.contentPos())
		c.layoutMenu(c.size)
	}
}

func (c *glCanvas) applyThemeOutOfTreeObjects() {
	if c.menu != nil {
		app.ApplyThemeTo(c.menu, c) // Ensure our menu gets the theme change message as it's out-of-tree
	}

	c.SetPadded(c.padded) // refresh the padding for potential theme differences
}

func newCanvas() *glCanvas {
	c := &glCanvas{scale: 1.0, texScale: 1.0, padded: true}
	connectKeyboard(c)
	c.Initialize(c, c.overlayChanged)
	c.applyContent(&canvas.Rectangle{FillColor: theme.Color(theme.ColorNameBackground)})
	return c
}
