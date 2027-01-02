package glfw

import (
	"runtime"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/app"
	"fyne.io/fyne/v2/internal/async"
	"fyne.io/fyne/v2/internal/build"
	"fyne.io/fyne/v2/internal/cache"
	"fyne.io/fyne/v2/internal/driver/common"
	"fyne.io/fyne/v2/internal/goos"
	"fyne.io/fyne/v2/internal/painter"
	"fyne.io/fyne/v2/internal/scale"
	"fyne.io/fyne/v2/internal/svg"
)

type funcData struct {
	f    func()
	done chan struct{} // Zero allocation signalling channel
}

// mainQueue holds the functions that goroutines have asked to run on the main thread.
type mainQueue struct {
	funcs   *async.UnboundedChan[funcData]
	stopped chan struct{} // closed when the main loop has ended
}

func newMainQueue() *mainQueue {
	return &mainQueue{funcs: async.NewUnboundedChan[funcData](), stopped: make(chan struct{})}
}

// add queues f and waits for it to run if wait is set.
// Once the main loop has ended nothing will run f, so it is ignored.
func (q *mainQueue) add(f func(), wait bool) {
	select {
	case <-q.stopped:
		return
	default:
	}

	if !wait {
		q.funcs.In() <- funcData{f: f}
		return
	}

	done := common.DonePool.Get()
	q.funcs.In() <- funcData{f: f, done: done}
	select {
	case <-done:
		common.DonePool.Put(done)
	case <-q.stopped: // f was still queued when the main loop ended, so done is not reused
	}
}

// stop is called on the main thread once the main loop has ended. Anything still queued is dropped
// and its callers are released. The channel is not closed, so that late callers cannot panic.
func (q *mainQueue) stop() {
	close(q.stopped)
}

// queue of functions to run on the main thread
var (
	funcQueue = newMainQueue()
	running   atomic.Bool
)

// Arrange that main.main runs on main thread.
func init() {
	runtime.LockOSThread()
	async.SetMainGoroutine()
}

// force a function f to run on the main thread
func runOnMain(f func()) {
	runOnMainWithWait(f, true)
}

// force a function f to run on the main thread and specify if we should wait for it to return
func runOnMainWithWait(f func(), wait bool) {
	// If we are on main before app run (or after it stopped) just execute - otherwise add it to the main queue.
	if !running.Load() && async.IsMainGoroutine() {
		f()
		return
	}

	funcQueue.add(f, wait)
}

func decideRepaint(visible, ready bool, checkDirtyAndClear func() bool) bool {
	return visible && ready && checkDirtyAndClear()
}

func (d *gLDriver) drawSingleFrame() {
	refreshed := false
	for _, win := range d.AllWindows() {
		w, _ := win.(*window)
		if w.closing {
			continue
		}

		if size, ok := w.takePendingResize(); ok {
			w.RunWithContext(func() {
				w.platformResize(size)
			})
			if build.IsWayland {
				w.frame.markReady()
			}
		}

		if decideRepaint(w.visible, w.frame.ready(), w.canvas.CheckDirtyAndClear) {
			w.RunWithContext(func() {
				if w.driver.repaintWindow(w) {
					refreshed = true
				}
			})
			w.updateAccessibility()
		} else {
			w.markCacheAlive()
		}
	}
	cache.Clean(refreshed)
}

func (w *window) markCacheAlive() {
	threshold := time.Now().Add(10*time.Second - cache.ValidDuration)
	if w.lastWalkedTime.Before(threshold) {
		w.canvas.WalkTrees(nil, func(node *common.RenderCacheNode, _ fyne.Position) {
			_ = cache.GetCanvasForObject(node.Obj())
			if wid, ok := node.Obj().(fyne.Widget); ok {
				_, _ = cache.CachedRenderer(wid)
			}
		})
		w.lastWalkedTime = time.Now()
	}
}

func (*gLDriver) applyThemeToWindow(w fyne.Window) {
	if win, ok := w.(*window); ok {
		win.setDarkMode()

		// A vector icon can take its colours from the theme, so draw it again.
		if win.icon != nil && svg.IsResourceSVG(win.icon) {
			win.SetIcon(win.icon)
		}
	}
}

func (d *gLDriver) runGL() (quitEarly bool) {
	if !running.CompareAndSwap(false, true) {
		return false
	}
	if d.quitBeforeRun {
		running.Store(false)
		return true
	}

	d.init()
	d.startTray()

	fyne.CurrentApp().Settings().AddListener(func(set fyne.Settings) {
		painter.ClearFontCache()
		cache.ResetThemeCaches()
		app.ApplySettingsWithCallback(set, fyne.CurrentApp(), func(w fyne.Window) {
			d.applyThemeToWindow(w)
			c, ok := w.Canvas().(*glCanvas)
			if !ok {
				return
			}
			c.applyThemeOutOfTreeObjects()
			c.reloadScale()
		})
	})

	if f := fyne.CurrentApp().Lifecycle().(*app.Lifecycle).OnStarted(); f != nil {
		f()
	}

	eventTick := time.NewTicker(time.Second / 60)
	for {
		select {
		case <-d.done:
			eventTick.Stop()
			d.Terminate()

			funcQueue.stop()

			l, _ := fyne.CurrentApp().Lifecycle().(*app.Lifecycle)
			if f := l.OnStopped(); f != nil {
				f()
			}
			return false
		case f := <-funcQueue.funcs.Out():
			f.f()
			if f.done != nil {
				f.done <- struct{}{}
			}
		case <-eventTick.C:
			d.pollEvents()
			for i := 0; i < len(d.windows); i++ {
				w, _ := d.windows[i].(*window)
				w.ensurePositionProcessed()

				if w.viewport == nil {
					continue
				}

				if w.viewport.ShouldClose() {
					d.destroyWindow(w, i)
					i-- // Trailing windows are moved forward one step.
					continue
				}

				expand := w.shouldExpand
				fullScreen := w.fullScreen

				if expand && !fullScreen {
					w.fitContent()
					shouldExpand := w.shouldExpand
					w.shouldExpand = false
					view := w.viewport

					if shouldExpand && runtime.GOOS != goos.JavaScript {
						view.SetSize(w.shouldWidth, w.shouldHeight)
					}
				}
			}

			d.animation.TickAnimations()
			d.drawSingleFrame()
		}
	}
}

func (d *gLDriver) destroyWindow(w *window, index int) {
	w.visible = false
	w.viewport.Destroy()
	w.destroy(d)

	if index < len(d.windows)-1 {
		copy(d.windows[index:], d.windows[index+1:])
	}
	d.windows[len(d.windows)-1] = nil
	d.windows = d.windows[:len(d.windows)-1]

	if len(d.windows) == 0 {
		d.Quit()
	}
}

func (*gLDriver) repaintWindow(w *window) bool {
	canvas := w.canvas
	freed := false
	if canvas.EnsureMinSize() {
		w.shouldExpand = true
	}
	freed = canvas.FreeDirtyTextures() > 0

	updateGLContext(w)
	canvas.paint(canvas.Size())

	view := w.viewport
	visible := w.visible

	if view != nil && visible {
		w.frame.requestFrame()
		view.SwapBuffers()
	}

	// mark that we have walked the window and don't
	// need to walk it again to mark caches alive
	w.lastWalkedTime = time.Now()
	return freed
}

// refreshWindow requests that the specified window be redrawn
func refreshWindow(w *window) {
	w.canvas.SetDirty()
}

func updateGLContext(w *window) {
	canvas := w.canvas
	size := canvas.Size()

	// On X11 the framebuffer size is a live query and may differ from the canvas
	// until the resize callback has run, so pass the real drawable size.
	fbWidth, fbHeight := w.viewport.GetFramebufferSize()
	if fbWidth <= 0 || fbHeight <= 0 {
		fbWidth = int(float32(scale.ToScreenCoordinate(canvas, size.Width)) * canvas.texScale)
		fbHeight = int(float32(scale.ToScreenCoordinate(canvas, size.Height)) * canvas.texScale)
	}

	canvas.Painter().SetFrameBufferScale(canvas.texScale)
	canvas.Painter().SetOutputSize(fbWidth, fbHeight)
}
