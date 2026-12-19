package widget_test

import (
	"image/color"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/internal/widget"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/stretchr/testify/assert"
)

func TestScrollContainer_Theme(t *testing.T) {
	rect := canvas.NewRectangle(color.Transparent)
	rect.SetMinSize(fyne.NewSize(250, 250))
	scroll := widget.NewScroll(rect)

	w := test.NewTempWindow(t, scroll)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(100, 100))
	test.AssertImageMatches(t, "scroll/theme_initial.png", w.Canvas().Capture())

	test.WithTestTheme(t, func() {
		time.Sleep(100 * time.Millisecond)
		scroll.Refresh()
		test.AssertImageMatches(t, "scroll/theme_changed.png", w.Canvas().Capture())
	})
}

func TestScrollContainer_ThemeOverride(t *testing.T) {
	rect := canvas.NewRectangle(color.Transparent)
	rect.SetMinSize(fyne.NewSize(250, 250))
	scroll := widget.NewScroll(rect)
	scroll.Resize(fyne.NewSize(100, 100))

	w := test.NewTempWindow(t, scroll)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(100, 100))
	test.ApplyTheme(t, test.NewTheme())
	test.AssertImageMatches(t, "scroll/theme_changed.png", w.Canvas().Capture())

	normal := test.Theme()
	bg := canvas.NewRectangle(normal.Color(theme.ColorNameBackground, theme.VariantDark))
	w.SetContent(container.NewStack(bg, container.NewThemeOverride(scroll, normal)))
	w.Resize(fyne.NewSize(100, 100))
	// TODO why is this off by a 1bit RGB difference?
	// test.AssertImageMatches(t, "scroll/theme_initial.png", w.Canvas().Capture())
}

func TestScroll_CanScroll(t *testing.T) {
	rect := canvas.NewRectangle(color.Transparent)
	rect.SetMinSize(fyne.NewSize(250, 250))
	scroll := widget.NewScroll(rect)
	scroll.Resize(fyne.NewSize(100, 100))
	var _ fyne.PartialScrollable = scroll

	// a negative delta scrolls towards the bottom right
	forward := fyne.NewDelta(-20, -20)
	back := fyne.NewDelta(20, 20)

	assert.Equal(t, forward, scroll.CanScroll(forward)) // at the top left
	assert.Equal(t, fyne.Delta{}, scroll.CanScroll(back))
	assert.Equal(t, fyne.Delta{}, scroll.CanScroll(fyne.Delta{}))

	scroll.ScrollToOffset(fyne.NewPos(50, 140)) // only part of the way is left going down
	assert.Equal(t, fyne.NewDelta(-20, -10), scroll.CanScroll(forward))
	assert.Equal(t, back, scroll.CanScroll(back))

	scroll.ScrollToOffset(fyne.NewPos(10, 150)) // at the bottom, near the left
	assert.Equal(t, fyne.NewDelta(-20, 0), scroll.CanScroll(forward))
	assert.Equal(t, fyne.NewDelta(10, 20), scroll.CanScroll(back))

	scroll.ScrollToOffset(fyne.NewPos(50, 50))
	scroll.Direction = widget.ScrollVerticalOnly
	assert.Equal(t, fyne.NewDelta(0, -20), scroll.CanScroll(forward))
	scroll.Direction = widget.ScrollHorizontalOnly
	assert.Equal(t, fyne.NewDelta(20, 0), scroll.CanScroll(back))
	scroll.Direction = widget.ScrollNone
	assert.Equal(t, fyne.Delta{}, scroll.CanScroll(forward))

	scroll.Direction = widget.ScrollBoth
	scroll.ScrollToOffset(fyne.Position{})
	scroll.Resize(fyne.NewSize(300, 300)) // content fits
	assert.Equal(t, fyne.Delta{}, scroll.CanScroll(forward))
	assert.Equal(t, fyne.Delta{}, scroll.CanScroll(back))
}
