package widget

import (
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/internal/async"
	"fyne.io/fyne/v2/internal/widget"
	"fyne.io/fyne/v2/theme"
)

// loadGroupStarts asks the callbacks for the first item of each group.
// The result is always ascending and within 0 to length, so it is safe to search.
func loadGroupStarts(count func() int, start func(int) int, length int, into []int) []int {
	into = into[:0]
	groups := count()
	prev := 0
	for g := 0; g < groups; g++ {
		s := start(g)
		if s > length {
			s = length
		}
		if s < prev {
			s = prev
		}
		into = append(into, s)
		prev = s
	}
	return into
}

// groupsUpTo returns how many groups start at or before the given item.
// An item is therefore in group groupsUpTo-1, or in no group if this is 0.
func groupsUpTo(starts []int, id int) int {
	return sort.SearchInts(starts, id+1)
}

// isGroupStart returns true if the given item is the first in a group.
func isGroupStart(starts []int, id int) bool {
	idx := sort.SearchInts(starts, id)
	return idx < len(starts) && starts[idx] == id
}

// groupSection returns the range of items that follow `section` headers.
// Section 0 is the items before any group, section n holds the items of group n-1.
func groupSection(starts []int, length, section int) (start, end int) {
	if group := section - 1; group >= 0 && group < len(starts) {
		start = starts[group]
	}
	end = length
	if section < len(starts) {
		end = starts[section]
	}
	return start, end
}

// Declare conformity with interfaces.
var (
	_ fyne.Widget       = (*groupHeader)(nil)
	_ fyne.Tappable     = (*groupHeader)(nil)
	_ desktop.Hoverable = (*groupHeader)(nil)
)

// groupHeader wraps the developer's header content for a collection group.
// It is opaque, and swallows pointer events, so that it can be stuck over the top of scrolling items.
type groupHeader struct {
	BaseWidget

	background, tint *canvas.Rectangle
	child            fyne.CanvasObject
}

func newGroupHeader(child fyne.CanvasObject) *groupHeader {
	h := &groupHeader{child: child}
	h.ExtendBaseWidget(h)
	return h
}

func (h *groupHeader) CreateRenderer() fyne.WidgetRenderer {
	h.ExtendBaseWidget(h)
	th := h.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()

	h.background = canvas.NewRectangle(th.Color(theme.ColorNameBackground, v))
	h.tint = canvas.NewRectangle(th.Color(theme.ColorNameHeaderBackground, v))
	return &groupHeaderRenderer{widget.NewBaseRenderer([]fyne.CanvasObject{h.background, h.tint, h.child}), h}
}

func (*groupHeader) MouseIn(*desktop.MouseEvent) {
}

func (*groupHeader) MouseMoved(*desktop.MouseEvent) {
}

func (*groupHeader) MouseOut() {
}

func (*groupHeader) Tapped(*fyne.PointEvent) {
}

type groupHeaderRenderer struct {
	widget.BaseRenderer

	header *groupHeader
}

func (r *groupHeaderRenderer) Layout(size fyne.Size) {
	r.header.background.Resize(size)
	r.header.tint.Resize(size)
	r.header.child.Resize(size)
}

func (r *groupHeaderRenderer) MinSize() fyne.Size {
	return r.header.child.MinSize()
}

func (r *groupHeaderRenderer) Refresh() {
	th := r.header.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()

	r.header.background.FillColor = th.Color(theme.ColorNameBackground, v)
	r.header.background.Refresh()
	r.header.tint.FillColor = th.Color(theme.ColorNameHeaderBackground, v)
	r.header.tint.Refresh()
	canvas.Refresh(r.header.super())
}

type groupHeaderAndID struct {
	header *groupHeader
	id     int
}

// groupHeaders manages the pool of headers that are visible in a collection,
// following the same re-use approach as the items of a List or GridWrap.
type groupHeaders struct {
	pool       async.Pool[*groupHeader]
	visible    []groupHeaderAndID
	wasVisible []groupHeaderAndID
}

// begin starts a layout pass, after which each visible header should be passed to place.
func (g *groupHeaders) begin() {
	g.wasVisible = append(g.wasVisible, g.visible...)
	clear(g.visible)
	g.visible = g.visible[:0]
}

// place positions the header for the group specified, which must be called in ascending order of group.
func (g *groupHeaders) place(id int, pos fyne.Position, size fyne.Size, create func() fyne.CanvasObject) {
	h, ok := g.search(g.wasVisible, id)
	if !ok {
		h = g.pool.Get()
		if h == nil {
			h = newGroupHeader(create())
		}
	}

	h.Move(pos)
	h.Resize(size)
	g.visible = append(g.visible, groupHeaderAndID{header: h, id: id})
}

// finish completes a layout pass, updating the content of headers that have appeared (or all if newOnly is false).
func (g *groupHeaders) finish(newOnly bool, update func(int, fyne.CanvasObject)) {
	for _, old := range g.wasVisible {
		if _, ok := g.search(g.visible, old.id); !ok {
			g.pool.Put(old.header)
		}
	}

	for _, vis := range g.visible {
		if newOnly {
			if _, ok := g.search(g.wasVisible, vis.id); ok {
				continue
			}
		} else {
			vis.header.Refresh()
		}
		if update != nil {
			update(vis.id, vis.header.child)
		}
	}

	if !newOnly {
		// a full refresh may change theme, drain the pool of unused headers instead of refreshing them.
		for g.pool.Get() != nil { //revive:disable-line:empty-block
		}
	}

	clear(g.wasVisible)
	g.wasVisible = g.wasVisible[:0]
}

// appendObjects adds the visible headers to a list of objects, ordered so that a stuck header draws above the rest.
func (g *groupHeaders) appendObjects(objs []fyne.CanvasObject) []fyne.CanvasObject {
	for i := len(g.visible) - 1; i >= 0; i-- {
		objs = append(objs, g.visible[i].header)
	}
	return objs
}

// invariant: visible is in ascending order of IDs
func (*groupHeaders) search(visible []groupHeaderAndID, id int) (*groupHeader, bool) {
	ln := len(visible)
	idx := sort.Search(ln, func(i int) bool { return visible[i].id >= id })
	if idx < ln && visible[idx].id == id {
		return visible[idx].header, true
	}
	return nil, false
}
