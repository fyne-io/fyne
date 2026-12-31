//go:build ((x11 && wayland) || (!x11 && !wayland)) && linux && !wasm && !test_web_driver

package glfw

import "os"

// forcePlatform reports which GLFW platform should be forced before glfw.Init()
// is called, or platformAuto to leave the choice to GLFW's own detection.
//
// A FYNE_PLATFORM value of "x11" or "wayland" overrides GLFW's detection.
func forcePlatform() string {
	switch os.Getenv("FYNE_PLATFORM") {
	case platformX11:
		return platformX11
	case platformWayland:
		return platformWayland
	}
	return platformAuto
}
