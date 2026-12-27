//go:build !linux && !freebsd && !openbsd && !netbsd

package glfw

import "fyne.io/fyne/v2"

func (w *window) platformResize(canvasSize fyne.Size) {
	d, ok := fyne.CurrentApp().Driver().(*gLDriver)
	if !ok { // don't wait to redraw in this way if we are running on test
		w.canvas.Resize(canvasSize)
		return
	}

	w.canvas.Resize(canvasSize)
	d.repaintWindow(w)
}

// handleResizeEvent applies the resize right away. On macOS and Windows the
// platform's live resize loop blocks glfw.PollEvents until the drag ends, so
// deferring the resize to drawSingleFrame would keep the old frame stretched
// for the whole drag. platformResize repaints synchronously on these platforms.
func (w *window) handleResizeEvent(width, height int) {
	w.processResized(width, height)
}
