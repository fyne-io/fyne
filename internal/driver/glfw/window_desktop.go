//go:build !wasm && !test_web_driver

package glfw

import (
	"bytes"
	"context"
	"image"
	_ "image/png" // for the icon
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/internal"
	"fyne.io/fyne/v2/internal/async"
	"fyne.io/fyne/v2/internal/build"
	"fyne.io/fyne/v2/internal/cache"
	"fyne.io/fyne/v2/internal/goos"
	"fyne.io/fyne/v2/internal/painter"
	"fyne.io/fyne/v2/internal/painter/gl"
	"fyne.io/fyne/v2/internal/scale"
	"fyne.io/fyne/v2/internal/svg"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"github.com/go-gl/glfw/v3.4/glfw"
)

const (
	defaultTitle              = "Fyne Application"
	disableDPIDetectionEnvKey = "FYNE_DISABLE_DPI_DETECTION"
)

// Input modes.
const (
	CursorMode             glfw.InputMode = glfw.CursorMode
	StickyKeysMode         glfw.InputMode = glfw.StickyKeysMode
	StickyMouseButtonsMode glfw.InputMode = glfw.StickyMouseButtonsMode
	LockKeyMods            glfw.InputMode = glfw.LockKeyMods
	RawMouseMotion         glfw.InputMode = glfw.RawMouseMotion
)

// Cursor mode values.
const (
	CursorNormal   int = glfw.CursorNormal
	CursorHidden   int = glfw.CursorHidden
	CursorDisabled int = glfw.CursorDisabled
)

var cursors [desktop.HiddenCursor + 1]*glfw.Cursor

func initCursors() {
	cursors = [desktop.HiddenCursor + 1]*glfw.Cursor{
		desktop.DefaultCursor:    glfw.CreateStandardCursor(glfw.ArrowCursor),
		desktop.TextCursor:       glfw.CreateStandardCursor(glfw.IBeamCursor),
		desktop.CrosshairCursor:  glfw.CreateStandardCursor(glfw.CrosshairCursor),
		desktop.PointerCursor:    glfw.CreateStandardCursor(glfw.HandCursor),
		desktop.HResizeCursor:    glfw.CreateStandardCursor(glfw.HResizeCursor),
		desktop.VResizeCursor:    glfw.CreateStandardCursor(glfw.VResizeCursor),
		desktop.NESWResizeCursor: glfw.CreateStandardCursor(glfw.ResizeNESWCursor),
		desktop.NWSEResizeCursor: glfw.CreateStandardCursor(glfw.ResizeNWSECursor),
		desktop.HiddenCursor:     nil,
	}
}

// Declare conformity to Window interface
var _ fyne.Window = (*window)(nil)

type window struct {
	viewport *glfw.Window
	frame    presentGate

	csdMargin      int
	appContent     fyne.CanvasObject
	decorations    *decoratedWindow
	titleLabel     *widget.RichText
	onStateChanged func()
	maximized      bool
	hasFocus       bool
	focusHoldUntil time.Time
	tiledEdges     int
	tiledWidth     int
	tiledHeight    int
	floatingWidth  int
	floatingHeight int

	// pendingResize keeps the latest size sent by the compositor; it is
	// applied once per frame instead of once per configure event.
	pendingResize    fyne.Size
	hasPendingResize bool
	created          bool
	decorate         bool
	closing          bool
	fixedSize        bool

	cursor       desktop.Cursor
	customCursor *glfw.Cursor
	canvas       *glCanvas
	driver       *gLDriver
	title        string
	icon         fyne.Resource
	mainmenu     *fyne.MainMenu

	master                          bool
	fullScreen, fullScreenSecondary bool
	centered, visible, onTop        bool

	mousePosUpdateProcessed    bool
	newMousePosX, newMousePosY float64
	mousePos                   fyne.Position
	mouseDragged               fyne.Draggable
	mouseDraggedObjStart       fyne.Position
	mouseDraggedOffset         fyne.Position
	mouseDragPos               fyne.Position
	mouseDragStarted           bool
	mouseButton                desktop.MouseButton
	mouseOver                  desktop.Hoverable
	mouseLastClick             fyne.CanvasObject
	mousePressed               fyne.CanvasObject
	mouseClickCount            int
	mouseCancelFunc            context.CancelFunc

	onClosed           func()
	onCloseIntercepted func()

	menuTogglePending       fyne.KeyName
	menuDeactivationPending fyne.KeyName

	xpos, ypos                      int
	width, height                   int
	requestedWidth, requestedHeight int
	shouldWidth, shouldHeight       int
	shouldExpand                    bool

	pending []func()

	lastWalkedTime   time.Time
	sizeLimitWarning sync.Once
}

func (w *window) SetFullScreen(full bool) {
	w.fullScreen = full
	w.fullScreenSecondary = false

	if w.view() != nil {
		async.EnsureMain(func() {
			w.doSetFullScreen(full)
		})
	}
}

func (w *window) RequestAlwaysOnTop() {
	w.onTop = true

	if w.view() != nil {
		async.EnsureMain(func() {
			w.view().SetAttrib(glfw.Floating, glfw.True)
		})
	}
}

func (w *window) RequestFullScreenSecondary() {
	w.fullScreenSecondary = true
	w.fullScreen = true

	if w.view() != nil {
		async.EnsureMain(func() {
			w.doSetFullScreen2(true)
		})
	}
}

func (w *window) RequestPosition(x, y int) {
	w.xpos = x
	w.ypos = y

	if w.view() != nil {
		w.view().SetPos(x, y)
	}
}

func (w *window) CenterOnScreen() {
	if build.IsWayland {
		return
	}

	w.centered = true

	w.runOnMainWhenCreated(w.doCenterOnScreen)
}

func (w *window) SetOnDropped(dropped func(pos fyne.Position, items []fyne.URI)) {
	w.runOnMainWhenCreated(func() {
		w.viewport.SetDropCallback(func(_ *glfw.Window, names []string) {
			if dropped == nil {
				return
			}

			uris := make([]fyne.URI, len(names))
			for i, name := range names {
				uris[i] = storage.NewFileURI(name)
			}

			w.ensurePositionProcessed()
			dropped(w.mousePos, uris)
		})
	})
}

func (w *window) doCenterOnScreen() {
	viewWidth, viewHeight := w.screenSize(w.canvas.size)
	if w.width > viewWidth { // in case our window has not called back to canvas size yet
		viewWidth = w.width
	}
	if w.height > viewHeight {
		viewHeight = w.height
	}

	// get window dimensions in pixels
	monitor := w.getMonitorForWindow()
	monMode := monitor.GetVideoMode()
	if monMode == nil { // monitor was disconnected
		return
	}

	// these come into play when dealing with multiple monitors
	monX, monY := monitor.GetPos()

	// math them to the middle
	newX := (monMode.Width-viewWidth)/2 + monX
	newY := (monMode.Height-viewHeight)/2 + monY

	// set new window coordinates
	w.viewport.SetPos(newX, newY)
}

func (w *window) RequestFocus() {
	if build.IsWayland || w.view() == nil {
		return
	}

	w.runOnMainWhenCreated(w.viewport.Focus)
}

func (w *window) SetIcon(icon fyne.Resource) {
	w.icon = icon
	if build.IsWayland {
		return
	}

	if icon == nil {
		appIcon := fyne.CurrentApp().Icon()
		if appIcon != nil {
			w.SetIcon(appIcon)
		}
		return
	}

	w.runOnMainWhenCreated(func() {
		if w.icon == nil {
			w.viewport.SetIcon(nil)
			return
		}

		var img image.Image
		if svg.IsResourceSVG(w.icon) {
			img = painter.PaintImage(&canvas.Image{Resource: w.icon}, nil, windowIconSize, windowIconSize)
		} else {
			pix, _, err := image.Decode(bytes.NewReader(w.icon.Content()))
			if err != nil {
				fyne.LogError("Failed to decode image for window icon", err)
				return
			}
			img = pix
		}

		w.viewport.SetIcon([]image.Image{img})
	})
}

func (w *window) SetMaster() {
	w.master = true
}

func (w *window) fitContent() {
	if w.canvas.Content() == nil || (w.fullScreen && w.visible) {
		return
	}

	if w.isClosing() {
		return
	}

	minWidth, minHeight := w.minSizeOnScreen()
	view := w.viewport
	w.shouldWidth, w.shouldHeight = w.width, w.height
	if w.width < minWidth || w.height < minHeight {
		if w.width < minWidth {
			w.shouldWidth = minWidth
		}
		if w.height < minHeight {
			w.shouldHeight = minHeight
		}
		w.shouldExpand = true // queue the resize to happen on main
	}
	if w.fixedSize {
		if w.shouldWidth > w.requestedWidth {
			w.requestedWidth = w.shouldWidth
		}
		if w.shouldHeight > w.requestedHeight {
			w.requestedHeight = w.shouldHeight
		}
		view.SetSizeLimits(w.requestedWidth, w.requestedHeight, w.requestedWidth, w.requestedHeight)
	} else {
		view.SetSizeLimits(minWidth, minHeight, glfw.DontCare, glfw.DontCare)
	}
}

// getMonitorScale returns the scale factor for a given monitor, handling platform-specific cases
func getMonitorScale(monitor *glfw.Monitor) float32 {
	const steamDeckIncorrectlyReportedDisplaySize = 60
	widthMm, heightMm := monitor.GetPhysicalSize()
	if runtime.GOOS == goos.Linux && widthMm == steamDeckIncorrectlyReportedDisplaySize && heightMm == steamDeckIncorrectlyReportedDisplaySize { // Steam Deck incorrectly reports 6cm square!
		return 1.0
	}

	videoMode := monitor.GetVideoMode()
	if videoMode == nil { // monitor was disconnected
		return 1.0
	}
	return calculateDetectedScale(widthMm, videoMode.Width)
}

// getScaledMonitorSize returns the monitor dimensions adjusted for scaling
func getScaledMonitorSize(monitor *glfw.Monitor) fyne.Size {
	videoMode := monitor.GetVideoMode()
	if videoMode == nil { // monitor was disconnected
		return fyne.NewSize(0, 0)
	}
	s := getMonitorScale(monitor)

	scaledWidth := float32(videoMode.Width) / s
	scaledHeight := float32(videoMode.Height) / s
	return fyne.NewSize(scaledWidth, scaledHeight)
}

func (w *window) getMonitorForWindow() *glfw.Monitor {
	if !build.IsWayland {
		x, y := w.xpos, w.ypos
		if w.fullScreen {
			x, y = w.viewport.GetPos()
		}
		xOff := x + (w.width / 2)
		yOff := y + (w.height / 2)

		for _, monitor := range glfw.GetMonitors() {
			x, y := monitor.GetPos()

			if x > xOff || y > yOff {
				continue
			}

			scaledSize := getScaledMonitorSize(monitor)
			if x+int(scaledSize.Width) <= xOff || y+int(scaledSize.Height) <= yOff {
				continue
			}

			return monitor
		}
	}

	// try built-in function to detect monitor if above logic didn't succeed
	// if it doesn't work then return primary monitor as default
	monitor := w.viewport.GetMonitor()
	if monitor == nil {
		monitor = glfw.GetPrimaryMonitor()
	}
	return monitor
}

// findSiblingMonitor returns the monitor of an already-visible window in this app, or nil.
func (w *window) findSiblingMonitor() *glfw.Monitor {
	for _, other := range w.driver.AllWindows() {
		ow, ok := other.(*window)
		if !ok || ow == w || !ow.visible || ow.viewport == nil {
			continue
		}
		return ow.getMonitorForWindow()
	}
	return nil
}

func (w *window) detectScale() float32 {
	if build.IsWayland { // Wayland controls scale through content scaling
		return 1
	}

	// check if DPI detection is disabled
	env := os.Getenv(disableDPIDetectionEnvKey)
	if strings.EqualFold(env, "true") || strings.EqualFold(env, "t") || env == "1" {
		return 1
	}

	monitor := w.getMonitorForWindow()
	if monitor == nil {
		return 1
	}

	return getMonitorScale(monitor)
}

func (w *window) moved(win *glfw.Window, x, y int) {
	w.movedWithState(win.GetAttrib(glfw.Iconified), x, y)
}

func (w *window) movedWithState(iconified, x, y int) {
	// Windows can move a minimized window before delivering the iconify callback.
	if iconified == glfw.True {
		return
	}
	w.processMoved(x, y)
}

// trackFloatingSize remembers the last size the window had while it was free
// to resize, so it can be restored when the compositor un-tiles it. GLFW
// updates the tiled state before it emits the size callback, so a configure
// that tiles the window is not mistaken for a floating size.
func (w *window) trackFloatingSize() {
	if w.maximized || w.fullScreen {
		return
	}
	if w.viewport != nil && w.viewport.TiledEdges() != 0 {
		return
	}
	if w.width > 0 && w.height > 0 {
		w.floatingWidth, w.floatingHeight = w.width, w.height
	}
}

func (w *window) maximizedChanged(_ *glfw.Window, maximized bool) {
	w.maximized = maximized
	w.refreshDecorations()
	if w.onStateChanged != nil {
		w.onStateChanged()
	}
}

func (w *window) resized(_ *glfw.Window, width, height int) {
	w.handleResizeEvent(width, height)
}

// handleResizeEvent applies the resize right away on macOS, where the live
// resize loop blocks glfw.PollEvents until the drag ends and a deferred resize
// would keep the old frame stretched for the whole drag. Windows also blocks
// in PollEvents but repaints from the refresh callback, so it coalesces events
// through queueResize like Wayland.
func (w *window) handleResizeEvent(width, height int) {
	if runtime.GOOS == "darwin" {
		w.processResized(width, height)
		return
	}
	w.queueResize(width, height)
}

// queueResize stores the latest window size. Compositors send many configure
// events during an interactive resize and applying each of them costs a full
// layout, which makes the window stutter: only the last size matters.
func (w *window) queueResize(width, height int) {
	canvasSize := w.computeCanvasSize(width, height)
	if !w.fullScreen {
		w.width = scale.ToScreenCoordinate(w.canvas, canvasSize.Width)
		w.height = scale.ToScreenCoordinate(w.canvas, canvasSize.Height)
	}
	w.trackFloatingSize()

	if !w.visible {
		w.canvas.Resize(canvasSize)
		return
	}
	if w.fixedSize {
		w.canvas.Resize(canvasSize)
		w.fitContent()
		return
	}

	w.pendingResize = canvasSize
	w.hasPendingResize = true
}

// takePendingResize returns the size queued by queueResize, if any, and clears
// the pending flag so that a size is only applied once per frame.
func (w *window) takePendingResize() (fyne.Size, bool) {
	if !w.hasPendingResize {
		return fyne.Size{}, false
	}

	size := w.pendingResize
	w.hasPendingResize = false
	return size, true
}

// clearPendingResize discards a queued resize that an immediate resize has
// already superseded.
func (w *window) clearPendingResize() {
	w.hasPendingResize = false
}

// drawPendingFrame applies the latest queued resize and repaints the window
// right away. On Windows, glfw.PollEvents blocks inside the platform live
// resize loop, so the render loop cannot run until the drag ends; GLFW calls
// the window refresh callback during that loop instead.
func (w *window) drawPendingFrame() {
	if w.isClosing() || !w.visible {
		return
	}

	resized := false
	if size, ok := w.takePendingResize(); ok {
		w.RunWithContext(func() {
			w.platformResize(size)
		})
		resized = true
	}

	w.driver.animation.TickAnimations()
	if !decideRepaint(w.visible, w.frame.ready(), w.canvas.CheckDirtyAndClear) {
		return
	}
	w.RunWithContext(func() {
		w.driver.repaintWindow(w)
	})
	if resized && runtime.GOOS == goos.Windows {
		// Windows may keep the newly exposed area transparent until the
		// resized framebuffer has been presented twice.
		w.RunWithContext(func() {
			w.driver.repaintWindow(w)
		})
	}
	w.updateAccessibility()
}

func (w *window) processRefresh() {
	refreshWindow(w)
	if runtime.GOOS == goos.Windows {
		w.drawPendingFrame()
	}
}

func (w *window) scaled(_ *glfw.Window, x, _ float32) {
	if build.IsWayland {
		w.canvas.texScale = x
		w.canvas.Refresh(w.canvas.content)
		return
	}
	// Reload scale on XWayland.
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		w.canvas.reloadScale()
	}
}

func (w *window) frameSized(_ *glfw.Window, width, height int) {
	w.processFrameSized(width, height)
}

func (w *window) refresh(_ *glfw.Window) {
	w.processRefresh()
}

func (w *window) closed(viewport *glfw.Window) {
	if viewport != nil {
		viewport.SetShouldClose(false) // reset the closed flag until we check the veto in processClosed
	}

	w.processClosed()
}

func fyneToNativeCursor(cursor desktop.Cursor) (*glfw.Cursor, bool) {
	cursorType, standard := cursor.(desktop.StandardCursor)
	if !standard {
		img, x, y := cursor.Image()
		if img == nil {
			return nil, true
		}
		return glfw.CreateCursor(img, x, y), true
	}

	if cursorType < 0 || cursorType >= desktop.StandardCursor(len(cursors)) {
		return cursors[desktop.DefaultCursor], false
	}

	return cursors[cursorType], false
}

func (w *window) SetCursor(cursor *glfw.Cursor) {
	async.EnsureMain(func() {
		w.viewport.SetCursor(cursor)
	})
}

func (w *window) setCustomCursor(rawCursor *glfw.Cursor, isCustomCursor bool) {
	if w.customCursor != nil {
		w.customCursor.Destroy()
		w.customCursor = nil
	}
	if isCustomCursor {
		w.customCursor = rawCursor
	}
}

func (w *window) mouseMoved(_ *glfw.Window, xpos, ypos float64) {
	w.newMousePosX = xpos
	w.newMousePosY = ypos
	w.mousePosUpdateProcessed = false
}

func (w *window) mouseClicked(_ *glfw.Window, btn glfw.MouseButton, action glfw.Action, mods glfw.ModifierKey) {
	button, modifiers := convertMouseButton(btn, mods)
	mouseAction := convertAction(action)

	w.processMouseClicked(button, mouseAction, modifiers)
}

func (w *window) mouseScrolled(viewport *glfw.Window, xoff float64, yoff float64) {
	if runtime.GOOS != goos.Darwin && xoff == 0 &&
		(viewport.GetKey(glfw.KeyLeftShift) == glfw.Press ||
			viewport.GetKey(glfw.KeyRightShift) == glfw.Press) {
		xoff, yoff = yoff, xoff
	}

	w.processMouseScrolled(xoff, yoff)
}

func convertMouseButton(btn glfw.MouseButton, mods glfw.ModifierKey) (desktop.MouseButton, fyne.KeyModifier) {
	modifier := desktopModifier(mods)
	rightClick := false
	if runtime.GOOS == goos.Darwin {
		if modifier&fyne.KeyModifierControl != 0 {
			rightClick = true
			modifier &^= fyne.KeyModifierControl
		}
		if modifier&fyne.KeyModifierSuper != 0 {
			modifier |= fyne.KeyModifierControl
			modifier &^= fyne.KeyModifierSuper
		}
	}

	switch btn {
	case glfw.MouseButton1:
		if rightClick {
			return desktop.MouseButtonSecondary, modifier
		}
		return desktop.MouseButtonPrimary, modifier
	case glfw.MouseButton2:
		return desktop.MouseButtonSecondary, modifier
	case glfw.MouseButton3:
		return desktop.MouseButtonTertiary, modifier
	default:
		return 0, modifier
	}
}

//gocyclo:ignore
func glfwKeyToKeyName(key glfw.Key) fyne.KeyName {
	switch key {
	// numbers - lookup by code to avoid AZERTY using the symbol name instead of number
	case glfw.Key0, glfw.KeyKP0:
		return fyne.Key0
	case glfw.Key1, glfw.KeyKP1:
		return fyne.Key1
	case glfw.Key2, glfw.KeyKP2:
		return fyne.Key2
	case glfw.Key3, glfw.KeyKP3:
		return fyne.Key3
	case glfw.Key4, glfw.KeyKP4:
		return fyne.Key4
	case glfw.Key5, glfw.KeyKP5:
		return fyne.Key5
	case glfw.Key6, glfw.KeyKP6:
		return fyne.Key6
	case glfw.Key7, glfw.KeyKP7:
		return fyne.Key7
	case glfw.Key8, glfw.KeyKP8:
		return fyne.Key8
	case glfw.Key9, glfw.KeyKP9:
		return fyne.Key9

	// non-printable
	case glfw.KeyEscape:
		return fyne.KeyEscape
	case glfw.KeyEnter:
		return fyne.KeyReturn
	case glfw.KeyTab:
		return fyne.KeyTab
	case glfw.KeyBackspace:
		return fyne.KeyBackspace
	case glfw.KeyInsert:
		return fyne.KeyInsert
	case glfw.KeyDelete:
		return fyne.KeyDelete
	case glfw.KeyRight:
		return fyne.KeyRight
	case glfw.KeyLeft:
		return fyne.KeyLeft
	case glfw.KeyDown:
		return fyne.KeyDown
	case glfw.KeyUp:
		return fyne.KeyUp
	case glfw.KeyPageUp:
		return fyne.KeyPageUp
	case glfw.KeyPageDown:
		return fyne.KeyPageDown
	case glfw.KeyHome:
		return fyne.KeyHome
	case glfw.KeyEnd:
		return fyne.KeyEnd

	case glfw.KeySpace:
		return fyne.KeySpace
	case glfw.KeyKPEnter:
		return fyne.KeyEnter

	// desktop
	case glfw.KeyLeftShift:
		return desktop.KeyShiftLeft
	case glfw.KeyRightShift:
		return desktop.KeyShiftRight
	case glfw.KeyLeftControl:
		return desktop.KeyControlLeft
	case glfw.KeyRightControl:
		return desktop.KeyControlRight
	case glfw.KeyLeftAlt:
		return desktop.KeyAltLeft
	case glfw.KeyRightAlt:
		return desktop.KeyAltRight
	case glfw.KeyLeftSuper:
		return desktop.KeySuperLeft
	case glfw.KeyRightSuper:
		return desktop.KeySuperRight
	case glfw.KeyMenu:
		return desktop.KeyMenu
	case glfw.KeyPrintScreen:
		return desktop.KeyPrintScreen
	case glfw.KeyCapsLock:
		return desktop.KeyCapsLock

	// functions
	case glfw.KeyF1:
		return fyne.KeyF1
	case glfw.KeyF2:
		return fyne.KeyF2
	case glfw.KeyF3:
		return fyne.KeyF3
	case glfw.KeyF4:
		return fyne.KeyF4
	case glfw.KeyF5:
		return fyne.KeyF5
	case glfw.KeyF6:
		return fyne.KeyF6
	case glfw.KeyF7:
		return fyne.KeyF7
	case glfw.KeyF8:
		return fyne.KeyF8
	case glfw.KeyF9:
		return fyne.KeyF9
	case glfw.KeyF10:
		return fyne.KeyF10
	case glfw.KeyF11:
		return fyne.KeyF11
	case glfw.KeyF12:
		return fyne.KeyF12
	}

	return fyne.KeyUnknown
}

func keyCodeToKeyName(code string) fyne.KeyName {
	if len(code) != 1 {
		return fyne.KeyUnknown
	}

	char := code[0]
	if char >= 'a' && char <= 'z' {
		return fyne.KeyName(char ^ ('a' - 'A')) // Corresponding KeyName is uppercase. Convert with simple bit flip.
	}

	switch char {
	case '[':
		return fyne.KeyLeftBracket
	case '\\':
		return fyne.KeyBackslash
	case ']':
		return fyne.KeyRightBracket
	case '\'':
		return fyne.KeyApostrophe
	case ',':
		return fyne.KeyComma
	case '-':
		return fyne.KeyMinus
	case '.':
		return fyne.KeyPeriod
	case '/':
		return fyne.KeySlash
	case '*':
		return fyne.KeyAsterisk
	case '`':
		return fyne.KeyBackTick
	case ';':
		return fyne.KeySemicolon
	case '+':
		return fyne.KeyPlus
	case '=':
		return fyne.KeyEqual
	}

	return fyne.KeyUnknown
}

func keyToName(code glfw.Key, scancode int) fyne.KeyName {
	ret := glfwKeyToKeyName(code)
	if ret != fyne.KeyUnknown {
		return ret
	}

	keyName := safeGetKeyName(code, scancode)
	return keyCodeToKeyName(keyName)
}

func safeGetKeyName(key glfw.Key, scancode int) string {
	defer func() {
		if r := recover(); r != nil {
			err, _ := r.(error)
			fyne.LogError("Failed to get GLFW key name", err)
		}
	}()
	return glfw.GetKeyName(key, scancode)
}

func convertAction(action glfw.Action) action {
	switch action {
	case glfw.Press:
		return press
	case glfw.Release:
		return release
	case glfw.Repeat:
		return repeat
	}
	panic("Could not convert glfw.Action.")
}

func convertASCII(key glfw.Key) fyne.KeyName {
	if key < glfw.KeyA || key > glfw.KeyZ {
		return fyne.KeyUnknown
	}

	return fyne.KeyName(rune(key))
}

func (w *window) keyPressed(_ *glfw.Window, key glfw.Key, scancode int, action glfw.Action, mods glfw.ModifierKey) {
	keyName := keyToName(key, scancode)
	keyDesktopModifier := desktopModifier(mods)
	w.driver.currentKeyModifiers = desktopModifierCorrected(mods, key, action)
	keyAction := convertAction(action)
	keyASCII := convertASCII(key)

	w.processKeyPressed(keyName, keyASCII, scancode, keyAction, keyDesktopModifier)
}

func desktopModifier(mods glfw.ModifierKey) fyne.KeyModifier {
	var m fyne.KeyModifier
	if (mods & glfw.ModShift) != 0 {
		m |= fyne.KeyModifierShift
	}
	if (mods & glfw.ModControl) != 0 {
		m |= fyne.KeyModifierControl
	}
	if (mods & glfw.ModAlt) != 0 {
		m |= fyne.KeyModifierAlt
	}
	if (mods & glfw.ModSuper) != 0 {
		m |= fyne.KeyModifierSuper
	}
	return m
}

func desktopModifierCorrected(mods glfw.ModifierKey, key glfw.Key, action glfw.Action) fyne.KeyModifier {
	// On X11, pressing/releasing modifier keys does not include newly pressed/released keys in 'mod' mask.
	// https://github.com/glfw/glfw/issues/1630
	switch action {
	case glfw.Press:
		mods |= glfwKeyToModifier(key)
	case glfw.Release:
		mods &= ^glfwKeyToModifier(key)
	}
	return desktopModifier(mods)
}

func glfwKeyToModifier(key glfw.Key) glfw.ModifierKey {
	switch key {
	case glfw.KeyLeftControl, glfw.KeyRightControl:
		return glfw.ModControl
	case glfw.KeyLeftAlt, glfw.KeyRightAlt:
		return glfw.ModAlt
	case glfw.KeyLeftShift, glfw.KeyRightShift:
		return glfw.ModShift
	case glfw.KeyLeftSuper, glfw.KeyRightSuper:
		return glfw.ModSuper
	default:
		return 0
	}
}

// charInput defines the character with modifiers callback which is called when a
// Unicode character is input.
//
// Characters do not map 1:1 to physical keys, as a key may produce zero, one or more characters.
func (w *window) charInput(_ *glfw.Window, char rune) {
	w.processCharInput(char)
}

func (w *window) focused(_ *glfw.Window, focused bool) {
	w.processFocused(focused)

	// A Wayland compositor may report a transient focus loss while it grabs
	// the pointer for an interactive move or resize. Do not let the decorations
	// flip to their inactive look during the gesture.
	if !focused && time.Now().Before(w.focusHoldUntil) {
		w.focusHoldUntil = time.Time{}
		return
	}
	w.focusHoldUntil = time.Time{}

	// The decorations follow the focus: the title text and buttons dim and
	// the shadow steps back while the window is not active.
	if w.hasFocus != focused {
		w.hasFocus = focused
		w.refreshDecorations()
	}
}

func (*window) DetachCurrentContext() {
	glfw.DetachCurrentContext()
}

func (w *window) RescaleContext() {
	if w.isClosing() {
		return
	}
	w.fitContent()

	if w.fullScreen {
		w.width, w.height = w.viewport.GetSize()
		scaledFull := fyne.NewSize(
			scale.ToFyneCoordinate(w.canvas, w.width),
			scale.ToFyneCoordinate(w.canvas, w.height),
		)
		w.canvas.Resize(scaledFull)
		return
	}

	size := internal.MaxSizes(w.canvas.size, w.canvas.MinSize())
	newWidth, newHeight := w.screenSize(size)
	w.viewport.SetSize(newWidth, newHeight)

	// Ensure textures re-rasterize at the new scale
	w.RunWithContext(func() {
		cache.DeleteTextTexturesFor(w.canvas)
	})
	w.canvas.content.Refresh()
}

func (w *window) create() {
	const fallbackScreenSize = 10

	// make the window hidden, we will set it up and then show it later
	glfw.WindowHint(glfw.Visible, glfw.False)
	if w.decorate && build.IsWayland {
		// Fyne draws the client-side decorations itself on Wayland; libdecor
		// is disabled in initGLFW and the window itself must stay undecorated
		// for the helpers to own the xdg_toplevel.
		glfw.WindowHint(glfw.TransparentFramebuffer, glfw.True)
		os.Setenv("FYNE_TRANSPARENT", "1")
		glfw.WindowHint(glfw.Decorated, glfw.False)
	} else if w.decorate {
		glfw.WindowHint(glfw.Decorated, glfw.True)
	} else {
		glfw.WindowHint(glfw.Decorated, glfw.False)
	}
	if w.fixedSize {
		glfw.WindowHint(glfw.Resizable, glfw.False)
	} else {
		glfw.WindowHint(glfw.Resizable, glfw.True)
	}
	if w.onTop {
		glfw.WindowHint(glfw.Floating, glfw.True)
	} else {
		glfw.WindowHint(glfw.Floating, glfw.False)
	}
	glfw.WindowHint(glfw.AutoIconify, glfw.False)
	initWindowHints()
	if build.IsWayland {
		glfw.WindowHintString(glfw.WaylandAppID, fyne.CurrentApp().UniqueID())
	}

	pixWidth, pixHeight := w.screenSize(w.canvas.size)
	pixWidth = int(max(float32(pixWidth), float32(w.width)))
	if pixWidth == 0 {
		pixWidth = fallbackScreenSize
	}
	pixHeight = int(max(float32(pixHeight), float32(w.height)))
	if pixHeight == 0 {
		pixHeight = fallbackScreenSize
	}

	win, err := glfw.CreateWindow(pixWidth, pixHeight, w.title, nil, nil)
	if err != nil {
		w.driver.initFailed("window creation error", err)
		return
	}

	w.viewport = win
	if w.view() == nil { // something went wrong above, it will have been logged
		return
	}

	// macOS 26 places new windows on a different screen than existing app windows;
	// default new windows onto the same monitor as a visible sibling when no position was set.
	if runtime.GOOS == goos.Darwin && !build.IsWayland && w.xpos == 0 && w.ypos == 0 {
		if monitor := w.findSiblingMonitor(); monitor != nil {
			monMode := monitor.GetVideoMode()
			if monMode != nil { // monitor was disconnected
				monX, monY := monitor.GetPos()
				w.xpos = monX + (monMode.Width-pixWidth)/2
				w.ypos = monY + (monMode.Height-pixHeight)/2
			}
		}
	}

	if (w.xpos != 0 || w.ypos != 0) && !build.IsWayland {
		win.SetPos(w.xpos, w.ypos)
	}

	// run the GL init on the draw thread
	w.RunWithContext(func() {
		w.canvas.SetPainter(gl.NewPainter(w.canvas, w))
		w.canvas.Painter().Init()

		if build.IsWayland || runtime.GOOS == goos.Windows {
			glfw.SwapInterval(0)
		}
	})

	w.setDarkMode()

	win.SetCloseCallback(w.closed)
	win.SetPosCallback(w.moved)
	win.SetSizeCallback(w.resized)
	win.SetMaximizeCallback(w.maximizedChanged)
	win.SetFramebufferSizeCallback(w.frameSized)
	win.SetRefreshCallback(w.refresh)
	win.SetContentScaleCallback(w.scaled)
	win.SetCursorPosCallback(w.mouseMoved)
	win.SetMouseButtonCallback(w.mouseClicked)
	win.SetScrollCallback(w.mouseScrolled)
	win.SetKeyCallback(w.keyPressed)
	win.SetCharCallback(w.charInput)
	win.SetFocusCallback(w.focused)
	// A window may be created without the focus, so read the real state instead
	// of assuming it: the decorations are built with it.
	w.hasFocus = win.GetAttrib(glfw.Focused) == 1

	w.canvas.detectedScale = w.detectScale()
	w.canvas.scale = w.calculatedScale()
	w.canvas.texScale = w.detectTextureScale()
	// update window size now we have scaled detected
	w.fitContent()

	w.drainPendingEvents()

	if w.FixedSize() && (w.requestedWidth == 0 || w.requestedHeight == 0) {
		bigEnough := w.canvas.canvasSize(w.canvas.Content().MinSize())
		w.width, w.height = w.screenSize(bigEnough)
		w.shouldWidth, w.shouldHeight = w.width, w.height
	}

	w.requestedWidth, w.requestedHeight = w.width, w.height
	// order of operation matters so we do these last items in order
	w.viewport.SetSize(w.shouldWidth, w.shouldHeight) // ensure we requested latest size

	// Initialize accessibility support
	w.initAccessibilityForWindow()
}

func (w *window) view() *glfw.Window {
	if w.closing {
		return nil
	}
	return w.viewport
}

// RequestWindowMove starts an interactive window move (client-side decorations).
func (w *window) RequestWindowMove() {
	if w.viewport != nil {
		w.focusHoldUntil = time.Now().Add(time.Second)
		w.viewport.RequestWindowMove()
	}
}

// RequestWindowResize starts an interactive window resize from the given edges.
func (w *window) RequestWindowResize(edges int) {
	if w.viewport != nil {
		w.focusHoldUntil = time.Now().Add(time.Second)
		w.viewport.RequestWindowResize(edges)
	}
}

// RequestWindowMinimize iconifies the window.
func (w *window) RequestWindowMinimize() {
	if w.viewport != nil {
		w.viewport.Iconify()
	}
}

// RequestWindowMaximize toggles the maximized state of the window.
func (w *window) RequestWindowMaximize() {
	if w.viewport == nil {
		return
	}
	if w.viewport.GetAttrib(glfw.Maximized) == 1 {
		w.viewport.Restore()
		return
	}
	w.viewport.Maximize()
}

// SetWindowMargin declares a transparent margin around the visible content.
func (w *window) SetWindowMargin(margin int) {
	w.csdMargin = margin
	w.applyWindowMargin()
}

// IsMaximized reports whether the window is currently maximized.
func (w *window) IsMaximized() bool {
	return w.maximized
}

// refreshWindowState polls the compositor state that has no GLFW callback
// (tiled edges) and notifies the application when it changes.
func (w *window) refreshWindowState() {
	if w.viewport == nil {
		return
	}
	tiled := w.viewport.TiledEdges()
	if tiled == w.tiledEdges {
		return
	}
	if w.tiledStateChanged(tiled) {
		w.restoreFloatingSize()
	}
	w.refreshDecorations()
	if w.onStateChanged != nil {
		w.onStateChanged()
	}
}

// tiledStateChanged records a change of the compositor tiled state. Leaving a
// tiled edge is special: the compositor sends a 0x0 configure and lets the
// client choose the size, so there is no size callback to restore the window.
// It returns true when the caller must restore the floating size; false when
// the compositor already chose a size, and when the window is now maximized or
// full screen, because those states own the geometry.
func (w *window) tiledStateChanged(tiled int) bool {
	wasTiled := w.tiledEdges != 0
	w.tiledEdges = tiled

	if tiled != 0 {
		// The configure that tiled the window has already applied its size.
		w.tiledWidth, w.tiledHeight = w.width, w.height
		return false
	}
	if !wasTiled || w.maximized || w.fullScreen {
		return false
	}
	if w.width != w.tiledWidth || w.height != w.tiledHeight {
		// The compositor restored a size in the configure, nothing to do.
		return false
	}
	return w.floatingWidth > 0 && w.floatingHeight > 0
}

// restoreFloatingSize asks the compositor for the size the window had before it
// was tiled. Setting the surface size does not emit a resize callback on
// Wayland, so processResized applies the new size to the canvas as well.
func (w *window) restoreFloatingSize() {
	w.viewport.SetSize(w.floatingWidth, w.floatingHeight)
	w.processResized(w.floatingWidth, w.floatingHeight)
}

// TiledEdges returns the edges the window is tiled against, or 0 when floating.
func (w *window) TiledEdges() int {
	if w.viewport == nil {
		return 0
	}
	return w.viewport.TiledEdges()
}

// SetOnWindowStateChanged registers a callback for maximize/restore.
func (w *window) SetOnWindowStateChanged(f func()) {
	w.onStateChanged = f
}

// applyWindowMargin tells the compositor about the visible part of the surface:
// the shadow margin is not part of the window, and does not take input.
func (w *window) applyWindowMargin() {
	if w.viewport == nil {
		return
	}

	// Tiled windows dock against the screen edges: no margin and no shadow.
	tiled := w.tiledEdges

	// A maximized, tiled or full screen window has no margin: it fills the area.
	flat := w.maximized || tiled != 0 || w.fullScreen

	if w.csdMargin <= 0 || flat {
		// Reset the input region to the whole surface.
		if flat {
			w.viewport.SetInputRegion(0, 0, 0, 0)
		}
		return
	}
	size := w.canvas.Size()
	margin := w.csdMargin
	width := int(size.Width) - 2*margin
	height := int(size.Height) - 2*margin
	if width <= 0 || height <= 0 {
		return
	}
	// The window geometry is deliberately not set: some compositors feed it
	// back as the next configure size, which shrinks the window by one margin
	// on every focus or workspace change. The input region is enough to let
	// clicks through the shadow.
	w.viewport.SetInputRegion(margin, margin, width, height)
}
