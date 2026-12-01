package mobile

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/internal/driver/mobile/app"
	"fyne.io/fyne/v2/widget"
)

// TEMPORARY: basic TV remote control navigation.
//
// A TV remote is delivered to us as key events (arrows, space for select, tab for
// play/pause and back for menu) which this file turns into focus navigation.
// This is a stop gap so that apps can be used on a TV, it will be replaced by the
// full game pad support as a remote is typically a small game pad.

// remoteKeyDown handles a key press from a TV remote before it is passed to the
// focused widget. It returns true if the key was used for navigation.
func (d *driver) remoteKeyDown(c *canvas, name fyne.KeyName) bool {
	if !isTV {
		return false
	}

	switch name {
	case mobile.KeyBack:
		top := c.Overlays().Top()
		if top == nil {
			return false
		}
		// tapping outside is how an overlay is dismissed, a modal one will ignore it
		if t, ok := top.(fyne.Tappable); ok {
			t.Tapped(&fyne.PointEvent{})
		}
		return true
	case fyne.KeySpace:
		// select on a text input opens the keyboard, which covers the whole screen
		keyb, ok := c.Focused().(mobile.Keyboardable)
		if dis, isDis := c.Focused().(fyne.Disableable); !ok || (isDis && dis.Disabled()) {
			return false
		}

		app.KeyboardText = ""
		if entry, isEntry := c.Focused().(*widget.Entry); isEntry {
			app.KeyboardText = entry.Text
		}
		d.device.ShowVirtualKeyboardType(keyb.Keyboard())
		return true
	case fyne.KeyUp, fyne.KeyDown, fyne.KeyLeft, fyne.KeyRight:
		focused := c.Focused()
		if focused != nil && remoteUsesArrowKey(focused, name) {
			return false
		}

		if focused != nil && (name == fyne.KeyUp || name == fyne.KeyLeft) {
			c.FocusPrevious()
		} else {
			c.FocusNext()
		}
		return focused == nil || c.Focused() != focused
	}
	return false
}

// remoteOverlayChanged records whether the back button has an overlay to dismiss,
// when it does not the system handles the press and leaves the app.
func remoteOverlayChanged(c *canvas) {
	app.BackCaptured.Store(c.Overlays().Top() != nil)
}

// remoteUsesArrowKey reports whether the focused object wants the arrow key itself,
// such as a list moving its selection, rather than it moving the focus elsewhere.
// Focus can always be moved on from these widgets with the play/pause button.
func remoteUsesArrowKey(obj fyne.Focusable, name fyne.KeyName) bool {
	vertical := name == fyne.KeyUp || name == fyne.KeyDown

	switch w := obj.(type) {
	case *widget.Entry:
		return w.MultiLine || !vertical
	case *widget.List:
		return vertical
	case *widget.Slider:
		return (w.Orientation == widget.Vertical) == vertical
	case *widget.GridWrap, *widget.Table, *widget.Tree, *widget.PopUpMenu:
		return true
	}
	return false
}
