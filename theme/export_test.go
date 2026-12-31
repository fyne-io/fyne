package theme

import "fyne.io/fyne/v2"

// BuiltinTheme returns the built-in default theme, ignoring any user theme file that
// DefaultTheme would otherwise return, so tests of the built-in values are not affected by local config.
func BuiltinTheme() fyne.Theme {
	if defaultTheme == nil {
		defaultTheme = setupDefaultTheme()
	}

	return defaultTheme
}
