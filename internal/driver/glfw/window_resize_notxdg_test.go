//go:build !no_glfw && !mobile && !wasm && !test_web_driver && !linux && !freebsd && !openbsd && !netbsd

package glfw

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWindow_ResizeEventAppliesImmediately(t *testing.T) {
	w := newResizeTestWindow()

	// These platforms block glfw.PollEvents during a live resize, so the size
	// callback must apply the resize instead of queueing it for the loop.
	w.resized(nil, 640, 480)

	assert.False(t, w.hasPendingResize, "size callback must not defer the resize")
	assert.Equal(t, 640, w.width)
	assert.Equal(t, 480, w.height)
}
