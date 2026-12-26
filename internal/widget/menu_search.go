package widget

import "fyne.io/fyne/v2"

// NewSearchMenu creates a menu widget with a field that searches all items of the main menu.
// It returns the menu and its search field, so that the caller can focus the field when showing the menu.
//
// This is set by the public widget package, which allows drivers to use the
// search menu without it being part of the public API.
var NewSearchMenu func(*fyne.Menu, *fyne.MainMenu) (fyne.Widget, fyne.Focusable)
