//go:build !linux && !freebsd && !openbsd && !netbsd

package glfw

import (
	"runtime"

	"fyne.io/fyne/v2"
)

func (w *window) platformResize(canvasSize fyne.Size) {
	d, ok := fyne.CurrentApp().Driver().(*gLDriver)
	if !ok { // don't wait to redraw in this way if we are running on test
		w.canvas.Resize(canvasSize)
		return
	}

	w.canvas.Resize(canvasSize)
	if runtime.GOOS == "darwin" {
		d.animation.TickAnimations()
		d.repaintWindow(w)
	}
}

// handleResizeEvent applies the resize right away on macOS, where the live
// resize loop blocks glfw.PollEvents until the drag ends and a deferred resize
// would keep the old frame stretched for the whole drag. Windows also blocks
// in PollEvents but repaints from the refresh callback, so it coalesces events
// through queueResize like Wayland.
func (w *window) handleResizeEvent(width, height int) {
	if runtime.GOOS == "darwin" {
		w.processResized(width, height)
		return
	}
	w.queueResize(width, height)
}
