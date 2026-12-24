//go:build !wasm && !test_web_driver

package glfw

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
