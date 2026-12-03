//go:build !no_glfw && !mobile && !wasm && !test_web_driver

package glfw

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newResizeTestWindow builds a window that is not attached to a GL viewport so
// that the resize queueing logic can be exercised without a display.
func newResizeTestWindow() *window {
	return &window{
		canvas:  &glCanvas{scale: 1, texScale: 1, content: &canvas.Rectangle{}},
		visible: true,
	}
}

func TestWindow_ResizeEventIsDeferred(t *testing.T) {
	w := newResizeTestWindow()
	initial := fyne.NewSize(100, 80)
	w.canvas.Resize(initial)

	// The GLFW size callback must only queue the new size, not lay out the
	// canvas, otherwise a burst of configure events starves the render loop.
	w.resized(nil, 640, 480)

	assert.True(t, w.hasPendingResize, "size callback should queue the resize")
	assert.Equal(t, fyne.NewSize(640, 480), w.pendingResize)
	assert.Equal(t, 640, w.width)
	assert.Equal(t, 480, w.height)
	assert.Equal(t, initial, w.canvas.Size(), "canvas must not be resized from the callback")
}

func TestWindow_ResizeEventKeepsOnlyLatestSize(t *testing.T) {
	w := newResizeTestWindow()

	for _, size := range []fyne.Size{
		fyne.NewSize(320, 240),
		fyne.NewSize(800, 600),
		fyne.NewSize(1024, 768),
	} {
		w.queueResize(int(size.Width), int(size.Height))
	}

	assert.True(t, w.hasPendingResize)
	assert.Equal(t, fyne.NewSize(1024, 768), w.pendingResize, "only the last size matters")
	assert.Equal(t, 1024, w.width)
	assert.Equal(t, 768, w.height)
}

func TestWindow_PendingResizeAppliedOnce(t *testing.T) {
	w := newResizeTestWindow()

	_, ok := w.takePendingResize()
	require.False(t, ok, "nothing should be pending before a resize")

	w.queueResize(320, 240)
	w.queueResize(400, 300)

	size, ok := w.takePendingResize()
	require.True(t, ok)
	assert.Equal(t, fyne.NewSize(400, 300), size)
	assert.False(t, w.hasPendingResize, "pending flag must be cleared once applied")

	_, ok = w.takePendingResize()
	assert.False(t, ok, "a size must only be applied once")
}

func TestWindow_ResizeHiddenAppliesImmediately(t *testing.T) {
	w := newResizeTestWindow()
	w.visible = false

	w.queueResize(640, 480)

	assert.False(t, w.hasPendingResize, "hidden windows have nothing to paint")
	assert.Equal(t, fyne.NewSize(640, 480), w.canvas.Size())
}

func TestWindow_ResizeFullScreenKeepsWindowSize(t *testing.T) {
	w := newResizeTestWindow()
	w.fullScreen = true
	w.width, w.height = 800, 600

	w.queueResize(1920, 1080)

	assert.True(t, w.hasPendingResize)
	assert.Equal(t, fyne.NewSize(1920, 1080), w.pendingResize)
	assert.Equal(t, 800, w.width, "full screen windows are not resized programmatically")
	assert.Equal(t, 600, w.height)
}

func TestWindow_ResizeFixedSizeAppliesImmediately(t *testing.T) {
	w := createWindowWithResizeCallback("TestResizeFixed")
	defer w.Close()

	w.SetFixedSize(true)
	// Windows keeps the current window size for fixed size windows, so the
	// expected canvas size is whatever computeCanvasSize resolves to.
	var expected fyne.Size
	runOnMain(func() {
		expected = w.computeCanvasSize(300, 200)
		w.queueResize(300, 200)
	})

	assert.False(t, w.hasPendingResize, "fixed size windows are fitted right away")
	assert.Equal(t, expected, w.Canvas().Size())
}

func TestWindow_TiledRestoresFloatingSize(t *testing.T) {
	w := &window{width: 1040, height: 780}
	w.trackFloatingSize()
	require.Equal(t, 1040, w.floatingWidth)
	require.Equal(t, 780, w.floatingHeight)

	// The configure that tiles the window has already applied its size.
	w.width, w.height = 1280, 1568
	assert.False(t, w.tiledStateChanged(4))
	assert.Equal(t, 1280, w.tiledWidth)

	// Untiling sends a 0x0 configure, so the driver must restore the size.
	assert.True(t, w.tiledStateChanged(0))
	assert.Equal(t, 0, w.tiledEdges)
}

func TestWindow_TiledKeepsCompositorRestoredSize(t *testing.T) {
	w := &window{width: 1280, height: 1568, floatingWidth: 1040, floatingHeight: 780}
	require.False(t, w.tiledStateChanged(4))

	// This compositor sends the restored size along with the configure.
	w.width, w.height = 1040, 780
	assert.False(t, w.tiledStateChanged(0))
}

func TestWindow_TiledDoesNotRestoreMaximized(t *testing.T) {
	w := &window{width: 1280, height: 1568, floatingWidth: 1040, floatingHeight: 780}
	require.False(t, w.tiledStateChanged(4))

	w.maximized = true
	assert.False(t, w.tiledStateChanged(0), "the maximized state owns the geometry")
}

func TestWindow_TiledKeepsSizeWithNoFloatingSize(t *testing.T) {
	w := &window{width: 1280, height: 1568}
	require.False(t, w.tiledStateChanged(4))

	assert.False(t, w.tiledStateChanged(0), "nothing to restore without a floating size")
}
