package mobile

import (
	"context"
	"image"
	"math"
	"slices"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/mobile"
	"fyne.io/fyne/v2/internal/app"
	intdriver "fyne.io/fyne/v2/internal/driver"
	"fyne.io/fyne/v2/internal/driver/common"
	"fyne.io/fyne/v2/theme"
)

var _ fyne.Canvas = (*canvas)(nil)

// tapCapture is the gesture target recorded at press time, before callbacks can relayout.
type tapCapture struct {
	obj      fyne.CanvasObject
	localPos fyne.Position
	downPos  fyne.Position
	touchPos fyne.Position
	moved    bool
}

type canvas struct {
	common.Canvas
	content        fyne.CanvasObject
	device         *device
	initialized    bool
	lastTapDown    map[int]time.Time
	lastTapDownPos map[int]fyne.Position
	lastTapDelta   map[int]fyne.Delta
	tapCaptured    map[int]tapCapture
	menu           fyne.CanvasObject
	padded         bool
	scale          float32
	size           fyne.Size
	touched        map[int]mobile.Touchable
	windowHead     *fyne.Container
	windowHeadBox  *fyne.Container // the head itself, which windowHead is or holds inside padding

	dragOffset     fyne.Position
	dragStart      fyne.Position
	dragging       fyne.Draggable
	draggingOuter  fyne.Draggable
	otherDirection container.ScrollDirection

	onTypedKey  func(event *fyne.KeyEvent)
	onTypedRune func(rune)

	touchCancelFunc context.CancelFunc
	touchCancelLock sync.Mutex
	touchLastTapped fyne.CanvasObject
	touchTapCount   int
}

func newCanvas(dev fyne.Device) fyne.Canvas {
	d, _ := dev.(*device)
	ret := &canvas{
		Canvas: common.Canvas{
			OnFocus:   d.handleKeyboard,
			OnUnfocus: d.HideVirtualKeyboard,
		},
		device:         d,
		lastTapDown:    make(map[int]time.Time),
		lastTapDownPos: make(map[int]fyne.Position),
		lastTapDelta:   make(map[int]fyne.Delta),
		tapCaptured:    make(map[int]tapCapture),
		padded:         true,
		scale:          dev.SystemScaleForWindow(nil), // we don't need a window parameter on mobile,
		touched:        make(map[int]mobile.Touchable),
	}
	ret.Initialize(ret, ret.overlayChanged)
	return ret
}

func (c *canvas) Capture() image.Image {
	return c.Painter().Capture(c)
}

func (c *canvas) Content() fyne.CanvasObject {
	return c.content
}

func (c *canvas) InteractiveArea() (fyne.Position, fyne.Size) {
	var pos fyne.Position
	var size fyne.Size
	if c.device == nil {
		// running in test mode
		size = c.Size()
	} else {
		safeLeft := float32(c.device.safeLeft) / c.scale
		safeTop := float32(c.device.safeTop) / c.scale
		safeRight := float32(c.device.safeRight) / c.scale
		safeBottom := float32(c.device.safeBottom) / c.scale
		pos = fyne.NewPos(safeLeft, safeTop)
		size = c.size.SubtractWidthHeight(safeLeft+safeRight, safeTop+safeBottom)
	}
	if c.windowHeadIsDisplacing() {
		offset := c.windowHead.MinSize().Height
		pos = pos.AddXY(0, offset)
		size = size.SubtractWidthHeight(0, offset)
	}
	return pos, size
}

func (c *canvas) MinSize() fyne.Size {
	return c.size // TODO check
}

func (c *canvas) OnTypedKey() func(*fyne.KeyEvent) {
	return c.onTypedKey
}

func (c *canvas) OnTypedRune() func(rune) {
	return c.onTypedRune
}

func (c *canvas) PixelCoordinateForPosition(pos fyne.Position) (x, y int) {
	return int(pos.X * c.scale), int(pos.Y * c.scale)
}

func (c *canvas) Resize(size fyne.Size) {
	if size == c.size {
		return
	}

	c.sizeContent(size)
}

func (c *canvas) Scale() float32 {
	return c.scale
}

func (c *canvas) SetContent(content fyne.CanvasObject) {
	c.applyContent(content)
	c.sizeContent(c.Size()) // fixed window size for mobile, cannot stretch to new content
	c.SetDirty()
}

func (c *canvas) SetOnTypedKey(typed func(*fyne.KeyEvent)) {
	c.onTypedKey = typed
}

func (c *canvas) SetOnTypedRune(typed func(rune)) {
	c.onTypedRune = typed
}

func (c *canvas) Size() fyne.Size {
	return c.size
}

func (c *canvas) applyContent(content fyne.CanvasObject) {
	c.content = content
	c.SetContentTreeAndFocusMgr(content)
}

func (c *canvas) applyThemeOutOfTreeObjects() {
	if c.menu != nil {
		app.ApplyThemeTo(c.menu, c) // Ensure our menu gets the theme change message as it's out-of-tree
	}
	if c.windowHead != nil {
		app.ApplyThemeTo(c.windowHead, c) // Ensure our child windows get the theme change message as it's out-of-tree
	}
}

func (c *canvas) findObjectAtPositionMatching(pos fyne.Position, test func(object fyne.CanvasObject) bool) (fyne.CanvasObject, fyne.Position, int) {
	if c.menu != nil {
		return intdriver.FindObjectAtPositionMatching(pos, test, c.Overlays().Top(), c.menu)
	}

	var wh fyne.CanvasObject
	if c.windowHead != nil {
		wh = c.windowHead
	}
	return intdriver.FindObjectAtPositionMatching(pos, test, c.Overlays().Top(), wh, c.content)
}

func (c *canvas) overlayChanged() {
	c.device.handleKeyboard(c.Focused())
	c.SetDirty()
}

func (c *canvas) setMenu(menu fyne.CanvasObject) {
	c.menu = menu
	c.SetMenuTreeAndFocusMgr(menu)
}

func (c *canvas) setWindowHead(head *fyne.Container) {
	c.windowHeadBox = head
	c.applyWindowHead()
}

// applyWindowHead puts the window head on show as the window's padding
// has it: inside padding of its own if the window is padded. It is called
// again if the padding changes, so that the two never disagree.
func (c *canvas) applyWindowHead() {
	head := c.windowHeadBox
	if head == nil {
		return
	}
	if c.padded {
		head = container.NewPadded(head)
	}
	c.windowHead = head
	c.SetMobileWindowHeadTree(head)
}

// setPadded changes whether the window's content, and its head, have
// padding around them.
func (c *canvas) setPadded(padded bool) {
	if c.padded == padded {
		return
	}
	c.padded = padded
	c.applyWindowHead()
	c.sizeContent(c.size) // the content has more room, or less
	c.SetDirty()
}

func (c *canvas) sizeContent(size fyne.Size) {
	if c.content == nil { // window may not be configured yet
		return
	}

	c.size = size
	areaPos, areaSize := c.InteractiveArea()

	if c.windowHead != nil {
		var headSize fyne.Size
		headPos := areaPos
		if c.windowHeadIsDisplacing() {
			headSize = fyne.NewSize(areaSize.Width, c.windowHead.MinSize().Height)
			headPos = headPos.SubtractXY(0, headSize.Height)
		} else {
			headSize = c.windowHead.MinSize()
		}
		c.windowHead.Resize(headSize)
		c.windowHead.Move(headPos)
	}

	for _, overlay := range c.Overlays().List() {
		overlay.Resize(areaSize)
		overlay.Move(areaPos)
	}

	if c.padded {
		c.content.Resize(areaSize.Subtract(fyne.NewSize(theme.Padding()*2, theme.Padding()*2)))
		c.content.Move(areaPos.Add(fyne.NewPos(theme.Padding(), theme.Padding())))
	} else {
		c.content.Resize(areaSize)
		c.content.Move(areaPos)
	}
	c.scrollFocusedObject()
}

// scrollFocusedObject reveals the focused object in its enclosing vertical scroll.
// It walks the object tree because canvas objects do not expose their parent.
func (c *canvas) scrollFocusedObject() {
	if c.device == nil || !c.device.keyboardShown {
		return
	}
	focused, ok := c.Focused().(fyne.CanvasObject)
	if !ok {
		return
	}

	for _, tree := range c.ObjectTrees() {
		var focusedY float32
		found := false
		if intdriver.WalkVisibleObjectTree(tree, func(obj fyne.CanvasObject, pos, _ fyne.Position, _ fyne.Size) bool {
			if obj != focused {
				return false
			}
			focusedY = pos.Y
			found = true
			return true
		}, func(obj fyne.CanvasObject, pos fyne.Position, _ fyne.CanvasObject) {
			scroll, ok := obj.(*container.Scroll)
			if !found || !ok || (scroll.Direction != container.ScrollVerticalOnly && scroll.Direction != container.ScrollBoth) {
				return
			}
			top := focusedY - pos.Y
			height := min(focused.Size().Height, scroll.Size().Height)
			delta := max(0, top+height-scroll.Size().Height)
			if top < 0 {
				delta = top
			}
			if delta != 0 {
				scroll.ScrollToOffset(scroll.Offset.AddXY(0, delta))
			}
			found = false
		}) {
			return
		}
	}
}

func matchesTapTarget(object fyne.CanvasObject) bool {
	switch object.(type) {
	case fyne.Tappable, fyne.SecondaryTappable, mobile.Touchable, fyne.DoubleTappable:
		return true
	}

	return false
}

func (c *canvas) eventAbsolutePosition(pos fyne.Position) fyne.Position {
	inset, _ := c.InteractiveArea()
	return pos.Subtract(inset)
}

func (c *canvas) tapDown(pos fyne.Position, tapID int) {
	c.lastTapDown[tapID] = time.Now()
	c.lastTapDownPos[tapID] = pos
	c.dragging = nil
	c.draggingOuter = nil
	delete(c.touched, tapID)

	// Record the release target before TouchDown or Unfocus can resize the canvas.
	tapObj, tapPos, _ := c.findObjectAtPositionMatching(pos, matchesTapTarget)
	c.tapCaptured[tapID] = tapCapture{obj: tapObj, localPos: tapPos, downPos: pos}

	co, objPos, layer := c.findObjectAtPositionMatching(pos, func(object fyne.CanvasObject) bool {
		switch object.(type) {
		case mobile.Touchable, fyne.Focusable:
			return true
		}

		return false
	})

	if wid, ok := co.(mobile.Touchable); ok {
		captured := c.tapCaptured[tapID]
		captured.touchPos = objPos
		c.tapCaptured[tapID] = captured

		touchEv := &mobile.TouchEvent{}
		touchEv.ID = tapID
		touchEv.Position = objPos
		touchEv.AbsolutePosition = c.eventAbsolutePosition(pos)
		wid.TouchDown(touchEv)
		c.touched[tapID] = wid
	}

	if layer != 1 { // 0 - overlay, 1 - window head / menu, 2 - content
		if wid, ok := co.(fyne.Focusable); !ok || wid != c.Focused() {
			c.Unfocus()
		}
	}
}

func (c *canvas) tapMove(pos fyne.Position, tapID int,
	dragCallback func(fyne.Draggable, *fyne.DragEvent),
) {
	previousPos := c.lastTapDownPos[tapID]
	deltaX := pos.X - previousPos.X
	deltaY := pos.Y - previousPos.Y

	if c.dragging == nil && (math.Abs(float64(deltaX)) < tapMoveThreshold && math.Abs(float64(deltaY)) < tapMoveThreshold) {
		return
	}
	if captured, found := c.tapCaptured[tapID]; found {
		captured.moved = true
		c.tapCaptured[tapID] = captured
	}
	c.lastTapDownPos[tapID] = pos
	offset := fyne.Delta{DX: deltaX, DY: deltaY}
	c.lastTapDelta[tapID] = offset

	co, objPos, _ := c.findObjectAtPositionMatching(pos, func(object fyne.CanvasObject) bool {
		if _, ok := object.(fyne.Draggable); ok {
			return true
		} else if _, ok := object.(mobile.Touchable); ok {
			return true
		}

		return false
	})

	if c.touched[tapID] != nil {
		if touch, ok := co.(mobile.Touchable); !ok || c.touched[tapID] != touch {
			touchEv := &mobile.TouchEvent{}
			touchEv.ID = tapID
			touchEv.Position = objPos
			touchEv.AbsolutePosition = c.eventAbsolutePosition(pos)
			c.touched[tapID].TouchCancel(touchEv)
			c.touched[tapID] = nil
		}
	}

	if c.dragging == nil {
		if _, ok := co.(fyne.Draggable); !ok {
			return
		}

		pressPos := c.tapCaptured[tapID].downPos
		co, objPos, _ = c.findObjectAtPositionMatching(pressPos, func(object fyne.CanvasObject) bool {
			_, ok := object.(fyne.Draggable)
			return ok
		})
		// a scroller that cannot move the way this drag is going passes it to one that can
		main := fyne.Delta{DY: deltaY} // the gesture is given out by the axis it mostly moves along
		if math.Abs(float64(deltaX)) > math.Abs(float64(deltaY)) {
			main = fyne.Delta{DX: deltaX}
		}
		if partial, ok := co.(fyne.PartialScrollable); ok && partial.CanScroll(main).IsZero() {
			scroller, scrollerPos, _ := c.findObjectAtPositionMatching(pressPos, func(object fyne.CanvasObject) bool {
				if _, ok := object.(fyne.Draggable); !ok {
					return false
				}
				partial, ok := object.(fyne.PartialScrollable)
				return ok && !partial.CanScroll(main).IsZero()
			})
			if scroller != nil {
				co, objPos = scroller, scrollerPos
			}
		}
		drag, ok := co.(fyne.Draggable)
		if !ok {
			return
		}

		c.dragging = drag
		c.dragOffset = pressPos.Subtract(objPos)
		c.dragStart = co.Position()
		c.otherDirection = container.ScrollBoth
		if scr, ok := co.(*container.Scroll); ok {
			switch scr.Direction {
			case container.ScrollHorizontalOnly:
				c.otherDirection = container.ScrollVerticalOnly
			case container.ScrollVerticalOnly:
				c.otherDirection = container.ScrollHorizontalOnly
			}
			if c.otherDirection != container.ScrollBoth {
				scrollOtherDirection, _, _ := c.findObjectAtPositionMatching(pressPos, func(object fyne.CanvasObject) bool {
					if scr, ok := object.(*container.Scroll); ok {
						return scr.Direction == c.otherDirection || scr.Direction == container.ScrollBoth
					}

					return false
				})
				c.draggingOuter, _ = scrollOtherDirection.(fyne.Draggable)
			}
		}
	}

	ev := &fyne.DragEvent{}
	draggedObjDelta := c.dragStart.Subtract(c.dragging.(fyne.CanvasObject).Position())
	ev.Position = pos.Subtract(c.dragOffset).Add(draggedObjDelta)
	ev.AbsolutePosition = c.eventAbsolutePosition(pos)
	ev.Dragged = offset

	dragCallback(c.dragging, ev)
	if c.draggingOuter != nil {
		if c.otherDirection == container.ScrollVerticalOnly {
			ev.Dragged.DX = 0
		} else {
			ev.Dragged.DY = 0
		}
		dragCallback(c.draggingOuter, ev)
	}
}

func (c *canvas) tapUp(pos fyne.Position, tapID int,
	tapCallback func(fyne.Tappable, *fyne.PointEvent),
	tapAltCallback func(fyne.SecondaryTappable, *fyne.PointEvent),
	doubleTapCallback func(fyne.DoubleTappable, *fyne.PointEvent),
	dragCallback func(fyne.Draggable, *fyne.DragEvent),
) {
	if c.dragging != nil {
		previousDelta := c.lastTapDelta[tapID]
		ev := &fyne.DragEvent{Dragged: previousDelta}
		draggedObjDelta := c.dragStart.Subtract(c.dragging.(fyne.CanvasObject).Position())
		ev.Position = pos.Subtract(c.dragOffset).Add(draggedObjDelta)
		ev.AbsolutePosition = c.eventAbsolutePosition(pos)
		dragCallback(c.dragging, ev)
		if c.draggingOuter != nil {
			if c.otherDirection == container.ScrollVerticalOnly {
				ev.Dragged.DX = 0
			} else {
				ev.Dragged.DY = 0
			}
			dragCallback(c.draggingOuter, ev)
		}

		c.dragging = nil
		c.draggingOuter = nil
		c.otherDirection = container.ScrollBoth
		c.clearCapturedTap(tapID)
		return
	}

	if c.menu != nil && c.Overlays().Top() == nil && pos.X > c.menu.Size().Width {
		c.menu.Hide()
		c.menu.Refresh()
		c.setMenu(nil)
		c.clearCapturedTap(tapID)
		return
	}

	captured, ok := c.tapCaptured[tapID]
	downTime, downOK := c.lastTapDown[tapID]
	if !ok || !downOK {
		c.clearCapturedTap(tapID)
		return
	}

	if !captured.moved {
		dx := pos.X - captured.downPos.X
		dy := pos.Y - captured.downPos.Y
		if math.Abs(float64(dx)) >= tapMoveThreshold || math.Abs(float64(dy)) >= tapMoveThreshold {
			captured.moved = true
		}
	}

	// Stationary taps stay on the widget pressed, even if relayout moved
	// another widget under the finger. A moved finger uses the release hit.
	var co fyne.CanvasObject
	var objPos fyne.Position
	if captured.moved {
		co, objPos, _ = c.findObjectAtPositionMatching(pos, matchesTapTarget)
	} else if c.tapTargetActive(captured.obj) {
		co = captured.obj
		objPos = captured.localPos
	}

	if captured.moved {
		if wid, isTouch := co.(mobile.Touchable); isTouch {
			touchEv := &mobile.TouchEvent{}
			touchEv.ID = tapID
			touchEv.Position = objPos
			touchEv.AbsolutePosition = c.eventAbsolutePosition(pos)
			wid.TouchUp(touchEv)
		}
	} else if wid := c.touched[tapID]; wid != nil {
		if target, isObj := wid.(fyne.CanvasObject); isObj && c.tapTargetActive(target) {
			touchEv := &mobile.TouchEvent{}
			touchEv.ID = tapID
			touchEv.Position = captured.touchPos
			touchEv.AbsolutePosition = c.eventAbsolutePosition(pos)
			wid.TouchUp(touchEv)
		}
	}

	ev := &fyne.PointEvent{
		Position:         objPos,
		AbsolutePosition: c.eventAbsolutePosition(pos),
	}
	duration := time.Since(downTime)
	c.clearCapturedTap(tapID)

	if duration < tapSecondaryDelay {
		_, doubleTap := co.(fyne.DoubleTappable)
		if doubleTap {
			c.touchCancelLock.Lock()
			c.touchTapCount++
			c.touchLastTapped = co
			cancel := c.touchCancelFunc
			c.touchCancelLock.Unlock()
			if cancel != nil {
				cancel()
				return
			}
			go c.waitForDoubleTap(co, ev, tapCallback, doubleTapCallback)
		} else {
			if wid, ok := co.(fyne.Tappable); ok {
				tapCallback(wid, ev)
			}
		}
	} else {
		if wid, ok := co.(fyne.SecondaryTappable); ok {
			prevOverlay := c.Overlays().Top()
			tapAltCallback(wid, ev)

			// if the secondary tap dismissed an overlay (rather than opening a new
			// one on top), forward the event to the widget underneath
			if prevOverlay != nil && !slices.Contains(c.Overlays().List(), prevOverlay) {
				co2, objPos2, _ := c.findObjectAtPositionMatching(pos, func(object fyne.CanvasObject) bool {
					_, ok := object.(fyne.SecondaryTappable)
					return ok
				})
				if sec2, ok := co2.(fyne.SecondaryTappable); ok {
					ev2 := &fyne.PointEvent{Position: objPos2, AbsolutePosition: c.eventAbsolutePosition(pos)}
					tapAltCallback(sec2, ev2)
				}
			}
		}
	}
}

func (c *canvas) clearCapturedTap(tapID int) {
	delete(c.tapCaptured, tapID)
	delete(c.lastTapDown, tapID)
	delete(c.lastTapDownPos, tapID)
	delete(c.lastTapDelta, tapID)
	delete(c.touched, tapID)
}

func canvasObjectInTree(obj, root fyne.CanvasObject) bool {
	if obj == nil || root == nil || !obj.Visible() {
		return false
	}

	return intdriver.WalkVisibleObjectTree(root, func(o fyne.CanvasObject, _, _ fyne.Position, _ fyne.Size) bool {
		return o == obj
	}, nil)
}

// tapTargetActive reports whether obj can still receive the gesture.
// Removed, hidden, and covered widgets cannot; a widget only shifted within the same overlay can.
func (c *canvas) tapTargetActive(obj fyne.CanvasObject) bool {
	if obj == nil || !obj.Visible() {
		return false
	}
	if top := c.Overlays().Top(); top != nil {
		return canvasObjectInTree(obj, top)
	}
	if c.menu != nil {
		return canvasObjectInTree(obj, c.menu)
	}
	// windowHead is a concrete pointer; a nil pointer must not be boxed as a CanvasObject.
	if c.windowHead != nil && canvasObjectInTree(obj, c.windowHead) {
		return true
	}
	return c.content != nil && canvasObjectInTree(obj, c.content)
}

func (c *canvas) waitForDoubleTap(co fyne.CanvasObject, ev *fyne.PointEvent, tapCallback func(fyne.Tappable, *fyne.PointEvent), doubleTapCallback func(fyne.DoubleTappable, *fyne.PointEvent)) {
	ctx, cancel := context.WithDeadline(context.TODO(), time.Now().Add(tapDoubleDelay))
	c.touchCancelLock.Lock()
	c.touchCancelFunc = cancel
	c.touchCancelLock.Unlock()
	defer cancel()

	<-ctx.Done()
	fyne.CurrentApp().Driver().DoFromGoroutine(func() {
		c.touchCancelLock.Lock()
		touchCount := c.touchTapCount
		touchLast := c.touchLastTapped
		c.touchCancelLock.Unlock()

		if touchCount == 2 && touchLast == co {
			if wid, ok := co.(fyne.DoubleTappable); ok {
				doubleTapCallback(wid, ev)
			}
		} else {
			if wid, ok := co.(fyne.Tappable); ok {
				tapCallback(wid, ev)
			}
		}

		c.touchCancelLock.Lock()
		c.touchTapCount = 0
		c.touchCancelFunc = nil
		c.touchLastTapped = nil
		c.touchCancelLock.Unlock()
	}, true)
}

func (c *canvas) windowHeadIsDisplacing() bool {
	if c.windowHead == nil {
		return false
	}

	// the box itself, whatever padding it has been put inside
	return c.windowHeadBox != nil && len(c.windowHeadBox.Objects) > 1
}
