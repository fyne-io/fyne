//go:build wasm || test_web_driver

package glfw

import "fyne.io/fyne/v2"

// The client-side decorations are only drawn by the desktop driver. These
// no-op stubs keep the shared window and canvas code compiling for WebAssembly.

func (w *window) windowContent() fyne.CanvasObject { return w.appContent }

func (*window) needsDecorations() bool { return false }

func (*window) refreshDecorations() {}

func (*window) refreshWindowState() {}

func (*window) trackFloatingSize() {}

func (*window) queueResize(int, int) {}

func (*window) applyWindowMargin() {}

func (*window) takePendingResize() (fyne.Size, bool) { return fyne.Size{}, false }

func (*window) decoratedBody() (fyne.Position, fyne.Size, float32, bool) {
	return fyne.Position{}, fyne.Size{}, 0, false
}

func (*window) canvasMenuArea() (fyne.Position, fyne.Size, bool) {
	return fyne.Position{}, fyne.Size{}, false
}

func (*window) decoratedBodyParts() (body, overlay fyne.CanvasObject) { return nil, nil }

func (*window) decorationChrome() fyne.Size { return fyne.Size{} }
