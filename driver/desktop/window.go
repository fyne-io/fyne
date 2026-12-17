package desktop

// Window describes desktop specific window features
//
// Since: 2.8
type Window interface {
	// RequestFullScreenSecondary asks for a window to fullscreen on a non-primary monitor.
	// When there is only one screen it will fullscreen on the primary monitor.
	RequestFullScreenSecondary()

	// RequestAlwaysOnTop asks for the window to remain above other windows, call before [Show].
	// This is subject to support on the current system and with the caveat that the window manager
	// may decide that other windows or panels remain above this one.
	RequestAlwaysOnTop()

	// RequestPosition asks the operating to position this window at the x, y coordinate
	// of the native system. These values may be scaled and so not necessarily pixel values.
	// This request may be ignored (for example Linux Wayland).
	// There is no contract of what these values represent and on multiple monitors may be greater
	// than the coordinates of the current monitor.
	RequestPosition(x, y int)
}

// Resize edges for CSDWindow.RequestWindowResize. They match the Wayland
// xdg_toplevel values.
const (
	ResizeEdgeTop         = 1
	ResizeEdgeBottom      = 2
	ResizeEdgeLeft        = 4
	ResizeEdgeRight       = 8
	ResizeEdgeTopLeft     = 5
	ResizeEdgeBottomLeft  = 6
	ResizeEdgeTopRight    = 9
	ResizeEdgeBottomRight = 10
)

// CSDWindow is implemented by windows that draw their own decorations
// (client-side decorations). Applications can type-assert their window to this
// interface to start a move or a resize from their own title bar.
type CSDWindow interface {
	// RequestWindowMove starts an interactive move of the window, using the
	// last pointer press. The compositor (or the window manager) takes over.
	RequestWindowMove()
	// RequestWindowResize starts an interactive resize from the given edges,
	// a bitwise OR of the ResizeEdge constants.
	RequestWindowResize(edges int)
	// RequestWindowMinimize iconifies the window.
	RequestWindowMinimize()
	// RequestWindowMaximize toggles the maximized state.
	RequestWindowMaximize()
	// SetWindowMargin declares a transparent margin around the visible content
	// (used for a client-side shadow). The compositor only sees the content.
	SetWindowMargin(margin int)
	// IsMaximized reports whether the window is currently maximized.
	IsMaximized() bool
	// TiledEdges returns the edges the window is tiled against (bitwise OR),
	// or 0 when it is floating.
	TiledEdges() int
	// SetOnWindowStateChanged registers a callback called when the window is
	// maximized or restored.
	SetOnWindowStateChanged(func())
}
