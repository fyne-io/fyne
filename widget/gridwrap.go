package widget

import (
	"fmt"
	"math"
	"sort"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/internal"
	"fyne.io/fyne/v2/internal/async"
	"fyne.io/fyne/v2/internal/widget"
	"fyne.io/fyne/v2/theme"
)

// Declare conformity with interfaces.
var (
	_ fyne.Widget    = (*GridWrap)(nil)
	_ fyne.Focusable = (*GridWrap)(nil)
)

// GridWrapItemID is the ID of an individual item in the GridWrap widget.
//
// Since: 2.4
type GridWrapItemID = int

// GridWrapGroupID is the ID of a group of items in the GridWrap widget.
//
// Since: 2.9
type GridWrapGroupID = int

// GridWrap is a widget with an API very similar to widget.List,
// that lays out items in a scrollable wrapping grid similar to container.NewGridWrap.
// It caches and reuses widgets for performance.
//
// Since: 2.4
type GridWrap struct {
	BaseWidget

	// Length is a callback for returning the number of items in the GridWrap.
	Length func() int `json:"-"`

	// CreateItem is a callback invoked to create a new widget to render
	// an item in the GridWrap.
	CreateItem func() fyne.CanvasObject `json:"-"`

	// UpdateItem is a callback invoked to update a GridWrap item widget
	// to display a new item in the list. The UpdateItem callback should
	// only update the given item, it should not invoke APIs that would
	// change other properties of the GridWrap itself.
	UpdateItem func(id GridWrapItemID, item fyne.CanvasObject) `json:"-"`

	// OnSelected is a callback to be notified when a given item
	// in the GridWrap has been selected.
	OnSelected func(id GridWrapItemID) `json:"-"`

	// OnUnselected is a callback to be notified when a given item
	// in the GridWrap has been unselected.
	OnUnselected func(id GridWrapItemID) `json:"-"`

	// OnHighlighted is a callback to be notified when a given item
	// in the GridWrap has been highlighted by keyboard navigation and mouse hover
	//
	// Since: 2.8
	OnHighlighted func(id GridWrapItemID) `json:"-"`

	// GroupCount is an optional callback for returning the number of groups that the items are arranged in.
	// Grouping is enabled when this, `GroupStart` and `CreateHeader` are all set.
	//
	// Since: 2.9
	GroupCount func() int `json:"-"`

	// GroupStart is a callback for returning the ID of the first item in the specified group.
	// A group continues until the start of the next group, and the last group continues to the end of the GridWrap.
	// The values returned must not decrease as the group ID increases.
	// Any items before the start of the first group will appear at the top of the GridWrap without a header.
	//
	// Since: 2.9
	GroupStart func(group GridWrapGroupID) GridWrapItemID `json:"-"`

	// CreateHeader is a callback invoked to create a new widget to render the header of a group.
	// Headers are cached and re-used in the same manner as items. They fill the width of the GridWrap, and the
	// header of the group at the top remains visible as its items scroll.
	//
	// Since: 2.9
	CreateHeader func() fyne.CanvasObject `json:"-"`

	// UpdateHeader is a callback invoked to update a header widget to display the specified group.
	//
	// Since: 2.9
	UpdateHeader func(group GridWrapGroupID, header fyne.CanvasObject) `json:"-"`

	currentHighlight ListItemID
	focused          bool
	scroller         *widget.Scroll
	selected         []GridWrapItemID
	itemMin          fyne.Size
	offsetY          float32
	offsetUpdated    func(fyne.Position)
	colCountCache    int
	minSizeCache     fyne.Size
	headerMin        fyne.Size
	groupStarts      []GridWrapItemID
	groupsLoaded     bool
	groupRows        []int
	groupRowsCols    int
}

// NewGridWrap creates and returns a GridWrap widget for displaying items in
// a wrapping grid layout with scrolling and caching for performance.
//
// Since: 2.4
func NewGridWrap(length func() int, createItem func() fyne.CanvasObject, updateItem func(GridWrapItemID, fyne.CanvasObject)) *GridWrap {
	gwList := &GridWrap{Length: length, CreateItem: createItem, UpdateItem: updateItem}
	gwList.ExtendBaseWidget(gwList)
	return gwList
}

// NewGridWrapWithData creates a new GridWrap widget that will display the contents of the provided data.
//
// Since: 2.4
func NewGridWrapWithData(data binding.DataList, createItem func() fyne.CanvasObject, updateItem func(binding.DataItem, fyne.CanvasObject)) *GridWrap {
	gwList := NewGridWrap(
		data.Length,
		createItem,
		func(i GridWrapItemID, o fyne.CanvasObject) {
			item, err := data.GetItem(i)
			if err != nil {
				fyne.LogError(fmt.Sprintf("Error getting data item %d", i), err)
				return
			}
			updateItem(item, o)
		},
	)

	data.AddListener(binding.NewDataListener(gwList.Refresh))
	return gwList
}

// CreateRenderer is a private method to Fyne which links this widget to its renderer.
func (l *GridWrap) CreateRenderer() fyne.WidgetRenderer {
	l.ExtendBaseWidget(l)

	if f := l.CreateItem; f != nil && l.itemMin.IsZero() {
		item := createItemAndApplyThemeScope(f, l)

		l.itemMin = item.MinSize()
	}
	l.updateHeaderMin()

	layout := &fyne.Container{Layout: newGridWrapLayout(l)}
	l.scroller = widget.NewVScroll(layout)
	layout.Resize(layout.MinSize())

	return newGridWrapRenderer([]fyne.CanvasObject{l.scroller}, l, l.scroller, layout)
}

// FocusGained is called after this GridWrap has gained focus.
func (l *GridWrap) FocusGained() {
	l.focused = true
	l.RefreshItem(l.currentHighlight)
	if f := l.OnHighlighted; f != nil {
		f(l.currentHighlight)
	}
}

// FocusLost is called after this GridWrap has lost focus.
func (l *GridWrap) FocusLost() {
	l.focused = false
	l.RefreshItem(l.currentHighlight)
}

// MinSize returns the size that this widget should not shrink below.
func (l *GridWrap) MinSize() fyne.Size {
	l.ExtendBaseWidget(l)
	return l.BaseWidget.MinSize()
}

func (l *GridWrap) scrollWithoutItemCheckTo(id GridWrapItemID) {
	if l.scroller == nil {
		return
	}

	pad := l.Theme().Size(theme.SizeNamePadding)
	row := id / l.ColumnCount()

	// items in a group have headers above them, and will scroll underneath the one that is stuck at the top
	stuck := float32(0)
	headers := 0
	if starts := l.groups(); len(starts) > 0 {
		if headers = groupsUpTo(starts, id); headers > 0 {
			stuck = l.headerMin.Height + pad
			row = l.groupRowOffsets()[headers-1] + (id-starts[headers-1])/l.ColumnCount()
		}
	}

	y := float32(row)*(l.itemMin.Height+pad) + float32(headers)*stuck
	if y-stuck < l.scroller.Offset.Y {
		l.scroller.Offset.Y = y - stuck
	} else if size := l.scroller.Size(); y+l.itemMin.Height > l.scroller.Offset.Y+size.Height {
		l.scroller.Offset.Y = y + l.itemMin.Height - size.Height
	}
	l.offsetUpdated(l.scroller.Offset)
}

// RefreshItem refreshes a single item, specified by the item ID passed in.
//
// Since: 2.4
func (l *GridWrap) RefreshItem(id GridWrapItemID) {
	l.minSizeCache = fyne.Size{}
	if l.scroller == nil {
		return
	}
	l.BaseWidget.Refresh()
	lo, _ := l.scroller.Content.(*fyne.Container).Layout.(*gridWrapLayout)
	item, ok := lo.searchVisible(lo.visible, id)
	if ok {
		lo.setupGridItem(item, id, l.focused && l.currentHighlight == id)
	}
}

// RefreshHeader refreshes the header of a single group, specified by the group ID passed in.
//
// Since: 2.9
func (l *GridWrap) RefreshHeader(group GridWrapGroupID) {
	if l.scroller == nil {
		return
	}
	lo, _ := l.scroller.Content.(*fyne.Container).Layout.(*gridWrapLayout)
	if header, ok := lo.headers.search(lo.headers.visible, group); ok {
		if f := l.UpdateHeader; f != nil {
			f(group, header.child)
		}
	}
}

// groups returns the first item ID of each group, or nil if this GridWrap is not grouped.
func (l *GridWrap) groups() []GridWrapItemID {
	if l.GroupCount == nil || l.GroupStart == nil || l.CreateHeader == nil {
		return nil
	}
	if !l.groupsLoaded {
		length := 0
		if f := l.Length; f != nil {
			length = f()
		}
		l.groupStarts = loadGroupStarts(l.GroupCount, l.GroupStart, length, l.groupStarts)
		l.groupsLoaded = true
		l.groupRowsCols = 0
	}
	return l.groupStarts
}

// groupRowOffsets returns the number of rows of items that appear above the header of each group.
// It has an additional final element which is the total number of rows in the GridWrap.
func (l *GridWrap) groupRowOffsets() []int {
	starts := l.groups()
	cols := l.ColumnCount()
	if l.groupRowsCols == cols && len(l.groupRows) == len(starts)+1 {
		return l.groupRows
	}

	length := 0
	if f := l.Length; f != nil {
		length = f()
	}

	l.groupRows = l.groupRows[:0]
	rows := 0
	for section := 0; section <= len(starts); section++ {
		start, end := groupSection(starts, length, section)
		if end > start {
			rows += (end - start + cols - 1) / cols
		}
		l.groupRows = append(l.groupRows, rows)
	}
	l.groupRowsCols = cols
	return l.groupRows
}

func (l *GridWrap) updateHeaderMin() {
	l.headerMin = fyne.Size{}
	if f := l.CreateHeader; f != nil {
		l.headerMin = createItemAndApplyThemeScope(f, l).MinSize()
	}
}

// Resize is called when this GridWrap should change size. We refresh to ensure invisible items are drawn.
func (l *GridWrap) Resize(s fyne.Size) {
	oldColCount := l.ColumnCount()
	oldHeight := l.size.Height
	l.colCountCache = 0
	l.minSizeCache = fyne.Size{} // content height depends on the column count
	l.BaseWidget.Resize(s)
	newColCount := l.ColumnCount()

	if oldColCount == newColCount && oldHeight == s.Height && len(l.groups()) == 0 {
		// no content update needed if resizing only horizontally and col count is unchanged
		return
	}

	if l.scroller != nil {
		l.offsetUpdated(l.scroller.Offset)
		l.scroller.Content.(*fyne.Container).Layout.(*gridWrapLayout).updateGrid(true)
	}
}

// Highlight scrolls to the item represented by id and highlights it
//
// Since: 2.8
func (l *GridWrap) Highlight(id GridWrapItemID) {
	if l.Length() == 0 {
		return
	}

	newID := id
	if id < 0 {
		newID = 0
	}

	if id > l.Length() {
		newID = l.Length() - 1
	}

	l.scrollWithoutItemCheckTo(newID)
	l.currentHighlight = newID
	if l.OnHighlighted != nil {
		l.OnHighlighted(newID)
	}
	l.Refresh()
}

// Select adds the item identified by the given ID to the selection.
func (l *GridWrap) Select(id GridWrapItemID) {
	if len(l.selected) > 0 && id == l.selected[0] {
		return
	}
	length := 0
	if f := l.Length; f != nil {
		length = f()
	}
	if id < 0 || id >= length {
		return
	}
	old := l.selected
	l.selected = []GridWrapItemID{id}
	defer func() {
		if f := l.OnUnselected; f != nil && len(old) > 0 {
			f(old[0])
		}
		if f := l.OnSelected; f != nil {
			f(id)
		}
	}()
	l.scrollWithoutItemCheckTo(id)
	l.Refresh()
}

// ScrollTo scrolls to the item represented by id
func (l *GridWrap) ScrollTo(id GridWrapItemID) {
	length := 0
	if f := l.Length; f != nil {
		length = f()
	}
	if id < 0 || id >= length {
		return
	}
	l.scrollWithoutItemCheckTo(id)
	l.Refresh()
}

// ScrollToGroup scrolls so that the header of the specified group, and the items following it, are at the top of the GridWrap.
//
// Since: 2.9
func (l *GridWrap) ScrollToGroup(group GridWrapGroupID) {
	starts := l.groups()
	if l.scroller == nil || group < 0 || group >= len(starts) {
		return
	}

	padding := l.Theme().Size(theme.SizeNamePadding)
	y := float32(l.groupRowOffsets()[group])*(l.itemMin.Height+padding) + float32(group)*(l.headerMin.Height+padding)
	if bottom := l.contentMinSize().Height - l.scroller.Size().Height; y > bottom {
		y = bottom
	}
	if y < 0 {
		y = 0
	}
	l.scroller.Offset.Y = y
	l.offsetUpdated(l.scroller.Offset)
	l.Refresh()
}

// ScrollToBottom scrolls to the end of the list
func (l *GridWrap) ScrollToBottom() {
	l.scroller.ScrollToBottom()
	l.offsetUpdated(l.scroller.Offset)
}

// ScrollToTop scrolls to the start of the list
func (l *GridWrap) ScrollToTop() {
	l.scroller.ScrollToTop()
	l.offsetUpdated(l.scroller.Offset)
}

// ScrollToOffset scrolls the list to the given offset position
func (l *GridWrap) ScrollToOffset(offset float32) {
	if l.scroller == nil {
		return
	}
	if offset < 0 {
		offset = 0
	}
	contentHeight := l.contentMinSize().Height
	if l.Size().Height >= contentHeight {
		return // content fully visible - no need to scroll
	}
	if offset > contentHeight {
		offset = contentHeight
	}
	l.scroller.ScrollToOffset(fyne.NewPos(0, offset))
	l.offsetUpdated(l.scroller.Offset)
}

// TypedKey is called if a key event happens while this GridWrap is focused.
func (l *GridWrap) TypedKey(event *fyne.KeyEvent) {
	oldHighlight := l.currentHighlight

	switch event.Name {
	case fyne.KeySpace:
		l.Select(l.currentHighlight)
	case fyne.KeyDown:
		count := 0
		if f := l.Length; f != nil {
			count = f()
		}
		l.RefreshItem(l.currentHighlight)
		if starts := l.groups(); len(starts) > 0 {
			l.currentHighlight = l.groupedRowMove(starts, count, l.currentHighlight, true)
		} else {
			l.currentHighlight += l.ColumnCount()
		}
		if l.currentHighlight >= count-1 {
			l.currentHighlight = count - 1
		}
		l.scrollWithoutItemCheckTo(l.currentHighlight)
		l.RefreshItem(l.currentHighlight)
	case fyne.KeyLeft:
		if l.currentHighlight <= 0 {
			return
		}

		l.RefreshItem(l.currentHighlight)
		l.currentHighlight--
		l.scrollWithoutItemCheckTo(l.currentHighlight)
		l.RefreshItem(l.currentHighlight)
	case fyne.KeyRight:
		if f := l.Length; f != nil && l.currentHighlight >= f()-1 {
			return
		}

		l.RefreshItem(l.currentHighlight)
		l.currentHighlight++
		l.scrollWithoutItemCheckTo(l.currentHighlight)
		l.RefreshItem(l.currentHighlight)
	case fyne.KeyUp:
		if l.currentHighlight <= 0 {
			return
		}
		l.RefreshItem(l.currentHighlight)
		if starts := l.groups(); len(starts) > 0 {
			count := 0
			if f := l.Length; f != nil {
				count = f()
			}
			l.currentHighlight = l.groupedRowMove(starts, count, l.currentHighlight, false)
		} else {
			l.currentHighlight -= l.ColumnCount()
		}
		if l.currentHighlight < 0 {
			l.currentHighlight = 0
		}
		l.scrollWithoutItemCheckTo(l.currentHighlight)
		l.RefreshItem(l.currentHighlight)
	}

	if oldHighlight != l.currentHighlight {
		if f := l.OnHighlighted; f != nil {
			f(l.currentHighlight)
		}
	}
}

// groupedRowMove returns the item that is in the row below, or above, the one specified when items are grouped.
// As each group starts a new row this will try to remain in the same column when moving between groups.
func (l *GridWrap) groupedRowMove(starts []GridWrapItemID, length int, id GridWrapItemID, down bool) GridWrapItemID {
	cols := l.ColumnCount()
	section := groupsUpTo(starts, id)
	start, end := groupSection(starts, length, section)
	col := (id - start) % cols

	if down {
		if id+cols < end {
			return id + cols
		}
		if lastRow := start + ((end-start-1)/cols)*cols; id < lastRow {
			return end - 1 // the last row is not as wide
		}
		for section++; section <= len(starts); section++ {
			if start, end = groupSection(starts, length, section); end > start {
				return min(start+col, end-1)
			}
		}
		return id
	}

	if id-cols >= start {
		return id - cols
	}
	for section--; section >= 0; section-- {
		if start, end = groupSection(starts, length, section); end > start {
			lastRow := start + ((end-start-1)/cols)*cols
			return min(lastRow+col, end-1)
		}
	}
	return id
}

// TypedRune is called if a text event happens while this GridWrap is focused.
func (*GridWrap) TypedRune(_ rune) {
	// intentionally left blank
}

// GetScrollOffset returns the current scroll offset position
func (l *GridWrap) GetScrollOffset() float32 {
	return l.offsetY
}

// Unselect removes the item identified by the given ID from the selection.
func (l *GridWrap) Unselect(id GridWrapItemID) {
	if len(l.selected) == 0 || l.selected[0] != id {
		return
	}

	l.selected = nil
	l.Refresh()
	if f := l.OnUnselected; f != nil {
		f(id)
	}
}

// UnselectAll removes all items from the selection.
func (l *GridWrap) UnselectAll() {
	if len(l.selected) == 0 {
		return
	}

	selected := l.selected
	l.selected = nil
	l.Refresh()
	if f := l.OnUnselected; f != nil {
		for _, id := range selected {
			f(id)
		}
	}
}

// Refresh causes this GridWrap to be redrawn in its current state.
func (l *GridWrap) Refresh() {
	l.minSizeCache = fyne.Size{}
	l.groupsLoaded = false
	l.BaseWidget.Refresh()
}

func (l *GridWrap) contentMinSize() fyne.Size {
	if !l.minSizeCache.IsZero() {
		return l.minSizeCache
	}

	padding := l.Theme().Size(theme.SizeNamePadding)
	if l.Length == nil {
		return fyne.NewSize(0, 0)
	}

	cols := l.ColumnCount()
	rows := float32(math.Ceil(float64(l.Length()) / float64(cols)))
	headers := float32(0)
	if starts := l.groups(); len(starts) > 0 {
		rows = float32(l.groupRowOffsets()[len(starts)])
		headers = float32(len(starts)) * (l.headerMin.Height + padding)
	}
	size := fyne.NewSize(max(l.itemMin.Width, l.headerMin.Width), (l.itemMin.Height+padding)*rows+headers-padding)
	l.minSizeCache = size
	return size
}

// Declare conformity with WidgetRenderer interface.
var _ fyne.WidgetRenderer = (*gridWrapRenderer)(nil)

type gridWrapRenderer struct {
	objects []fyne.CanvasObject

	list     *GridWrap
	scroller *widget.Scroll
	layout   *fyne.Container
}

func newGridWrapRenderer(objects []fyne.CanvasObject, l *GridWrap, scroller *widget.Scroll, layout *fyne.Container) *gridWrapRenderer {
	lr := &gridWrapRenderer{objects: objects, list: l, scroller: scroller, layout: layout}
	lr.scroller.OnScrolled = l.offsetUpdated
	return lr
}

func (l *gridWrapRenderer) Layout(size fyne.Size) {
	l.scroller.Resize(size)
}

func (l *gridWrapRenderer) MinSize() fyne.Size {
	return internal.MaxSizes(internal.MaxSizes(l.scroller.MinSize(), l.list.itemMin), l.list.headerMin)
}

func (l *gridWrapRenderer) Refresh() {
	l.list.minSizeCache = fyne.Size{}
	l.list.groupsLoaded = false
	if f := l.list.CreateItem; f != nil {
		item := createItemAndApplyThemeScope(f, l.list)

		l.list.itemMin = item.MinSize()
	}
	l.list.updateHeaderMin()
	l.Layout(l.list.Size())
	l.scroller.Refresh()
	l.layout.Layout.(*gridWrapLayout).updateGrid(false)
	canvas.Refresh(l.list)
}

func (*gridWrapRenderer) Destroy() {
}

func (l *gridWrapRenderer) Objects() []fyne.CanvasObject {
	return l.objects
}

// Declare conformity with interfaces.
var (
	_ fyne.Widget       = (*gridWrapItem)(nil)
	_ fyne.Tappable     = (*gridWrapItem)(nil)
	_ desktop.Hoverable = (*gridWrapItem)(nil)
)

type gridWrapItem struct {
	BaseWidget

	onTapped          func()
	onHovered         func()
	background        *canvas.Rectangle
	child             fyne.CanvasObject
	hovered, selected bool
}

func newGridWrapItem(child fyne.CanvasObject, tapped func()) *gridWrapItem {
	gw := &gridWrapItem{
		child:    child,
		onTapped: tapped,
	}

	gw.ExtendBaseWidget(gw)
	return gw
}

// CreateRenderer is a private method to Fyne which links this widget to its renderer.
func (gw *gridWrapItem) CreateRenderer() fyne.WidgetRenderer {
	gw.ExtendBaseWidget(gw)
	th := gw.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()

	gw.background = canvas.NewRectangle(th.Color(theme.ColorNameHover, v))
	gw.background.CornerRadius = th.Size(theme.SizeNameSelectionRadius)
	gw.background.Hide()

	objects := []fyne.CanvasObject{gw.background, gw.child}

	return &gridWrapItemRenderer{widget.NewBaseRenderer(objects), gw}
}

// MinSize returns the size that this widget should not shrink below.
func (gw *gridWrapItem) MinSize() fyne.Size {
	gw.ExtendBaseWidget(gw)
	return gw.BaseWidget.MinSize()
}

// MouseIn is called when a desktop pointer enters the widget.
func (gw *gridWrapItem) MouseIn(*desktop.MouseEvent) {
	if gw.onHovered != nil {
		gw.onHovered()
	}
	gw.hovered = true
	gw.Refresh()
}

// MouseMoved is called when a desktop pointer hovers over the widget.
func (*gridWrapItem) MouseMoved(*desktop.MouseEvent) {
}

// MouseOut is called when a desktop pointer exits the widget.
func (gw *gridWrapItem) MouseOut() {
	gw.hovered = false
	gw.Refresh()
}

// Tapped is called when a pointer tapped event is captured and triggers any tap handler.
func (gw *gridWrapItem) Tapped(*fyne.PointEvent) {
	if gw.onTapped != nil {
		gw.selected = true
		gw.Refresh()
		gw.onTapped()
	}
}

// Declare conformity with the WidgetRenderer interface.
var _ fyne.WidgetRenderer = (*gridWrapItemRenderer)(nil)

type gridWrapItemRenderer struct {
	widget.BaseRenderer

	item *gridWrapItem
}

// MinSize calculates the minimum size of a listItem.
// This is based on the size of the status indicator and the size of the child object.
func (gw *gridWrapItemRenderer) MinSize() fyne.Size {
	return gw.item.child.MinSize()
}

// Layout the components of the listItem widget.
func (gw *gridWrapItemRenderer) Layout(size fyne.Size) {
	gw.item.background.Resize(size)
	gw.item.child.Resize(size)
}

func (gw *gridWrapItemRenderer) Refresh() {
	th := gw.item.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()

	gw.item.background.CornerRadius = th.Size(theme.SizeNameSelectionRadius)
	if gw.item.selected {
		gw.item.background.FillColor = th.Color(theme.ColorNameSelection, v)
		gw.item.background.Show()
	} else if gw.item.hovered {
		gw.item.background.FillColor = th.Color(theme.ColorNameHover, v)
		gw.item.background.Show()
	} else {
		gw.item.background.Hide()
	}
	gw.item.background.Refresh()
	canvas.Refresh(gw.item.super())
}

// Declare conformity with Layout interface.
var _ fyne.Layout = (*gridWrapLayout)(nil)

type gridItemAndID struct {
	item *gridWrapItem
	id   GridWrapItemID
}

type gridWrapLayout struct {
	gw *GridWrap

	itemPool   async.Pool[*gridWrapItem]
	visible    []gridItemAndID
	wasVisible []gridItemAndID
	headers    groupHeaders
}

func newGridWrapLayout(gw *GridWrap) fyne.Layout {
	gwl := &gridWrapLayout{gw: gw}
	gw.offsetUpdated = gwl.offsetUpdated
	return gwl
}

func (l *gridWrapLayout) Layout(_ []fyne.CanvasObject, _ fyne.Size) {
	l.updateGrid(true)
}

func (l *gridWrapLayout) MinSize(_ []fyne.CanvasObject) fyne.Size {
	return l.gw.contentMinSize()
}

func (l *gridWrapLayout) getItem() *gridWrapItem {
	if item := l.itemPool.Get(); item != nil {
		return item
	}

	if f := l.gw.CreateItem; f != nil {
		return newGridWrapItem(createItemAndApplyThemeScope(f, l.gw), nil)
	}

	return nil
}

func (l *gridWrapLayout) offsetUpdated(pos fyne.Position) {
	if l.gw.offsetY == pos.Y {
		return
	}
	l.gw.offsetY = pos.Y
	l.updateGrid(true)
}

func (l *gridWrapLayout) setupGridItem(li *gridWrapItem, id GridWrapItemID, focus bool) {
	previousIndicator := li.selected
	li.selected = false
	for _, s := range l.gw.selected {
		if id == s {
			li.selected = true
			break
		}
	}
	if focus {
		li.hovered = true
		li.Refresh()
	} else if previousIndicator != li.selected || li.hovered {
		li.hovered = false
		li.Refresh()
	}
	if f := l.gw.UpdateItem; f != nil {
		f(id, li.child)
	}
	li.onHovered = func() {
		if f := l.gw.OnHighlighted; f != nil {
			f(id)
		}
	}
	li.onTapped = func() {
		if !fyne.CurrentDevice().IsMobile() {
			l.gw.RefreshItem(l.gw.currentHighlight)
			canvas := fyne.CurrentApp().Driver().CanvasForObject(l.gw.super())
			if canvas != nil {
				canvas.Focus(l.gw.super().(fyne.Focusable))
			}

			l.gw.currentHighlight = id
		}

		l.gw.Select(id)
	}
}

// ColumnCount returns the number of columns that are/will be shown
// in this GridWrap, based on the widget's current width.
//
// Since: 2.5
func (l *GridWrap) ColumnCount() int {
	if l.colCountCache < 1 {
		padding := l.Theme().Size(theme.SizeNamePadding)
		l.colCountCache = 1
		width := l.Size().Width
		if width > l.itemMin.Width {
			l.colCountCache = int(math.Floor(float64(width+padding) / float64(l.itemMin.Width+padding)))
		}
	}
	return l.colCountCache
}

func (l *gridWrapLayout) updateGrid(newOnly bool) {
	// code here is a mashup of listLayout.updateList and gridWrapLayout.Layout
	padding := l.gw.Theme().Size(theme.SizeNamePadding)

	length := 0
	if f := l.gw.Length; f != nil {
		length = f()
	}

	colCount := l.gw.ColumnCount()
	visibleRowsCount := int(math.Ceil(float64(l.gw.scroller.Size().Height)/float64(l.gw.itemMin.Height+padding))) + 1

	offY := l.gw.offsetY - float32(math.Mod(float64(l.gw.offsetY), float64(l.gw.itemMin.Height+padding)))
	minRow := int(offY / (l.gw.itemMin.Height + padding))
	minItem := minRow * colCount
	maxRow := int(math.Min(float64(minRow+visibleRowsCount), math.Ceil(float64(length)/float64(colCount))))
	maxItem := GridWrapItemID(math.Min(float64(maxRow*colCount), float64(length-1)))

	if l.gw.UpdateItem == nil {
		fyne.LogError("Missing UpdateItem callback required for GridWrap", nil)
	}

	// l.wasVisible now represents the currently visible items, while
	// l.visible will be updated to represent what is visible *after* the update
	l.wasVisible = append(l.wasVisible, l.visible...)
	l.visible = l.visible[:0]

	c, _ := l.gw.scroller.Content.(*fyne.Container)
	oldObjLen := len(c.Objects)
	c.Objects = c.Objects[:0]
	place := func(id GridWrapItemID, x, y float32) {
		item, ok := l.searchVisible(l.wasVisible, id)
		if !ok {
			item = l.getItem()
			if item == nil {
				return
			}
			item.Resize(l.gw.itemMin)
		}

		item.Move(fyne.NewPos(x, y))
		item.Resize(l.gw.itemMin)

		l.visible = append(l.visible, gridItemAndID{item: item, id: id})
		c.Objects = append(c.Objects, item)
	}

	l.headers.begin()
	if starts := l.gw.groups(); len(starts) > 0 {
		l.placeGrouped(starts, length, colCount, padding, place)
	} else {
		y := offY
		curItemID := minItem
		for row := minRow; row <= maxRow && curItemID <= maxItem; row++ {
			x := float32(0)
			for col := 0; col < colCount && curItemID <= maxItem; col++ {
				place(curItemID, x, y)
				x += l.gw.itemMin.Width + padding
				curItemID++
			}
			y += l.gw.itemMin.Height + padding
		}
	}
	c.Objects = l.headers.appendObjects(c.Objects)
	l.nilOldSliceData(c.Objects, len(c.Objects), oldObjLen)
	l.headers.finish(newOnly, l.gw.UpdateHeader)

	for _, old := range l.wasVisible {
		if _, ok := l.searchVisible(l.visible, old.id); !ok {
			l.itemPool.Put(old.item)
		}
	}

	if newOnly {
		for _, obj := range l.visible {
			if _, ok := l.searchVisible(l.wasVisible, obj.id); !ok {
				l.setupGridItem(obj.item, obj.id, l.gw.focused && l.gw.currentHighlight == obj.id)
			}
		}
	} else {
		for _, obj := range l.visible {
			l.setupGridItem(obj.item, obj.id, l.gw.focused && l.gw.currentHighlight == obj.id)
		}
	}

	// we don't need wasVisible now until next call to update
	// nil out all references before truncating slice
	clear(l.wasVisible)
	l.wasVisible = l.wasVisible[:0]
}

// placeGrouped positions the visible items and headers of a GridWrap that has groups, each group starting a new row.
// The header of the group at the top is always included, stuck at the scroll offset.
func (l *gridWrapLayout) placeGrouped(starts []GridWrapItemID, length, cols int, padding float32, place func(GridWrapItemID, float32, float32)) {
	viewHeight := l.gw.scroller.Size().Height
	if viewHeight <= 0 {
		return
	}

	rowOffsets := l.gw.groupRowOffsets()
	width := l.gw.Size().Width
	headerHeight := l.gw.headerMin.Height
	paddedHeader := headerHeight + padding
	paddedItem := l.gw.itemMin.Height + padding
	top := l.gw.offsetY
	bottom := top + viewHeight
	headerY := func(g int) float32 {
		return float32(rowOffsets[g])*paddedItem + float32(g)*paddedHeader
	}
	create := func() fyne.CanvasObject {
		return createItemAndApplyThemeScope(l.gw.CreateHeader, l.gw)
	}

	// the last header that is at, or above, the top of the view is the one that will stick
	stuck := sort.Search(len(starts), func(g int) bool { return headerY(g) > top }) - 1
	for group := stuck; group < len(starts); group++ {
		y := float32(0) // the top of the items in this section, which have no header if they come before the first group
		if group >= 0 {
			y = headerY(group)
			if y >= bottom {
				break
			}
			if group == stuck {
				// stick the current header to the top, unless the next header is pushing it out of the way
				y = top
				if group+1 < len(starts) && headerY(group+1)-paddedHeader < y {
					y = headerY(group+1) - paddedHeader
				}
			}
			l.headers.place(group, fyne.NewPos(0, y), fyne.NewSize(width, headerHeight), create)
			y = headerY(group) + paddedHeader
		}

		start, end := groupSection(starts, length, group+1)
		row := 0
		if top > y {
			row = int((top - y) / paddedItem)
		}
		for id := start + row*cols; id < end; row++ {
			rowY := y + float32(row)*paddedItem
			if rowY >= bottom {
				break
			}
			x := float32(0)
			for col := 0; col < cols && id < end; col++ {
				place(id, x, rowY)
				x += l.gw.itemMin.Width + padding
				id++
			}
		}
	}
}

// invariant: visible is in ascending order of IDs
func (*gridWrapLayout) searchVisible(visible []gridItemAndID, id GridWrapItemID) (*gridWrapItem, bool) {
	ln := len(visible)
	idx := sort.Search(ln, func(i int) bool { return visible[i].id >= id })
	if idx < ln && visible[idx].id == id {
		return visible[idx].item, true
	}
	return nil, false
}

func (*gridWrapLayout) nilOldSliceData(objs []fyne.CanvasObject, length, oldLength int) {
	if oldLength > length {
		objs = objs[:oldLength] // gain view into old data
		clear(objs[length:])
	}
}
