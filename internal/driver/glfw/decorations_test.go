package glfw

import (
	"fmt"
	"image"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	softwaredriver "fyne.io/fyne/v2/driver/software"
	softpainter "fyne.io/fyne/v2/internal/painter/software"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// buildFakeAppContent mimics the real application layout: a toolbar with a
// separator on top, a scrollable body and a status bar.
func buildFakeAppContent() fyne.CanvasObject {
	toolbar := container.NewHBox(widget.NewButton("Refresh", func() {}), layout.NewSpacer())
	body := container.NewVBox()
	for i := 0; i < 20; i++ {
		body.Add(container.NewPadded(widget.NewLabel(fmt.Sprintf("Line %d", i))))
	}
	scroll := container.NewVScroll(body)
	return container.NewBorder(
		container.NewVBox(container.NewPadded(toolbar), widget.NewSeparator()),
		container.NewPadded(widget.NewLabel("11 device(s)")),
		nil, nil,
		scroll,
	)
}

// TestDecoratedWindowCoversContent renders the decorated window with the transparent software
// canvas (same clearing behaviour as the GL ARGB surface) and reports any
// uncovered pixel inside the visible area.
func TestDecoratedWindowCoversContent(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	app.Settings().SetTheme(theme.DarkTheme())

	w := &window{title: "Fyne-Enki"}
	d := newDecoratedWindow(w, buildFakeAppContent())

	c := softwaredriver.NewTransparentCanvasWithPainter(softpainter.NewPainter())
	c.SetPadded(false) // what the driver does for decorated windows
	c.SetContent(d)
	c.Resize(fyne.NewSize(1012, 752))

	img := c.Capture()
	t.Logf("image %v, content %v at %v", img.Bounds(), d.Size(), d.Position())

	// The transparent margin and the rounded corners are deliberate: only the
	// straight part of the visible area must be fully opaque.
	pos := d.Position()
	size := d.Size()
	inset := float32(decorationMargin + decorationRadius + 2)
	x0, y0 := int(pos.X+inset), int(pos.Y+inset)
	x1, y1 := int(pos.X+size.Width-inset), int(pos.Y+size.Height-inset)

	holes := 0
	var first image.Point
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a < 0xFFFF {
				holes++
				if holes == 1 {
					first = image.Pt(x, y)
				}
			}
		}
	}
	if holes > 0 {
		t.Fatalf("%d partially transparent pixel(s) inside the content, first at %v", holes, first)
	}
}

// TestDecoratedWindowFlatCoversAll checks that a maximized window paints every
// pixel of the surface: a transparent border would show the desktop as a dark
// frame around a window that is supposed to fill the work area.
func TestDecoratedWindowFlatCoversAll(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	app.Settings().SetTheme(theme.DarkTheme())

	w := &window{title: "Fyne-Enki"}
	d := newDecoratedWindow(w, buildFakeAppContent())

	c := softwaredriver.NewTransparentCanvasWithPainter(softpainter.NewPainter())
	c.SetPadded(false) // what the driver does for decorated windows
	c.SetContent(d)
	c.Resize(fyne.NewSize(1012, 752))

	w.maximized = true
	d.Refresh()

	img := c.Capture()
	bounds := img.Bounds()
	holes := 0
	var first image.Point
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a < 0xFFFF {
				holes++
				if holes == 1 {
					first = image.Pt(x, y)
				}
			}
		}
	}
	if holes > 0 {
		t.Fatalf("%d uncovered pixel(s) on a flat window, first at %v (content at %v size %v)",
			holes, first, d.Position(), d.Size())
	}
}

// TestDecoratedWindowFollowsState checks that maximizing, restoring and tiling
// only re-lay the decorations out: no content tree is rebuilt, and the rounded
// corners come back when the window is restored.
func TestDecoratedWindowFollowsState(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	app.Settings().SetTheme(theme.DarkTheme())

	w := &window{title: "Fyne-Enki"}
	d := newDecoratedWindow(w, buildFakeAppContent())

	c := softwaredriver.NewTransparentCanvasWithPainter(softpainter.NewPainter())
	c.SetPadded(false) // what the driver does for decorated windows
	c.SetContent(d)
	c.Resize(fyne.NewSize(1012, 752))

	check := func(name string, wantMargin int, wantRadius float32) {
		t.Helper()
		if w.csdMargin != wantMargin {
			t.Fatalf("%s: margin = %d, want %d", name, w.csdMargin, wantMargin)
		}
		if d.background.topLeft != wantRadius || d.background.bottomRight != wantRadius {
			t.Fatalf("%s: radius = %v, want %v", name, d.background.topLeft, wantRadius)
		}
	}

	check("floating", decorationMargin, decorationRadius)

	w.maximized = true
	d.Refresh()
	check("maximized", 0, 0)

	w.maximized = false
	d.Refresh()
	check("restored", decorationMargin, decorationRadius)

	w.tiledEdges = 4
	d.Refresh()
	check("tiled", 0, 0)

	w.tiledEdges = 0
	d.Refresh()
	check("untiled", decorationMargin, decorationRadius)
}
