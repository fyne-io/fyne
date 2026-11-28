package glfw

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/internal/build"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Decoration metrics for the vanilla client-side decorations.
const (
	decorationButtonSize = 30
	// decorationTitleMinWidth keeps a narrow window from squeezing the title
	// down to nothing; past that width the text is truncated with an ellipsis.
	decorationTitleMinWidth = 140
)

// decoratedWindow wraps the application content with the vanilla client-side
// decorations: a header bar with the window title and the window buttons.
type decoratedWindow struct {
	widget.BaseWidget

	content fyne.CanvasObject
	body    fyne.CanvasObject
	overlay fyne.CanvasObject

	size fyne.Size
}

// windowContent returns the object to put on the canvas. On Wayland, when the
// window has no system decorations, the application content is wrapped with the
// vanilla header bar.
func (w *window) windowContent() fyne.CanvasObject {
	if !w.needsDecorations() {
		w.decorations = nil
		return w.appContent
	}

	w.decorations = newDecoratedWindow(w, w.appContent)
	return w.decorations
}

// needsDecorations reports whether this window draws its own decorations.
func (w *window) needsDecorations() bool {
	return !w.decorate && build.IsWayland && w.appContent != nil
}

func newDecoratedWindow(w *window, content fyne.CanvasObject) *decoratedWindow {
	d := &decoratedWindow{content: content}
	d.body = container.NewBorder(w.decoratedTitleBar(), nil, nil, nil, content)
	d.overlay = decoratedResizeOverlay(w)
	d.ExtendBaseWidget(d)
	return d
}

func (d *decoratedWindow) CreateRenderer() fyne.WidgetRenderer {
	return &decoratedWindowRenderer{d: d}
}

// MinSize implements [fyne.Widget].
func (d *decoratedWindow) MinSize() fyne.Size {
	return d.body.MinSize()
}

type decoratedWindowRenderer struct {
	d *decoratedWindow
}

func (r *decoratedWindowRenderer) Layout(size fyne.Size) {
	d := r.d
	d.size = size

	d.body.Move(fyne.NewPos(0, 0))
	d.body.Resize(size)

	d.overlay.Move(fyne.NewPos(0, 0))
	d.overlay.Resize(size)
}

func (r *decoratedWindowRenderer) MinSize() fyne.Size {
	return r.d.MinSize()
}

func (r *decoratedWindowRenderer) Refresh() {
	if r.d.size.Width <= 0 || r.d.size.Height <= 0 {
		return
	}
	r.Layout(r.d.size)
}

func (r *decoratedWindowRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.d.body, r.d.overlay}
}

func (r *decoratedWindowRenderer) Destroy() {}

// decoratedTitleBar builds the vanilla header bar: title on the left, window
// buttons on the right, and a drag area behind them.
func (w *window) decoratedTitleBar() fyne.CanvasObject {
	title := widget.NewLabel(w.title)
	title.TextStyle = fyne.TextStyle{Bold: true}
	title.Truncation = fyne.TextTruncateEllipsis
	w.titleLabel = title

	closeButton := decoratedButton(theme.WindowCloseIcon(), true, w.Close)
	minimizeButton := decoratedButton(theme.WindowMinimizeIcon(), false, w.RequestWindowMinimize)
	maximizeButton := decoratedButton(theme.WindowMaximizeIcon(), false, w.RequestWindowMaximize)

	buttons := container.NewHBox(minimizeButton, maximizeButton, closeButton)
	drag := decoratedDragArea(w.RequestWindowMove, w.RequestWindowMaximize)
	// Centred vertically inside the bar, whatever the label height.
	titleBox := container.NewVBox(layout.NewSpacer(), title, layout.NewSpacer())

	return container.NewPadded(container.New(decoratedTitleBarLayout{}, drag, titleBox, buttons))
}

// decoratedTitleBarLayout lays the drag area over the whole bar, the title on
// the left and the window buttons on the right. A plain border would give the
// title only its MinSize, which for an ellipsis-truncated label is the width of
// the ellipsis itself, so the bar would show a lone "…".
type decoratedTitleBarLayout struct{}

func (decoratedTitleBarLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	buttons := objects[2].MinSize()
	height := fyne.Max(buttons.Height, theme.TextSize()+theme.Padding())
	return fyne.NewSize(buttons.Width+decorationTitleMinWidth, height)
}

func (decoratedTitleBarLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	drag, title, buttons := objects[0], objects[1], objects[2]

	buttonsSize := buttons.MinSize()
	buttons.Resize(fyne.NewSize(buttonsSize.Width, size.Height))
	buttons.Move(fyne.NewPos(size.Width-buttonsSize.Width, 0))

	dragWidth := fyne.Max(size.Width-buttonsSize.Width, 0)
	drag.Resize(fyne.NewSize(dragWidth, size.Height))
	drag.Move(fyne.NewPos(0, 0))

	padding := theme.Padding()
	title.Resize(fyne.NewSize(fyne.Max(dragWidth-2*padding, 0), size.Height))
	title.Move(fyne.NewPos(padding, 0))
}

// --- window buttons ---------------------------------------------------------

type decoratedButtonWidget struct {
	widget.BaseWidget

	icon   fyne.Resource
	action func()
	close  bool
	hover  bool

	background *canvas.Rectangle
}

func decoratedButton(icon fyne.Resource, close bool, action func()) *decoratedButtonWidget {
	b := &decoratedButtonWidget{icon: icon, close: close, action: action}
	b.ExtendBaseWidget(b)
	return b
}

func (b *decoratedButtonWidget) CreateRenderer() fyne.WidgetRenderer {
	b.background = canvas.NewRectangle(color.Transparent)
	b.background.CornerRadius = decorationButtonSize / 2
	return &decoratedButtonRenderer{button: b, background: b.background, icon: widget.NewIcon(b.icon)}
}

func (b *decoratedButtonWidget) Tapped(*fyne.PointEvent) {
	if b.action != nil {
		b.action()
	}
}

func (b *decoratedButtonWidget) MouseIn(*desktop.MouseEvent) {
	b.hover = true
	b.Refresh()
}

func (b *decoratedButtonWidget) MouseMoved(*desktop.MouseEvent) {}

func (b *decoratedButtonWidget) MouseOut() {
	b.hover = false
	b.Refresh()
}

type decoratedButtonRenderer struct {
	button     *decoratedButtonWidget
	background *canvas.Rectangle
	icon       *widget.Icon
}

func (r *decoratedButtonRenderer) Layout(size fyne.Size) {
	side := size.Width
	if size.Height < side {
		side = size.Height
	}
	r.background.Resize(fyne.NewSize(side, side))
	r.background.Move(fyne.NewPos((size.Width-side)/2, (size.Height-side)/2))
	r.background.CornerRadius = side / 2

	iconSize := fyne.NewSize(16, 16)
	r.icon.Resize(iconSize)
	r.icon.Move(fyne.NewPos((size.Width-iconSize.Width)/2, (size.Height-iconSize.Height)/2))
}

func (r *decoratedButtonRenderer) MinSize() fyne.Size {
	return fyne.NewSize(decorationButtonSize, decorationButtonSize)
}

func (r *decoratedButtonRenderer) Refresh() {
	switch {
	case !r.button.hover:
		r.background.FillColor = color.Transparent
	case r.button.close:
		r.background.FillColor = theme.Color(theme.ColorNameError)
	default:
		r.background.FillColor = theme.Color(theme.ColorNameHover)
	}
	r.background.Refresh()
	r.icon.Refresh()
}

func (r *decoratedButtonRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.background, r.icon}
}

func (r *decoratedButtonRenderer) Destroy() {}

// --- drag and resize areas ---------------------------------------------------

type decoratedDragWidget struct {
	widget.BaseWidget

	move     func()
	maximize func()
}

func decoratedDragArea(move, maximize func()) *decoratedDragWidget {
	d := &decoratedDragWidget{move: move, maximize: maximize}
	d.ExtendBaseWidget(d)
	return d
}

func (d *decoratedDragWidget) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

func (d *decoratedDragWidget) MouseDown(*desktop.MouseEvent) {
	if d.move != nil {
		d.move()
	}
}

func (d *decoratedDragWidget) MouseUp(*desktop.MouseEvent) {}

func (d *decoratedDragWidget) DoubleTapped(*fyne.PointEvent) {
	if d.maximize != nil {
		d.maximize()
	}
}

func (d *decoratedDragWidget) Cursor() desktop.Cursor {
	return desktop.DefaultCursor
}

type decoratedEdgeWidget struct {
	widget.BaseWidget

	window *window
	edge   int
}

func (e *decoratedEdgeWidget) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

func (e *decoratedEdgeWidget) MouseDown(*desktop.MouseEvent) {
	e.window.RequestWindowResize(e.edge)
}

func (e *decoratedEdgeWidget) MouseUp(*desktop.MouseEvent) {}

func (e *decoratedEdgeWidget) Cursor() desktop.Cursor {
	switch e.edge {
	case desktop.ResizeEdgeTop, desktop.ResizeEdgeBottom:
		return desktop.VResizeCursor
	case desktop.ResizeEdgeLeft, desktop.ResizeEdgeRight:
		return desktop.HResizeCursor
	case desktop.ResizeEdgeTopLeft, desktop.ResizeEdgeBottomRight:
		return desktop.NWSEResizeCursor
	default:
		return desktop.NESWResizeCursor
	}
}

type decoratedEdgeLayout struct{}

func (decoratedEdgeLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(0, 0)
}

func (decoratedEdgeLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	const thickness float32 = 6
	const corner float32 = 12

	w, h := size.Width, size.Height
	objects[0].Move(fyne.NewPos(corner, 0))
	objects[0].Resize(fyne.NewSize(w-2*corner, thickness))
	objects[1].Move(fyne.NewPos(corner, h-thickness))
	objects[1].Resize(fyne.NewSize(w-2*corner, thickness))
	objects[2].Move(fyne.NewPos(0, corner))
	objects[2].Resize(fyne.NewSize(thickness, h-2*corner))
	objects[3].Move(fyne.NewPos(w-thickness, corner))
	objects[3].Resize(fyne.NewSize(thickness, h-2*corner))
	objects[4].Move(fyne.NewPos(0, 0))
	objects[4].Resize(fyne.NewSize(corner, corner))
	objects[5].Move(fyne.NewPos(w-corner, 0))
	objects[5].Resize(fyne.NewSize(corner, corner))
	objects[6].Move(fyne.NewPos(0, h-corner))
	objects[6].Resize(fyne.NewSize(corner, corner))
	objects[7].Move(fyne.NewPos(w-corner, h-corner))
	objects[7].Resize(fyne.NewSize(corner, corner))
}

func decoratedResizeOverlay(w *window) fyne.CanvasObject {
	zone := func(edge int) fyne.CanvasObject {
		return &decoratedEdgeWidget{window: w, edge: edge}
	}
	return container.New(decoratedEdgeLayout{},
		zone(desktop.ResizeEdgeTop),
		zone(desktop.ResizeEdgeBottom),
		zone(desktop.ResizeEdgeLeft),
		zone(desktop.ResizeEdgeRight),
		zone(desktop.ResizeEdgeTopLeft),
		zone(desktop.ResizeEdgeTopRight),
		zone(desktop.ResizeEdgeBottomLeft),
		zone(desktop.ResizeEdgeBottomRight),
	)
}
