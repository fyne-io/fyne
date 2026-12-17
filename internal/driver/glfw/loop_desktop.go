//go:build !wasm && !test_web_driver

package glfw

import (
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/build"

	"github.com/go-gl/glfw/v3.4/glfw"
)

// platform values returned by forcePlatform to override GLFW's auto-detection.
const (
	platformAuto    = ""
	platformX11     = "x11"
	platformWayland = "wayland"
)

func (*gLDriver) initGLFW() {
	// GTK-free decorations: libdecor's GTK3 plugin is a huge dependency for a
	// title bar. GLFW has its own minimal fallback decorations.
	if os.Getenv("FYNE_WAYLAND_LIBDECOR") == "disable" || os.Getenv("FYNE_UNDECORATED") != "" {
		// libdecor owns the xdg_toplevel, which the client-side decoration
		// helpers need: disable it for undecorated windows.
		glfw.InitHint(glfw.WaylandLibdecor, glfw.WaylandDisableLibdecor)
	}
	switch forcePlatform() {
	case platformX11:
		glfw.InitHint(glfw.PlatformHint, int(glfw.PlatformX11))
	case platformWayland:
		glfw.InitHint(glfw.PlatformHint, int(glfw.PlatformWayland))
	}
	err := glfw.Init()
	if err != nil {
		fyne.LogError("failed to initialise GLFW", err)
		return
	}

	initCursors()
	if glfw.GetPlatform() == glfw.PlatformWayland {
		build.IsWayland = true
	}
}

func (*gLDriver) pollEvents() {
	glfw.PollEvents() // This call blocks while window is being resized, which prevents freeDirtyTextures from being called
}

func (*gLDriver) Terminate() {
	glfw.Terminate()
}
