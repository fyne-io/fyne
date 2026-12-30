package container

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/stretchr/testify/assert"
)

func TestNavigation_RootWithTitle(t *testing.T) {
	l := widget.NewLabel("something")
	nav := NewNavigationWithTitle(l, "Title")
	tr := test.TempWidgetRenderer(t, nav)
	r := tr.(*navigatorRenderer)

	assert.Equal(t, true, r.back.Hidden)
	assert.Equal(t, 1, len(nav.stack.Objects))
	assert.Equal(t, 1, len(nav.titles))

	assert.Nil(t, nav.Back())
	assert.Nil(t, nav.Forward())

	assert.Equal(t, "Title", r.title.Text)

	nav.SetCurrentTitle("Testing")
	assert.Equal(t, "Title", r.title.Text)
	assert.Len(t, nav.titles, 1)

	a := widget.NewLabel("a")
	nav.PushWithTitle(a, "A")
	assert.Equal(t, "A", r.title.Text)
	assert.Len(t, nav.titles, 2)

	nav.SetCurrentTitle("Testing")
	assert.Equal(t, "Testing", r.title.Text)

	nav.SetTitle("Meep")
	assert.Equal(t, "Meep", nav.Title)
	b := widget.NewLabel("b")
	nav.Push(b)
	assert.Equal(t, "Meep", r.title.Text)
	assert.Len(t, nav.titles, 3)
}

func TestNavigation_EmptyPushWithTitle(t *testing.T) {
	a := widget.NewLabel("a")
	b := widget.NewLabel("b")
	c := widget.NewLabel("c")
	nav := NewNavigationWithTitle(nil, "Title")
	tr := test.TempWidgetRenderer(t, nav)
	r := tr.(*navigatorRenderer)

	assert.Equal(t, true, r.back.Hidden)
	assert.Equal(t, 0, len(nav.stack.Objects))
	assert.Equal(t, 0, len(nav.titles))
	assert.Equal(t, 0, nav.level)

	nav.PushWithTitle(a, "A")
	assert.Equal(t, 1, len(nav.stack.Objects))
	assert.Equal(t, 1, nav.level)
	assert.Equal(t, "A", r.title.Text)
	assert.Equal(t, false, r.back.Hidden)

	nav.PushWithTitle(b, "B")
	assert.Equal(t, 2, len(nav.stack.Objects))
	assert.Equal(t, 2, nav.level)
	assert.Equal(t, "B", r.title.Text)
	assert.Equal(t, false, r.back.Hidden)

	assert.Equal(t, b, nav.Back())
	assert.Equal(t, 1, nav.level)
	assert.Equal(t, b, nav.Forward())
	assert.Equal(t, 2, nav.level)

	nav.PushWithTitle(c, "C")
	assert.Equal(t, 3, len(nav.stack.Objects))
	assert.Equal(t, 3, nav.level)
	assert.Equal(t, "C", r.title.Text)
	assert.Equal(t, false, r.back.Hidden)

	assert.Equal(t, 3, len(nav.titles))

	assert.Equal(t, c, nav.Back())
	assert.Equal(t, 3, len(nav.stack.Objects))
	assert.Equal(t, 2, nav.level)
	assert.Equal(t, "B", r.title.Text)
	assert.Equal(t, false, r.back.Hidden)

	assert.Equal(t, b, nav.Back())
	assert.Equal(t, "A", r.title.Text)
	assert.Equal(t, 3, len(nav.stack.Objects))
	assert.Equal(t, 3, len(nav.titles))
	assert.Equal(t, 1, nav.level)
	assert.Equal(t, false, r.back.Hidden)

	assert.Equal(t, a, nav.Back())
	assert.Equal(t, "Title", r.title.Text)
	assert.Equal(t, 3, len(nav.stack.Objects))
	assert.Equal(t, 3, len(nav.titles))
	assert.Equal(t, 0, nav.level)
	assert.Equal(t, true, r.back.Hidden)

	assert.Nil(t, nav.Back())
	assert.Equal(t, "Title", r.title.Text)
	assert.Equal(t, 3, len(nav.stack.Objects))
	assert.Equal(t, 3, len(nav.titles))
	assert.Equal(t, 0, nav.level)
	assert.Equal(t, true, r.back.Hidden)
}

func TestNavigation_Empty(t *testing.T) {
	nav := NewNavigationWithTitle(nil, "Title")
	tr := test.TempWidgetRenderer(t, nav)
	r := tr.(*navigatorRenderer)

	assert.Equal(t, true, r.back.Hidden)
	assert.Equal(t, 0, len(nav.stack.Objects))
	assert.Equal(t, 0, len(nav.titles))

	assert.Nil(t, nav.Back())

	assert.Equal(t, "Title", r.title.Text)
}

func TestNavigation_WithoutConstructor(t *testing.T) {
	nav := &Navigation{Title: "Nav Test"}
	_ = test.TempWidgetRenderer(t, nav)

	assert.Equal(t, 0, len(nav.stack.Objects))
	assert.Equal(t, 0, len(nav.titles))

	assert.Nil(t, nav.Back())

	assert.Equal(t, "Nav Test", nav.Title)
}

func TestNavigation_StructWithRootAndTitle(t *testing.T) {
	nav := &Navigation{
		Title: "Nav Test",
		Root:  widget.NewLabel("Something"),
	}

	assert.Equal(t, 0, len(nav.stack.Objects))
	assert.Equal(t, 0, len(nav.titles))

	tr := test.TempWidgetRenderer(t, nav)
	r := tr.(*navigatorRenderer)

	assert.Equal(t, 1, len(nav.stack.Objects))
	assert.Equal(t, 1, len(nav.titles))

	assert.Nil(t, nav.Back())

	assert.Equal(t, "Nav Test", nav.Title)
	assert.Equal(t, "Nav Test", r.title.Text)
}

func TestNavigation_ForwardRefresh(t *testing.T) {
	vbox := NewVBox()
	nav := NewNavigationWithTitle(vbox, "Root")

	secVb := NewVBox()
	secVb.Add(widget.NewLabel("Second"))
	secVb.Add(widget.NewProgressBarInfinite())

	secTit := "Progressbar"
	secBtn := widget.NewButton("NextPage", func() {
		nav.PushWithTitle(secVb, secTit)
	})

	vbox.Add(secBtn)

	thrVb := NewVBox()
	thrVb.Add(widget.NewLabel("Third"))
	thrVb.Add(widget.NewSlider(1, 100))

	thrTit := "Third layout"
	thrBtn := widget.NewButton("toThird", func() {
		nav.PushWithTitle(thrVb, thrTit)
	})

	secVb.Add(thrBtn)

	tr := test.TempWidgetRenderer(t, nav)
	r := tr.(*navigatorRenderer)

	secBtn.Tapped(&fyne.PointEvent{})
	thrBtn.Tapped(&fyne.PointEvent{})

	nav.Back()
	nav.Back()

	nav.Forward()
	assert.Equal(t, secTit, r.title.Text)
	nav.Forward()
	assert.Equal(t, thrTit, r.title.Text)
}

func TestNavigation_RendererRecreated(t *testing.T) {
	root := widget.NewLabel("root")
	nav := NewNavigationWithTitle(root, "Title")
	_ = test.TempWidgetRenderer(t, nav)

	a := widget.NewLabel("a")
	nav.PushWithTitle(a, "A")

	// A renderer is made again when the last was destroyed, as happens once a
	// widget has been off screen for a while. The stack must be as it was.
	r := nav.CreateRenderer().(*navigatorRenderer)
	r.Refresh()

	assert.Equal(t, 2, len(nav.stack.Objects))
	assert.Equal(t, 2, nav.level)
	assert.Equal(t, "A", r.title.Text)
	assert.False(t, r.back.Hidden)
	assert.True(t, a.Visible())
	assert.False(t, root.Visible())

	assert.Equal(t, a, nav.Back())
	assert.True(t, root.Visible())
}

func TestNavigation_PushBeforeRenderer(t *testing.T) {
	root := widget.NewLabel("root")
	nav := NewNavigationWithTitle(root, "Title")

	a := widget.NewLabel("a")
	nav.PushWithTitle(a, "A")

	tr := test.TempWidgetRenderer(t, nav)
	r := tr.(*navigatorRenderer)
	r.Refresh()

	assert.Equal(t, 2, len(nav.stack.Objects))
	assert.Equal(t, 2, nav.level)
	assert.Equal(t, "A", r.title.Text)
	assert.False(t, r.back.Hidden)
	assert.False(t, root.Visible())
}

func TestNavigation_DisableForward(t *testing.T) {
	root := widget.NewLabel("root")
	nav := NewNavigationWithTitle(root, "Title")
	nav.DisableForward = true

	tr := test.TempWidgetRenderer(t, nav)
	r := tr.(*navigatorRenderer)

	a := widget.NewLabel("a")
	nav.PushWithTitle(a, "A")
	assert.True(t, r.forward.Hidden)
	assert.False(t, r.back.Hidden)

	// going back would normally reveal the forward button
	assert.Equal(t, a, nav.Back())
	assert.True(t, r.forward.Hidden)
	assert.True(t, r.back.Hidden)

	// only the button is removed, the stack can still be moved forward in code
	assert.Equal(t, a, nav.Forward())
	assert.Equal(t, "A", r.title.Text)
	assert.True(t, a.Visible())
	assert.True(t, r.forward.Hidden)

	// turning it off again shows the button when there is somewhere to go
	nav.Back()
	nav.DisableForward = false
	nav.Refresh()
	assert.False(t, r.forward.Hidden)

	// and turning it on hides a button that was already showing
	nav.DisableForward = true
	nav.Refresh()
	assert.True(t, r.forward.Hidden)
}
