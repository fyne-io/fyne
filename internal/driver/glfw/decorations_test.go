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
	for i := range 20 {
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
// focus of the window: the title bar background stays the same, the title text
// and buttons dim, and the shadow keeps only half of its layers when the
// window is not active.
func TestDecoratedWindowFollowsFocus(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	setDarkTestTheme(app)

	w := &window{title: "Fyne-Enki", hasFocus: true}
	d := newDecoratedWindow(w, buildFakeAppContent())
	renderer := test.WidgetRenderer(d.shadow).(*decoratedShadowRenderer)
	buttonRenderers := make([]*decoratedButtonRenderer, len(d.buttons))
	for i, button := range d.buttons {
		buttonRenderers[i] = test.WidgetRenderer(button).(*decoratedButtonRenderer)
	}

	// Lay the decorations out, as the canvas does before the window is shown.
	d.size = fyne.NewSize(900, 620)
	d.Refresh()

	background := theme.Color(theme.ColorNameBackground)
	if d.titleBarBackground.FillColor != background {
		t.Fatalf("focused: title bar %v, want the window background %v", d.titleBarBackground.FillColor, background)
	}
	if segment, ok := w.titleLabel.Segments[0].(*widget.TextSegment); !ok || segment.Style.ColorName != theme.ColorNameForeground {
		t.Fatalf("focused: title segment %#v, want foreground colour", w.titleLabel.Segments[0])
	}
	for i, button := range buttonRenderers {
		res, ok := button.icon.Resource.(fyne.ThemedResource)
		if !ok || res.ThemeColorName() != theme.ColorNameForeground {
			t.Fatalf("focused: button %d icon %v, want foreground colour", i, button.icon.Resource)
		}
	}
	if visible := countVisible(renderer.rects); visible != len(renderer.rects) {
		t.Fatalf("focused: %d of %d shadow layers, want all of them", visible, len(renderer.rects))
	}

	w.hasFocus = false
	d.Refresh()

	if d.titleBarBackground.FillColor != background {
		t.Fatalf("unfocused: title bar %v, want the window background %v", d.titleBarBackground.FillColor, background)
	}
	if segment, ok := w.titleLabel.Segments[0].(*widget.TextSegment); !ok || segment.Style.ColorName != theme.ColorNamePlaceHolder {
		t.Fatalf("unfocused: title segment %#v, want placeholder colour", w.titleLabel.Segments[0])
	}
	for i, button := range buttonRenderers {
		res, ok := button.icon.Resource.(fyne.ThemedResource)
		if !ok || res.ThemeColorName() != theme.ColorNamePlaceHolder {
			t.Fatalf("unfocused: button %d icon %v, want placeholder colour", i, button.icon.Resource)
		}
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
	events []paintEvent
}

type opaqueCall struct {
	pos    fyne.Position
	size   fyne.Size
	radius float32
}

type paintEvent struct {
	kind   string
	obj    fyne.CanvasObject
	pos    fyne.Position
	size   fyne.Size
	radius float32
}

var _ glpainter.Painter = (*recordingPainter)(nil)

func (*recordingPainter) Init()                           {}
func (*recordingPainter) Capture(fyne.Canvas) image.Image { return nil }
func (*recordingPainter) Clear()                          {}
func (*recordingPainter) Free(fyne.CanvasObject)          {}
func (*recordingPainter) MaxTextureSize() int             { return 0 }
func (p *recordingPainter) Paint(obj fyne.CanvasObject, pos fyne.Position, _ fyne.Size, _ *internal.ClipItem) {
	p.events = append(p.events, paintEvent{kind: "paint", obj: obj, pos: pos})
}
func (*recordingPainter) SetFrameBufferScale(float32)            {}
func (*recordingPainter) SetOutputSize(int, int)                 {}
func (*recordingPainter) StartClipping(fyne.Position, fyne.Size) {}
func (*recordingPainter) StopClipping()                          {}
func (p *recordingPainter) StartRoundedClip(pos fyne.Position, size fyne.Size, radius float32) bool {
	p.events = append(p.events, paintEvent{kind: "clip", pos: pos, size: size, radius: radius})
	return true
}

func (p *recordingPainter) StopRoundedClip() {
	p.events = append(p.events, paintEvent{kind: "unclip"})
}

func (p *recordingPainter) PaintOpaque(pos fyne.Position, size fyne.Size, radius float32) {
	p.opaque = append(p.opaque, opaqueCall{pos, size, radius})
}

// TestDecoratedCanvasClipsContentToBody checks that the application content is
// painted inside the rounded body. Without it, an opaque content background
// covers the bottom corners of the client-side decorated window.
func TestDecoratedCanvasClipsContentToBody(t *testing.T) {
	app := test.NewApp()
	defer test.NewApp()
	setDarkTestTheme(app)

	content := buildFakeAppContent()
	w := &window{title: "Fyne-Enki"}
	d := newDecoratedWindow(w, content)
	w.decorations = d

	painter := &recordingPainter{}
	c := newCanvas()
	c.context = w
	c.SetPainter(painter)
	c.SetPadded(false)
	c.SetContent(d)
	c.Resize(fyne.NewSize(900, 620))

	painter.events = nil
	c.paint(c.Size())
	clip, unclip, contentPaint := -1, -1, -1
	wantPos := fyne.NewPos(decorationMargin, decorationMargin)
	wantSize := fyne.NewSize(900-2*decorationMargin, 620-2*decorationMargin)
	for i, e := range painter.events {
		switch {
		case e.kind == "clip" && clip < 0 && e.pos == wantPos && e.size == wantSize && e.radius == decorationRadius:
			clip = i
		case e.kind == "unclip" && clip >= 0 && unclip < 0:
			unclip = i
		case e.kind == "paint" && e.obj == content:
			contentPaint = i
		}
	}
	if clip < 0 || contentPaint < 0 || unclip < 0 {
		t.Fatalf("not all events recorded: clip=%d paint=%d unclip=%d (events %v)", clip, contentPaint, unclip, painter.events)
	}
	if clip > contentPaint || contentPaint > unclip {
		t.Fatalf("content is not painted inside the rounded clip: clip=%d paint=%d unclip=%d", clip, contentPaint, unclip)
	}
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
