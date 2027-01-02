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
	"fyne.io/fyne/v2/internal/cache"
	"fyne.io/fyne/v2/internal/widget"
	"fyne.io/fyne/v2/theme"
)

const scrollAtEdgeTolerance = 1.0

// ListItemID uniquely identifies an item within a list.
type ListItemID = int

// ListGroupID uniquely identifies a group of items within a list.
//
// Since: 2.9
type ListGroupID = int

// Declare conformity with interfaces.
var (
	_ fyne.Widget    = (*List)(nil)
	_ fyne.Focusable = (*List)(nil)
)

type listBind struct {
	listener annotatedListener

	oldLength func() int
	oldUpdate func(id ListItemID, item fyne.CanvasObject)
}

// ScrollGravity represents the scroll gravity for auto-scrolling when list items change.
// It dictates whether the list should remain pinned to the top, stick to the bottom, or not auto-scroll at all.
//
// Since: 2.9
type ScrollGravity int

const (
	// ScrollGravityNone disables auto-scrolling.
	ScrollGravityNone ScrollGravity = iota
	// ScrollGravityBottom auto-scrolls to the bottom when new items are added and the list is at the bottom.
	ScrollGravityBottom
	// ScrollGravityTop auto-scrolls to the top when new items are added and the list is at the top.
	ScrollGravityTop
)

// List is a widget that pools list items for performance and
// lays the items out in a vertical direction inside of a scroller.
// By default, List requires that all items are the same size, but specific
// rows can have their heights set with SetItemHeight.
//
// Since: 1.4
type List struct {
	BaseWidget

	// Length is a callback for returning the number of items in the list.
	Length func() int `json:"-"`

	// CreateItem is a callback invoked to create a new widget to render
	// a row in the list.
	CreateItem func() fyne.CanvasObject `json:"-"`

	// UpdateItem is a callback invoked to update a list row widget
	// to display a new row in the list. The UpdateItem callback should
	// only update the given item, it should not invoke APIs that would
	// change other properties of the list itself.
	UpdateItem func(id ListItemID, item fyne.CanvasObject) `json:"-"`

	// OnSelected is a callback to be notified when a given item
	// in the list has been selected.
	OnSelected func(id ListItemID) `json:"-"`

	// OnUnselected is a callback to be notified when a given item
	// in the list has been unselected.
	OnUnselected func(id ListItemID) `json:"-"`

	// HideSeparators hides the separators between list rows
	//
	// Since: 2.5
	HideSeparators bool

	// OnHighlighted is a callback to be notified when a given item
	// in the list has been highlighted by keyboard navigation and mouse hover
	//
	// Since: 2.8
	OnHighlighted func(id ListItemID) `json:"-"`

	// Gravity sets whether the list should automatically scroll to the bottom or top
	// when new items are added, if the list is already scrolled to that edge.
	//
	// Since: 2.9
	Gravity ScrollGravity

	// GroupCount is an optional callback for returning the number of groups that the items are arranged in.
	// Grouping is enabled when this, `GroupStart` and `CreateHeader` are all set.
	//
	// Since: 2.9
	GroupCount func() int `json:"-"`

	// GroupStart is a callback for returning the ID of the first item in the specified group.
	// A group continues until the start of the next group, and the last group continues to the end of the list.
	// The values returned must not decrease as the group ID increases.
	// Any items before the start of the first group will appear at the top of the list without a header.
	//
	// Since: 2.9
	GroupStart func(group ListGroupID) ListItemID `json:"-"`

	// CreateHeader is a callback invoked to create a new widget to render the header of a group.
	// Headers are cached and re-used in the same manner as items, and the header
	// of the group at the top of the list remains visible as its items scroll.
	//
	// Since: 2.9
	CreateHeader func() fyne.CanvasObject `json:"-"`

	// UpdateHeader is a callback invoked to update a header widget to display the specified group.
	//
	// Since: 2.9
	UpdateHeader func(group ListGroupID, header fyne.CanvasObject) `json:"-"`

	currentHighlight ListItemID
	focused          bool
	scroller         *widget.Scroll
	selected         []ListItemID
	itemMin          fyne.Size
	itemHeights      map[ListItemID]float32
	offsetY          float32
	offsetUpdated    func(fyne.Position)
	minSizeCache     fyne.Size
	headerMin        fyne.Size
	groupStarts      []ListItemID
	groupsLoaded     bool

	lastBind *listBind
}

// NewList creates and returns a list widget for displaying items in
// a vertical layout with scrolling and caching for performance.
//
// Since: 1.4
func NewList(length func() int, createItem func() fyne.CanvasObject, updateItem func(ListItemID, fyne.CanvasObject)) *List {
	list := &List{Length: length, CreateItem: createItem, UpdateItem: updateItem}
	list.ExtendBaseWidget(list)
	return list
}

// NewListWithData creates a new list widget that will display the contents of the provided data.
//
// Since: 2.0
func NewListWithData(data binding.DataList, createItem func() fyne.CanvasObject, updateItem func(binding.DataItem, fyne.CanvasObject)) *List {
	l := NewList(
		data.Length,
		createItem,
		func(i ListItemID, o fyne.CanvasObject) {
			item, err := data.GetItem(i)
			if err != nil {
				fyne.LogError(fmt.Sprintf("Error getting data item %d", i), err)
				return
			}
			updateItem(item, o)
		},
	)

	data.AddListener(binding.NewDataListener(l.Refresh))
	return l
}

// Bind connects the specified data source to this List.
// The current contents of the DataList will be used to determine length and content any changes in the data will cause the widget to update.
// The same types of item will be used but the replacement `update` function will be called when an item should update.
// Upon binding all items will update.
//
// Since: 2.8
func (l *List) Bind(data binding.DataList, update func(di binding.DataItem, o fyne.CanvasObject)) {
	l.Unbind()

	oldLength := l.Length
	oldUpdate := l.UpdateItem
	l.Length = data.Length
	l.UpdateItem = func(i ListItemID, o fyne.CanvasObject) {
		item, err := data.GetItem(i)
		if err != nil {
			fyne.LogError(fmt.Sprintf("Error getting data item %d", i), err)
			return
		}
		update(item, o)
	}

	fn := binding.NewDataListener(l.Refresh)
	data.AddListener(fn)
	l.lastBind = &listBind{listener: annotatedListener{data: data, listener: fn}, oldLength: oldLength, oldUpdate: oldUpdate}
	l.Refresh()
}

// CreateRenderer is a private method to Fyne which links this widget to its renderer.
func (l *List) CreateRenderer() fyne.WidgetRenderer {
	l.ExtendBaseWidget(l)

	if f := l.CreateItem; f != nil && l.itemMin.IsZero() {
		item := createItemAndApplyThemeScope(f, l)

		l.itemMin = item.MinSize()
	}
	l.updateHeaderMin()

	layout := &fyne.Container{Layout: newListLayout(l)}
	l.scroller = widget.NewVScroll(layout)
	layout.Resize(layout.MinSize())
	objects := []fyne.CanvasObject{l.scroller}
	return newListRenderer(objects, l, l.scroller, layout)
}

// FocusGained is called after this List has gained focus.
func (l *List) FocusGained() {
	l.focused = true
	l.RefreshItem(l.currentHighlight)
	if f := l.OnHighlighted; f != nil {
		f(l.currentHighlight)
	}
}

// FocusLost is called after this List has lost focus.
func (l *List) FocusLost() {
	l.focused = false
	l.RefreshItem(l.currentHighlight)
}

// MinSize returns the size that this widget should not shrink below.
func (l *List) MinSize() fyne.Size {
	l.ExtendBaseWidget(l)
	return l.BaseWidget.MinSize()
}

// RefreshItem refreshes a single item, specified by the item ID passed in.
//
// Since: 2.4
func (l *List) RefreshItem(id ListItemID) {
	l.minSizeCache = fyne.Size{}
	if l.scroller == nil {
		return
	}
	l.BaseWidget.Refresh()
	lo, _ := l.scroller.Content.(*fyne.Container).Layout.(*listLayout)
	item, ok := lo.searchVisible(lo.visible, id)
	if ok {
		lo.setupListItem(item, id, l.focused && l.currentHighlight == id)
	}
}

// RefreshHeader refreshes the header of a single group, specified by the group ID passed in.
//
// Since: 2.9
func (l *List) RefreshHeader(group ListGroupID) {
	if l.scroller == nil {
		return
	}
	lo, _ := l.scroller.Content.(*fyne.Container).Layout.(*listLayout)
	if header, ok := lo.headers.search(lo.headers.visible, group); ok {
		if f := l.UpdateHeader; f != nil {
			f(group, header.child)
		}
	}
}

// SetItemHeight supports changing the height of the specified list item. Items normally take the height of the template
// returned from the CreateItem callback. The height parameter uses the same units as a fyne.Size type and refers
// to the internal content height not including the divider size.
//
// Since: 2.3
func (l *List) SetItemHeight(id ListItemID, height float32) {
	if l.itemHeights == nil {
		l.itemHeights = make(map[ListItemID]float32)
	}

	refresh := l.itemHeights[id] != height
	l.itemHeights[id] = height

	if refresh {
		l.RefreshItem(id)
	}
}

// Unbind disconnects any configured data source from this List.
// The contents will return to what was displayed before binding.
// Upon unbinding all items will update.
//
// Since: 2.8
func (l *List) Unbind() {
	if l.lastBind == nil {
		return
	}

	l.lastBind.listener.data.RemoveListener(l.lastBind.listener.listener)
	l.UpdateItem = l.lastBind.oldUpdate
	l.Length = l.lastBind.oldLength
	l.lastBind = nil
	l.Refresh()
}

func (l *List) scrollWithoutItemCheckTo(id ListItemID) {
	if l.scroller == nil {
		return
	}

	separatorThickness := l.Theme().Size(theme.SizeNamePadding)
	y := l.itemOffset(id, separatorThickness)
	lastItemHeight := l.itemMin.Height
	if h, ok := l.itemHeights[id]; ok {
		lastItemHeight = h
	}

	// items in a group have headers above them, and will scroll underneath the one that is stuck at the top
	stuck := float32(0)
	if before := groupsUpTo(l.groups(), id); before > 0 {
		stuck = l.headerMin.Height + separatorThickness
		y += float32(before) * stuck
	}

	if y-stuck < l.scroller.Offset.Y {
		l.scroller.Offset.Y = y - stuck
	} else if y+l.itemMin.Height > l.scroller.Offset.Y+l.scroller.Size().Height {
		l.scroller.Offset.Y = y + lastItemHeight - l.scroller.Size().Height
	}
	l.offsetUpdated(l.scroller.Offset)
}

// itemOffset returns the distance from the top of the first item to the top of the one specified, ignoring any headers.
func (l *List) itemOffset(id ListItemID, padding float32) float32 {
	if len(l.itemHeights) == 0 {
		return float32(id) * (l.itemMin.Height + padding)
	}

	y := float32(0)
	for i := 0; i < id; i++ {
		height := l.itemMin.Height
		if h, ok := l.itemHeights[i]; ok {
			height = h
		}

		y += height + padding
	}
	return y
}

// groups returns the first item ID of each group, or nil if this list is not grouped.
func (l *List) groups() []ListItemID {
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
	}
	return l.groupStarts
}

func (l *List) updateHeaderMin() {
	l.headerMin = fyne.Size{}
	if f := l.CreateHeader; f != nil {
		l.headerMin = createItemAndApplyThemeScope(f, l).MinSize()
	}
}

// Resize is called when this list should change size. We refresh to ensure invisible items are drawn.
func (l *List) Resize(s fyne.Size) {
	l.BaseWidget.Resize(s)
	if l.scroller == nil {
		return
	}

	l.offsetUpdated(l.scroller.Offset)
	l.scroller.Content.(*fyne.Container).Layout.(*listLayout).updateList(true)
}

// Highlight scrolls to the item represented by id and highlights it
//
// Since: 2.8
func (l *List) Highlight(id ListItemID) {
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

// Select add the item identified by the given ID to the selection.
func (l *List) Select(id ListItemID) {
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
	l.selected = []ListItemID{id}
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
//
// Since: 2.1
func (l *List) ScrollTo(id ListItemID) {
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

// ScrollToGroup scrolls so that the header of the specified group, and the items following it, are at the top of the list.
//
// Since: 2.9
func (l *List) ScrollToGroup(group ListGroupID) {
	starts := l.groups()
	if l.scroller == nil || group < 0 || group >= len(starts) {
		return
	}

	padding := l.Theme().Size(theme.SizeNamePadding)
	y := l.itemOffset(starts[group], padding) + float32(group)*(l.headerMin.Height+padding)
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
//
// Since: 2.1
func (l *List) ScrollToBottom() {
	l.scroller.ScrollToBottom()
	l.offsetUpdated(l.scroller.Offset)
}

// ScrollToTop scrolls to the start of the list
//
// Since: 2.1
func (l *List) ScrollToTop() {
	l.scroller.ScrollToTop()
	l.offsetUpdated(l.scroller.Offset)
}

// ScrollToOffset scrolls the list to the given offset position.
//
// Since: 2.5
func (l *List) ScrollToOffset(offset float32) {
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

// GetScrollOffset returns the current scroll offset position
//
// Since: 2.5
func (l *List) GetScrollOffset() float32 {
	return l.offsetY
}

// TypedKey is called if a key event happens while this List is focused.
func (l *List) TypedKey(event *fyne.KeyEvent) {
	oldFocus := l.currentHighlight

	switch event.Name {
	case fyne.KeySpace:
		l.Select(l.currentHighlight)
	case fyne.KeyDown:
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
		l.currentHighlight--
		l.scrollWithoutItemCheckTo(l.currentHighlight)
		l.RefreshItem(l.currentHighlight)
	}

	if oldFocus != l.currentHighlight {
		if f := l.OnHighlighted; f != nil {
			f(l.currentHighlight)
		}
	}
}

// TypedRune is called if a text event happens while this List is focused.
func (*List) TypedRune(_ rune) {
	// intentionally left blank
}

// Unselect removes the item identified by the given ID from the selection.
func (l *List) Unselect(id ListItemID) {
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
//
// Since: 2.1
func (l *List) UnselectAll() {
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

// Refresh causes this List to be redrawn in its current state
func (l *List) Refresh() {
	l.minSizeCache = fyne.Size{}
	l.groupsLoaded = false
	l.BaseWidget.Refresh()
}

func (l *List) contentMinSize() fyne.Size {
	if !l.minSizeCache.IsZero() {
		return l.minSizeCache
	}

	separatorThickness := l.Theme().Size(theme.SizeNamePadding)
	if l.Length == nil {
		return fyne.NewSize(0, 0)
	}
	items := l.Length()
	headers := float32(len(l.groups())) * (l.headerMin.Height + separatorThickness)

	if len(l.itemHeights) == 0 {
		return fyne.NewSize(max(l.itemMin.Width, l.headerMin.Width),
			(l.itemMin.Height+separatorThickness)*float32(items)+headers-separatorThickness)
	}

	height := float32(0)
	totalCustom := 0
	templateHeight := l.itemMin.Height
	for id, itemHeight := range l.itemHeights {
		if id < items {
			totalCustom++
			height += itemHeight
		}
	}
	height += float32(items-totalCustom) * templateHeight

	size := fyne.NewSize(max(l.itemMin.Width, l.headerMin.Width), height+separatorThickness*float32(items-1)+headers)
	l.minSizeCache = size
	return size
}

// fills l.visibleRowHeights and also returns offY and minRow
func (l *listLayout) calculateVisibleRowHeights(itemHeight float32, length int, th fyne.Theme) (offY float32, minRow int) {
	rowOffset := float32(0)
	isVisible := false
	l.visibleRowHeights = l.visibleRowHeights[:0]

	if l.list.scroller.Size().Height <= 0 {
		return offY, minRow
	}

	padding := th.Size(theme.SizeNamePadding)

	if len(l.list.itemHeights) == 0 {
		paddedItemHeight := itemHeight + padding

		offY = float32(math.Floor(float64(l.list.offsetY/paddedItemHeight))) * paddedItemHeight
		minRow = int(math.Floor(float64(offY / paddedItemHeight)))
		maxRow := int(math.Ceil(float64((offY + l.list.scroller.Size().Height) / paddedItemHeight)))

		if minRow > length-1 {
			minRow = length - 1
		}
		if minRow < 0 {
			minRow = 0
			offY = 0
		}

		if maxRow > length-1 {
			maxRow = length - 1
		}

		for i := 0; i <= maxRow-minRow; i++ {
			l.visibleRowHeights = append(l.visibleRowHeights, itemHeight)
		}
		return offY, minRow
	}

	for i := 0; i < length; i++ {
		height := itemHeight
		if h, ok := l.list.itemHeights[i]; ok {
			height = h
		}

		if rowOffset > l.list.offsetY-height-padding && rowOffset <= l.list.offsetY {
			minRow = i
			offY = rowOffset
			isVisible = true
		}
		if rowOffset >= l.list.offsetY+l.list.scroller.Size().Height {
			break
		}

		rowOffset += height + padding
		if isVisible {
			l.visibleRowHeights = append(l.visibleRowHeights, height)
		}
	}
	return offY, minRow
}

// calculateVisibleGroupedRows fills l.visibleRows and l.visibleHeaders for a list that has groups.
// The header of the group at the top of the list is always included, stuck at the scroll offset.
func (l *listLayout) calculateVisibleGroupedRows(itemHeight float32, length int, starts []ListItemID, th fyne.Theme) {
	l.visibleRows = l.visibleRows[:0]
	l.visibleHeaders = l.visibleHeaders[:0]

	viewHeight := l.list.scroller.Size().Height
	if viewHeight <= 0 {
		return
	}

	padding := th.Size(theme.SizeNamePadding)
	headerHeight := l.list.headerMin.Height
	paddedHeader := headerHeight + padding
	top := l.list.offsetY
	bottom := top + viewHeight

	item, group, stuck, y := 0, 0, -1, float32(0)
	if len(l.list.itemHeights) == 0 {
		// with a standard item height we can skip directly to the first visible row
		paddedItem := itemHeight + padding
		headerY := func(g int) float32 {
			return float32(starts[g])*paddedItem + float32(g)*paddedHeader
		}
		above := sort.Search(len(starts), func(g int) bool { return headerY(g) > top })
		stuck = above - 1
		if above == 0 {
			item = int(top / paddedItem)
		} else {
			group = above - 1
			item = starts[group]
			if skip := int((top - headerY(group) - paddedHeader) / paddedItem); skip > 0 {
				item += skip
			}
		}
		if item > length {
			item = length
		}
		before := groupsUpTo(starts, item-1) // the header for an item at a group start is still to come
		if before > group {
			group = before
		}
		y = float32(item)*paddedItem + float32(group)*paddedHeader
	}

	for y < bottom {
		if group < len(starts) && starts[group] <= item {
			if y <= top {
				stuck = group
			} else {
				l.visibleHeaders = append(l.visibleHeaders, listRow{id: group, y: y, height: headerHeight})
			}
			y += paddedHeader
			group++
			continue
		}
		if item >= length {
			break
		}

		height := itemHeight
		if h, ok := l.list.itemHeights[item]; ok {
			height = h
		}
		if y+height+padding > top {
			l.visibleRows = append(l.visibleRows, listRow{id: item, y: y, height: height})
		}
		y += height + padding
		item++
	}

	if stuck == -1 {
		return
	}
	// stick the current header to the top, unless the next header is pushing it out of the way
	stuckY := top
	if len(l.visibleHeaders) > 0 && l.visibleHeaders[0].y-paddedHeader < stuckY {
		stuckY = l.visibleHeaders[0].y - paddedHeader
	}
	l.visibleHeaders = append(l.visibleHeaders, listRow{})
	copy(l.visibleHeaders[1:], l.visibleHeaders)
	l.visibleHeaders[0] = listRow{id: stuck, y: stuckY, height: headerHeight}
}

// Declare conformity with WidgetRenderer interface.
var _ fyne.WidgetRenderer = (*listRenderer)(nil)

type listRenderer struct {
	widget.BaseRenderer

	list     *List
	scroller *widget.Scroll
	layout   *fyne.Container
}

func newListRenderer(objects []fyne.CanvasObject, l *List, scroller *widget.Scroll, layout *fyne.Container) *listRenderer {
	lr := &listRenderer{BaseRenderer: widget.NewBaseRenderer(objects), list: l, scroller: scroller, layout: layout}
	lr.scroller.OnScrolled = l.offsetUpdated
	return lr
}

func (l *listRenderer) Layout(size fyne.Size) {
	l.scroller.Resize(size)
}

func (l *listRenderer) MinSize() fyne.Size {
	return internal.MaxSizes(internal.MaxSizes(l.scroller.MinSize(), l.list.itemMin), l.list.headerMin)
}

func (l *listRenderer) Refresh() {
	wasAtBottom := false
	wasAtTop := false
	if l.scroller.Content != nil {
		wasAtBottom = l.scroller.Offset.Y+l.scroller.Size().Height >= l.scroller.Content.Size().Height-scrollAtEdgeTolerance
		wasAtTop = l.scroller.Offset.Y <= scrollAtEdgeTolerance
	}

	l.list.minSizeCache = fyne.Size{}
	l.list.groupsLoaded = false
	if f := l.list.CreateItem; f != nil {
		item := createItemAndApplyThemeScope(f, l.list)
		l.list.itemMin = item.MinSize()
	}
	l.list.updateHeaderMin()
	l.Layout(l.list.Size())
	l.scroller.Refresh()
	layout, _ := l.layout.Layout.(*listLayout)
	layout.updateList(false)

	for _, s := range layout.separators {
		s.Refresh()
	}
	canvas.Refresh(l.list.super())

	switch l.list.Gravity {
	case ScrollGravityBottom:
		if wasAtBottom {
			l.scroller.ScrollToBottom()
		}
	case ScrollGravityTop:
		if wasAtTop {
			l.scroller.ScrollToTop()
		}
	}
}

// Declare conformity with interfaces.
var (
	_ fyne.Widget       = (*listItem)(nil)
	_ fyne.Tappable     = (*listItem)(nil)
	_ desktop.Hoverable = (*listItem)(nil)
)

type listItem struct {
	BaseWidget

	onTapped          func()
	onHovered         func()
	background        *canvas.Rectangle
	child             fyne.CanvasObject
	hovered, selected bool
}

func newListItem(child fyne.CanvasObject, tapped func()) *listItem {
	li := &listItem{
		child:    child,
		onTapped: tapped,
	}

	li.ExtendBaseWidget(li)
	return li
}

// CreateRenderer is a private method to Fyne which links this widget to its renderer.
func (li *listItem) CreateRenderer() fyne.WidgetRenderer {
	li.ExtendBaseWidget(li)
	th := li.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()

	li.background = canvas.NewRectangle(th.Color(theme.ColorNameHover, v))
	li.background.CornerRadius = th.Size(theme.SizeNameSelectionRadius)
	li.background.Hide()

	objects := []fyne.CanvasObject{li.background, li.child}

	return &listItemRenderer{widget.NewBaseRenderer(objects), li}
}

// MinSize returns the size that this widget should not shrink below.
func (li *listItem) MinSize() fyne.Size {
	li.ExtendBaseWidget(li)
	return li.BaseWidget.MinSize()
}

// MouseIn is called when a desktop pointer enters the widget.
func (li *listItem) MouseIn(*desktop.MouseEvent) {
	if li.onHovered != nil {
		li.onHovered()
	}
	li.hovered = true
	li.Refresh()
}

// MouseMoved is called when a desktop pointer hovers over the widget.
func (*listItem) MouseMoved(*desktop.MouseEvent) {
}

// MouseOut is called when a desktop pointer exits the widget.
func (li *listItem) MouseOut() {
	li.hovered = false
	li.Refresh()
}

// Tapped is called when a pointer tapped event is captured and triggers any tap handler.
func (li *listItem) Tapped(*fyne.PointEvent) {
	if li.onTapped != nil {
		li.selected = true
		li.Refresh()
		li.onTapped()
	}
}

// Declare conformity with the WidgetRenderer interface.
var _ fyne.WidgetRenderer = (*listItemRenderer)(nil)

type listItemRenderer struct {
	widget.BaseRenderer

	item *listItem
}

// MinSize calculates the minimum size of a listItem.
// This is based on the size of the status indicator and the size of the child object.
func (li *listItemRenderer) MinSize() fyne.Size {
	return li.item.child.MinSize()
}

// Layout the components of the listItem widget.
func (li *listItemRenderer) Layout(size fyne.Size) {
	li.item.background.Resize(size)
	li.item.child.Resize(size)
}

func (li *listItemRenderer) Refresh() {
	th := li.item.Theme()
	v := fyne.CurrentApp().Settings().ThemeVariant()

	li.item.background.CornerRadius = th.Size(theme.SizeNameSelectionRadius)
	if li.item.selected {
		li.item.background.FillColor = th.Color(theme.ColorNameSelection, v)
		li.item.background.Show()
	} else if li.item.hovered {
		li.item.background.FillColor = th.Color(theme.ColorNameHover, v)
		li.item.background.Show()
	} else {
		li.item.background.Hide()
	}
	li.item.background.Refresh()
	canvas.Refresh(li.item.super())
}

// Declare conformity with Layout interface.
var _ fyne.Layout = (*listLayout)(nil)

type listItemAndID struct {
	item *listItem
	id   ListItemID
}

// listRow describes where a visible item, or header, should appear in a grouped list.
type listRow struct {
	id        int
	y, height float32
}

type listLayout struct {
	list       *List
	separators []fyne.CanvasObject
	children   []fyne.CanvasObject

	itemPool          async.Pool[*listItem]
	visible           []listItemAndID
	wasVisible        []listItemAndID
	visibleRowHeights []float32

	headers        groupHeaders
	visibleRows    []listRow
	visibleHeaders []listRow
}

func newListLayout(list *List) fyne.Layout {
	l := &listLayout{list: list}
	list.offsetUpdated = l.offsetUpdated
	return l
}

func (l *listLayout) Layout([]fyne.CanvasObject, fyne.Size) {
	l.updateList(true)
}

func (l *listLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return l.list.contentMinSize()
}

func (l *listLayout) getItem() *listItem {
	if item := l.itemPool.Get(); item != nil {
		return item
	}

	if f := l.list.CreateItem; f != nil {
		return newListItem(createItemAndApplyThemeScope(f, l.list), nil)
	}

	return nil
}

func (l *listLayout) offsetUpdated(pos fyne.Position) {
	if l.list.offsetY == pos.Y {
		return
	}
	l.list.offsetY = pos.Y
	l.updateList(true)
}

func (l *listLayout) setupListItem(li *listItem, id ListItemID, focus bool) {
	previousIndicator := li.selected
	li.selected = false
	for _, s := range l.list.selected {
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
	if f := l.list.UpdateItem; f != nil {
		f(id, li.child)
	}
	li.onHovered = func() {
		if f := l.list.OnHighlighted; f != nil {
			f(id)
		}
	}
	li.onTapped = func() {
		if !fyne.CurrentDevice().IsMobile() {
			canvas := fyne.CurrentApp().Driver().CanvasForObject(l.list.super())
			if canvas != nil {
				canvas.Focus(l.list.super().(fyne.Focusable))
			}

			l.list.currentHighlight = id
		}

		l.list.Select(id)
	}
}

func (l *listLayout) updateList(newOnly bool) {
	th := l.list.Theme()
	separatorThickness := th.Size(theme.SizeNamePadding)
	width := l.list.Size().Width
	length := 0
	if f := l.list.Length; f != nil {
		length = f()
	}
	if l.list.UpdateItem == nil {
		fyne.LogError("Missing UpdateItem callback required for List", nil)
	}

	// l.wasVisible now represents the currently visible items, while
	// l.visible will be updated to represent what is visible *after* the update
	l.wasVisible = append(l.wasVisible, l.visible...)
	l.visible = l.visible[:0]

	starts := l.list.groups()
	grouped := len(starts) > 0
	offY, minRow := float32(0), 0
	if grouped {
		l.calculateVisibleGroupedRows(l.list.itemMin.Height, length, starts, th)
		if l.list.scroller.Size().Height <= 0 { // we can't show anything until we have some dimensions
			return
		}
	} else {
		offY, minRow = l.calculateVisibleRowHeights(l.list.itemMin.Height, length, th)
		if len(l.visibleRowHeights) == 0 && length > 0 { // we can't show anything until we have some dimensions
			return
		}
	}

	oldChildrenLen := len(l.children)
	l.children = l.children[:0]

	place := func(row ListItemID, y, itemHeight float32) {
		size := fyne.NewSize(width, itemHeight)

		c, ok := l.searchVisible(l.wasVisible, row)
		if !ok {
			c = l.getItem()
			if c == nil {
				return
			}
			c.Resize(size)
		}

		c.Move(fyne.NewPos(0, y))
		c.Resize(size)

		l.visible = append(l.visible, listItemAndID{id: row, item: c})
		l.children = append(l.children, c)
	}

	l.headers.begin()
	if grouped {
		for _, row := range l.visibleRows {
			place(row.id, row.y, row.height)
		}
		create := func() fyne.CanvasObject {
			return createItemAndApplyThemeScope(l.list.CreateHeader, l.list)
		}
		for _, row := range l.visibleHeaders {
			l.headers.place(row.id, fyne.NewPos(0, row.y), fyne.NewSize(width, row.height), create)
		}
	} else {
		y := offY
		for index, itemHeight := range l.visibleRowHeights {
			place(index+minRow, y, itemHeight)
			y += itemHeight + separatorThickness
		}
	}
	l.nilOldSliceData(l.children, len(l.children), oldChildrenLen)

	for _, wasVis := range l.wasVisible {
		if _, ok := l.searchVisible(l.visible, wasVis.id); !ok {
			l.itemPool.Put(wasVis.item)
		}
	}

	l.updateSeparators(starts)

	c, _ := l.list.scroller.Content.(*fyne.Container)
	oldObjLen := len(c.Objects)
	c.Objects = c.Objects[:0]
	c.Objects = append(c.Objects, l.children...)
	c.Objects = append(c.Objects, l.separators...)
	c.Objects = l.headers.appendObjects(c.Objects)
	l.nilOldSliceData(c.Objects, len(c.Objects), oldObjLen)
	l.headers.finish(newOnly, l.list.UpdateHeader)

	if newOnly {
		for _, vis := range l.visible {
			if _, ok := l.searchVisible(l.wasVisible, vis.id); !ok {
				l.setupListItem(vis.item, vis.id, l.list.focused && l.list.currentHighlight == vis.id)
			}
		}
	} else {
		for _, vis := range l.visible {
			l.setupListItem(vis.item, vis.id, l.list.focused && l.list.currentHighlight == vis.id)
		}

		// a full refresh may change theme, we should drain the pool of unused items instead of refreshing them.
		for l.itemPool.Get() != nil { //revive:disable-line:empty-block
		}
	}

	// we don't need wasVisible now until next call to update; clear and reset its length
	clear(l.wasVisible)
	l.wasVisible = l.wasVisible[:0]
}

func (l *listLayout) updateSeparators(starts []ListItemID) {
	if l.list.HideSeparators {
		l.separators = nil
		return
	}
	if lenChildren := len(l.children); lenChildren > 1 {
		if lenSep := len(l.separators); lenSep > lenChildren {
			l.separators = l.separators[:lenChildren]
		} else {
			for i := lenSep; i < lenChildren; i++ {
				sep := NewSeparator()
				if cache.OverrideThemeMatchingScope(sep, l.list) {
					sep.Refresh()
				}
				l.separators = append(l.separators, sep)
			}
		}
	} else {
		l.separators = nil
	}

	th := l.list.Theme()
	separatorThickness := th.Size(theme.SizeNameSeparatorThickness)
	dividerOff := (th.Size(theme.SizeNamePadding) + separatorThickness) / 2
	for i, child := range l.children {
		if i == 0 {
			continue
		}
		l.separators[i].Move(fyne.NewPos(0, child.Position().Y-dividerOff))
		l.separators[i].Resize(fyne.NewSize(l.list.Size().Width, separatorThickness))
		if isGroupStart(starts, l.visible[i].id) {
			l.separators[i].Hide() // the row above is a header
			continue
		}
		l.separators[i].Show()
	}
}

// invariant: visible is in ascending order of IDs
func (*listLayout) searchVisible(visible []listItemAndID, id ListItemID) (*listItem, bool) {
	ln := len(visible)
	idx := sort.Search(ln, func(i int) bool { return visible[i].id >= id })
	if idx < ln && visible[idx].id == id {
		return visible[idx].item, true
	}
	return nil, false
}

func (*listLayout) nilOldSliceData(objs []fyne.CanvasObject, length, oldLength int) {
	if oldLength > length {
		objs = objs[:oldLength] // gain view into old data
		clear(objs[length:])
	}
}

func createItemAndApplyThemeScope(f func() fyne.CanvasObject, scope fyne.Widget) fyne.CanvasObject {
	item := f()
	if !cache.OverrideThemeMatchingScope(item, scope) {
		return item
	}

	item.Refresh()
	return item
}
