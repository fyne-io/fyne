//go:build !no_glfw && !mobile && !wasm && !test_web_driver && (linux || freebsd || openbsd || netbsd)

package glfw

import (
	"testing"

	"fyne.io/fyne/v2"
	"github.com/stretchr/testify/assert"
)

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
