package driver

import (
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/cache"
)

// AbsolutePositionForObject returns the absolute position of an object in a set of object trees.
// If the object is not part of any of the trees, the position (0,0) is returned.
func AbsolutePositionForObject(object fyne.CanvasObject, trees []fyne.CanvasObject) fyne.Position {
	var pos fyne.Position
	findPos := func(o fyne.CanvasObject, p fyne.Position, _ fyne.Position, _ fyne.Size) bool {
		if o == object {
			pos = p
			return true
		}
		return false
	}
	for _, tree := range trees {
		if WalkVisibleObjectTree(tree, findPos, nil) {
			break
		}
	}
	return pos
}

// FindObjectAtPositionMatching is used to find an object in a canvas at the specified position.
// The matches function determines of the type of object that is found at this position is of a suitable type.
// The various canvas roots and overlays that can be searched are also passed in.
func FindObjectAtPositionMatching(mouse fyne.Position, matches func(object fyne.CanvasObject) bool, overlay fyne.CanvasObject, roots ...fyne.CanvasObject) (fyne.CanvasObject, fyne.Position, int) {
	var found fyne.CanvasObject
	var foundPos fyne.Position

	findFunc := func(walked fyne.CanvasObject, pos fyne.Position, clipPos fyne.Position, clipSize fyne.Size) bool {
		if !walked.Visible() {
			return false
		}

		if mouse.X < clipPos.X || mouse.Y < clipPos.Y {
			return false
		}

		if mouse.X >= clipPos.X+clipSize.Width || mouse.Y >= clipPos.Y+clipSize.Height {
			return false
		}

		if mouse.X < pos.X || mouse.Y < pos.Y {
			return false
		}

		if mouse.X >= pos.X+walked.Size().Width || mouse.Y >= pos.Y+walked.Size().Height {
			return false
		}

		if matches(walked) {
			found = walked
			foundPos = fyne.NewPos(mouse.X-pos.X, mouse.Y-pos.Y)
		}
		return false
	}

	layer := 0
	if overlay != nil {
		WalkVisibleObjectTree(overlay, findFunc, nil)
	} else {
		for _, root := range roots {
			layer++
			if root == nil {
				continue
			}
			WalkVisibleObjectTree(root, findFunc, nil)
			if found != nil {
				break
			}
		}
	}

	return found, foundPos, layer
}

// CanScroll returns how much of the scroll delta the object is able to scroll by.
// Anything that is not a [fyne.PartialScrollable] is assumed to accept every scroll.
func CanScroll(o fyne.CanvasObject, delta fyne.Delta) fyne.Delta {
	if partial, ok := o.(fyne.PartialScrollable); ok {
		return partial.CanScroll(delta)
	}
	return delta
}

// SendScroll delivers a scroll of delta at the absolute position pos.
// The find function must return the top-most object at pos that passes the given test, and where pos is inside it.
//
// Each axis of the scroll goes to the innermost [fyne.Scrollable] that can scroll that way, so a
// [fyne.PartialScrollable] that cannot (wrong direction, or it has reached its limit) is passed over for its parent.
// If nothing can scroll then the innermost scrollable gets the event, as it did before PartialScrollable existed.
func SendScroll(pos fyne.Position, delta fyne.Delta,
	find func(test func(fyne.CanvasObject) bool) (fyne.CanvasObject, fyne.Position),
) {
	isScrollable := func(o fyne.CanvasObject) bool {
		_, ok := o.(fyne.Scrollable)
		return ok
	}
	// each axis is asked about on its own, so that one cannot answer for the other
	target := func(d fyne.Delta) (fyne.CanvasObject, fyne.Position) {
		if d.IsZero() {
			return nil, fyne.Position{}
		}
		return find(func(o fyne.CanvasObject) bool {
			return isScrollable(o) && !CanScroll(o, d).IsZero()
		})
	}
	send := func(o fyne.CanvasObject, objPos fyne.Position, d fyne.Delta) {
		scroll, ok := o.(fyne.Scrollable)
		if !ok {
			return
		}
		scroll.Scrolled(&fyne.ScrollEvent{
			PointEvent: fyne.PointEvent{Position: objPos, AbsolutePosition: pos},
			Scrolled:   d,
		})
	}

	xObj, xPos := target(fyne.Delta{DX: delta.DX})
	yObj, yPos := target(fyne.Delta{DY: delta.DY})
	switch {
	case xObj == nil && yObj == nil:
		o, objPos := find(isScrollable)
		send(o, objPos, delta)
	case xObj == nil || xObj == yObj:
		send(yObj, yPos, delta)
	case yObj == nil:
		send(xObj, xPos, delta)
	default: // each axis has a different taker
		send(xObj, xPos, fyne.Delta{DX: delta.DX})
		send(yObj, yPos, fyne.Delta{DY: delta.DY})
	}
}

// ReverseWalkVisibleObjectTree will walk an object tree in reverse order for all visible objects
// executing the passed functions following the following rules:
// - beforeChildren is called for the start obj before traversing its children
// - the obj's children are traversed by calling walkObjects on each of the visible items
// - afterChildren is called for the obj after traversing the obj's children
// The walk can be aborted by returning true in one of the functions:
//   - if beforeChildren returns true, further traversing is stopped immediately, the after function
//     will not be called for the obj where the walk stopped, however, it will be called for all its
//     parents
func ReverseWalkVisibleObjectTree(
	obj fyne.CanvasObject,
	beforeChildren func(fyne.CanvasObject, fyne.Position, fyne.Position, fyne.Size) bool,
	afterChildren func(fyne.CanvasObject, fyne.Position, fyne.CanvasObject),
) bool {
	clipSize := fyne.NewSize(math.MaxInt32, math.MaxInt32)
	return walkObjectTree(obj, true, nil, fyne.NewPos(0, 0), fyne.NewPos(0, 0), clipSize, beforeChildren, afterChildren, true, cache.Renderer)
}

// WalkCompleteObjectTree will walk an object tree for all objects (ignoring visible state) executing the passed
// functions following the following rules:
// - beforeChildren is called for the start obj before traversing its children
// - the obj's children are traversed by calling walkObjects on each of the items
// - afterChildren is called for the obj after traversing the obj's children
// The walk can be aborted by returning true in one of the functions:
//   - if beforeChildren returns true, further traversing is stopped immediately, the after function
//     will not be called for the obj where the walk stopped, however, it will be called for all its
//     parents
func WalkCompleteObjectTree(
	obj fyne.CanvasObject,
	beforeChildren func(fyne.CanvasObject, fyne.Position, fyne.Position, fyne.Size) bool,
	afterChildren func(fyne.CanvasObject, fyne.Position, fyne.CanvasObject),
) bool {
	clipSize := fyne.NewSize(math.MaxInt32, math.MaxInt32)
	return walkObjectTree(obj, false, nil, fyne.NewPos(0, 0), fyne.NewPos(0, 0), clipSize, beforeChildren, afterChildren, false, cache.Renderer)
}

// WalkVisibleObjectTree will walk an object tree for all visible objects executing the passed functions following
// the following rules:
// - beforeChildren is called for the start obj before traversing its children
// - the obj's children are traversed by calling walkObjects on each of the visible items
// - afterChildren is called for the obj after traversing the obj's children
// The walk can be aborted by returning true in one of the functions:
//   - if beforeChildren returns true, further traversing is stopped immediately, the after function
//     will not be called for the obj where the walk stopped, however, it will be called for all its
//     parents
func WalkVisibleObjectTree(
	obj fyne.CanvasObject,
	beforeChildren func(fyne.CanvasObject, fyne.Position, fyne.Position, fyne.Size) bool,
	afterChildren func(fyne.CanvasObject, fyne.Position, fyne.CanvasObject),
) bool {
	return WalkVisibleObjectTreeRenderers(obj, beforeChildren, afterChildren, cache.Renderer)
}

// WalkVisibleObjectTreeRenderers walks like WalkVisibleObjectTree, looking up
// each widget's renderer with renderer just before beforeChildren is called.
func WalkVisibleObjectTreeRenderers(
	obj fyne.CanvasObject,
	beforeChildren func(fyne.CanvasObject, fyne.Position, fyne.Position, fyne.Size) bool,
	afterChildren func(fyne.CanvasObject, fyne.Position, fyne.CanvasObject),
	renderer func(fyne.Widget) fyne.WidgetRenderer,
) bool {
	clipSize := fyne.NewSize(math.MaxInt32, math.MaxInt32)
	return walkObjectTree(obj, false, nil, fyne.NewPos(0, 0), fyne.NewPos(0, 0), clipSize, beforeChildren, afterChildren, true, renderer)
}

func walkObjectTree(
	obj fyne.CanvasObject,
	reverse bool,
	parent fyne.CanvasObject,
	offset, clipPos fyne.Position,
	clipSize fyne.Size,
	beforeChildren func(fyne.CanvasObject, fyne.Position, fyne.Position, fyne.Size) bool,
	afterChildren func(fyne.CanvasObject, fyne.Position, fyne.CanvasObject),
	requireVisible bool,
	rendererOf func(fyne.Widget) fyne.WidgetRenderer,
) bool {
	if obj == nil {
		return false
	}
	if requireVisible && !obj.Visible() {
		return false
	}
	pos := obj.Position().Add(offset)

	// The renderer lookup is a cache map hit per node per walk, and a walk runs
	// several times per frame - so look it up once here and hand it to the clip
	// check rather than letting IsClip repeat it.
	var children []fyne.CanvasObject
	var renderer fyne.WidgetRenderer
	switch co := obj.(type) {
	case *fyne.Container:
		children = co.Objects
	case fyne.Widget:
		if requireVisible || cache.IsRendered(co) {
			renderer = rendererOf(co)
			children = renderer.Objects()
		}
	}

	if isClipWithRenderer(obj, renderer) {
		clipPos = pos
		clipSize = obj.Size()
	}

	if beforeChildren != nil {
		if beforeChildren(obj, pos, clipPos, clipSize) {
			return true
		}
	}

	cancelled := false
	followChild := func(child fyne.CanvasObject) bool {
		if walkObjectTree(child, reverse, obj, pos, clipPos, clipSize, beforeChildren, afterChildren, requireVisible, rendererOf) {
			cancelled = true
			return true
		}
		return false
	}
	if reverse {
		for i := len(children) - 1; i >= 0; i-- {
			if followChild(children[i]) {
				break
			}
		}
	} else {
		for _, child := range children {
			if followChild(child) {
				break
			}
		}
	}

	if afterChildren != nil {
		afterChildren(obj, pos, parent)
	}
	return cancelled
}

func IsClip(o fyne.CanvasObject) bool {
	if _, scroll := o.(fyne.Scrollable); scroll {
		return true
	}

	wid, isWid := o.(fyne.Widget)
	if !isWid {
		return false
	}
	r, rendered := cache.CachedRenderer(wid)
	if !rendered {
		return false
	}

	_, clip := r.(interface{ IsClip() })
	return clip
}

// isClipWithRenderer is IsClip for a caller that already holds the object's
// renderer (nil if it has none), saving the repeated cache lookup.
func isClipWithRenderer(o fyne.CanvasObject, r fyne.WidgetRenderer) bool {
	if _, scroll := o.(fyne.Scrollable); scroll {
		return true
	}
	if r == nil {
		return false
	}

	_, clip := r.(interface{ IsClip() })
	return clip
}

// AccessibilityChildren returns the objects that an accessibility walker should
// descend into for the given object. Leaf accessible elements (anything that is
// not a container) return no children, containers return their objects and
// widgets that are not leaf elements expose the objects of their renderer.
func AccessibilityChildren(obj fyne.CanvasObject) []fyne.CanvasObject {
	if a, ok := obj.(fyne.Accessible); ok && a.AccessibilityRole() != fyne.AccessibleRoleContainer {
		return nil
	}

	switch o := obj.(type) {
	case *fyne.Container:
		return o.Objects
	case fyne.Widget:
		return cache.Renderer(o).Objects()
	}
	return nil
}
