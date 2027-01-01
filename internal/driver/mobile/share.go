package mobile

import (
	"fyne.io/fyne/v2"
	intdriver "fyne.io/fyne/v2/internal/driver"
)

var _ intdriver.NativeSharer = (*window)(nil)

// ShowNativeShare presents the share interface of the mobile operating system.
// It returns false if this is not available, for example when simulating on a desktop.
func (w *window) ShowNativeShare(content fyne.ShareContent, pos fyne.Position, size fyne.Size) bool {
	// positions on the canvas are relative to the interactive area, the native anchor is not
	inset, _ := w.canvas.InteractiveArea()
	x, y, width, height := intdriver.ShareAnchorFraction(w.canvas, pos.Add(inset), size)

	return nativeShare(content, x, y, width, height)
}
