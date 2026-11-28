package glfw

import (
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

// TestDecoratedTitleBarLayout checks that the title gets all the room left by
// the window buttons. A plain border layout used to give it only its MinSize,
// which for an ellipsis-truncated label is the width of the ellipsis itself.
func TestDecoratedTitleBarLayout(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	app.Settings().SetTheme(theme.DarkTheme())

	transparent := color.Transparent
	drag := container.NewGridWrap(fyne.NewSize(0, 0), canvas.NewRectangle(transparent))
	title := container.NewGridWrap(fyne.NewSize(10, 10), canvas.NewRectangle(transparent))
	buttons := container.NewGridWrap(fyne.NewSize(90, 30), canvas.NewRectangle(transparent))

	size := fyne.NewSize(400, 40)
	layout := decoratedTitleBarLayout{}
	layout.Layout([]fyne.CanvasObject{drag, title, buttons}, size)

	if got := buttons.Position().X; got != 310 {
		t.Fatalf("buttons at x=%v, want 310", got)
	}
	if got, want := drag.Size().Width, float32(310); got != want {
		t.Fatalf("drag width=%v, want %v", got, want)
	}
	if got, want := title.Size().Width, 310-2*theme.Padding(); got != want {
		t.Fatalf("title width=%v, want %v", got, want)
	}
	if got, want := title.Position().X, theme.Padding(); got != want {
		t.Fatalf("title at x=%v, want %v", got, want)
	}

	minimum := layout.MinSize([]fyne.CanvasObject{drag, title, buttons})
	if want := float32(90) + decorationTitleMinWidth; minimum.Width != want {
		t.Fatalf("MinSize width=%v, want %v", minimum.Width, want)
	}
}
