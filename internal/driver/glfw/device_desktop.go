//go:build !wasm

package glfw

import (
	"os"
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/build"
)

func (*glDevice) IsMobile() bool {
	return false
}

func (*glDevice) SystemScaleForWindow(w fyne.Window) float32 {
	if runtime.GOOS == "darwin" {
		return 1.0 // macOS scaling is done at the texture level
	}
	if runtime.GOOS == "windows" {
		xScale, _ := w.(*window).viewport.GetContentScale()
		return xScale
	}

	// Use Xft.dpi for XWayland
	if !build.IsWayland && os.Getenv("WAYLAND_DISPLAY") != "" {
		xScale, _ := w.(*window).viewport.GetContentScale()
		if xScale > 0 {
			return xScale
		}
	}

	return scaleAuto
}

func connectKeyboard(*glCanvas) {
	// no-op, mobile web compatibility
}

func isMacOSRuntime() bool {
	return runtime.GOOS == "darwin"
}
