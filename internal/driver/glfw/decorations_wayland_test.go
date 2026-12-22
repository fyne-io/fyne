//go:build !wasm && !test_web_driver

package glfw

import (
	"fmt"
	"image/color"
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	softwaredriver "fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/internal/build"
	softpainter "fyne.io/fyne/v2/internal/painter/software"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// enableWayland marks the runtime as Wayland for the decoration layout. The
// upstream default build selects Wayland at runtime, so the tests exercise the
// decorated paths without relying on the explicit wayland build tag.
func enableWayland(t *testing.T) {
	t.Helper()
	previous := build.IsWayland
	build.IsWayland = true
	t.Cleanup(func() { build.IsWayland = previous })
}

func TestWindowDecorationPolicyOnX11(t *testing.T) {
	previous := build.IsWayland
	build.IsWayland = false
	t.Cleanup(func() { build.IsWayland = previous })

	c := newCanvas()
	w := &window{title: "Fyne-Enki", canvas: c, decorate: true}
	c.context = w
	content := buildFakeAppContent()
	w.appContent = content

	if w.needsDecorations() {
		t.Fatal("X11 windows must keep system decorations, not Fyne client-side decorations")
	}
	if got := w.windowContent(); got != content {
		t.Fatal("X11 window content must not be wrapped in client-side decorations")
	}
}

func TestWindowDecorationPolicyOnWayland(t *testing.T) {
	enableWayland(t)

	tests := []struct {
		name     string
		decorate bool
		want     bool
	}{
		{name: "decorated window uses client-side decorations", decorate: true, want: true},
		{name: "undecorated window stays undecorated", decorate: false, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newCanvas()
			w := &window{title: "Fyne-Enki", canvas: c, decorate: tt.decorate}
			c.context = w
			content := buildFakeAppContent()
			w.appContent = content

			if got := w.needsDecorations(); got != tt.want {
				t.Fatalf("needsDecorations() = %t, want %t", got, tt.want)
			}
			if got := w.windowContent(); (got != content) != tt.want {
				t.Fatalf("windowContent() wrapped=%t, want %t", got != content, tt.want)
			}
		})
	}
}

// TestDecoratedWindowReservesMenuSpace checks that a main menu is laid out
// inside the decorated body instead of being drawn at the raw surface edge.
// Before this, the menu bar occupied the top of the canvas, so the decoration
// started below it: the top corners were square, the top shadow was missing and
// the bar was wider than the body.
func TestDecoratedWindowReservesMenuSpace(t *testing.T) {
	enableWayland(t)
	app := test.NewApp()
	defer test.NewApp()
	setDarkTestTheme(app)

	for _, withMenu := range []bool{true, false} {
		t.Run(fmt.Sprintf("menu=%t", withMenu), func(t *testing.T) {
			c := newCanvas()
			w := &window{title: "Fyne-Enki", canvas: c, decorate: true}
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
			innerHeight := d.body.Size().Height - d.titleBar.MinSize().Height - theme.Padding()
			if got := d.content.Position().Y + d.content.Size().Height; got != innerHeight {
				t.Fatalf("content bottom is at y=%v, want %v: it must reach the bottom of the body", got, innerHeight)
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

// TestDecoratedWindowContentReachesBottom renders the decorated body with
// an error-coloured content and checks the bottom edge of the opaque area. A
// VBox used to give the content its MinSize only, leaving a gap at the bottom;
// the content must fill the body whether a menu is present or not.
func TestDecoratedWindowContentReachesBottom(t *testing.T) {
	enableWayland(t)
	app := test.NewApp()
	defer test.NewApp()
	setDarkTestTheme(app)

	for _, withMenu := range []bool{true, false} {
		t.Run(fmt.Sprintf("menu=%t", withMenu), func(t *testing.T) {
			c := newCanvas()
			w := &window{title: "Fyne-Enki", canvas: c, decorate: true}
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

// TestWindowResizeAddsDecorationChrome checks that Window.Resize keeps its
// meaning (the application content size) when client-side decorations are
// active: the surface grows by the title bar, menu and shadow margin instead
// of shrinking the content.
func TestWindowResizeAddsDecorationChrome(t *testing.T) {
	enableWayland(t)
	app := test.NewApp()
	defer test.NewApp()
	setDarkTestTheme(app)

	for _, withMenu := range []bool{true, false} {
		t.Run(fmt.Sprintf("menu=%t", withMenu), func(t *testing.T) {
			c := newCanvas()
			w := &window{title: "Fyne-Enki", canvas: c, decorate: true}
			c.context = w
			content := canvas.NewRectangle(color.RGBA{R: 0xFF, A: 0xFF})
			content.SetMinSize(fyne.NewSize(100, 100))
			w.appContent = content
			if withMenu {
				c.setMenuOverlay(container.NewVBox(widget.NewLabel("File")))
			}

			d := newDecoratedWindow(w, content)
			w.decorations = d
			c.SetPadded(false)
			c.SetContent(d)

			chrome := w.decorationChrome()
			if withMenu && chrome.Height <= 0 {
				t.Fatal("menu decoration chrome has no height")
			}
			w.Resize(fyne.NewSize(640, 460))
			want := fyne.NewSize(640, 460).Add(chrome)
			// glCanvas.Resize rounds each dimension up at scale 1.
			want = fyne.NewSize(float32(math.Ceil(float64(want.Width))), float32(math.Ceil(float64(want.Height))))
			if c.Size() != want {
				t.Fatalf("canvas size = %v, want content 640x460 + chrome %v = %v", c.Size(), chrome, want)
			}
		})
	}
}
