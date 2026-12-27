//go:build linux || freebsd || openbsd || netbsd

package glfw

import "fyne.io/fyne/v2"

func (w *window) platformResize(canvasSize fyne.Size) {
	w.canvas.Resize(canvasSize)
}

// handleResizeEvent coalesces the many configure events sent during an
// interactive resize. drawSingleFrame applies the latest size once per frame.
func (w *window) handleResizeEvent(width, height int) {
	w.queueResize(width, height)
}
