package widget

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
)

const (
	groupTestItemHeight   = float32(20)
	groupTestHeaderHeight = float32(30)
)

func groupTestObject(height float32) func() fyne.CanvasObject {
	return func() fyne.CanvasObject {
		r := canvas.NewRectangle(nil)
		r.SetMinSize(fyne.NewSize(40, height))
		return r
	}
}

// createGroupedList returns a list in a 200x200 window with groups starting at the items specified.
func createGroupedList(t *testing.T, length int, starts []int) (list *List, updated map[int]int, created *int) {
	test.NewTempApp(t)
	updated = make(map[int]int)
	created = new(int)

	list = NewList(func() int { return length }, groupTestObject(groupTestItemHeight),
		func(ListItemID, fyne.CanvasObject) {})
	list.GroupCount = func() int { return len(starts) }
	list.GroupStart = func(g ListGroupID) ListItemID { return starts[g] }
	list.CreateHeader = func() fyne.CanvasObject {
		*created++
		return groupTestObject(groupTestHeaderHeight)()
	}
	list.UpdateHeader = func(g ListGroupID, _ fyne.CanvasObject) { updated[g]++ }

	w := test.NewTempWindow(t, list)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(200, 200))
	return list, updated, created
}

func listHeaderPositions(l *List) map[int]float32 {
	lo := l.scroller.Content.(*fyne.Container).Layout.(*listLayout)
	ret := make(map[int]float32)
	for _, h := range lo.headers.visible {
		ret[h.id] = h.header.Position().Y
	}
	return ret
}

func listItemPositions(l *List) map[int]float32 {
	lo := l.scroller.Content.(*fyne.Container).Layout.(*listLayout)
	ret := make(map[int]float32)
	for _, v := range lo.visible {
		ret[v.id] = v.item.Position().Y
	}
	return ret
}

func TestGroupHelpers(t *testing.T) {
	starts := loadGroupStarts(func() int { return 5 }, func(g int) int { return []int{-3, 4, 2, 9, 50}[g] }, 10, nil)
	assert.Equal(t, []int{0, 4, 4, 9, 10}, starts, "starts should be ascending and within the length")

	starts = []int{2, 5, 5, 8}
	assert.Equal(t, 0, groupsUpTo(starts, 1))
	assert.Equal(t, 1, groupsUpTo(starts, 2))
	assert.Equal(t, 1, groupsUpTo(starts, 4))
	assert.Equal(t, 3, groupsUpTo(starts, 5))
	assert.Equal(t, 4, groupsUpTo(starts, 20))

	assert.True(t, isGroupStart(starts, 5))
	assert.False(t, isGroupStart(starts, 6))

	start, end := groupSection(starts, 10, 0)
	assert.Equal(t, []int{0, 2}, []int{start, end})
	start, end = groupSection(starts, 10, 2)
	assert.Equal(t, []int{5, 5}, []int{start, end})
	start, end = groupSection(starts, 10, 4)
	assert.Equal(t, []int{8, 10}, []int{start, end})
}

func TestList_Group_Layout(t *testing.T) {
	list, updated, _ := createGroupedList(t, 100, []int{0, 3, 50})
	pad := theme.Padding()
	item := groupTestItemHeight + pad
	header := groupTestHeaderHeight + pad

	assert.Equal(t, 100*item+3*header-pad, list.contentMinSize().Height)

	headers := listHeaderPositions(list)
	assert.Equal(t, map[int]float32{0: 0, 1: header + 3*item}, headers)
	assert.Equal(t, map[int]int{0: 1, 1: 1}, updated)

	items := listItemPositions(list)
	assert.Equal(t, header, items[0])
	assert.Equal(t, header+2*item, items[2])
	assert.Equal(t, 2*header+3*item, items[3])

	// the header objects are last so that they draw over the items
	objects := list.scroller.Content.(*fyne.Container).Objects
	_, ok := objects[len(objects)-1].(*groupHeader)
	assert.True(t, ok)
	assert.Equal(t, float32(200), objects[len(objects)-1].Size().Width)
	assert.Equal(t, groupTestHeaderHeight, objects[len(objects)-1].Size().Height)
}

func TestList_Group_Sticky(t *testing.T) {
	list, updated, created := createGroupedList(t, 100, []int{0, 3, 50})
	pad := theme.Padding()
	item := groupTestItemHeight + pad
	header := groupTestHeaderHeight + pad
	second := header + 3*item

	// part way through the first group its header stays at the top
	list.ScrollToOffset(20)
	headers := listHeaderPositions(list)
	assert.Equal(t, float32(20), headers[0])
	assert.Equal(t, second, headers[1])

	// when the next header arrives it pushes the stuck one away
	list.ScrollToOffset(second - 10)
	headers = listHeaderPositions(list)
	assert.Equal(t, second-header, headers[0])
	assert.Equal(t, second, headers[1])

	// and then takes over
	list.ScrollToOffset(second + 5)
	assert.Equal(t, map[int]float32{1: second + 5}, listHeaderPositions(list))

	// deep in a long group only the stuck header is needed, however far away it started
	list.ScrollToOffset(second + 30*item)
	assert.Equal(t, map[int]float32{1: second + 30*item}, listHeaderPositions(list))
	items := listItemPositions(list)
	assert.Contains(t, items, 32)
	assert.Equal(t, 2*header+32*item, items[32])
	assert.NotContains(t, items, 3)

	assert.Equal(t, map[int]int{0: 1, 1: 1}, updated, "headers should only update when they appear")
	// one is created to measure, the others are those that have been visible at the same time
	assert.LessOrEqual(t, *created, 3)
}

func TestList_Group_ItemsBeforeFirstGroup(t *testing.T) {
	list, _, _ := createGroupedList(t, 100, []int{2})
	pad := theme.Padding()
	item := groupTestItemHeight + pad

	assert.Equal(t, map[int]float32{0: 2 * item}, listHeaderPositions(list))
	items := listItemPositions(list)
	assert.Equal(t, float32(0), items[0])
	assert.Equal(t, item, items[1])
	assert.Equal(t, 2*item+groupTestHeaderHeight+pad, items[2])
}

func TestList_Group_SingleHeader(t *testing.T) {
	list, _, _ := createGroupedList(t, 100, []int{0})

	list.ScrollToBottom()
	offset := list.GetScrollOffset()
	assert.Positive(t, offset)
	assert.Equal(t, map[int]float32{0: offset}, listHeaderPositions(list), "a single group is a header that stays at the top")
	assert.Contains(t, listItemPositions(list), 99)
}

func TestList_Group_Separators(t *testing.T) {
	list, _, _ := createGroupedList(t, 100, []int{0, 3})
	lo := list.scroller.Content.(*fyne.Container).Layout.(*listLayout)

	for i, vis := range lo.visible {
		if i == 0 {
			continue
		}
		assert.Equal(t, vis.id != 3, lo.separators[i].Visible(), "item %d", vis.id)
	}
}

func TestList_Group_ItemHeights(t *testing.T) {
	list, _, _ := createGroupedList(t, 100, []int{0, 3})
	pad := theme.Padding()
	item := groupTestItemHeight + pad
	header := groupTestHeaderHeight + pad

	list.SetItemHeight(1, 50)
	assert.Equal(t, 100*item+30+2*header-pad, list.contentMinSize().Height)

	second := header + 3*item + 30
	assert.Equal(t, map[int]float32{0: 0, 1: second}, listHeaderPositions(list))
	assert.Equal(t, second+header, listItemPositions(list)[3])

	list.ScrollToOffset(second + header + 10*item)
	assert.Equal(t, map[int]float32{1: second + header + 10*item}, listHeaderPositions(list))
	assert.Equal(t, second+header+10*item, listItemPositions(list)[13])
}

func TestList_Group_ScrollTo(t *testing.T) {
	list, _, _ := createGroupedList(t, 100, []int{0, 3, 50})
	pad := theme.Padding()
	item := groupTestItemHeight + pad
	header := groupTestHeaderHeight + pad

	list.ScrollToGroup(2)
	third := 2*header + 50*item
	assert.Equal(t, third, list.GetScrollOffset())
	assert.Equal(t, map[int]float32{2: third}, listHeaderPositions(list))

	// scrolling up to an item should leave it visible below the stuck header
	list.ScrollTo(20)
	assert.Equal(t, header+20*item, list.GetScrollOffset())
	assert.Equal(t, list.GetScrollOffset()+header, listItemPositions(list)[20])

	// scrolling down should line the item up with the bottom
	list.ScrollTo(80)
	assert.Equal(t, 3*header+81*item-pad-200, list.GetScrollOffset())

	list.ScrollToGroup(0)
	assert.Equal(t, float32(0), list.GetScrollOffset())

	list.ScrollToGroup(7) // does not exist
	assert.Equal(t, float32(0), list.GetScrollOffset())
}

func TestList_Group_Refresh(t *testing.T) {
	starts := []int{0, 3}
	list, updated, _ := createGroupedList(t, 100, starts)
	list.GroupCount = func() int { return len(starts) }
	list.GroupStart = func(g ListGroupID) ListItemID { return starts[g] }

	list.RefreshHeader(1)
	assert.Equal(t, map[int]int{0: 1, 1: 2}, updated)
	list.RefreshHeader(5) // not visible
	assert.Equal(t, map[int]int{0: 1, 1: 2}, updated)

	starts = []int{0, 1, 2}
	list.Refresh()
	assert.Len(t, listHeaderPositions(list), 3)
	assert.Positive(t, updated[2])

	// removing the grouping returns to a plain list
	list.GroupCount = nil
	list.Refresh()
	assert.Empty(t, listHeaderPositions(list))
	assert.Equal(t, float32(0), listItemPositions(list)[0])
	for _, o := range list.scroller.Content.(*fyne.Container).Objects {
		_, isHeader := o.(*groupHeader)
		assert.False(t, isHeader)
	}
}

func TestList_Group_HeaderNotSelectable(t *testing.T) {
	list, _, _ := createGroupedList(t, 100, []int{0})
	selected := -1
	list.OnSelected = func(id ListItemID) { selected = id }
	list.ScrollToOffset(100) // items are now beneath the header

	c := fyne.CurrentApp().Driver().CanvasForObject(list)
	test.TapCanvas(c, fyne.NewPos(10, 10))
	assert.Equal(t, -1, selected)

	test.TapCanvas(c, fyne.NewPos(10, 90))
	assert.Equal(t, 6, selected)
}

func TestList_Group_Empty(t *testing.T) {
	list, _, _ := createGroupedList(t, 0, []int{0, 0})
	pad := theme.Padding()

	assert.Equal(t, 2*groupTestHeaderHeight+pad, list.contentMinSize().Height)
	assert.Equal(t, map[int]float32{0: 0, 1: groupTestHeaderHeight + pad}, listHeaderPositions(list))
}

// createGroupedGridWrap returns a GridWrap with 3 columns in a 150x200 window with groups starting at the items specified.
func createGroupedGridWrap(t *testing.T, length int, starts []int) (grid *GridWrap, updated map[int]int) {
	test.NewTempApp(t)
	updated = make(map[int]int)

	grid = NewGridWrap(func() int { return length }, groupTestObject(groupTestItemHeight),
		func(GridWrapItemID, fyne.CanvasObject) {})
	grid.GroupCount = func() int { return len(starts) }
	grid.GroupStart = func(g GridWrapGroupID) GridWrapItemID { return starts[g] }
	grid.CreateHeader = groupTestObject(groupTestHeaderHeight)
	grid.UpdateHeader = func(g GridWrapGroupID, _ fyne.CanvasObject) { updated[g]++ }

	w := test.NewTempWindow(t, grid)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(150, 200))
	require.Equal(t, 3, grid.ColumnCount())
	return grid, updated
}

func gridHeaderPositions(g *GridWrap) map[int]float32 {
	lo := g.scroller.Content.(*fyne.Container).Layout.(*gridWrapLayout)
	ret := make(map[int]float32)
	for _, h := range lo.headers.visible {
		ret[h.id] = h.header.Position().Y
	}
	return ret
}

func gridItemPositions(g *GridWrap) map[int]fyne.Position {
	lo := g.scroller.Content.(*fyne.Container).Layout.(*gridWrapLayout)
	ret := make(map[int]fyne.Position)
	for _, v := range lo.visible {
		ret[v.id] = v.item.Position()
	}
	return ret
}

func TestGridWrap_Group_Layout(t *testing.T) {
	// rows are: 0 1 | header | 2 3 4, 5 6 | header | 7 8 9, ...
	grid, updated := createGroupedGridWrap(t, 100, []int{2, 7})
	pad := theme.Padding()
	item := groupTestItemHeight + pad
	header := groupTestHeaderHeight + pad
	col := 40 + pad

	assert.Equal(t, []int{1, 3, 34}, grid.groupRowOffsets())
	assert.Equal(t, 34*item+2*header-pad, grid.contentMinSize().Height)

	assert.Equal(t, map[int]float32{0: item, 1: 3*item + header}, gridHeaderPositions(grid))
	assert.Equal(t, map[int]int{0: 1, 1: 1}, updated)

	items := gridItemPositions(grid)
	assert.Equal(t, fyne.NewPos(col, 0), items[1])
	assert.Equal(t, fyne.NewPos(0, item+header), items[2], "a group starts a new row")
	assert.Equal(t, fyne.NewPos(2*col, item+header), items[4])
	assert.Equal(t, fyne.NewPos(col, 2*item+header), items[6])
	assert.Equal(t, fyne.NewPos(0, 3*item+2*header), items[7])

	objects := grid.scroller.Content.(*fyne.Container).Objects
	assert.Equal(t, fyne.NewSize(150, groupTestHeaderHeight), objects[len(objects)-1].Size(), "headers fill the width")
}

func TestGridWrap_Group_Sticky(t *testing.T) {
	grid, updated := createGroupedGridWrap(t, 100, []int{2, 7})
	pad := theme.Padding()
	item := groupTestItemHeight + pad
	header := groupTestHeaderHeight + pad
	second := 3*item + header

	grid.ScrollToOffset(item + 10)
	headers := gridHeaderPositions(grid)
	assert.Equal(t, item+10, headers[0])
	assert.Equal(t, second, headers[1])

	grid.ScrollToOffset(second - 10)
	headers = gridHeaderPositions(grid)
	assert.Equal(t, second-header, headers[0])
	assert.Equal(t, second, headers[1])

	grid.ScrollToOffset(second + 10*item)
	assert.Equal(t, map[int]float32{1: second + 10*item}, gridHeaderPositions(grid))
	items := gridItemPositions(grid)
	assert.Equal(t, fyne.NewPos(0, second+header+10*item), items[37])
	assert.NotContains(t, items, 7)

	assert.Equal(t, map[int]int{0: 1, 1: 1}, updated)
}

func TestGridWrap_Group_ScrollTo(t *testing.T) {
	grid, _ := createGroupedGridWrap(t, 100, []int{2, 7})
	pad := theme.Padding()
	item := groupTestItemHeight + pad
	header := groupTestHeaderHeight + pad

	grid.ScrollToGroup(1)
	assert.Equal(t, 3*item+header, grid.GetScrollOffset())

	grid.ScrollToBottom()
	grid.ScrollTo(37)
	assert.Equal(t, header+13*item, grid.GetScrollOffset())
	assert.Equal(t, grid.GetScrollOffset()+header, gridItemPositions(grid)[37].Y)

	grid.ScrollToGroup(0)
	assert.Equal(t, item, grid.GetScrollOffset())
}

func TestGridWrap_Group_Resize(t *testing.T) {
	grid, _ := createGroupedGridWrap(t, 100, []int{2, 7})
	pad := theme.Padding()

	grid.Resize(fyne.NewSize(170, 200)) // the same number of columns
	objects := grid.scroller.Content.(*fyne.Container).Objects
	assert.Equal(t, float32(170), objects[len(objects)-1].Size().Width)

	grid.Resize(fyne.NewSize(4*40+3*pad, 200))
	assert.Equal(t, 4, grid.ColumnCount())
	assert.Equal(t, []int{1, 3, 27}, grid.groupRowOffsets())
}

func TestGridWrap_Group_TypedKey(t *testing.T) {
	// rows are: 0 1 | header | 2 3 4, 5 6 | header | header | 7 8 9, 10
	grid, _ := createGroupedGridWrap(t, 11, []int{2, 7, 7})
	move := func(from int, key fyne.KeyName) int {
		grid.currentHighlight = from
		grid.TypedKey(&fyne.KeyEvent{Name: key})
		return grid.currentHighlight
	}

	for _, tt := range []struct{ from, down, up int }{
		{from: 0, down: 2, up: 0},
		{from: 1, down: 3, up: 1},
		{from: 2, down: 5, up: 0},
		{from: 4, down: 6, up: 1}, // no item directly above or below, so the end of that row
		{from: 5, down: 7, up: 2},
		{from: 6, down: 8, up: 3},
		{from: 7, down: 10, up: 5},
		{from: 9, down: 10, up: 6},
		{from: 10, down: 10, up: 7},
	} {
		t.Run(fmt.Sprintf("from %d", tt.from), func(t *testing.T) {
			assert.Equal(t, tt.down, move(tt.from, fyne.KeyDown), "down")
			assert.Equal(t, tt.up, move(tt.from, fyne.KeyUp), "up")
		})
	}

	assert.Equal(t, 7, move(6, fyne.KeyRight))
	assert.Equal(t, 6, move(7, fyne.KeyLeft))
}
