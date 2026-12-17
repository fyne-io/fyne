//go:build !no_glfw && !mobile

package glfw

import (
	"image/color"
	"net/url"
	"os"
	"runtime"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/internal/build"
	"fyne.io/fyne/v2/internal/cache"
	"fyne.io/fyne/v2/internal/scale"
	internalTest "fyne.io/fyne/v2/internal/test"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/go-gl/glfw/v3.4/glfw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var d = NewGLDriver().(*gLDriver)

func init() {
	runtime.LockOSThread()
}

// TestMain makes sure that our driver is running on the main thread.
// This must be done for some of our tests to function correctly.
func TestMain(m *testing.M) {
	if os.Getenv(quitBeforeRunEnv) != "" {
		d.Quit()
		d.Run()
		os.Exit(0)
	}

	d.init()

	waitForStart := make(chan struct{})
	go func() {
		// Wait for GLFW loop to be running (plus a moment in case of scheduling switches).
		// If we try to create windows before the context is created, this will fail with an exception.
		<-waitForStart
		time.Sleep(time.Millisecond * 100)

		initMainMenu()
		os.Exit(m.Run()) //revive:disable-line:redundant-test-main-exit
	}()

	master := createWindow("Master")
	master.SetOnClosed(func() {
		// we do not close, keeping the driver running
	})

	close(waitForStart) // Signal that execution can continue.
	d.Run()
}

func TestGLDriver_CreateWindow(t *testing.T) {
	w := createWindow("Test")

	assert.Equal(t, 1, w.viewport.GetAttrib(glfw.Decorated))
	assert.True(t, w.Padded())
	assert.False(t, w.centered)
}

func TestGLDriver_CreateWindow_EmptyTitle(t *testing.T) {
	w := createWindow("")
	assert.Equal(t, w.Title(), "Fyne Application")
}

func TestGLDriver_CreateSplashWindow(t *testing.T) {
	var w *window
	runOnMain(func() { // tests launch in a different context
		w = d.CreateSplashWindow().(*window)
		w.create()
	})

	// Verify that the glfw driver implements desktop.Driver.
	var driver fyne.Driver = d
	_, ok := driver.(desktop.Driver)
	assert.True(t, ok)

	assert.Equal(t, 0, w.viewport.GetAttrib(glfw.Decorated))
	assert.False(t, w.Padded())
	assert.True(t, w.centered)
}

func TestSystemScaleForWindow_XWayland(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "freebsd" && runtime.GOOS != "openbsd" && runtime.GOOS != "netbsd" {
		t.Skip("XWayland is only relevant on Linux/BSD")
	}
	if build.IsWayland {
		t.Skip("XWayland detection only applies on the X11 GLFW platform")
	}

	w := createWindow("Test")
	defer w.Close()

	dev := &glDevice{}

	oldVal, oldSet := os.LookupEnv("WAYLAND_DISPLAY")
	defer func() {
		if oldSet {
			os.Setenv("WAYLAND_DISPLAY", oldVal)
		} else {
			os.Unsetenv("WAYLAND_DISPLAY")
		}
	}()

	os.Unsetenv("WAYLAND_DISPLAY")
	runOnMain(func() {
		assert.Equal(t, scaleAuto, dev.SystemScaleForWindow(w.window),
			"without WAYLAND_DISPLAY set, should use scaleAuto (physical DPI detection)")
	})

	os.Setenv("WAYLAND_DISPLAY", "wayland-0")
	runOnMain(func() {
		assert.NotEqual(t, scaleAuto, dev.SystemScaleForWindow(w.window),
			"with WAYLAND_DISPLAY set, should use GetContentScale() not scaleAuto")
	})
}

func TestWindow_MinSize_Fixed(t *testing.T) {
	w := createWindowWithResizeCallback("Test")
	r := canvas.NewRectangle(color.White)
	minSize := fyne.NewSize(100, 100)
	minSizePlusPadding := minSize.AddWidthHeight(theme.Padding()*2, theme.Padding()*2)
	r.SetMinSize(minSize)
	w.SetContent(r)
	w.SetFixedSize(true)
	assertCanvasSize(t, w, minSizePlusPadding)

	w = createWindow("Test")
	runOnMain(func() {
		r.SetMinSize(fyne.NewSize(100, 100))
	})
	w.SetFixedSize(true)
	w.SetContent(r)
	assertCanvasSize(t, w, minSizePlusPadding)
}

func TestWindow_MinSize_Oversized(t *testing.T) {
	assert.Equal(t, 16384, maxWindowSize(0, 1))
	assert.Equal(t, 8192, maxWindowSize(8192, 1))
	assert.Equal(t, 32767, maxWindowSize(65536, 1))
	assert.Equal(t, 8192, maxWindowSize(16384, 2))

	w := createWindow("Test")
	r := canvas.NewRectangle(color.White)
	r.SetMinSize(fyne.NewSize(100_000, 100))
	w.SetContent(r)

	width, height := w.minSizeOnScreen()
	assert.LessOrEqual(t, width, 32767)
	assert.Less(t, height, 1000)
}

func TestWindow_ToggleMainMenuByKeyboard(t *testing.T) {
	w := createWindow("Test")
	c := w.Canvas()
	m := fyne.NewMainMenu(fyne.NewMenu("File"), fyne.NewMenu("Edit"), fyne.NewMenu("Help"))
	menuBar := buildMenuOverlay(m, w.window).(*MenuBar)
	c.setMenuOverlay(menuBar)
	w.SetContent(canvas.NewRectangle(color.Black))

	altPressingMod := glfw.ModAlt
	altReleasingMod := glfw.ModifierKey(0)
	// Simulate known issue with GLFW inconsistency https://github.com/glfw/glfw/issues/1630
	if runtime.GOOS == "linux" {
		altPressingMod = 0
		altReleasingMod = glfw.ModAlt
	}

	require.False(t, menuBar.IsActive())
	t.Run("toggle via left Alt", func(t *testing.T) {
		w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Press, altPressingMod)
		assert.False(t, menuBar.IsActive())
		w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Release, altReleasingMod)
		assert.True(t, menuBar.IsActive())

		w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Press, altPressingMod)
		assert.True(t, menuBar.IsActive())
		w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Release, altReleasingMod)
		assert.False(t, menuBar.IsActive())
	})

	require.False(t, menuBar.IsActive())
	t.Run("toggle via right Alt", func(t *testing.T) {
		w.keyPressed(w.viewport, glfw.KeyRightAlt, 0, glfw.Press, altPressingMod)
		assert.False(t, menuBar.IsActive())
		w.keyPressed(w.viewport, glfw.KeyRightAlt, 0, glfw.Release, altReleasingMod)
		assert.True(t, menuBar.IsActive())

		w.keyPressed(w.viewport, glfw.KeyRightAlt, 0, glfw.Press, altPressingMod)
		assert.True(t, menuBar.IsActive())
		w.keyPressed(w.viewport, glfw.KeyRightAlt, 0, glfw.Release, altReleasingMod)
		assert.False(t, menuBar.IsActive())
	})

	require.False(t, menuBar.IsActive())
	t.Run("press non-special key after pressing Alt and release it before releasing Alt", func(t *testing.T) {
		w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Press, altPressingMod)
		assert.False(t, menuBar.IsActive())
		w.keyPressed(w.viewport, glfw.KeyA, 0, glfw.Press, glfw.ModAlt)
		w.keyPressed(w.viewport, glfw.KeyA, 0, glfw.Release, glfw.ModAlt)
		w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Release, altReleasingMod)
		assert.False(t, menuBar.IsActive())
	})

	for name, tt := range map[string]struct {
		key glfw.Key
		mod glfw.ModifierKey
	}{
		"left shift":    {key: glfw.KeyLeftShift, mod: glfw.ModShift},
		"right shift":   {key: glfw.KeyRightShift, mod: glfw.ModShift},
		"left control":  {key: glfw.KeyLeftControl, mod: glfw.ModControl},
		"right control": {key: glfw.KeyRightControl, mod: glfw.ModControl},
		"left super":    {key: glfw.KeyLeftSuper, mod: glfw.ModSuper},
		"right super":   {key: glfw.KeyRightSuper, mod: glfw.ModSuper},
	} {
		require.False(t, menuBar.IsActive())
		t.Run("press and release "+name+" after pressing Alt and before releasing it", func(t *testing.T) {
			w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Press, altPressingMod)
			assert.False(t, menuBar.IsActive())
			w.keyPressed(w.viewport, tt.key, 0, glfw.Press, glfw.ModAlt|tt.mod)
			w.keyPressed(w.viewport, tt.key, 0, glfw.Release, glfw.ModAlt)
			w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Release, altReleasingMod)
			assert.False(t, menuBar.IsActive())
		})

		require.False(t, menuBar.IsActive())
		t.Run("press "+name+" before pressing Alt and release it before releasing Alt", func(t *testing.T) {
			w.keyPressed(w.viewport, tt.key, 0, glfw.Press, tt.mod)
			w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Press, tt.mod|altPressingMod)
			assert.False(t, menuBar.IsActive())
			w.keyPressed(w.viewport, tt.key, 0, glfw.Release, glfw.ModAlt)
			w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Release, altReleasingMod)
			assert.False(t, menuBar.IsActive())
		})

		require.False(t, menuBar.IsActive())
		t.Run("press "+name+" after pressing Alt and release it after releasing Alt", func(t *testing.T) {
			w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Press, altPressingMod)
			assert.False(t, menuBar.IsActive())
			w.keyPressed(w.viewport, tt.key, 0, glfw.Press, glfw.ModAlt|tt.mod)
			w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Release, altReleasingMod|tt.mod)
			w.keyPressed(w.viewport, tt.key, 0, glfw.Release, 0)
			assert.False(t, menuBar.IsActive())
		})

		require.False(t, menuBar.IsActive())
		t.Run("press "+name+" before pressing Alt and release it after releasing Alt", func(t *testing.T) {
			w.keyPressed(w.viewport, tt.key, 0, glfw.Press, tt.mod)
			w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Press, tt.mod|altPressingMod)
			assert.False(t, menuBar.IsActive())
			w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Release, tt.mod|altReleasingMod)
			w.keyPressed(w.viewport, tt.key, 0, glfw.Release, 0)
			assert.False(t, menuBar.IsActive())
		})
	}

	require.False(t, menuBar.IsActive())
	t.Run("toggle via Escape", func(t *testing.T) {
		w.keyPressed(w.viewport, glfw.KeyEscape, 0, glfw.Press, 0)
		assert.False(t, menuBar.IsActive())
		w.keyPressed(w.viewport, glfw.KeyEscape, 0, glfw.Release, 0)
		assert.False(t, menuBar.IsActive(), "Escape does not activate the menu")

		c.ToggleMenu()
		require.True(t, menuBar.IsActive())

		w.keyPressed(w.viewport, glfw.KeyEscape, 0, glfw.Press, 0)
		assert.True(t, menuBar.IsActive())
		w.keyPressed(w.viewport, glfw.KeyEscape, 0, glfw.Release, 0)
		assert.False(t, menuBar.IsActive())
	})

	t.Run("when canvas has no menu", func(*testing.T) {
		w = createWindow("Test")
		w.SetContent(canvas.NewRectangle(color.Black))

		w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Press, altPressingMod)
		w.keyPressed(w.viewport, glfw.KeyLeftAlt, 0, glfw.Release, altReleasingMod)
		// does not crash :)
	})
}

func TestWindow_Cursor(t *testing.T) {
	w := createWindow("Test")
	e := widget.NewEntry()
	u, _ := url.Parse("https://testing.fyne")
	h := widget.NewHyperlink("Testing", u)
	b := widget.NewButton("Test", nil)

	w.SetContent(container.NewVBox(e, h, b))
	repaintWindow(w)
	ensureCanvasSize(t, w, fyne.NewSize(72, 123))
	runOnMain(func() {
		w.moveMouse(10, float64(e.Position().Y+10))
		textCursor := desktop.TextCursor
		assert.Equal(t, textCursor, w.cursor)
	})

	/*
		// See fyne-io/fyne/issues/4513 - Hyperlink doesn't update its cursor type until
		// mouse moves are processed in the event queue
			w.mouseMoved(w.viewport, float64(h.Position().X+10), float64(h.Position().Y+10))
			pointerCursor := desktop.PointerCursor
			assert.Equal(t, pointerCursor, w.cursor)
	*/
	runOnMain(func() {
		w.moveMouse(10, float64(b.Position().Y+10))
		defaultCursor := desktop.DefaultCursor
		assert.Equal(t, defaultCursor, w.cursor)
	})
}

func TestWindow_CursorUnderInnerWindow(t *testing.T) {
	w := createWindow("Test")
	e := widget.NewEntry()
	iw := container.NewInnerWindow("Inner", widget.NewLabel("Content"))

	w.SetContent(container.NewStack(e, iw))
	repaintWindow(w)
	runOnMain(func() {
		w.moveMouse(float64(iw.Size().Width/2), float64(iw.Size().Height/2))
		assert.Equal(t, desktop.Cursor(desktop.DefaultCursor), w.cursor)
	})
}

func TestWindow_HandleHoverable(t *testing.T) {
	w := createWindow("Test")
	h1 := &hoverableObject{Rectangle: canvas.NewRectangle(color.White)}
	h1.SetMinSize(fyne.NewSize(10, 10))
	h2 := &hoverableObject{Rectangle: canvas.NewRectangle(color.Black)}
	h2.SetMinSize(fyne.NewSize(10, 10))
	w.SetContent(container.NewHBox(h1, h2))
	w.Resize(fyne.NewSize(30, 20))

	repaintWindow(w)
	runOnMain(func() {
		require.Equal(t, fyne.NewPos(0, 0), h1.Position())
		require.Equal(t, fyne.NewPos(14, 0), h2.Position())
	})

	runOnMain(func() {
		w.moveMouse(9, 9)
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(5, 5),
			AbsolutePosition: fyne.NewPos(9, 9),
		}}, h1.popMouseInEvent())
		assert.Nil(t, h1.popMouseMovedEvent())
		assert.Nil(t, h1.popMouseOutEvent())

		w.moveMouse(9, 8)
		assert.Nil(t, h1.popMouseInEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(5, 4),
			AbsolutePosition: fyne.NewPos(9, 8),
		}}, h1.popMouseMovedEvent())
		assert.Nil(t, h1.popMouseOutEvent())

		w.moveMouse(23, 11)
		assert.Nil(t, h1.popMouseInEvent())
		assert.Nil(t, h1.popMouseMovedEvent())
		assert.NotNil(t, h1.popMouseOutEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(5, 7),
			AbsolutePosition: fyne.NewPos(23, 11),
		}}, h2.popMouseInEvent())
		assert.Nil(t, h2.popMouseMovedEvent())
		assert.Nil(t, h2.popMouseOutEvent())

		w.moveMouse(23, 10)
		assert.Nil(t, h2.popMouseInEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(5, 6),
			AbsolutePosition: fyne.NewPos(23, 10),
		}}, h2.popMouseMovedEvent())
		assert.Nil(t, h2.popMouseOutEvent())
	})
}

func TestWindow_HandleOutsideHoverableObject(t *testing.T) {
	w := createWindow("Test")
	runOnMain(func() {
		test.ApplyTheme(t, internalTest.DarkTheme(theme.DefaultTheme()))
	})
	l := widget.NewList(
		func() int { return 2 },
		func() fyne.CanvasObject { return widget.NewEntry() },
		func(widget.ListItemID, fyne.CanvasObject) {},
	)
	runOnMain(func() {
		l.Resize(fyne.NewSize(200, 300))
	})
	w.SetContent(l)
	w.SetFixedSize(true)
	ensureCanvasSize(t, w, fyne.NewSize(45, 44))
	w.Resize(fyne.NewSize(200, 300))
	repaintWindow(w)
	ensureCanvasSize(t, w, fyne.NewSize(200, 300))
	repaintWindow(w)

	runOnMain(func() {
		w.moveMouse(15, 48)
	})
	repaintWindow(w)
	assert.NotNil(t, w.mouseOver)
	test.AssertRendersToMarkup(t, "windows_hover_object.xml", w.Canvas())

	runOnMain(func() {
		w.moveMouse(42, 48)
	})
	repaintWindow(w)
	assert.NotNil(t, w.mouseOver)
	test.AssertRendersToMarkup(t, "windows_hover_object.xml", w.Canvas())

	runOnMain(func() {
		w.moveMouse(42, 100)
	})
	repaintWindow(w)
	assert.Nil(t, w.mouseOver)
	test.AssertRendersToMarkup(t, "windows_no_hover_outside_object.xml", w.Canvas())
}

func TestWindow_HandleDragging(t *testing.T) {
	w := createWindow("Test")
	d1 := &draggableObject{Rectangle: canvas.NewRectangle(color.White)}
	d1.SetMinSize(fyne.NewSize(10, 10))
	d2 := &draggableObject{Rectangle: canvas.NewRectangle(color.Black)}
	d2.SetMinSize(fyne.NewSize(10, 10))
	w.SetContent(container.NewHBox(d1, d2))

	repaintWindow(w)
	runOnMain(func() {
		require.Equal(t, fyne.NewPos(0, 0), d1.Position())
		require.Equal(t, fyne.NewPos(14, 0), d2.Position())

		// no drag event in simple move
		w.moveMouse(9, 9)
		assert.Nil(t, d1.popDragEvent())
		assert.Nil(t, d2.popDragEvent())

		// no drag event on secondary mouseDown
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Press, 0)
		assert.Nil(t, d1.popDragEvent())
		assert.Nil(t, d2.popDragEvent())

		// no drag start and no drag event with pressed secondary mouse button
		w.moveMouse(8, 8)
		assert.Nil(t, d1.popDragEvent())
		assert.Nil(t, d2.popDragEvent())

		// no drag end event on secondary mouseUp
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Release, 0)
		assert.Nil(t, d1.popDragEndEvent())
		assert.Nil(t, d2.popDragEndEvent())

		// no drag event in simple move
		w.moveMouse(9, 9)
		assert.Nil(t, d1.popDragEvent())
		assert.Nil(t, d2.popDragEvent())

		// no drag event on secondary mouseDown
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Press, 0)
		assert.Nil(t, d1.popDragEvent())
		assert.Nil(t, d2.popDragEvent())

		// no drag start and no drag event with pressed secondary mouse button
		w.moveMouse(8, 8)
		assert.Nil(t, d1.popDragEvent())
		assert.Nil(t, d2.popDragEvent())

		// no drag end event on secondary mouseUp
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Release, 0)
		assert.Nil(t, d1.popDragEndEvent())
		assert.Nil(t, d2.popDragEndEvent())

		// no drag event in simple move
		w.moveMouse(10, 10)
		assert.Nil(t, d1.popDragEvent())
		assert.Nil(t, d2.popDragEvent())

		// no drag event on mouseDown
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		assert.Nil(t, d1.popDragEvent())
		assert.Nil(t, d2.popDragEvent())

		// drag start and drag event with pressed mouse button
		w.moveMouse(8, 8)
		assert.Equal(
			t,
			&fyne.DragEvent{
				PointEvent: fyne.PointEvent{
					Position:         fyne.NewPos(4, 4),
					AbsolutePosition: fyne.NewPos(8, 8),
				},
				Dragged: fyne.NewDelta(-2, -2),
			},
			d1.popDragEvent(),
		)
		assert.Nil(t, d1.popDragEndEvent())
		assert.Nil(t, d2.popDragEvent())

		// drag event going outside the widget's area
		w.moveMouse(16, 8)
		assert.Equal(
			t,
			&fyne.DragEvent{
				PointEvent: fyne.PointEvent{
					Position:         fyne.NewPos(12, 4),
					AbsolutePosition: fyne.NewPos(16, 8),
				},
				Dragged: fyne.NewDelta(8, 0),
			},
			d1.popDragEvent(),
		)
		assert.Nil(t, d1.popDragEndEvent())
		assert.Nil(t, d2.popDragEvent())

		// drag event entering a _different_ widget's area still for the widget dragged initially
		w.moveMouse(22, 6)
		assert.Equal(
			t,
			&fyne.DragEvent{
				PointEvent: fyne.PointEvent{
					Position:         fyne.NewPos(18, 2),
					AbsolutePosition: fyne.NewPos(22, 6),
				},
				Dragged: fyne.NewDelta(6, -2),
			},
			d1.popDragEvent(),
		)
		assert.Nil(t, d2.popDragEvent())

		// drag end event on mouseUp
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
		assert.Nil(t, d1.popDragEvent())
		assert.NotNil(t, d1.popDragEndEvent())
		assert.Nil(t, d2.popDragEvent())

		// no drag event on further mouse move
		w.moveMouse(22, 6)
		assert.Nil(t, d1.popDragEvent())
		assert.Nil(t, d2.popDragEvent())

		// no drag event on mouseDown
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		assert.Nil(t, d1.popDragEvent())
		assert.Nil(t, d2.popDragEvent())

		// drag event for other widget
		w.moveMouse(26, 9)
		assert.Nil(t, d1.popDragEvent())
		assert.Equal(
			t,
			&fyne.DragEvent{
				PointEvent: fyne.PointEvent{
					Position:         fyne.NewPos(8, 5),
					AbsolutePosition: fyne.NewPos(26, 9),
				},
				Dragged: fyne.NewDelta(4, 3),
			},
			d2.popDragEvent(),
		)
	})
}

func TestWindow_DragObjectThatMoves(t *testing.T) {
	w := createWindow("Test")
	d1 := &draggableObject{Rectangle: canvas.NewRectangle(color.White)}
	d1.SetMinSize(fyne.NewSize(20, 20))
	w.SetContent(container.NewHBox(d1))

	repaintWindow(w)
	runOnMain(func() {
		require.Equal(t, fyne.NewPos(0, 0), d1.Position())

		// drag -1,-1
		w.moveMouse(12, 12)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.moveMouse(10, 10)
		assert.Equal(
			t,
			&fyne.DragEvent{
				PointEvent: fyne.PointEvent{
					Position:         fyne.NewPos(6, 6),
					AbsolutePosition: fyne.NewPos(10, 10),
				},
				Dragged: fyne.NewDelta(-2, -2),
			},
			d1.popDragEvent(),
		)
		assert.Nil(t, d1.popDragEndEvent())

		// element follows
		d1.Move(fyne.NewPos(-1, -1))

		// drag again -> position is relative to new element position
		w.moveMouse(12, 12)
		assert.Equal(
			t,
			&fyne.DragEvent{
				PointEvent: fyne.PointEvent{
					Position:         fyne.NewPos(9, 9),
					AbsolutePosition: fyne.NewPos(12, 12),
				},
				Dragged: fyne.NewDelta(2, 2),
			},
			d1.popDragEvent(),
		)
	})
}

func TestWindow_DragIntoNewObjectKeepingFocus(t *testing.T) {
	w := createWindow("Test")
	d1 := &draggableMouseableObject{Rectangle: canvas.NewRectangle(color.White)}
	d1.SetMinSize(fyne.NewSize(20, 20))
	d2 := &draggableMouseableObject{Rectangle: canvas.NewRectangle(color.White)}
	d2.SetMinSize(fyne.NewSize(20, 20))
	w.SetContent(container.NewHBox(d1, d2))

	repaintWindow(w)
	runOnMain(func() {
		require.Equal(t, fyne.NewPos(0, 0), d1.Position())

		// drag from d1 into d2
		w.moveMouse(11, 11)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.moveMouse(21, 11)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		// we should only have 2 mouse events on d1
		assert.Equal(
			t,
			&desktop.MouseEvent{
				PointEvent: fyne.PointEvent{Position: fyne.NewPos(7, 7), AbsolutePosition: fyne.NewPos(11, 11)},
				Button:     desktop.MouseButtonPrimary,
			},
			d1.popMouseEvent(),
		)
		assert.Equal(
			t,
			&desktop.MouseEvent{
				PointEvent: fyne.PointEvent{Position: fyne.NewPos(17, 7), AbsolutePosition: fyne.NewPos(21, 11)},
				Button:     desktop.MouseButtonPrimary,
			},
			d1.popMouseEvent(),
		)
		assert.Nil(t, d1.popMouseEvent())

		// we should have no mouse events on d2
		assert.Nil(t, d2.popMouseEvent())
	})
}

func TestWindow_NoDragAfterPressOutsideObject(t *testing.T) {
	w := createWindow("Test")
	r := canvas.NewRectangle(color.Black)
	r.SetMinSize(fyne.NewSize(20, 20))
	d := &draggableObject{Rectangle: canvas.NewRectangle(color.White)}
	d.SetMinSize(fyne.NewSize(20, 20))
	w.SetContent(container.NewHBox(r, d))

	repaintWindow(w)
	runOnMain(func() {
		require.Equal(t, fyne.NewPos(24, 0), d.Position())

		w.moveMouse(10, 10)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.moveMouse(32, 10)
		w.moveMouse(34, 10)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
	})
}

func TestWindow_NoDragEndWithoutDraggedEvent(t *testing.T) {
	w := createWindow("Test")
	do := &draggableMouseableObject{Rectangle: canvas.NewRectangle(color.White)}
	do.SetMinSize(fyne.NewSize(10, 10))
	w.SetContent(do)

	repaintWindow(w)

	runOnMain(func() {
		require.Equal(t, fyne.NewPos(4, 4), do.Position())

		w.moveMouse(9, 9)
		// mouse down (potential drag)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		// mouse release without move (not really a drag)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		assert.Nil(t, do.popDragEvent(), "no drag event without move")
		assert.Nil(t, do.popDragEndEvent(), "no drag end event without drag event")
	})
}

func TestWindow_HoverableOnDragging(t *testing.T) {
	w := createWindow("Test")
	dh := &draggableHoverableObject{Rectangle: canvas.NewRectangle(color.White)}
	c := container.NewWithoutLayout(dh)
	dh.Resize(fyne.NewSize(20, 20))
	w.SetContent(c)

	repaintWindow(w)

	runOnMain(func() {
		w.moveMouse(10, 10)
		assert.Equal(
			t,
			&desktop.MouseEvent{PointEvent: fyne.PointEvent{
				Position:         fyne.NewPos(6, 6),
				AbsolutePosition: fyne.NewPos(10, 10),
			}},
			dh.popMouseInEvent(),
		)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.moveMouse(12, 12)
		assert.Equal(
			t,
			&fyne.DragEvent{
				PointEvent: fyne.PointEvent{
					Position:         fyne.NewPos(8, 8),
					AbsolutePosition: fyne.NewPos(12, 12),
				},
				Dragged: fyne.NewDelta(2, 2),
			},
			dh.popDragEvent(),
		)

		// drag event going outside the widget's area
		w.moveMouse(20, 12)
		assert.Equal(
			t,
			&fyne.DragEvent{
				PointEvent: fyne.PointEvent{
					Position:         fyne.NewPos(16, 8),
					AbsolutePosition: fyne.NewPos(20, 12),
				},
				Dragged: fyne.NewDelta(8, 0),
			},
			dh.popDragEvent(),
		)
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())

		// drag event going inside the widget's area again
		w.moveMouse(12, 12)
		assert.Equal(
			t,
			&fyne.DragEvent{
				PointEvent: fyne.PointEvent{
					Position:         fyne.NewPos(8, 8),
					AbsolutePosition: fyne.NewPos(12, 12),
				},
				Dragged: fyne.NewDelta(-8, 0),
			},
			dh.popDragEvent(),
		)
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())

		// no hover events on end of drag event
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())

		// mouseOut on mouse release after dragging out of area
		w.moveMouse(12, 12)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.moveMouse(28, 12) // outside the 20x20 object
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
		assert.NotNil(t, dh.popMouseOutEvent())
	})
}

func TestWindow_HoverableUnderDraggable(t *testing.T) {
	w := createWindow("Test")
	h := &hoverableObject{Rectangle: canvas.NewRectangle(color.White)}
	d := &draggableObject{Rectangle: canvas.NewRectangle(color.White)}
	dh := &draggableHoverableObject{Rectangle: canvas.NewRectangle(color.White)}

	c := container.NewWithoutLayout(h, d, dh)
	h.Resize(fyne.NewSize(50, 50))
	h.Move(fyne.NewPos(0, 0))
	d.Resize(fyne.NewSize(30, 30))
	d.Move(fyne.NewPos(10, 10))
	dh.Resize(fyne.NewSize(10, 10))
	dh.Move(fyne.NewPos(20, 20))

	w.SetContent(c)

	repaintWindow(w)

	// 1. move over to hoverableObject and verify
	//  - mouseIn received by hoverableObject
	//  - no events by draggableObject
	//  - no events by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(7, 7)
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(3, 3),
			AbsolutePosition: fyne.NewPos(7, 7),
		}}, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 1.a test for drag in non-draggable
	//  - move in hoverableObject
	//  - no events by draggableObject
	//  - no events by draggableHoverableObject
	runOnMain(func() {
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.moveMouse(8, 8)
		assert.Nil(t, h.popMouseInEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(4, 4),
			AbsolutePosition: fyne.NewPos(8, 8),
		}, Button: 1, Modifier: 0}, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
	})

	// 2. move over to draggableObject and verify
	//  - mouseMoved by hoverableObject
	//  - no events by draggableObject
	//  - no events by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(16, 16)
		assert.Nil(t, h.popMouseInEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(12, 12),
			AbsolutePosition: fyne.NewPos(16, 16),
		}}, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 2.a test for drag in draggable
	//  - move in hoverableObject
	//  - drag begin by draggableObject
	//  - no events by draggableHoverableObject
	runOnMain(func() {
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.moveMouse(18, 18)
		assert.Nil(t, h.popMouseInEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(14, 14),
			AbsolutePosition: fyne.NewPos(18, 18),
		}, Button: 1, Modifier: 0}, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Equal(t, &fyne.DragEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(4, 4),
			AbsolutePosition: fyne.NewPos(18, 18),
		}, Dragged: fyne.NewDelta(2, 2)}, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 2.b drag end
	//  - no events by hoverableObject
	//  - drag end by draggableObject
	//  - no events by draggableHoverableObject
	runOnMain(func() {
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
		assert.Nil(t, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.NotNil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 3. move to draggableHoverableObject and verify
	// - mouseOut received by hoverableObject
	// - no events by draggableObject
	// - mouseIn by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(27, 27)
		assert.Nil(t, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.NotNil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(3, 3),
			AbsolutePosition: fyne.NewPos(27, 27),
		}}, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 4. move over to draggableObject and verify
	// - mouseIn received by hoverableObject
	// - no events by draggableObject
	// - mouseOut by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(37, 37)
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(33, 33),
			AbsolutePosition: fyne.NewPos(37, 37),
		}}, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.NotNil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 5. move to hoverableObject and verify
	//  - mouseMoved by hoverableObject
	//  - no events by draggableObject
	//  - no events by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(47, 47)
		assert.Nil(t, h.popMouseInEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(43, 43),
			AbsolutePosition: fyne.NewPos(47, 47),
		}}, h.popMouseMovedEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 6. move outside hoverableObject and verify
	//  - mouseOut by hoverableObject
	//  - no events by draggableObject
	//  - no events by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(57, 57)
		assert.Nil(t, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.NotNil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})
}

func TestWindow_HoverableUnderDraggable_DragAcross(t *testing.T) {
	w := createWindow("Test")
	h := &hoverableObject{Rectangle: canvas.NewRectangle(color.White)}
	d := &draggableObject{Rectangle: canvas.NewRectangle(color.White)}
	dh := &draggableHoverableObject{Rectangle: canvas.NewRectangle(color.White)}

	c := container.NewWithoutLayout(h, d, dh)
	h.Resize(fyne.NewSize(50, 50))
	h.Move(fyne.NewPos(0, 0))
	d.Resize(fyne.NewSize(30, 30))
	d.Move(fyne.NewPos(10, 10))
	dh.Resize(fyne.NewSize(10, 10))
	dh.Move(fyne.NewPos(20, 20))

	w.SetContent(c)
	repaintWindow(w)

	// 1. drag across hoverable
	//  - mouseIn by hoverableObject
	//  - no events by draggableObject
	//  - no events by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(16, 16)
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(12, 12),
			AbsolutePosition: fyne.NewPos(16, 16),
		}}, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 2 start drag in draggable
	//  - move in hoverableObject
	//  - drag begin by draggableObject
	//  - no events by draggableHoverableObject
	runOnMain(func() {
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.moveMouse(18, 18)
		assert.Nil(t, h.popMouseInEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(14, 14),
			AbsolutePosition: fyne.NewPos(18, 18),
		}, Button: 1, Modifier: 0}, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Equal(t, &fyne.DragEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(4, 4),
			AbsolutePosition: fyne.NewPos(18, 18),
		}, Dragged: fyne.NewDelta(2, 2)}, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 3 drag to draggable+hoverable
	//  - moveOut hoverableObject
	//  - drag events by draggableObject
	//  - moveIn by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(27, 27)
		assert.Nil(t, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.NotNil(t, h.popMouseOutEvent())
		assert.Equal(t, &fyne.DragEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(13, 13),
			AbsolutePosition: fyne.NewPos(27, 27),
		}, Dragged: fyne.NewDelta(9, 9)}, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(3, 3),
			AbsolutePosition: fyne.NewPos(27, 27),
		}, Button: 1, Modifier: 0}, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 4 move over to draggableObject and verify
	// - mouseIn received by hoverableObject
	// - drag event by draggableObject
	// - mouseOut by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(37, 37)
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(33, 33),
			AbsolutePosition: fyne.NewPos(37, 37),
		}, Button: 1, Modifier: 0}, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Equal(t, &fyne.DragEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(23, 23),
			AbsolutePosition: fyne.NewPos(37, 37),
		}, Dragged: fyne.NewDelta(10, 10)}, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.NotNil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 5 drag end
	//  - no events by hoverableObject
	//  - drag end by draggableObject
	//  - no events by draggableHoverableObject
	runOnMain(func() {
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
		assert.Nil(t, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.NotNil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})
}

func TestWindow_HoverableUnderDraggable_Drag_draggableHoverable(t *testing.T) {
	w := createWindow("Test")
	h := &hoverableObject{Rectangle: canvas.NewRectangle(color.White)}
	d := &draggableObject{Rectangle: canvas.NewRectangle(color.White)}
	dh := &draggableHoverableObject{Rectangle: canvas.NewRectangle(color.White)}

	c := container.NewWithoutLayout(h, d, dh)
	h.Resize(fyne.NewSize(50, 50))
	h.Move(fyne.NewPos(0, 0))
	d.Resize(fyne.NewSize(30, 30))
	d.Move(fyne.NewPos(10, 10))
	dh.Resize(fyne.NewSize(10, 10))
	dh.Move(fyne.NewPos(20, 20))

	w.SetContent(c)
	repaintWindow(w)

	// 1. drag of draggableHoverable
	//  - no event by hoverableObject
	//  - no event by draggableObject
	//  - moveIn event by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(28, 28)
		assert.Nil(t, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(4, 4),
			AbsolutePosition: fyne.NewPos(28, 28),
		}}, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 2. start drag in draggableHoverable
	//  - no events by hoverableObject
	//  - no events by draggableObject
	//  - drag begin by draggableHoverableObject
	runOnMain(func() {
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.moveMouse(30, 30)
		assert.Nil(t, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Equal(t, &fyne.DragEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(6, 6),
			AbsolutePosition: fyne.NewPos(30, 30),
		}, Dragged: fyne.NewDelta(2, 2)}, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 3. drag to hoverable
	//  - moveIn by hoverableObject
	//  - no events by draggableObject
	//  - drag and moveOut by draggableHoverableObject
	runOnMain(func() {
		w.moveMouse(47, 47)
		assert.Equal(t, &desktop.MouseEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(43, 43),
			AbsolutePosition: fyne.NewPos(47, 47),
		}, Button: 1, Modifier: 0}, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.NotNil(t, dh.popMouseOutEvent())
		assert.Equal(t, &fyne.DragEvent{PointEvent: fyne.PointEvent{
			Position:         fyne.NewPos(23, 23),
			AbsolutePosition: fyne.NewPos(47, 47),
		}, Dragged: fyne.NewDelta(17, 17)}, dh.popDragEvent())
		assert.Nil(t, dh.popDragEndEvent())
	})

	// 4. drag end
	//  - no events by hoverableObject
	//  - no events by draggableObject
	//  - drag end by draggableHoverableObject
	runOnMain(func() {
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
		assert.Nil(t, h.popMouseInEvent())
		assert.Nil(t, h.popMouseMovedEvent())
		assert.Nil(t, h.popMouseOutEvent())
		assert.Nil(t, d.popDragEvent())
		assert.Nil(t, d.popDragEndEvent())
		assert.Nil(t, dh.popMouseInEvent())
		assert.Nil(t, dh.popMouseMovedEvent())
		assert.Nil(t, dh.popMouseOutEvent())
		assert.Nil(t, dh.popDragEvent())
		assert.NotNil(t, dh.popDragEndEvent())
	})
}

func TestWindow_DragEndWithoutTappedEvent(t *testing.T) {
	w := createWindow("Test")
	do := &draggableTappableObject{Rectangle: canvas.NewRectangle(color.White)}
	do.SetMinSize(fyne.NewSize(14, 14))
	w.SetContent(do)

	repaintWindow(w)
	runOnMain(func() {
		require.Equal(t, fyne.NewPos(4, 4), do.Position())
	})

	runOnMain(func() {
		w.moveMouse(11, 11)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.moveMouse(10, 10) // Less than drag threshold
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		assert.NotNil(t, do.popTapEvent()) // it was slight drag, so call it a tap

		w.moveMouse(7, 7)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		assert.Nil(t, do.popTapEvent())
	})
}

func TestWindow_Scrolled(t *testing.T) {
	w := createWindow("Test")
	o := &scrollable{Rectangle: canvas.NewRectangle(color.White)}
	minSize := fyne.NewSize(100, 100)
	o.SetMinSize(minSize)
	w.SetContent(o)
	ensureCanvasSize(t, w, minSize.AddWidthHeight(theme.Padding()*2, theme.Padding()*2))

	w.mousePos = fyne.NewPos(50, 60)
	w.mouseScrolled(w.viewport, 10, 10)

	if e, _ := o.popScrollEvent().(*fyne.ScrollEvent); assert.NotNil(t, e, "scroll event") {
		assert.Equal(t, fyne.NewPos(50, 60), e.AbsolutePosition)
		assert.Equal(t, fyne.NewPos(46, 56), e.Position)
	}
}

func TestWindow_Tapped(t *testing.T) {
	w := createWindow("Test")
	prop := canvas.NewRectangle(color.White)
	prop.SetMinSize(fyne.NewSize(100, 100))
	o := &tappableObject{Rectangle: canvas.NewRectangle(color.White)}
	w.SetContent(container.NewStack(prop, o))

	runOnMain(func() {
		w.mousePos = fyne.NewPos(50, 60)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		assert.Nil(t, o.popSecondaryTapEvent(), "no secondary tap")
		if e, _ := o.popTapEvent().(*fyne.PointEvent); assert.NotNil(t, e, "tapped") {
			assert.Equal(t, fyne.NewPos(50, 60), e.AbsolutePosition)
			assert.Equal(t, fyne.NewPos(46, 56), e.Position)
		}
	})
}

func TestWindow_TouchScreenTappedWithMouseMovePending(t *testing.T) {
	w := createWindow("Test")
	left := &tappableObject{Rectangle: canvas.NewRectangle(color.White)}
	right := &tappableObject{Rectangle: canvas.NewRectangle(color.White)}
	w.SetContent(container.NewGridWithColumns(2, left, right))
	w.Resize(fyne.NewSize(200, 100))

	runOnMain(func() {
		w.moveMouse(20, 50) // the pointer comes to rest over the left object

		w.mouseMoved(w.viewport, 150, 50)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		assert.Nil(t, left.popTapEvent(), "the tap did not land where the pointer had been")
		assert.NotNil(t, right.popTapEvent(), "the object under the tap was tapped")
	})
}

func TestWindow_DroppedWithMouseMovePending(t *testing.T) {
	w := createWindow("Test")
	w.Resize(fyne.NewSize(200, 100))

	runOnMain(func() {
		var droppedAt fyne.Position
		w.SetOnDropped(func(pos fyne.Position, _ []fyne.URI) {
			droppedAt = pos
		})
		w.moveMouse(20, 50)

		// On macOS and Windows, GLFW reports the drop point just before the drop callback
		w.mouseMoved(w.viewport, 150, 50)
		dropped := w.viewport.SetDropCallback(nil)
		dropped(w.viewport, []string{"file.txt"})

		assert.Equal(t, fyne.NewPos(150, 50), droppedAt)
	})
}

func TestWindow_TappedSecondary(t *testing.T) {
	w := createWindow("Test")
	prop := canvas.NewRectangle(color.White)
	prop.SetMinSize(fyne.NewSize(100, 100))
	o := &tappableObject{Rectangle: canvas.NewRectangle(color.White)}
	w.SetContent(container.NewStack(prop, o))

	runOnMain(func() {
		w.mousePos = fyne.NewPos(50, 60)
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Release, 0)

		assert.Nil(t, o.popTapEvent(), "no primary tap")
		if e, _ := o.popSecondaryTapEvent().(*fyne.PointEvent); assert.NotNil(t, e, "tapped secondary") {
			assert.Equal(t, fyne.NewPos(50, 60), e.AbsolutePosition)
			assert.Equal(t, fyne.NewPos(46, 56), e.Position)
		}
	})
}

func TestWindow_TappedSecondary_RedispatchAfterOverlayDismiss(t *testing.T) {
	w := createWindow("Test")
	o := &tappableObject{Rectangle: canvas.NewRectangle(color.White)}
	o.SetMinSize(fyne.NewSize(100, 100))
	w.SetContent(o)
	ensureCanvasSize(t, w, fyne.NewSize(108, 108))

	menu := fyne.NewMenu("", fyne.NewMenuItem("A", nil))
	pop := widget.NewPopUpMenu(menu, w.canvas)

	runOnMain(func() {
		pop.ShowAtPosition(fyne.NewPos(0, 0))
		assert.NotNil(t, w.canvas.Overlays().Top(), "overlay should be present")

		// right-click outside the popup menu but inside the tappable object
		w.mousePos = fyne.NewPos(80, 80)
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Release, 0)

		assert.Nil(t, w.canvas.Overlays().Top(), "overlay should be dismissed")
		assert.Nil(t, o.popTapEvent(), "no primary tap")
		assert.NotNil(t, o.popSecondaryTapEvent(), "secondary tap should reach widget underneath")
	})
}

func TestWindow_TappedSecondary_OpenMenuInsideExistingOverlay(t *testing.T) {
	w := createWindow("Test")
	inner := &tappableObject{Rectangle: canvas.NewRectangle(color.White)}
	inner.SetMinSize(fyne.NewSize(100, 100))

	pop := widget.NewModalPopUp(inner, w.canvas)
	ensureCanvasSize(t, w, fyne.NewSize(200, 200))

	runOnMain(func() {
		pop.Show()

		menu := fyne.NewMenu("", fyne.NewMenuItem("A", nil))
		inner.secondaryTapAction = func(e *fyne.PointEvent) {
			widget.ShowPopUpMenuAtPosition(menu, w.canvas, e.AbsolutePosition)
		}

		before := len(w.canvas.Overlays().List())

		// right-click inside the widget under the modal popup, which opens a
		// new pop-up menu overlay on top of the existing modal overlay
		w.mousePos = fyne.NewPos(50, 50)
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Release, 0)

		after := len(w.canvas.Overlays().List())
		assert.Equal(t, before+1, after, "the newly opened menu overlay should not be immediately dismissed")
	})
}

func TestWindow_TappedSecondary_OnPrimaryOnlyTarget(t *testing.T) {
	w := createWindow("Test")
	tapped := false
	o := widget.NewButton("Test", func() {
		tapped = true
	})
	w.SetContent(o)
	ensureCanvasSize(t, w, fyne.NewSize(53, 44))

	runOnMain(func() {
		w.mousePos = fyne.NewPos(10, 25)
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Release, 0)

		assert.False(t, tapped)

		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		assert.True(t, tapped)
	})
}

func TestWindow_TappedPassesThroughSecondaryTappableOnlyChild(t *testing.T) {
	w := createWindow("Test")
	selected := -1
	secondaryTapped := 0

	list := widget.NewList(
		func() int { return 2 },
		func() fyne.CanvasObject {
			item := &secondaryOnlyWidget{
				onSecondaryTap: func() {
					secondaryTapped++
				},
			}
			item.ExtendBaseWidget(item)
			return item
		},
		func(_ widget.ListItemID, _ fyne.CanvasObject) {},
	)
	list.OnSelected = func(id widget.ListItemID) {
		selected = id
	}

	w.SetContent(list)
	ensureCanvasSize(t, w, fyne.NewSize(200, 120))

	runOnMain(func() {
		w.mousePos = fyne.NewPos(50, 20)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		assert.Equal(t, 0, selected, "primary click should select list item through secondary-only child")
		assert.Equal(t, 0, secondaryTapped, "primary click should not trigger secondary tap")

		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton2, glfw.Release, 0)

		assert.Equal(t, 1, secondaryTapped, "secondary click should reach secondary-only child")
	})
}

func TestWindow_TappedIgnoresScrollerClip(t *testing.T) {
	w := createWindow("Test")
	runOnMain(func() {
		fyne.CurrentApp().Settings().SetTheme(internalTest.DarkTheme(theme.DefaultTheme()))
	})
	rect := canvas.NewRectangle(color.White)
	rect.SetMinSize(fyne.NewSize(100, 100))
	tapped := false
	button := widget.NewButton("Tap", func() {
		tapped = true
	})
	rect2 := canvas.NewRectangle(color.Black)
	rect2.SetMinSize(fyne.NewSize(100, 100))
	child := container.NewGridWithColumns(1, button, rect2)
	scroll := container.NewScroll(child)
	scroll.Offset = fyne.NewPos(0, 50)

	base := container.New(layout.NewGridLayout(1), rect, scroll)
	w.SetContent(base)
	runOnMain(func() {
		refreshWindow(w.window) // ensure any async resize is done
	})

	ensureCanvasSize(t, w, fyne.NewSize(108, 212))

	runOnMain(func() {
		w.mousePos = fyne.NewPos(10, 80)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		assert.False(t, tapped, "Tapped button that was clipped")

		w.mousePos = fyne.NewPos(10, 120)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)

		assert.True(t, tapped, "Tapped button that was clipped")
	})
}

func TestWindow_TappedAndDoubleTapped(t *testing.T) {
	w := createWindow("Test")
	waitSingleTapped := make(chan struct{}, 1)
	waitDoubleTapped := make(chan struct{}, 1)
	but := newDoubleTappableButton()
	but.OnTapped = func() {
		waitSingleTapped <- struct{}{}
	}
	but.onDoubleTap = func() {
		waitDoubleTapped <- struct{}{}
	}
	w.SetContent(but)

	runOnMain(func() {
		but.Resize(fyne.NewSquareSize(50))

		w.moveMouse(15, 25)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
	})
	<-waitSingleTapped

	time.Sleep(d.DoubleTapDelay()) // reset

	runOnMain(func() {
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
		time.Sleep(time.Millisecond * 100)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
	})

	mustBeBefore := time.NewTimer(d.DoubleTapDelay())
	select {
	case <-waitDoubleTapped:
	case <-mustBeBefore.C:
		t.Error("Double tap took too long")
	}
}

func TestWindow_MouseEventContainsModifierKeys(t *testing.T) {
	w := createWindow("Test")
	m := &mouseableObject{Rectangle: canvas.NewRectangle(color.White)}
	minSize := fyne.NewSize(20, 20)
	m.SetMinSize(minSize)
	w.SetContent(m)
	repaintWindow(w)
	ensureCanvasSize(t, w, minSize.AddWidthHeight(theme.Padding()*2, theme.Padding()*2))

	runOnMain(func() { w.moveMouse(7, 7) })

	// On OS X a Ctrl+Click is normally translated into a Right-Click.
	// The well-known Ctrl+Click for extending a selection is a Cmd+Click there.
	var superModifier, ctrlModifier fyne.KeyModifier
	if runtime.GOOS == "darwin" {
		superModifier = fyne.KeyModifierControl
		ctrlModifier = 0
	} else {
		superModifier = fyne.KeyModifierSuper
		ctrlModifier = fyne.KeyModifierControl
	}

	tests := map[string]struct {
		modifier              glfw.ModifierKey
		expectedEventModifier fyne.KeyModifier
	}{
		"no modifier key": {
			modifier:              0,
			expectedEventModifier: 0,
		},
		"shift": {
			modifier:              glfw.ModShift,
			expectedEventModifier: fyne.KeyModifierShift,
		},
		"ctrl": {
			modifier:              glfw.ModControl,
			expectedEventModifier: ctrlModifier,
		},
		"alt": {
			modifier:              glfw.ModAlt,
			expectedEventModifier: fyne.KeyModifierAlt,
		},
		"super": {
			modifier:              glfw.ModSuper,
			expectedEventModifier: superModifier,
		},
		"shift+ctrl": {
			modifier:              glfw.ModShift | glfw.ModControl,
			expectedEventModifier: fyne.KeyModifierShift | ctrlModifier,
		},
		"shift+alt": {
			modifier:              glfw.ModShift | glfw.ModAlt,
			expectedEventModifier: fyne.KeyModifierShift | fyne.KeyModifierAlt,
		},
		"shift+super": {
			modifier:              glfw.ModShift | glfw.ModSuper,
			expectedEventModifier: fyne.KeyModifierShift | superModifier,
		},
		"ctrl+alt": {
			modifier:              glfw.ModControl | glfw.ModAlt,
			expectedEventModifier: ctrlModifier | fyne.KeyModifierAlt,
		},
		"ctrl+super": {
			modifier:              glfw.ModControl | glfw.ModSuper,
			expectedEventModifier: ctrlModifier | superModifier,
		},
		"alt+super": {
			modifier:              glfw.ModAlt | glfw.ModSuper,
			expectedEventModifier: fyne.KeyModifierAlt | superModifier,
		},
		"shift+ctrl+alt": {
			modifier:              glfw.ModShift | glfw.ModControl | glfw.ModAlt,
			expectedEventModifier: fyne.KeyModifierShift | ctrlModifier | fyne.KeyModifierAlt,
		},
		"shift+ctrl+super": {
			modifier:              glfw.ModShift | glfw.ModControl | glfw.ModSuper,
			expectedEventModifier: fyne.KeyModifierShift | ctrlModifier | superModifier,
		},
		"shift+alt+super": {
			modifier:              glfw.ModShift | glfw.ModAlt | glfw.ModSuper,
			expectedEventModifier: fyne.KeyModifierShift | fyne.KeyModifierAlt | superModifier,
		},
		"ctrl+alt+super": {
			modifier:              glfw.ModControl | glfw.ModAlt | glfw.ModSuper,
			expectedEventModifier: ctrlModifier | fyne.KeyModifierAlt | superModifier,
		},
		"shift+ctrl+alt+super": {
			modifier:              glfw.ModShift | glfw.ModControl | glfw.ModAlt | glfw.ModSuper,
			expectedEventModifier: fyne.KeyModifierShift | ctrlModifier | fyne.KeyModifierAlt | superModifier,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			require.Nil(t, m.popMouseEvent(), "no initial mouse event")
			w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, tt.modifier)

			me, _ := m.popMouseEvent().(*desktop.MouseEvent)
			if assert.NotNil(t, me, "mouse event triggered") {
				assert.Equal(t, tt.expectedEventModifier, me.Modifier, "expect modifier to be correct")
			}
		})
	}
}

func TestWindow_SetTitle(t *testing.T) {
	w := createWindow("Test")

	title := "My title"
	runOnMain(func() {
		w.SetTitle(title)
	})

	assert.Equal(t, title, w.Title())
}

func TestWindow_SetIcon(t *testing.T) {
	w := createWindow("Test")
	assert.Equal(t, fyne.CurrentApp().Icon(), w.Icon())

	newIcon := theme.ComputerIcon()
	w.SetIcon(newIcon)
	assert.Equal(t, newIcon, w.Icon())
}

func TestWindow_PixelSize(t *testing.T) {
	w := createWindow("Test")
	w.SetPadded(false)

	rect := &canvas.Rectangle{}
	rect.SetMinSize(fyne.NewSize(100, 100))
	w.SetContent(container.NewWithoutLayout(rect))
	w.Canvas().Refresh(w.Content())

	winW, winH := w.minSizeOnScreen()
	assert.Equal(t, scale.ToScreenCoordinate(w.Canvas(), 100), winW)
	assert.Equal(t, scale.ToScreenCoordinate(w.Canvas(), 100), winH)
}

var scaleTests = []struct {
	user, system, detected, expected float32
	name                             string
}{
	{1.0, 1.0, 1.0, 1.0, "Windows with user setting 1.0"},
	{1.5, 1.0, 1.0, 1.5, "Windows with user setting 1.5"},

	{1.0, scaleAuto, 1.0, 1.0, "Linux lowDPI with user setting 1.0"},
	{1.5, scaleAuto, 1.0, 1.5, "Linux lowDPI with user setting 1.5"},

	{1.0, scaleAuto, 2.0, 2.0, "Linux highDPI with user setting 1.0"},
	{1.5, scaleAuto, 2.0, 3.0, "Linux highDPI with user setting 1.5"},
}

func TestWindow_calculateScale(t *testing.T) {
	for _, tt := range scaleTests {
		t.Run(tt.name, func(t *testing.T) {
			calculated := calculateScale(tt.user, tt.system, tt.detected)
			assert.Equal(t, tt.expected, calculated)
		})
	}
}

func TestWindow_Padded(t *testing.T) {
	w := createWindow("Test")
	content := canvas.NewRectangle(color.White)
	w.SetContent(content)

	runOnMain(func() {
		width, _ := w.minSizeOnScreen()
		assert.Equal(t, int(theme.Padding()*2+content.MinSize().Width), width)
		assert.Equal(t, theme.Padding(), content.Position().X)
	})
}

func TestWindow_SetPadded(t *testing.T) {
	var menuHeight float32
	if build.HasNativeMenu {
		menuHeight = 0
	} else {
		menuHeight = canvas.NewText("", color.Black).MinSize().Height + theme.Padding()*2
	}
	runOnMain(func() {
		fyne.CurrentApp().Settings().SetTheme(internalTest.DarkTheme(theme.DefaultTheme()))
	})
	tests := []struct {
		name               string
		padding            bool
		menu               bool
		expectedPad        float32
		expectedMenuHeight float32
	}{
		{"window without padding", false, false, 0, 0},
		{"window with padding", true, false, theme.Padding(), 0},
		{"window with menu without padding", false, true, 0, menuHeight},
		{"window with menu and padding", true, true, theme.Padding(), menuHeight},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := createWindow("Test")
			w.SetPadded(tt.padding)
			runOnMain(func() {
				if tt.menu {
					w.SetMainMenu(fyne.NewMainMenu(fyne.NewMenu("Test", fyne.NewMenuItem("Test", func() {}))))
				}
			})
			content := canvas.NewRectangle(color.White)
			w.SetContent(content)
			oldCanvasSize := fyne.NewSize(100, 100)
			w.Resize(oldCanvasSize)
			ensureCanvasSize(t, w, oldCanvasSize)

			repaintWindow(w)

			var contentSize, expectedCanvasSize fyne.Size
			runOnMain(func() {
				contentSize = content.Size()
				expectedCanvasSize = contentSize.
					Add(fyne.NewSize(2*tt.expectedPad, 2*tt.expectedPad)).
					Add(fyne.NewSize(0, tt.expectedMenuHeight))
			})

			w.SetPadded(tt.padding)
			repaintWindow(w)

			canvas := w.Canvas()
			runOnMain(func() {
				assert.Equal(t, contentSize, content.Size())
				assert.Equal(t, fyne.NewPos(tt.expectedPad, tt.expectedPad+tt.expectedMenuHeight), content.Position())
				assert.Equal(t, expectedCanvasSize, canvas.Size())
			})
		})
	}
}

func TestWindow_Focus(t *testing.T) {
	w := createWindow("Test")

	e1 := widget.NewEntry()
	e2 := widget.NewEntry()

	w.SetContent(container.NewVBox(e1, e2))
	w.Canvas().Focus(e1)

	w.charInput(w.viewport, 'a')
	w.charInput(w.viewport, 'b')
	w.charInput(w.viewport, 'c')
	w.charInput(w.viewport, 'd')
	w.keyPressed(w.viewport, glfw.KeyTab, 0, glfw.Press, 0)

	w.keyPressed(w.viewport, glfw.KeyTab, 0, glfw.Release, 0)
	w.charInput(w.viewport, 'e')
	w.charInput(w.viewport, 'f')

	assert.Equal(t, "abcd", e1.Text)
	assert.Equal(t, "ef", e2.Text)
}

func TestWindow_CollectionEmptyAreaUnfocus(t *testing.T) {
	// List, GridWrap, Table and Tree are all Focusable themselves (for keyboard
	// navigation), but that should not stop a tap on an empty area (with no
	// row/cell/node under the cursor) from unfocusing another currently
	// focused widget - see https://github.com/fyne-io/fyne/issues/4770.
	newWidgets := map[string]func() fyne.CanvasObject{
		"List": func() fyne.CanvasObject {
			return widget.NewList(func() int { return 1 },
				func() fyne.CanvasObject { return widget.NewLabel("Item") },
				func(widget.ListItemID, fyne.CanvasObject) {})
		},
		"GridWrap": func() fyne.CanvasObject {
			return widget.NewGridWrap(func() int { return 1 },
				func() fyne.CanvasObject { return widget.NewLabel("Item") },
				func(widget.GridWrapItemID, fyne.CanvasObject) {})
		},
		"Table": func() fyne.CanvasObject {
			return widget.NewTable(func() (int, int) { return 1, 1 },
				func() fyne.CanvasObject { return widget.NewLabel("Item") },
				func(widget.TableCellID, fyne.CanvasObject) {})
		},
		"Tree": func() fyne.CanvasObject {
			return widget.NewTreeWithStrings(map[string][]string{"": {"leaf1"}})
		},
	}

	for name, newWidget := range newWidgets {
		t.Run(name, func(t *testing.T) {
			w := createWindow("Test")
			entry := widget.NewEntry()
			coll := newWidget()

			w.SetContent(container.NewBorder(entry, nil, nil, nil, coll))
			w.Resize(fyne.NewSize(200, 200))
			repaintWindow(w)

			w.Canvas().Focus(entry)
			require.Equal(t, entry, w.Canvas().Focused())

			runOnMain(func() {
				w.moveMouse(20, 150) // well below the single row/cell/node, but still within the widget
				w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
				w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
			})

			assert.Nil(t, w.Canvas().Focused())
		})
	}
}

func TestWindow_CaptureTypedShortcut(t *testing.T) {
	w := createWindow("Test")
	content := &typedShortcutable{}
	content.SetMinSize(fyne.NewSize(10, 10))
	w.SetContent(content)
	repaintWindow(w)

	w.Canvas().Focus(content)

	w.keyPressed(nil, glfw.KeyLeftControl, 0, glfw.Press, glfw.ModControl)
	w.keyPressed(nil, glfw.KeyLeftShift, 0, glfw.Press, glfw.ModControl)
	w.keyPressed(nil, glfw.KeyF, 0, glfw.Press, glfw.ModControl)
	w.keyPressed(nil, glfw.KeyLeftShift, 0, glfw.Press, glfw.ModControl)
	w.keyPressed(nil, glfw.KeyLeftControl, 0, glfw.Release, glfw.ModControl)
	w.keyPressed(nil, glfw.KeyF, 0, glfw.Release, glfw.ModControl)

	assert.Equal(t, 1, len(content.capturedShortcuts))
	assert.Equal(t, "CustomDesktop:Control+F", content.capturedShortcuts[0].ShortcutName())
}

func TestWindow_CaptureTypedShortcutClipboard(t *testing.T) {
	w := createWindow("Test")
	content := &typedShortcutable{}
	content.SetMinSize(fyne.NewSize(10, 10))
	w.SetContent(content)
	repaintWindow(w)

	w.Canvas().Focus(content)

	w.keyPressed(nil, glfw.KeyLeftControl, 0, glfw.Press, ctrlMod())
	w.keyPressed(nil, glfw.KeyV, 0, glfw.Press, ctrlMod())
	w.keyPressed(nil, glfw.KeyLeftControl, 0, glfw.Release, ctrlMod())
	w.keyPressed(nil, glfw.KeyV, 0, glfw.Release, ctrlMod())

	assert.Equal(t, 1, len(content.capturedShortcuts))
	paste, ok := content.capturedShortcuts[0].(*fyne.ShortcutPaste)
	if assert.True(t, ok) {
		assert.False(t, paste.Secondary)
	}

	w.keyPressed(nil, glfw.KeyLeftShift, 0, glfw.Press, glfw.ModShift)
	w.keyPressed(nil, glfw.KeyInsert, 0, glfw.Press, glfw.ModShift)
	w.keyPressed(nil, glfw.KeyLeftShift, 0, glfw.Press, glfw.ModShift)
	w.keyPressed(nil, glfw.KeyInsert, 0, glfw.Release, glfw.ModShift)

	assert.Equal(t, 2, len(content.capturedShortcuts))
	paste, ok = content.capturedShortcuts[1].(*fyne.ShortcutPaste)
	if assert.True(t, ok) {
		assert.True(t, paste.Secondary)
	}
}

func TestWindow_OnlyTabAndShiftTabToCapturesTab(t *testing.T) {
	w := createWindow("Test")
	content := &tabbable{}
	content.SetMinSize(fyne.NewSize(10, 10))
	w.SetContent(content)
	repaintWindow(w)

	w.Canvas().Focus(content)

	// Tab and Shift-Tab are passed to capturesTab
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Press, glfw.ModShift)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Release, glfw.ModShift)
	assert.Equal(t, 1, content.acceptTabCallCount)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Press, 0)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Release, 0)
	assert.Equal(t, 2, content.acceptTabCallCount)

	// Tab with ctrl or alt is not passed
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Press, glfw.ModControl)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Release, glfw.ModControl)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Press, glfw.ModControl|glfw.ModShift)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Release, glfw.ModControl|glfw.ModShift)
	assert.Equal(t, 2, content.acceptTabCallCount)
}

func TestWindow_TabWithModifierToTriggersShortcut(t *testing.T) {
	w := createWindow("Test")
	content := &typedShortcutable{}
	content.SetMinSize(fyne.NewSize(10, 10))
	w.SetContent(content)
	repaintWindow(w)

	w.Canvas().Focus(content)

	// Tab and Shift-Tab are passed to capturesTab
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Press, glfw.ModShift)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Release, glfw.ModShift)

	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Press, 0)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Release, 0)

	assert.Equal(t, 0, len(content.capturedShortcuts))

	// Tab with ctrl or alt is not passed
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Press, glfw.ModControl)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Release, glfw.ModControl)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Press, glfw.ModControl|glfw.ModShift)
	w.keyPressed(nil, glfw.KeyTab, 0, glfw.Release, glfw.ModControl|glfw.ModShift)
	assert.Equal(t, 2, len(content.capturedShortcuts))
	assert.Equal(t, "CustomDesktop:Control+Tab", content.capturedShortcuts[0].ShortcutName())
	assert.Equal(t, "CustomDesktop:Shift+Control+Tab", content.capturedShortcuts[1].ShortcutName())
}

func TestWindow_ManualFocus(t *testing.T) {
	w := createWindow("Test")
	content := &focusable{}
	content.SetMinSize(fyne.NewSize(10, 10))
	w.SetContent(content)
	repaintWindow(w)

	runOnMain(func() {
		w.moveMouse(9, 9)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
		assert.Equal(t, 1, content.focusedTimes)
		assert.Equal(t, 0, content.unfocusedTimes)

		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Release, 0)
		assert.Equal(t, 1, content.focusedTimes)
		assert.Equal(t, 0, content.unfocusedTimes)
	})

	w.Canvas().Focus(content)

	runOnMain(func() {
		assert.Equal(t, 1, content.focusedTimes)
		assert.Equal(t, 0, content.unfocusedTimes)
	})

	w.Canvas().Unfocus()

	runOnMain(func() {
		assert.Equal(t, 1, content.focusedTimes)
		assert.Equal(t, 1, content.unfocusedTimes)

		content.Disable()
	})

	w.Canvas().Focus(content)

	runOnMain(func() {
		assert.Equal(t, 1, content.focusedTimes)
		assert.Equal(t, 1, content.unfocusedTimes)

		w.mouseClicked(w.viewport, glfw.MouseButton1, glfw.Press, 0)
		assert.Equal(t, 1, content.focusedTimes)
		assert.Equal(t, 1, content.unfocusedTimes)
	})
}

func TestWindow_ClipboardCopy_DisabledEntry(t *testing.T) {
	w := createWindow("Test")
	e := widget.NewEntry()
	runOnMain(func() {
		e.SetText("Testing")
		e.Disable()
	})
	w.SetContent(e)
	repaintWindow(w)

	w.Canvas().Focus(e)
	e.DoubleTapped(nil)
	assert.Equal(t, "Testing", e.SelectedText())

	w.keyPressed(nil, glfw.KeyC, 0, glfw.Repeat, ctrlMod())

	assert.Equal(t, "Testing", NewClipboard().Content())

	e.SetText("Testing2")
	e.DoubleTapped(nil)
	assert.Equal(t, "Testing2", e.SelectedText())

	// any other shortcut should be forbidden (Cut)
	w.keyPressed(nil, glfw.KeyX, 0, glfw.Repeat, ctrlMod())

	assert.Equal(t, "Testing2", e.Text)
	assert.Equal(t, "Testing", NewClipboard().Content())

	// any other shortcut should be forbidden (Paste)
	w.keyPressed(nil, glfw.KeyV, 0, glfw.Repeat, ctrlMod())

	assert.Equal(t, "Testing2", e.Text)
	assert.Equal(t, "Testing", NewClipboard().Content())
}

func TestWindow_KeyDownOnRepeat(t *testing.T) {
	w := createWindow("Test")
	content := &keyableFocusable{}
	content.SetMinSize(fyne.NewSize(10, 10))
	w.SetContent(content)
	repaintWindow(w)

	w.Canvas().Focus(content)

	w.keyPressed(nil, glfw.KeyDown, 0, glfw.Press, 0)
	require.Len(t, content.keyDownEvents, 1)
	assert.Equal(t, fyne.KeyDown, content.keyDownEvents[0].Name)
	assert.False(t, content.keyDownEvents[0].Repeat)

	w.keyPressed(nil, glfw.KeyDown, 0, glfw.Repeat, 0)
	require.Len(t, content.keyDownEvents, 2)
	assert.Equal(t, fyne.KeyDown, content.keyDownEvents[1].Name)
	assert.True(t, content.keyDownEvents[1].Repeat)

	w.keyPressed(nil, glfw.KeyDown, 0, glfw.Repeat, 0)
	require.Len(t, content.keyDownEvents, 3)
	assert.True(t, content.keyDownEvents[2].Repeat)

	w.keyPressed(nil, glfw.KeyDown, 0, glfw.Release, 0)
	require.Len(t, content.keyDownEvents, 3) // release does not trigger KeyDown
}

func TestWindow_KeyDownOnRepeat_NoFocused(t *testing.T) {
	w := createWindow("Test")
	w.SetContent(canvas.NewRectangle(color.Black))
	repaintWindow(w)

	var lastEvent *fyne.KeyEvent
	w.canvas.onKeyDown = func(ev *fyne.KeyEvent) {
		lastEvent = ev
	}

	w.keyPressed(nil, glfw.KeyDown, 0, glfw.Press, 0)
	require.NotNil(t, lastEvent)
	assert.False(t, lastEvent.Repeat)

	lastEvent = nil
	w.keyPressed(nil, glfw.KeyDown, 0, glfw.Repeat, 0)
	require.NotNil(t, lastEvent)
	assert.True(t, lastEvent.Repeat)
	assert.Equal(t, fyne.KeyDown, lastEvent.Name)
}

func TestWindow_CloseInterception(t *testing.T) {
	// Note: The #Close() is run asynchronously when the window is notified about the viewport close.
	// Therefore, we have to wait some time before checking its state via the onClosed callback.

	d := NewGLDriver().(*gLDriver)
	t.Run("when closing window with #Close()", func(t *testing.T) {
		w := createWindow("test")
		onIntercepted := false
		onClosed := false
		w.SetCloseIntercept(func() { onIntercepted = true })
		w.SetOnClosed(func() { onClosed = true })
		w.Close()

		assert.False(t, onIntercepted, "the interceptor should not have been called")
		assert.True(t, onClosed, "the on closed handler should have been called")
		assert.True(t, w.viewport.ShouldClose()) // For #2694
		w.destroy(d)
	})

	t.Run("when window is closed from the outside (notified by GLFW callback)", func(t *testing.T) {
		w := createWindow("test")
		onIntercepted := false
		w.SetCloseIntercept(func() { onIntercepted = true })
		closed := make(chan bool, 1)
		w.SetOnClosed(func() { closed <- true })
		w.closed(w.viewport)

		assert.True(t, onIntercepted, "the interceptor should have been called")
		select {
		case <-closed:
			t.Error("window was unexpectedly closed")
		case <-time.After(20 * time.Millisecond):
			// hopefully enough time to let an unexpected asynchronous Close() finish.
		}
		w.destroy(d)
	})

	t.Run("when window is closed from the outside but no interceptor is set", func(t *testing.T) {
		w := createWindow("test")
		closed := make(chan bool, 1)
		w.SetOnClosed(func() { closed <- true })
		w.closed(w.viewport)

		select {
		case <-closed:
		case <-time.After(20 * time.Millisecond):
			t.Error("window was not closed")
		}
		w.destroy(d)
	})
}

func TestWindow_Close_ReleasesTextTextures(t *testing.T) {
	w := createWindow("test")
	ent := cache.FontCacheEntry{Canvas: w.canvas}
	freed := false
	cache.SetTextTexture(ent, cache.NoTexture, w.canvas, func() { freed = true })

	w.Close()

	_, ok := cache.GetTextTexture(ent)
	assert.False(t, ok, "text textures of a closed window should be released")
	assert.True(t, freed)
}

func TestWindow_ClosedBeforeShow(t *testing.T) {
	w := createWindow("Test")
	// viewport will be nil if window is closed before show
	assert.NotPanics(t, func() { w.closed(nil) })
}

func TestWindow_SetContent_Twice(t *testing.T) {
	w := createWindow("Test")

	e1 := widget.NewLabel("1")
	e2 := widget.NewLabel("2")

	w.SetContent(e1)
	assert.True(t, e1.Visible())
	w.SetContent(e2)
	assert.True(t, e2.Visible())
	w.SetContent(e1)
	assert.True(t, e1.Visible())
}

func TestWindow_SetFullScreen(t *testing.T) {
	var w *window
	runOnMain(func() { // tests launch in a different context
		w = d.CreateWindow("Full").(*window)
		w.SetFullScreen(true)
		w.create()

		w.Show()
		assert.Zero(t, w.width)
		assert.Zero(t, w.height)

		w.SetFullScreen(false)
	})

	time.Sleep(time.Second) // macOS fullscreen transition takes time
	runOnMain(func() {
		// ensure we realised size now!
		assert.NotZero(t, w.width)
		assert.NotZero(t, w.height)
	})
}

func TestWindow_Shortcut(t *testing.T) {
	testShortcut := &desktop.CustomShortcut{
		KeyName:  fyne.Key9,
		Modifier: fyne.KeyModifierSuper,
	}

	w := createWindow("Test")
	content := &typedShortcutable{}
	w.SetContent(content)

	called := ""
	w.Canvas().AddShortcut(testShortcut, func(fyne.Shortcut) {
		called = "canvas"
	})

	trigger := func() {
		w.triggersShortcut("9", fyne.Key9, fyne.KeyModifierSuper)
	}

	trigger()
	assert.Equal(t, 0, len(content.capturedShortcuts))
	assert.Equal(t, "canvas", called)

	if runtime.GOOS == "darwin" { // macOS menus are special
		return
	}

	item := fyne.NewMenuItem("Test", func() {
		called = "menu"
	})
	item.Shortcut = testShortcut
	file := fyne.NewMenu("File", []*fyne.MenuItem{item}...)

	runOnMain(func() {
		w.SetMainMenu(fyne.NewMainMenu(file))
	})
	trigger()
	assert.Equal(t, 0, len(content.capturedShortcuts))
	assert.Equal(t, "menu", called)

	called = "obj"
	w.Canvas().Focus(content)
	trigger()
	assert.Equal(t, 0, len(content.capturedShortcuts))
	assert.Equal(t, "menu", called)

	called = "obj"
	w.triggersShortcut("D", fyne.KeyD, fyne.KeyModifierSuper) // not in the menu
	assert.Equal(t, 1, len(content.capturedShortcuts))
	assert.Equal(t, "obj", called)
}

func TestWindow_RescaleContext(t *testing.T) {
	w := createWindow("Test")
	// Use a size that produces a float after scaling
	w.Resize(fyne.NewSize(51, 51))
	runOnMain(func() {
		w.canvas.scale = 1.3
		w.RescaleContext()
		initialWidth := w.width

		w.RescaleContext()
		assert.Equal(t, initialWidth, w.width)
	})
}

func createWindow(title string) *safeWindow {
	var w *window
	runOnMain(func() { // tests launch in a different context
		w = d.CreateWindow(title).(*window)
		w.create()
		// disable the GLFW window size callback because it causes a delayed canvas
		// resize that breaks some tests sometimes
		w.view().SetSizeCallback(func(_ *glfw.Window, _, _ int) {})
	})
	return &safeWindow{window: w}
}

func createWindowWithResizeCallback(title string) *safeWindow {
	var w *window
	runOnMain(func() { // tests launch in a different context
		w = d.CreateWindow(title).(*window)
		w.create()
	})
	return &safeWindow{window: w}
}

func ctrlMod() glfw.ModifierKey {
	if isMacOSRuntime() {
		return glfw.ModSuper
	}

	return glfw.ModControl
}

//
// Test structs
//

type hoverableObject struct {
	*canvas.Rectangle
	hoverable
}

var _ desktop.Hoverable = (*hoverable)(nil)

type hoverable struct {
	mouseInEvents    []any
	mouseOutEvents   []any
	mouseMovedEvents []any
}

func (h *hoverable) MouseIn(e *desktop.MouseEvent) {
	h.mouseInEvents = append(h.mouseInEvents, e)
}

func (h *hoverable) MouseMoved(e *desktop.MouseEvent) {
	h.mouseMovedEvents = append(h.mouseMovedEvents, e)
}

func (h *hoverable) MouseOut() {
	h.mouseOutEvents = append(h.mouseOutEvents, true)
}

func (h *hoverable) popMouseInEvent() (e any) {
	e, h.mouseInEvents = pop(h.mouseInEvents)
	return e
}

func (h *hoverable) popMouseMovedEvent() (e any) {
	e, h.mouseMovedEvents = pop(h.mouseMovedEvents)
	return e
}

func (h *hoverable) popMouseOutEvent() (e any) {
	e, h.mouseOutEvents = pop(h.mouseOutEvents)
	return e
}

type draggableObject struct {
	*canvas.Rectangle
	draggable
}

var _ fyne.Draggable = (*draggable)(nil)

type draggable struct {
	events    []any
	endEvents []any
}

func (d *draggable) Dragged(e *fyne.DragEvent) {
	d.events = append(d.events, e)
}

func (d *draggable) DragEnd() {
	d.endEvents = append(d.endEvents, true)
}

func (d *draggable) popDragEvent() (e any) {
	e, d.events = pop(d.events)
	return e
}

func (d *draggable) popDragEndEvent() (e any) {
	e, d.endEvents = pop(d.endEvents)
	return e
}

type draggableHoverableObject struct {
	*canvas.Rectangle
	draggable
	hoverable
}

type mouseableObject struct {
	*canvas.Rectangle
	mouseable
}

var _ desktop.Mouseable = (*mouseable)(nil)

type mouseable struct {
	mouseEvents []any
}

func (m *mouseable) MouseDown(e *desktop.MouseEvent) {
	m.mouseEvents = append(m.mouseEvents, e)
}

func (m *mouseable) MouseUp(e *desktop.MouseEvent) {
	m.mouseEvents = append(m.mouseEvents, e)
}

func (m *mouseable) popMouseEvent() (e any) {
	e, m.mouseEvents = pop(m.mouseEvents)
	return e
}

type draggableMouseableObject struct {
	*canvas.Rectangle
	draggable
	mouseable
}

type tappableObject struct {
	*canvas.Rectangle
	tappable
}

type secondaryOnlyWidget struct {
	widget.BaseWidget
	onSecondaryTap func()
}

func (s *secondaryOnlyWidget) CreateRenderer() fyne.WidgetRenderer {
	rect := canvas.NewRectangle(color.White)
	rect.SetMinSize(fyne.NewSize(100, 30))
	return widget.NewSimpleRenderer(rect)
}

func (s *secondaryOnlyWidget) TappedSecondary(*fyne.PointEvent) {
	if s.onSecondaryTap != nil {
		s.onSecondaryTap()
	}
}

var _ fyne.Tappable = (*tappable)(nil)

type tappable struct {
	tapEvents          []any
	secondaryTapEvents []any
	secondaryTapAction func(*fyne.PointEvent)
}

func (t *tappable) Tapped(e *fyne.PointEvent) {
	t.tapEvents = append(t.tapEvents, e)
}

func (t *tappable) TappedSecondary(e *fyne.PointEvent) {
	t.secondaryTapEvents = append(t.secondaryTapEvents, e)
	if t.secondaryTapAction != nil {
		t.secondaryTapAction(e)
	}
}

func (t *tappable) popTapEvent() (e any) {
	e, t.tapEvents = pop(t.tapEvents)
	return e
}

func (t *tappable) popSecondaryTapEvent() (e any) {
	e, t.secondaryTapEvents = pop(t.secondaryTapEvents)
	return e
}

type draggableTappableObject struct {
	*canvas.Rectangle
	draggable
	tappable
}

var (
	_ fyne.Focusable   = (*focusable)(nil)
	_ fyne.Disableable = (*focusable)(nil)
)

var _ desktop.Keyable = (*keyableFocusable)(nil)

type keyableFocusable struct {
	focusable
	keyDownEvents []*fyne.KeyEvent
	keyUpEvents   []*fyne.KeyEvent
}

func (k *keyableFocusable) KeyDown(ev *fyne.KeyEvent) {
	k.keyDownEvents = append(k.keyDownEvents, ev)
}

func (k *keyableFocusable) KeyUp(ev *fyne.KeyEvent) {
	k.keyUpEvents = append(k.keyUpEvents, ev)
}

type focusable struct {
	canvas.Rectangle
	id             string // helps identifying instances in comparisons
	focused        bool
	focusedTimes   int
	unfocusedTimes int
	disabled       bool
}

func (f *focusable) Tapped(*fyne.PointEvent) {
	d.CanvasForObject(f).Focus(f)
}

func (*focusable) TypedRune(rune) {
}

func (*focusable) TypedKey(*fyne.KeyEvent) {
}

func (f *focusable) FocusGained() {
	f.focusedTimes++
	if f.Disabled() {
		return
	}
	f.focused = true
}

func (f *focusable) FocusLost() {
	f.unfocusedTimes++
	f.focused = false
}

func (f *focusable) Enable() {
	f.disabled = false
}

func (f *focusable) Disable() {
	f.disabled = true
}

func (f *focusable) Disabled() bool {
	return f.disabled
}

type typedShortcutable struct {
	focusable
	capturedShortcuts []fyne.Shortcut
}

func (ts *typedShortcutable) TypedShortcut(s fyne.Shortcut) {
	ts.capturedShortcuts = append(ts.capturedShortcuts, s)
}

var _ fyne.Scrollable = (*scrollable)(nil)

type scrollable struct {
	*canvas.Rectangle
	events []any
}

func (s *scrollable) Scrolled(e *fyne.ScrollEvent) {
	s.events = append(s.events, e)
}

func (s *scrollable) popScrollEvent() (e any) {
	e, s.events = pop(s.events)
	return e
}

//
// Test helper
//

func pop(s []any) (any, []any) {
	if len(s) == 0 {
		return nil, s
	}
	return s[0], s[1:]
}

type doubleTappableButton struct {
	widget.Button

	onDoubleTap func()
}

func (t *doubleTappableButton) DoubleTapped(_ *fyne.PointEvent) {
	t.onDoubleTap()
}

func newDoubleTappableButton() *doubleTappableButton {
	but := &doubleTappableButton{}
	but.ExtendBaseWidget(but)

	return but
}

type tabbable struct {
	focusable
	acceptTabCallCount int
}

func (t *tabbable) AcceptsTab() bool {
	t.acceptTabCallCount++
	return true
}

type safeWindow struct {
	*window
}

func (s *safeWindow) Canvas() (ret *safeCanvas) {
	runOnMain(func() {
		ret = &safeCanvas{glCanvas: s.window.Canvas().(*glCanvas)}
	})
	return ret
}

func (s *safeWindow) Close() {
	runOnMain(s.window.Close)
}

func (s *safeWindow) Resize(size fyne.Size) {
	runOnMain(func() {
		s.window.Resize(size)
	})
}

func (s *safeWindow) SetContent(content fyne.CanvasObject) {
	runOnMain(func() {
		s.window.SetContent(content)
	})
}

func (s *safeWindow) SetFixedSize(fixed bool) {
	runOnMain(func() {
		s.window.SetFixedSize(fixed)
	})
}

func (s *safeWindow) SetOnClosed(fn func()) {
	runOnMain(func() {
		s.window.SetOnClosed(fn)
	})
}

func (s *safeWindow) SetPadded(padded bool) {
	runOnMain(func() {
		s.window.SetPadded(padded)
	})
}

func (s *safeWindow) closed(v *glfw.Window) {
	runOnMain(func() {
		s.window.closed(v)
	})
}

func (s *safeWindow) charInput(viewport *glfw.Window, char rune) {
	runOnMain(func() {
		s.window.charInput(viewport, char)
	})
}

func (s *safeWindow) keyPressed(w *glfw.Window, key glfw.Key, scancode int, action glfw.Action, mods glfw.ModifierKey) {
	runOnMain(func() {
		s.window.keyPressed(w, key, scancode, action, mods)
	})
}

func (s *safeWindow) moveMouse(xpos, ypos float64) {
	s.mouseMoved(s.viewport, xpos, ypos)
	s.mousePosUpdateProcessed = true
	s.processMouseMoved(s.newMousePosX, s.newMousePosY)
}
