package mobile

import (
	"math"
	"runtime"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	fynecanvas "fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/internal"
	"fyne.io/fyne/v2/internal/animation"
	intapp "fyne.io/fyne/v2/internal/app"
	"fyne.io/fyne/v2/internal/async"
	"fyne.io/fyne/v2/internal/build"
	"fyne.io/fyne/v2/internal/cache"
	intdriver "fyne.io/fyne/v2/internal/driver"
	"fyne.io/fyne/v2/internal/driver/common"
	"fyne.io/fyne/v2/internal/driver/mobile/app"
	"fyne.io/fyne/v2/internal/driver/mobile/event/key"
	"fyne.io/fyne/v2/internal/driver/mobile/event/lifecycle"
	"fyne.io/fyne/v2/internal/driver/mobile/event/mouse"
	"fyne.io/fyne/v2/internal/driver/mobile/event/paint"
	"fyne.io/fyne/v2/internal/driver/mobile/event/size"
	"fyne.io/fyne/v2/internal/driver/mobile/event/touch"
	"fyne.io/fyne/v2/internal/driver/mobile/gl"
	"fyne.io/fyne/v2/internal/goos"
	"fyne.io/fyne/v2/internal/painter"
	pgl "fyne.io/fyne/v2/internal/painter/gl"
	"fyne.io/fyne/v2/internal/scale"
	"fyne.io/fyne/v2/theme"
)

const (
	tapMoveDecay        = 0.97                   // how much should the scroll continue decay on each frame?
	tapMoveEndThreshold = 2.0                    // at what offset will we stop decaying?
	tapMoveInterval     = 16 * time.Millisecond  // approximate frame duration for one flick step
	tapMoveThreshold    = 4.0                    // how far can we move before it is a drag
	tapSecondaryDelay   = 300 * time.Millisecond // how long before secondary tap
	tapDoubleDelay      = 500 * time.Millisecond // max duration between taps for a DoubleTap event
	touchMaxAge         = 100 * time.Millisecond // maximum age of movement used to start a flick
)

// Configuration is the system information about the current device
type Configuration struct {
	SystemTheme fyne.ThemeVariant
}

// ConfiguredDriver is a simple type that allows packages to hook into configuration changes of this driver.
type ConfiguredDriver interface {
	SetOnConfigurationChanged(func(*Configuration))
}

type driver struct {
	app   app.App
	glctx gl.Context

	windows     []fyne.Window
	device      device
	animation   animation.Runner
	currentSize size.Event

	theme           fyne.ThemeVariant
	onConfigChanged func(*Configuration)
	painting        bool
	running         bool
	started         bool       // set once the started hook has run
	pendingOpen     []fyne.URI // open requests the system sent before we started
	queuedFuncs     *async.UnboundedChan[func()]
	inertiaCancel   chan struct{}
	touchPos        fyne.Position
	touchTime       time.Time
	touchVelocity   fyne.Delta
}

// Declare conformity with Driver
var (
	_ fyne.Driver      = (*driver)(nil)
	_ ConfiguredDriver = (*driver)(nil)
)

func init() {
	runtime.LockOSThread()
}

func (d *driver) DoFromGoroutine(fn func(), wait bool) {
	caller := func() {
		if d.queuedFuncs == nil {
			fn() // before the app actually starts
			return
		}
		var done chan struct{}
		if wait {
			done = common.DonePool.Get()
			defer common.DonePool.Put(done)
		}

		d.queuedFuncs.In() <- func() {
			fn()
			if wait {
				done <- struct{}{}
			}
		}

		if wait {
			<-done
		}
	}

	if wait {
		async.EnsureNotMain(caller)
	} else {
		caller()
	}
}

func (d *driver) CreateWindow(title string) fyne.Window {
	c, _ := newCanvas(fyne.CurrentDevice()).(*canvas)
	ret := &window{title: title, canvas: c, isChild: len(d.windows) > 0}
	c.applyContent(&fynecanvas.Rectangle{FillColor: theme.Color(theme.ColorNameBackground)})
	c.SetPainter(pgl.NewPainter(c, ret))
	d.windows = append(d.windows, ret)
	return ret
}

func (d *driver) AllWindows() []fyne.Window {
	return d.windows
}

// currentWindow returns the most recently opened window - we can only show one at a time.
func (d *driver) currentWindow() *window {
	if len(d.windows) == 0 {
		return nil
	}

	var last *window
	for i := len(d.windows) - 1; i >= 0; i-- {
		last, _ = d.windows[i].(*window)
		if last.visible {
			return last
		}
	}

	return last
}

func (*driver) Clipboard() fyne.Clipboard {
	return NewClipboard()
}

func (*driver) RenderedTextSize(text string, textSize float32, style fyne.TextStyle, source fyne.Resource) (fyne.Size, float32) {
	return painter.RenderedTextSize(text, textSize, style, source)
}

func (d *driver) CanvasForObject(fyne.CanvasObject) fyne.Canvas {
	if len(d.windows) == 0 {
		return nil
	}

	// TODO figure out how we handle multiple windows...
	return d.currentWindow().Canvas()
}

func (d *driver) AbsolutePositionForObject(co fyne.CanvasObject) fyne.Position {
	c := d.CanvasForObject(co)
	if c == nil {
		return fyne.NewPos(0, 0)
	}

	mc, _ := c.(*canvas)
	pos := intdriver.AbsolutePositionForObject(co, mc.ObjectTrees())
	inset, _ := c.InteractiveArea()
	return pos.Subtract(inset)
}

func (*driver) GoBack() {
	app.GoBack()
}

func (*driver) Quit() {
	// Android and iOS guidelines say this should not be allowed!
}

func (d *driver) Run() {
	if d.running {
		return // Run was called twice.
	}
	d.running = true

	app.Main(func(a app.App) {
		async.SetMainGoroutine()
		d.app = a
		d.queuedFuncs = async.NewUnboundedChan[func()]()

		fyne.CurrentApp().Settings().AddListener(func(s fyne.Settings) {
			painter.ClearFontCache()
			cache.ResetThemeCaches()
			intapp.ApplySettingsWithCallback(s, fyne.CurrentApp(), func(w fyne.Window) {
				c, ok := w.Canvas().(*canvas)
				if !ok {
					return
				}
				c.applyThemeOutOfTreeObjects()
			})
		})

		draw := time.NewTicker(time.Second / 60)
		defer func() {
			l, _ := fyne.CurrentApp().Lifecycle().(*intapp.Lifecycle)

			// exhaust the event queue
			go func() {
				l.WaitForEvents()
				d.queuedFuncs.Close()
			}()
			for fn := range d.queuedFuncs.Out() {
				fn()
			}

			l.DestroyEventQueue()
		}()

		for {
			select {
			case <-draw.C:
				d.sendPaintEvent()
			case fn := <-d.queuedFuncs.Out():
				fn()
			case e, ok := <-a.Events():
				if !ok {
					return // events channel closed, app done
				}
				if open, ok := e.(app.OpenEvent); ok {
					d.handleOpen(open)
					continue
				}

				current := d.currentWindow()
				if current == nil {
					continue
				}
				c, _ := current.Canvas().(*canvas)

				switch e := a.Filter(e).(type) {
				case lifecycle.Event:
					d.handleLifecycle(e, current)
				case size.Event:
					d.handleSize(e, current)
				case paint.Event:
					d.handlePaint(e, current)
				case touch.Event:
					d.handleTouch(current, e)
				case mouse.ScrollEvent:
					d.scrollCanvas(current, e)
				case key.Event:
					if runtime.GOOS == goos.Android && e.Code == key.CodeDeleteBackspace && e.Rune < 0 && d.device.keyboardShown {
						break // we are getting release/press on backspace during soft backspace
					}

					switch e.Direction {
					case key.DirPress:
						d.typeDownCanvas(c, e.Rune, e.Code, e.Modifiers)
					case key.DirRelease:
						d.typeUpCanvas(c, e.Rune, e.Code, e.Modifiers)
					}
				}
			}
		}
	})
}

func (*driver) SetDisableScreenBlanking(disable bool) {
	setDisableScreenBlank(disable)
}

func (d *driver) handleTouch(w *window, e touch.Event) {
	at := e.Time
	if at.IsZero() {
		at = time.Now()
	}
	switch e.Type {
	case touch.TypeBegin:
		d.tapDownCanvas(w, e.X, e.Y, e.Sequence, at)
	case touch.TypeMove:
		d.tapMoveCanvas(w, e.X, e.Y, e.Sequence, at)
	case touch.TypeEnd:
		d.tapUpCanvas(w, e.X, e.Y, e.Sequence, at)
	}
}

func (d *driver) handleLifecycle(e lifecycle.Event, w *window) {
	c, _ := w.Canvas().(*canvas)
	switch e.Crosses(lifecycle.StageAlive) {
	case lifecycle.CrossOn:
		d.onStart()
	case lifecycle.CrossOff:
		d.onStop()
	}
	switch e.Crosses(lifecycle.StageVisible) {
	case lifecycle.CrossOn:
		d.glctx, _ = e.DrawContext.(gl.Context)
		// this is a fix for some android phone to prevent the app from being drawn as a blank screen after being pushed in the background
		c.Content().Refresh()

		d.sendPaintEvent()
	case lifecycle.CrossOff:
		d.glctx = nil
	}
	switch e.Crosses(lifecycle.StageFocused) {
	case lifecycle.CrossOn: // foregrounding
		if f := fyne.CurrentApp().Lifecycle().(*intapp.Lifecycle).OnEnteredForeground(); f != nil {
			f()
		}
	case lifecycle.CrossOff: // will enter background
		if runtime.GOOS == goos.Darwin || runtime.GOOS == goos.IOS {
			if d.glctx == nil {
				return
			}

			s := fyne.NewSize(float32(d.currentSize.WidthPx)/c.scale, float32(d.currentSize.HeightPx)/c.scale)
			app.BeginPaint()
			d.paintWindow(w, s)
			d.app.Publish()
		}
		if f := fyne.CurrentApp().Lifecycle().(*intapp.Lifecycle).OnExitedForeground(); f != nil {
			f()
		}
	}
}

// pointsPerInch converts the pixels per point that a size event reports to dots per inch.
const pointsPerInch = 72

func (d *driver) handleSize(e size.Event, current *window) {
	c, _ := current.Canvas().(*canvas)
	if e.WidthPx <= 0 {
		return
	}
	d.currentSize = e
	currentOrientation = e.Orientation
	currentDPI = e.PixelsPerPt * pointsPerInch
	d.setTheme(e.DarkMode)

	dev := &d.device
	insetChange := dev.safeTop != e.InsetTopPx || dev.safeBottom != e.InsetBottomPx ||
		dev.safeLeft != e.InsetLeftPx || dev.safeRight != e.InsetRightPx
	dev.safeTop = e.InsetTopPx
	dev.safeLeft = e.InsetLeftPx
	dev.safeBottom = e.InsetBottomPx
	dev.safeRight = e.InsetRightPx
	c.scale = fyne.CurrentDevice().SystemScaleForWindow(nil)
	c.Painter().SetFrameBufferScale(1.0)

	if insetChange {
		current.canvas.sizeContent(current.canvas.size) // even if size didn't change we invalidate
	}
	// make sure that we paint on the next frame
	c.Content().Refresh()
}

func (d *driver) handlePaint(e paint.Event, w *window) {
	c, _ := w.Canvas().(*canvas)
	if e.Window != 0 { // not all paint events come from hardware
		w.handle = e.Window
	}
	d.painting = false
	if d.glctx == nil || e.External {
		return
	}

	d.animation.TickAnimations()
	needsInit := !c.initialized
	canvasNeedRefresh := c.FreeDirtyTextures() > 0 || c.CheckDirtyAndClear()
	if !needsInit && !canvasNeedRefresh {
		cache.Clean(false)
		return
	}

	// Everything below queues GL calls that only the UI thread can run, and it blocks on each one.
	app.BeginPaint()

	if needsInit {
		c.initialized = true
		c.Painter().Init() // we cannot init until the context is set above
	}

	newSize := fyne.NewSize(float32(d.currentSize.WidthPx)/c.scale, float32(d.currentSize.HeightPx)/c.scale)
	if c.EnsureMinSize() {
		c.sizeContent(newSize) // force resize of content
	} else { // if screen changed
		w.Resize(newSize)
	}

	d.paintWindow(w, newSize)
	d.app.Publish()
	w.updateAccessibility()
	cache.Clean(true)
}

// handleOpen tells the app that it has been asked to open the resources of an event.
// Requests that arrive before the app has started are held until it has, as the system
// can tell us what to open before it reports that the app is alive.
func (d *driver) handleOpen(e app.OpenEvent) {
	uris := make([]fyne.URI, 0, len(e.URIs))
	for _, u := range e.URIs {
		if uri := nativeURI(u); uri != nil {
			uris = append(uris, uri)
		}
	}

	if !d.started {
		d.pendingOpen = append(d.pendingOpen, uris...)
		return
	}
	d.opened(uris)
}

func (*driver) opened(uris []fyne.URI) {
	if len(uris) == 0 {
		return
	}
	if f := fyne.CurrentApp().Lifecycle().(*intapp.Lifecycle).OnOpened(); f != nil {
		f(uris)
	}
}

func (d *driver) onStart() {
	if f := fyne.CurrentApp().Lifecycle().(*intapp.Lifecycle).OnStarted(); f != nil {
		f()
	}

	d.started = true
	uris := d.pendingOpen
	d.pendingOpen = nil
	d.opened(uris)
}

func (d *driver) onStop() {
	d.started = false
	l, _ := fyne.CurrentApp().Lifecycle().(*intapp.Lifecycle)
	if f := l.OnStopped(); f != nil {
		l.QueueEvent(f)
	}
}

func (d *driver) paintWindow(window fyne.Window, s fyne.Size) {
	clips := &internal.ClipStack{}
	c, _ := window.Canvas().(*canvas)

	c.Painter().SetOutputSize(d.currentSize.WidthPx, d.currentSize.HeightPx)

	r, g, b, a := theme.Color(theme.ColorNameBackground).RGBA()
	max16bit := float32(255 * 255)
	d.glctx.ClearColor(float32(r)/max16bit, float32(g)/max16bit, float32(b)/max16bit, float32(a)/max16bit)
	d.glctx.Clear(gl.ColorBufferBit)

	draw := func(node *common.RenderCacheNode, pos fyne.Position) {
		obj := node.Obj()
		if node.IsClip() {
			inner := clips.Push(pos, obj.Size())
			c.Painter().StartClipping(inner.Rect())
		}

		if s.Width <= 0 || s.Height <= 0 { // iconifying on Windows can do bad things
			return
		}
		c.Painter().Paint(obj, pos, s, clips.Top())
	}
	afterDraw := func(node *common.RenderCacheNode, pos fyne.Position) {
		if node.IsClip() {
			c.Painter().StopClipping()
			clips.Pop()
			if top := clips.Top(); top != nil {
				c.Painter().StartClipping(top.Rect())
			}
		}

		if build.Mode == fyne.BuildDebug {
			c.DrawDebugOverlay(node.Obj(), pos, s, clips.Top())
		}
	}

	c.WalkTrees(draw, afterDraw)
	// The painter batches text and plain rectangles, so the tail of the tree can
	// still be sitting in a queue when the walk ends.
	if p, ok := c.Painter().(interface{ FlushGlyphs() }); ok {
		p.FlushGlyphs()
	}
}

func (d *driver) sendPaintEvent() {
	if d.painting {
		return
	}
	d.app.Send(paint.Event{})
	d.painting = true
}

func (d *driver) setTheme(dark bool) {
	var mode fyne.ThemeVariant
	if dark {
		mode = theme.VariantDark
	} else {
		mode = theme.VariantLight
	}

	if d.theme != mode && d.onConfigChanged != nil {
		d.onConfigChanged(&Configuration{SystemTheme: mode})
	}
	d.theme = mode
}

func (d *driver) beginTouch(pos fyne.Position, at time.Time) {
	d.touchPos = pos
	d.touchTime = at
	d.touchVelocity = fyne.Delta{}
}

func (d *driver) recordTouch(pos fyne.Position, at time.Time) {
	elapsed := at.Sub(d.touchTime)
	if elapsed <= 0 || pos == d.touchPos {
		return
	}
	if elapsed > touchMaxAge {
		d.touchVelocity = fyne.Delta{}
	} else {
		d.touchVelocity = fyne.NewDelta(
			(pos.X-d.touchPos.X)/float32(elapsed.Seconds()),
			(pos.Y-d.touchPos.Y)/float32(elapsed.Seconds()),
		)
	}
	d.touchPos = pos
	d.touchTime = at
}

// endTouch returns the velocity from the last move events, ignoring the
// release position.
func (d *driver) endTouch(_ fyne.Position, at time.Time) fyne.Delta {
	if at.Sub(d.touchTime) > touchMaxAge {
		return fyne.Delta{}
	}
	return d.touchVelocity
}

func (d *driver) tapDownCanvas(w *window, x, y float32, tapID touch.Sequence, at time.Time) {
	d.cancelInertia()

	tapX := scale.ToFyneCoordinate(w.canvas, int(x))
	tapY := scale.ToFyneCoordinate(w.canvas, int(y))
	pos := fyne.NewPos(tapX, tapY+tapYOffset)
	if tapID == 0 {
		d.beginTouch(pos, at)
	}

	w.canvas.tapDown(pos, int(tapID))
}

func (d *driver) cancelInertia() {
	if d.inertiaCancel == nil {
		return
	}
	select {
	case <-d.inertiaCancel:
	default:
		close(d.inertiaCancel)
	}
	d.inertiaCancel = nil
}

func (d *driver) tapMoveCanvas(w *window, x, y float32, tapID touch.Sequence, at time.Time) {
	tapX := scale.ToFyneCoordinate(w.canvas, int(x))
	tapY := scale.ToFyneCoordinate(w.canvas, int(y))
	pos := fyne.NewPos(tapX, tapY+tapYOffset)
	if tapID == 0 {
		d.recordTouch(pos, at)
	}

	co, posMovable, _ := w.canvas.findObjectAtPositionMatching(pos, func(object fyne.CanvasObject) bool {
		if _, ok := object.(mobile.Movable); ok {
			return true
		}
		return false
	})

	if co != nil {
		co.(mobile.Movable).TouchMoved(&mobile.TouchEvent{
			PointEvent: fyne.PointEvent{
				Position: posMovable,
			},
			ID: int(tapID),
		})
	}

	if tapID == 0 {
		w.canvas.tapMove(pos, int(tapID), func(wid fyne.Draggable, ev *fyne.DragEvent) {
			wid.Dragged(ev)
		})
	}
}

func (d *driver) tapUpCanvas(w *window, x, y float32, tapID touch.Sequence, at time.Time) {
	tapX := scale.ToFyneCoordinate(w.canvas, int(x))
	tapY := scale.ToFyneCoordinate(w.canvas, int(y))
	pos := fyne.NewPos(tapX, tapY+tapYOffset)
	var velocity fyne.Delta
	if tapID == 0 {
		velocity = d.endTouch(pos, at)
	}

	d.cancelInertia()
	cancel := make(chan struct{})
	d.inertiaCancel = cancel
	started := false

	w.canvas.tapUp(pos, int(tapID), func(wid fyne.Tappable, ev *fyne.PointEvent) {
		wid.Tapped(ev)
	}, func(wid fyne.SecondaryTappable, ev *fyne.PointEvent) {
		wid.TappedSecondary(ev)
	}, func(wid fyne.DoubleTappable, ev *fyne.PointEvent) {
		wid.DoubleTapped(ev)
	}, func(wid fyne.Draggable, ev *fyne.DragEvent) {
		e := *ev
		factor := float32(tapMoveInterval.Seconds())
		e.Dragged = fyne.NewDelta(velocity.DX*factor, velocity.DY*factor)
		if math.Abs(float64(e.Dragged.DX)) <= tapMoveEndThreshold && math.Abs(float64(e.Dragged.DY)) <= tapMoveEndThreshold {
			wid.DragEnd()
			return
		}

		started = true
		go d.flick(cancel, wid, e)
	})

	if !started {
		d.cancelInertia()
	}
}

// flick decays a drag until it stops or a new touch cancels it.
func (d *driver) flick(cancel <-chan struct{}, wid fyne.Draggable, e fyne.DragEvent) {
	ticker := time.NewTicker(tapMoveInterval)
	defer ticker.Stop()
	defer func() { d.DoFromGoroutine(wid.DragEnd, false) }()

	for math.Abs(float64(e.Dragged.DX)) > tapMoveEndThreshold || math.Abs(float64(e.Dragged.DY)) > tapMoveEndThreshold {
		select {
		case <-cancel:
			return
		default:
		}

		e.Dragged.DX *= tapMoveDecay
		e.Dragged.DY *= tapMoveDecay

		event := e
		d.DoFromGoroutine(func() {
			select {
			case <-cancel:
			default:
				wid.Dragged(&event)
			}
		}, false)

		select {
		case <-cancel:
			return
		case <-ticker.C:
		}
	}
}

// scrollCanvas sends a vertical mouse wheel scroll from the simulator to the
// scrollable object under the mouse, if there is one at that position. It
// uses the shared scroll speed, without the desktop driver's acceleration.
func (*driver) scrollCanvas(w *window, e mouse.ScrollEvent) {
	pos := fyne.NewPos(scale.ToFyneCoordinate(w.canvas, int(e.X)),
		scale.ToFyneCoordinate(w.canvas, int(e.Y))+tapYOffset)

	delta := fyne.NewDelta(0, e.ScrollY*common.ScrollSpeed)
	intdriver.SendScroll(pos, delta, func(test func(fyne.CanvasObject) bool) (fyne.CanvasObject, fyne.Position) {
		co, objPos, _ := w.canvas.findObjectAtPositionMatching(pos, test)
		return co, objPos
	})
}

var keyCodeMap = map[key.Code]fyne.KeyName{
	// non-printable
	key.CodeEscape:          fyne.KeyEscape,
	key.CodeReturnEnter:     fyne.KeyReturn,
	key.CodeTab:             fyne.KeyTab,
	key.CodeDeleteBackspace: fyne.KeyBackspace,
	key.CodeDeleteForward:   fyne.KeyDelete,
	key.CodeInsert:          fyne.KeyInsert,
	key.CodePageUp:          fyne.KeyPageUp,
	key.CodePageDown:        fyne.KeyPageDown,
	key.CodeHome:            fyne.KeyHome,
	key.CodeEnd:             fyne.KeyEnd,

	key.CodeLeftArrow:  fyne.KeyLeft,
	key.CodeRightArrow: fyne.KeyRight,
	key.CodeUpArrow:    fyne.KeyUp,
	key.CodeDownArrow:  fyne.KeyDown,

	key.CodeF1:  fyne.KeyF1,
	key.CodeF2:  fyne.KeyF2,
	key.CodeF3:  fyne.KeyF3,
	key.CodeF4:  fyne.KeyF4,
	key.CodeF5:  fyne.KeyF5,
	key.CodeF6:  fyne.KeyF6,
	key.CodeF7:  fyne.KeyF7,
	key.CodeF8:  fyne.KeyF8,
	key.CodeF9:  fyne.KeyF9,
	key.CodeF10: fyne.KeyF10,
	key.CodeF11: fyne.KeyF11,
	key.CodeF12: fyne.KeyF12,

	key.CodeKeypadEnter: fyne.KeyEnter,

	// printable
	key.CodeA:       fyne.KeyA,
	key.CodeB:       fyne.KeyB,
	key.CodeC:       fyne.KeyC,
	key.CodeD:       fyne.KeyD,
	key.CodeE:       fyne.KeyE,
	key.CodeF:       fyne.KeyF,
	key.CodeG:       fyne.KeyG,
	key.CodeH:       fyne.KeyH,
	key.CodeI:       fyne.KeyI,
	key.CodeJ:       fyne.KeyJ,
	key.CodeK:       fyne.KeyK,
	key.CodeL:       fyne.KeyL,
	key.CodeM:       fyne.KeyM,
	key.CodeN:       fyne.KeyN,
	key.CodeO:       fyne.KeyO,
	key.CodeP:       fyne.KeyP,
	key.CodeQ:       fyne.KeyQ,
	key.CodeR:       fyne.KeyR,
	key.CodeS:       fyne.KeyS,
	key.CodeT:       fyne.KeyT,
	key.CodeU:       fyne.KeyU,
	key.CodeV:       fyne.KeyV,
	key.CodeW:       fyne.KeyW,
	key.CodeX:       fyne.KeyX,
	key.CodeY:       fyne.KeyY,
	key.CodeZ:       fyne.KeyZ,
	key.Code0:       fyne.Key0,
	key.CodeKeypad0: fyne.Key0,
	key.Code1:       fyne.Key1,
	key.CodeKeypad1: fyne.Key1,
	key.Code2:       fyne.Key2,
	key.CodeKeypad2: fyne.Key2,
	key.Code3:       fyne.Key3,
	key.CodeKeypad3: fyne.Key3,
	key.Code4:       fyne.Key4,
	key.CodeKeypad4: fyne.Key4,
	key.Code5:       fyne.Key5,
	key.CodeKeypad5: fyne.Key5,
	key.Code6:       fyne.Key6,
	key.CodeKeypad6: fyne.Key6,
	key.Code7:       fyne.Key7,
	key.CodeKeypad7: fyne.Key7,
	key.Code8:       fyne.Key8,
	key.CodeKeypad8: fyne.Key8,
	key.Code9:       fyne.Key9,
	key.CodeKeypad9: fyne.Key9,

	key.CodeSemicolon: fyne.KeySemicolon,
	key.CodeEqualSign: fyne.KeyEqual,

	key.CodeSpacebar:           fyne.KeySpace,
	key.CodeApostrophe:         fyne.KeyApostrophe,
	key.CodeComma:              fyne.KeyComma,
	key.CodeHyphenMinus:        fyne.KeyMinus,
	key.CodeKeypadHyphenMinus:  fyne.KeyMinus,
	key.CodeFullStop:           fyne.KeyPeriod,
	key.CodeKeypadFullStop:     fyne.KeyPeriod,
	key.CodeSlash:              fyne.KeySlash,
	key.CodeLeftSquareBracket:  fyne.KeyLeftBracket,
	key.CodeBackslash:          fyne.KeyBackslash,
	key.CodeRightSquareBracket: fyne.KeyRightBracket,
	key.CodeGraveAccent:        fyne.KeyBackTick,

	key.CodeBackButton: mobile.KeyBack,

	key.CodeLeftShift:    desktop.KeyShiftLeft,
	key.CodeRightShift:   desktop.KeyShiftRight,
	key.CodeLeftControl:  desktop.KeyControlLeft,
	key.CodeRightControl: desktop.KeyControlRight,
	key.CodeLeftAlt:      desktop.KeyAltLeft,
	key.CodeRightAlt:     desktop.KeyAltRight,
	key.CodeLeftGUI:      desktop.KeySuperLeft,
	key.CodeRightGUI:     desktop.KeySuperRight,
}

func keyToName(code key.Code) fyne.KeyName {
	ret, ok := keyCodeMap[code]
	if !ok {
		return ""
	}

	return ret
}

func keyModifiers(mod key.Modifiers) fyne.KeyModifier {
	var ret fyne.KeyModifier
	if mod&key.ModShift != 0 {
		ret |= fyne.KeyModifierShift
	}
	if mod&key.ModControl != 0 {
		ret |= fyne.KeyModifierControl
	}
	if mod&key.ModAlt != 0 {
		ret |= fyne.KeyModifierAlt
	}
	if mod&key.ModMeta != 0 {
		ret |= fyne.KeyModifierSuper
	}

	return ret
}

func isKeyModifier(keyName fyne.KeyName) bool {
	return keyName == desktop.KeyShiftLeft || keyName == desktop.KeyShiftRight ||
		keyName == desktop.KeyControlLeft || keyName == desktop.KeyControlRight ||
		keyName == desktop.KeyAltLeft || keyName == desktop.KeyAltRight ||
		keyName == desktop.KeySuperLeft || keyName == desktop.KeySuperRight
}

// shortcutForKey mirrors the built-in shortcut detection of the desktop driver.
// All other combinations of a modifier and a key become a desktop.CustomShortcut,
// which widgets such as Entry use for behaviours like word selection or deletion.
func shortcutForKey(keyName fyne.KeyName, modifier fyne.KeyModifier) fyne.Shortcut {
	var shortcut fyne.Shortcut
	if modifier == fyne.KeyModifierShortcutDefault {
		switch keyName {
		case fyne.KeyZ: // detect undo shortcut
			shortcut = &fyne.ShortcutUndo{}
		case fyne.KeyY: // detect redo shortcut
			shortcut = &fyne.ShortcutRedo{}
		case fyne.KeyV: // detect paste shortcut
			shortcut = &fyne.ShortcutPaste{
				Clipboard: NewClipboard(),
			}
		case fyne.KeyC: // detect copy shortcut
			shortcut = &fyne.ShortcutCopy{
				Clipboard: NewClipboard(),
			}
		case fyne.KeyInsert: // detect copy shortcut (alternative)
			shortcut = &fyne.ShortcutCopy{
				Clipboard: NewClipboard(),
				Secondary: true,
			}
		case fyne.KeyX: // detect cut shortcut
			shortcut = &fyne.ShortcutCut{
				Clipboard: NewClipboard(),
			}
		case fyne.KeyA: // detect selectAll shortcut
			shortcut = &fyne.ShortcutSelectAll{}
		}
	}

	if modifier == fyne.KeyModifierShift {
		switch keyName {
		case fyne.KeyInsert: // detect paste shortcut (alternative)
			shortcut = &fyne.ShortcutPaste{
				Clipboard: NewClipboard(),
				Secondary: true,
			}
		case fyne.KeyDelete: // detect cut shortcut (alternative)
			shortcut = &fyne.ShortcutCut{
				Clipboard: NewClipboard(),
				Secondary: true,
			}
		}
	}

	if shortcut == nil && modifier != 0 && !isKeyModifier(keyName) && modifier != fyne.KeyModifierShift {
		shortcut = &desktop.CustomShortcut{
			KeyName:  keyName,
			Modifier: modifier,
		}
	}

	return shortcut
}

func runeToPrintable(r rune) rune {
	if strconv.IsPrint(r) {
		return r
	}

	return 0
}

func (d *driver) typeDownCanvas(canvas *canvas, r rune, code key.Code, mod key.Modifiers) {
	keyName := keyToName(code)
	if keyName == fyne.KeyTab {
		capture := false
		if ent, ok := canvas.Focused().(fyne.Tabbable); ok {
			capture = ent.AcceptsTab()
		}
		if !capture {
			switch mod {
			case 0:
				canvas.FocusNext()
				return
			case key.ModShift:
				canvas.FocusPrevious()
				return
			}
		}
	}

	modifier := keyModifiers(mod)
	r = runeToPrintable(r)
	keyEvent := &fyne.KeyEvent{Name: keyName}

	if canvas.Focused() != nil {
		if keyable, ok := canvas.Focused().(desktop.Keyable); ok {
			keyable.KeyDown(keyEvent)
		}

		if shortcut := shortcutForKey(keyName, modifier); shortcut != nil {
			if focusable, ok := canvas.Focused().(fyne.Shortcutable); ok {
				focusable.TypedShortcut(shortcut)
				return
			}
		}

		if keyName != "" {
			canvas.Focused().TypedKey(keyEvent)
		}
		if r > 0 {
			canvas.Focused().TypedRune(r)
		}
	} else {
		if keyName != "" {
			if canvas.onTypedKey != nil {
				canvas.onTypedKey(keyEvent)
			} else if keyName == mobile.KeyBack {
				d.GoBack()
			}
		}
		if r > 0 && canvas.onTypedRune != nil {
			canvas.onTypedRune(r)
		}
	}
}

func (*driver) typeUpCanvas(canvas *canvas, _ rune, code key.Code, _ key.Modifiers) {
	if canvas.Focused() == nil {
		return
	}

	keyEvent := &fyne.KeyEvent{Name: keyToName(code)}
	if keyable, ok := canvas.Focused().(desktop.Keyable); ok {
		keyable.KeyUp(keyEvent)
	}
}

func (d *driver) Device() fyne.Device {
	return &d.device
}

func (d *driver) SetOnConfigurationChanged(f func(*Configuration)) {
	d.onConfigChanged = f
}

func (*driver) DoubleTapDelay() time.Duration {
	return tapDoubleDelay
}

// NewGoMobileDriver sets up a new Driver instance implemented using the Go
// Mobile extension and OpenGL bindings.
func NewGoMobileDriver() fyne.Driver {
	d := &driver{
		theme: fyne.ThemeVariant(2), // unspecified
	}

	registerRepository(d)
	return d
}

// RenderedTextSizeFor measures text in the fonts of the theme scope o is in.
func (*driver) RenderedTextSizeFor(o fyne.CanvasObject, text string, textSize float32, style fyne.TextStyle, source fyne.Resource) (fyne.Size, float32) {
	return painter.RenderedTextSizeFor(o, text, textSize, style, source)
}
