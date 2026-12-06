//go:build !wasm && !test_web_driver

package glfw

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	softwaredriver "fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/internal"
	"fyne.io/fyne/v2/internal/build"
	glpainter "fyne.io/fyne/v2/internal/painter/gl"
	softpainter "fyne.io/fyne/v2/internal/painter/software"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// darkTestTheme forces the dark variant of the default theme. The tests check
// the decoration colours, so they must not depend on the user preference.
type darkTestTheme struct {
	fyne.Theme
}

func (darkTestTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return theme.DefaultTheme().Color(name, theme.VariantDark)
}

func setDarkTestTheme(app fyne.App) {
	app.Settings().SetTheme(darkTestTheme{theme.DefaultTheme()})
}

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
	setDarkTestTheme(app)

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
// TestDecoratedWindowReservesMenuSpace checks that a main menu is laid out
// inside the decorated body instead of being drawn at the raw surface edge.
// Before this, the menu bar occupied the top of the canvas, so the decoration
// started below it: the top corners were square, the top shadow was missing and
// the bar was wider than the body.
func TestDecoratedWindowReservesMenuSpace(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	setDarkTestTheme(app)

	oldWayland := build.IsWayland
	build.IsWayland = true
	defer func() { build.IsWayland = oldWayland }()

	for _, withMenu := range []bool{true, false} {
		t.Run(fmt.Sprintf("menu=%v", withMenu), func(t *testing.T) {
			c := newCanvas()
			w := &window{title: "Fyne-Enki", canvas: c, decorate: false}
			c.context = w

			content := buildFakeAppContent()
			w.appContent = content

			if withMenu {
				c.setMenuOverlay(container.NewVBox(widget.NewLabel("File")))
			}
			d := newDecoratedWindow(w, content)
			w.decorations = d

			c.SetPadded(false)
			c.SetContent(d)
			c.Resize(fyne.NewSize(800, 600))

			if !withMenu {
				if d.menuHeight != 0 {
					t.Fatalf("menuHeight = %v without a menu, want 0", d.menuHeight)
				}
				want := d.titleBar.MinSize().Height + theme.Padding()
				if got := d.content.Position().Y; got != want {
					t.Fatalf("content starts at y=%v without a menu, want %v", got, want)
				}
				return
			}

			if d.menuHeight <= 0 {
				t.Fatal("menuHeight is zero with a menu")
			}
			pos, area := d.menuArea()
			origin, visible, _ := d.opaqueArea()
			if pos.X != origin.X || pos.Y < origin.Y ||
				pos.Y+area.Height > origin.Y+visible.Height || area.Width != visible.Width {
				t.Fatalf("menu area %v %v is outside the opaque body %v %v", pos, area, origin, visible)
			}
			wantTop := d.menuHeight + theme.Padding()
			if got := d.content.Position().Y; got != wantTop {
				t.Fatalf("content starts at y=%v, want %v (menu + border padding)", got, wantTop)
			}
			if got, want := d.content.Position().Y+d.content.Size().Height, d.bodyContent.Size().Height; got != want {
				t.Fatalf("content bottom is at y=%v, want %v: it must reach the bottom of the body", got, want)
			}

			menu := c.menu
			if menu == nil {
				t.Fatal("canvas menu is nil")
			}
			if menu.Position() != pos || menu.Size() != area {
				t.Fatalf("menu is at %v %v, want %v %v", menu.Position(), menu.Size(), pos, area)
			}
		})
	}
}

// TestDecoratedWindowMenuContentReachesBottom renders the decorated body with
// an error-coloured content and checks the bottom edge of the opaque area. A
// VBox used to give the content its MinSize only, leaving a gap at the bottom;
// the content must fill the body whether a menu is present or not.
func TestDecoratedWindowMenuContentReachesBottom(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	setDarkTestTheme(app)

	oldWayland := build.IsWayland
	build.IsWayland = true
	defer func() { build.IsWayland = oldWayland }()

	for _, withMenu := range []bool{true, false} {
		t.Run(fmt.Sprintf("menu=%v", withMenu), func(t *testing.T) {
			c := newCanvas()
			w := &window{title: "Fyne-Enki", canvas: c, decorate: false}
			c.context = w
			if withMenu {
				c.setMenuOverlay(container.NewVBox(widget.NewLabel("File")))
			}

			red := canvas.NewRectangle(color.RGBA{R: 0xFF, A: 0xFF})
			red.SetMinSize(fyne.NewSize(10, 10))
			d := newDecoratedWindow(w, red)
			w.decorations = d

			sw := softwaredriver.NewTransparentCanvasWithPainter(softpainter.NewPainter())
			sw.SetPadded(false)
			sw.SetContent(d)
			sw.Resize(fyne.NewSize(400, 300))

			img := sw.Capture()
			pos := d.Position()
			size := d.Size()
			x := int(pos.X + size.Width/2)
			y := int(pos.Y + size.Height - decorationMargin - 3)
			r, g, b, a := img.At(x, y).RGBA()
			if a < 0xFFFF || r < 0xE000 || g > 0x1000 || b > 0x1000 {
				t.Fatalf("bottom pixel (%d,%d) is rgba(%04x,%04x,%04x,%04x), want opaque red: content does not reach the bottom", x, y, r, g, b, a)
			}
		})
	}
}

func TestDecoratedWindowFlatCoversAll(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	setDarkTestTheme(app)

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
	setDarkTestTheme(app)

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

	// A full screen window is kiosk material: no margin, no shadow and no title
	// bar, the content takes the whole surface.
	w.fullScreen = true
	d.Refresh()
	check("fullscreen", 0, 0)
	if d.titleBar.Visible() {
		t.Fatal("fullscreen: the title bar is still visible")
	}

	w.fullScreen = false
	d.Refresh()
	check("windowed", decorationMargin, decorationRadius)
	if !d.titleBar.Visible() {
		t.Fatal("windowed: the title bar is not visible")
	}
}

// TestDecoratedWindowFollowsFocus checks that the decorations react to the
// focus of the window: the title bar takes a shade of its own and the shadow
// keeps only half of its layers when the window is not active.
func TestDecoratedWindowFollowsFocus(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	setDarkTestTheme(app)

	w := &window{title: "Fyne-Enki", hasFocus: true}
	d := newDecoratedWindow(w, buildFakeAppContent())
	renderer := test.WidgetRenderer(d.shadow).(*decoratedShadowRenderer)

	// Lay the decorations out, as the canvas does before the window is shown.
	d.size = fyne.NewSize(900, 620)
	d.Refresh()

	focused := titleBarColor(true)
	inactive := titleBarColor(false)
	if focused == inactive {
		t.Fatal("the title bar has the same colour focused and unfocused")
	}
	// A focused window keeps the title bar on the window background; the chrome
	// surface only marks an inactive window.
	if want := theme.Color(theme.ColorNameBackground); focused != want {
		t.Fatalf("focused: title bar colour %v, want the window background %v", focused, want)
	}
	if want := theme.Color(theme.ColorNameMenuBackground); inactive != want {
		t.Fatalf("unfocused: title bar colour %v, want the menu background %v", inactive, want)
	}
	if d.titleBarBackground.FillColor != focused {
		t.Fatalf("focused: title bar %v, want %v", d.titleBarBackground.FillColor, focused)
	}
	if visible := countVisible(renderer.rects); visible != len(renderer.rects) {
		t.Fatalf("focused: %d of %d shadow layers, want all of them", visible, len(renderer.rects))
	}

	w.hasFocus = false
	d.Refresh()

	if d.titleBarBackground.FillColor != inactive {
		t.Fatalf("unfocused: title bar %v, want %v", d.titleBarBackground.FillColor, inactive)
	}
	if visible := countVisible(renderer.rects); visible*2 != len(renderer.rects) {
		t.Fatalf("unfocused: %d of %d shadow layers, want half of them", visible, len(renderer.rects))
	}
}

func countVisible(objects []*canvas.Rectangle) int {
	visible := 0
	for _, object := range objects {
		if object.Visible() {
			visible++
		}
	}
	return visible
}

// recordingPainter remembers the opaque areas the canvas asked for and ignores
// every other paint call: the geometry is what this test checks.
type recordingPainter struct {
	opaque []opaqueCall
}

type opaqueCall struct {
	pos    fyne.Position
	size   fyne.Size
	radius float32
}

var _ glpainter.Painter = (*recordingPainter)(nil)

func (*recordingPainter) Init()                                                                 {}
func (*recordingPainter) Capture(fyne.Canvas) image.Image                                       { return nil }
func (*recordingPainter) Clear()                                                                {}
func (*recordingPainter) Free(fyne.CanvasObject)                                                {}
func (*recordingPainter) MaxTextureSize() int                                                   { return 0 }
func (*recordingPainter) Paint(fyne.CanvasObject, fyne.Position, fyne.Size, *internal.ClipItem) {}
func (*recordingPainter) SetFrameBufferScale(float32)                                           {}
func (*recordingPainter) SetOutputSize(int, int)                                                {}
func (*recordingPainter) StartClipping(fyne.Position, fyne.Size)                                {}
func (*recordingPainter) StopClipping()                                                         {}
func (*recordingPainter) StartRoundedClip(fyne.Position, fyne.Size, float32) bool               { return true }
func (*recordingPainter) StopRoundedClip()                                                      {}

func (p *recordingPainter) PaintOpaque(pos fyne.Position, size fyne.Size, radius float32) {
	p.opaque = append(p.opaque, opaqueCall{pos, size, radius})
}

// TestDecoratedCanvasKeepsBodyOpaque checks that a frame ends with a request to
// mark the window body opaque: the surface is ARGB for the shadow, and a
// translucent backdrop must not let the desktop show through the window.
func TestDecoratedCanvasKeepsBodyOpaque(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	setDarkTestTheme(app)

	w := &window{title: "Fyne-Enki"}
	d := newDecoratedWindow(w, buildFakeAppContent())
	w.decorations = d

	painter := &recordingPainter{}
	c := newCanvas()
	c.context = w
	c.SetPainter(painter)
	c.SetPadded(false) // what the driver does for decorated windows
	c.SetContent(d)
	c.Resize(fyne.NewSize(900, 620))

	check := func(name string, wantPos fyne.Position, wantSize fyne.Size, wantRadius float32) {
		t.Helper()
		painter.opaque = nil
		c.paint(c.Size())

		if len(painter.opaque) != 1 {
			t.Fatalf("%s: %d opaque area(s), want 1", name, len(painter.opaque))
		}
		got := painter.opaque[0]
		if got.pos != wantPos || got.size != wantSize || got.radius != wantRadius {
			t.Fatalf("%s: opaque area %v %v radius %v, want %v %v radius %v",
				name, got.pos, got.size, got.radius, wantPos, wantSize, wantRadius)
		}
	}

	// The margin of a floating window holds the shadow and stays transparent.
	check("floating", fyne.NewPos(decorationMargin, decorationMargin),
		fyne.NewSize(900-2*decorationMargin, 620-2*decorationMargin), decorationRadius)

	// A maximized or tiled window fills the surface: there is no margin left.
	w.maximized = true
	d.Refresh()
	check("maximized", fyne.NewPos(0, 0), fyne.NewSize(900, 620), 0)

	w.maximized = false
	w.tiledEdges = 4
	d.Refresh()
	check("tiled", fyne.NewPos(0, 0), fyne.NewSize(900, 620), 0)
}
