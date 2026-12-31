//go:build !wasm && !test_web_driver

package glfw

import (
	"testing"

	"fyne.io/systray"
	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2"
)

func TestSystrayShortcutKey(t *testing.T) {
	assert.Equal(t, "S", systrayShortcutKey(fyne.KeyS))
	assert.Equal(t, "F5", systrayShortcutKey(fyne.KeyF5))
	assert.Equal(t, "Return", systrayShortcutKey(fyne.KeyReturn))
	assert.Equal(t, "Enter", systrayShortcutKey(fyne.KeyEnter))
	assert.Equal(t, "PageUp", systrayShortcutKey(fyne.KeyPageUp))
	assert.Equal(t, "PageDown", systrayShortcutKey(fyne.KeyPageDown))
}

func TestSystrayModifiers(t *testing.T) {
	assert.Equal(t, systray.KeyModifier(0), systrayModifiers(0))
	assert.Equal(t, systray.KeyModifierControl, systrayModifiers(fyne.KeyModifierControl))
	assert.Equal(t, systray.KeyModifierShift|systray.KeyModifierAlt,
		systrayModifiers(fyne.KeyModifierShift|fyne.KeyModifierAlt))
	assert.Equal(t, systray.KeyModifierShift|systray.KeyModifierControl|systray.KeyModifierAlt|systray.KeyModifierSuper,
		systrayModifiers(fyne.KeyModifierShift|fyne.KeyModifierControl|fyne.KeyModifierAlt|fyne.KeyModifierSuper))
}
