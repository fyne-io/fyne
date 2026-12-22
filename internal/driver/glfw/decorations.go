//go:build !wasm && !test_web_driver

package glfw

import (
	"image/color"
	"math"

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
	decorationMargin         = 14
	decorationRadius         = 12
	decorationButtonSize     = 30
	decorationButtonIconSize = 16
	// decorationTitleMinWidth keeps a narrow window from squeezing the title
	// down to nothing; past that width the text is truncated with an ellipsis.
	decorationTitleMinWidth = 140
)

// decoratedWindow wraps the application content with the vanilla client-side
// decorations. It is a single widget whose layout reads the current window
// state, so maximizing, restoring and tiling never rebuild the content tree:
// they only lay the same objects out again.
type decoratedWindow struct {
	widget.BaseWidget

	win                *window
	content            fyne.CanvasObject
	body               fyne.CanvasObject
	titleBar           fyne.CanvasObject
	titleBarBackground *canvas.Rectangle
	buttons            []*decoratedButtonWidget
	background         *decoratedBackgroundWidget
	shadow             *decoratedShadowWidget
	overlay            fyne.CanvasObject

	// menuHeight is the space reserved under the title bar for the main menu.
	// The menu itself is still rendered by the canvas menu tree; the spacer
	// keeps the application content below it and inside the decorated frame.
	menuHeight float32
	menuSpacer *canvas.Rectangle

	size fyne.Size
}

// windowContent returns the object to put on the canvas. On Wayland, when the
// window has no system decorations, the application content is wrapped with the
// vanilla title bar, shadow and rounded corners.
func (w *window) windowContent() fyne.CanvasObject {
	if w.decorate || !build.IsWayland || w.appContent == nil {
		w.decorations = nil
		return w.appContent
	}

	w.decorations = newDecoratedWindow(w, w.appContent)
	return w.decorations
}

// decoratedWindow reports whether this window draws its own decorations.
func (w *window) needsDecorations() bool {
	return !w.decorate && build.IsWayland && w.appContent != nil
}

// refreshDecorations re-applies the decoration geometry after the window was
// maximized, restored or tiled. The content tree is left untouched.
func (w *window) refreshDecorations() {
	if w.decorations != nil {
		w.decorations.Refresh()
	}
}

// decoratedBody returns the visible part of the window, in canvas coordinates,
// and the radius of its corners. The canvas uses it to keep the overlays out of
// the transparent shadow margin.
func (w *window) decoratedBody() (fyne.Position, fyne.Size, float32, bool) {
	if w.decorations == nil {
		return fyne.Position{}, fyne.Size{}, 0, false
	}
	pos, area, radius := w.decorations.opaqueArea()
	return pos, area, radius, true
}

func newDecoratedWindow(w *window, content fyne.CanvasObject) *decoratedWindow {
	d := &decoratedWindow{win: w, content: content}
	// No separator under the title bar: the application usually puts its own
	// toolbar there, and two stacked lines read as a gap between the bars.
	titleBar, titleBackground, buttons := w.decoratedTitleBar()
	d.titleBar = titleBar
	d.titleBarBackground = titleBackground
	d.buttons = buttons

	body := content
	if w.canvas != nil {
		d.menuHeight = w.canvas.menuBarHeight()
	}
	if d.menuHeight > 0 {
		// The menu bar is rendered as a separate canvas tree, so it cannot be
		// a child of the decorated body. Reserve its exact height here and let
		// the canvas draw the menu over this spacer: the content then starts
		// below the menu, inside the opaque body and its rounded corners.
		spacer := canvas.NewRectangle(color.Transparent)
		spacer.SetMinSize(fyne.NewSize(1, d.menuHeight))
		d.menuSpacer = spacer
		// A Border, unlike a VBox, gives the middle object all the remaining
		// height: the application content must reach the bottom of the window.
		body = container.NewBorder(spacer, nil, nil, nil, content)
	}
	d.body = container.NewBorder(titleBar, nil, nil, nil, body)
	d.background = decoratedBackground(theme.ColorNameBackground,
		decorationRadius, decorationRadius, decorationRadius, decorationRadius)
	d.shadow = decoratedShadow(decorationMargin, decorationRadius)
	d.shadow.setFocused(w.hasFocus)
	d.overlay = decoratedResizeOverlay(w)
	d.ExtendBaseWidget(d)
	return d
}

func (d *decoratedWindow) CreateRenderer() fyne.WidgetRenderer {
	return &decoratedWindowRenderer{d: d}
}

// flat reports whether the window fills its area and must therefore drop the
// shadow margin and the rounded corners: maximized, docked against an edge, or
// full screen.
func (d *decoratedWindow) flat() bool {
	return d.win.maximized || d.win.tiledEdges != 0 || d.win.fullScreen
}

// fullscreen reports whether the window covers a whole monitor: it then shows
// no title bar at all, the content takes the entire surface.
func (d *decoratedWindow) fullscreen() bool {
	return d.win.fullScreen
}

func (d *decoratedWindow) margin() float32 {
	if d.flat() {
		return 0
	}
	return decorationMargin
}

// opaqueArea returns the part of the window that must stay opaque, in canvas
// coordinates, and the radius of its corners. It matches the background drawn
// behind the content: the transparent margin only holds the shadow.
func (d *decoratedWindow) opaqueArea() (fyne.Position, fyne.Size, float32) {
	margin := d.margin()
	radius := float32(0)
	if margin > 0 {
		radius = decorationRadius
	}
	return fyne.NewPos(margin, margin),
		fyne.NewSize(max(d.size.Width-2*margin, 0), max(d.size.Height-2*margin, 0)),
		radius
}

// decorationChrome is the space the client-side decorations add around the
// application content: title bar, menu and shadow margins.
func (w *window) decorationChrome() fyne.Size {
	d := w.decorations
	if d == nil || d.content == nil {
		return fyne.Size{}
	}
	// Width only adds the shadow margins: the title bar stretches to the window
	// width, its minimum width is handled by the normal MinSize clamping. Height
	// stacks the title bar, the menu and their border padding.
	height := d.MinSize().Height - d.content.MinSize().Height
	return fyne.NewSize(2*d.margin(), height)
}

// decoratedBodyParts returns the body and the resize overlay of the decorated
// window. The canvas clips their whole subtrees to the rounded body.
func (w *window) decoratedBodyParts() (body, overlay fyne.CanvasObject) {
	if w.decorations == nil {
		return nil, nil
	}
	return w.decorations.body, w.decorations.overlay
}

// canvasMenuArea reports where the canvas main menu overlay must be drawn when
// the window has client-side decorations, and false otherwise.
func (w *window) canvasMenuArea() (fyne.Position, fyne.Size, bool) {
	if w.decorations == nil {
		return fyne.Position{}, fyne.Size{}, false
	}
	pos, area := w.decorations.menuArea()
	if area.Height <= 0 {
		return fyne.Position{}, fyne.Size{}, false
	}
	return pos, area, true
}

// menuArea returns where the canvas menu bar must be drawn: inside the opaque
// body, directly under the title bar, and only as wide as the body so it does
// not cover the rounded corners or the shadow margin.
func (d *decoratedWindow) menuArea() (fyne.Position, fyne.Size) {
	if d.menuHeight <= 0 {
		return fyne.Position{}, fyne.Size{}
	}
	origin, visible, _ := d.opaqueArea()
	top := float32(0)
	if !d.fullscreen() {
		// BorderLayout inserts theme.Padding() between the title bar and the
		// body, so the menu starts after both.
		top = d.titleBar.MinSize().Height + theme.Padding()
	}
	return origin.Add(fyne.NewPos(0, top)), fyne.NewSize(visible.Width, d.menuHeight)
}

// MinSize implements [fyne.Widget]. The transparent margin is only part of the
// window when the shadow is shown.
func (d *decoratedWindow) MinSize() fyne.Size {
	size := d.body.MinSize()
	if !d.flat() {
		size = size.Add(fyne.NewSquareSize(2 * decorationMargin))
	}
	return size
}

type decoratedWindowRenderer struct {
	d *decoratedWindow
}

func (r *decoratedWindowRenderer) Layout(size fyne.Size) {
	d := r.d
	d.size = size

	// The menu bar height follows the theme. Keep the reserved space in sync
	// without rebuilding the tree: adding or removing the menu itself already
	// goes through window.SetContent.
	if d.menuSpacer != nil && d.win.canvas != nil {
		if h := d.win.canvas.menuBarHeight(); h > 0 && h != d.menuHeight {
			d.menuHeight = h
			d.menuSpacer.SetMinSize(fyne.NewSize(1, h))
		}
	}

	// The background covers exactly the area kept opaque, so both are laid out
	// from the same geometry.
	origin, visible, radius := d.opaqueArea()
	margin := d.margin()

	// The title bar sits at the top of the body: it takes the same rounding or
	// it would cover the corners of the window.
	d.titleBarBackground.TopLeftCornerRadius = radius
	d.titleBarBackground.TopRightCornerRadius = radius
	d.setTitleBarVisible(!d.fullscreen())

	d.shadow.Move(fyne.NewPos(0, 0))
	d.shadow.Resize(size)

	d.background.setRadius(radius)
	d.background.Move(origin)
	d.background.Resize(visible)

	d.body.Move(origin)
	d.body.Resize(visible)

	d.overlay.Move(origin)
	d.overlay.Resize(visible)

	d.win.SetWindowMargin(int(margin))
}

func (r *decoratedWindowRenderer) MinSize() fyne.Size {
	return r.d.MinSize()
}

// setTitleBarVisible shows or hides the title bar. A full screen window shows
// none: the content takes the whole surface.
func (d *decoratedWindow) setTitleBarVisible(visible bool) {
	if d.titleBar.Visible() == visible {
		return
	}
	if visible {
		d.titleBar.Show()
	} else {
		d.titleBar.Hide()
	}

	// A container only lays its children out when its size changes, and going
	// full screen from a maximized window does not change the size.
	if body, ok := d.body.(*fyne.Container); ok {
		body.Layout.Layout(body.Objects, body.Size())
	}
}

func (r *decoratedWindowRenderer) Refresh() {
	if r.d.size.Width <= 0 || r.d.size.Height <= 0 {
		return
	}
	r.Layout(r.d.size)

	focused := r.d.win.hasFocus
	r.d.titleBarBackground.FillColor = theme.Color(theme.ColorNameBackground)
	r.d.shadow.setFocused(focused)

	importance := titleBarTextColor(focused)
	if r.d.win.titleLabel != nil {
		if segment, ok := r.d.win.titleLabel.Segments[0].(*widget.TextSegment); ok && segment.Style.ColorName != importance {
			segment.Style.ColorName = importance
			r.d.win.titleLabel.Refresh()
		}
	}
	for _, button := range r.d.buttons {
		button.setFocused(focused)
	}

	canvas.Refresh(r.d.background)
	canvas.Refresh(r.d.titleBarBackground)
}

func (r *decoratedWindowRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.d.shadow, r.d.background, r.d.body, r.d.overlay}
}

func (*decoratedWindowRenderer) Destroy() {}

// decoratedTitleBar builds the vanilla header bar: title centred in the bar,
// window buttons on the right, and a drag area behind them. It also returns the
// background of the bar and the buttons, so their focus state can be updated.
func (w *window) decoratedTitleBar() (fyne.CanvasObject, *canvas.Rectangle, []*decoratedButtonWidget) {
	title := widget.NewRichText(&widget.TextSegment{
		Style: widget.RichTextStyle{
			Alignment: fyne.TextAlignCenter,
			ColorName: titleBarTextColor(w.hasFocus),
			Inline:    true,
			SizeName:  theme.SizeNameText,
			TextStyle: fyne.TextStyle{Bold: true},
		},
		Text: w.title,
	})
	title.Wrapping = fyne.TextWrapOff
	title.Truncation = fyne.TextTruncateEllipsis
	w.titleLabel = title

	closeButton := decoratedButton(theme.WindowCloseIcon(), true, w.processClosed)
	minimizeButton := decoratedButton(theme.WindowMinimizeIcon(), false, w.RequestWindowMinimize)
	maximizeButton := decoratedButton(theme.WindowMaximizeIcon(), false, w.RequestWindowMaximize)
	buttons := []*decoratedButtonWidget{minimizeButton, maximizeButton, closeButton}
	for _, button := range buttons {
		button.setFocused(w.hasFocus)
	}

	buttonsBox := container.NewHBox(minimizeButton, maximizeButton, closeButton)
	drag := decoratedDragArea(w.RequestWindowMove, w.RequestWindowMaximize)
	// Centred vertically inside the bar, whatever the label height.
	titleBox := container.NewVBox(layout.NewSpacer(), title, layout.NewSpacer())

	background := canvas.NewRectangle(theme.Color(theme.ColorNameBackground))
	bar := container.NewPadded(container.New(decoratedTitleBarLayout{title: title}, drag, titleBox, buttonsBox))
	return container.NewStack(background, bar), background, buttons
}

// titleBarTextColor returns the colour of the title text and window buttons.
// The active window uses the standard foreground; an inactive one dims them
// like the desktop decorations do, while the title bar background stays put.
func titleBarTextColor(focused bool) fyne.ThemeColorName {
	if focused {
		return theme.ColorNameForeground
	}
	return theme.ColorNamePlaceHolder
}

// setDecoratedTitle updates the title text shown in the client-side title bar.
func (w *window) setDecoratedTitle(title string) {
	if w.titleLabel == nil || len(w.titleLabel.Segments) == 0 {
		return
	}
	if segment, ok := w.titleLabel.Segments[0].(*widget.TextSegment); ok {
		segment.Text = title
	}
	w.titleLabel.Refresh()
}

// decoratedTitleBarLayout lays the drag area over the whole bar, the title
// centred in the bar and the window buttons on the right. The title is
// centred relative to the whole bar as freedesktop decorations do, and only
// shifts left when it would otherwise overlap the buttons. A plain border
// would give the title only its MinSize, which for an ellipsis-truncated label
// is the width of the ellipsis itself, so the bar used to show a lone "…".
type decoratedTitleBarLayout struct {
	title *widget.RichText
}

func (decoratedTitleBarLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	buttons := objects[2].MinSize()
	height := max(buttons.Height, theme.TextSize()+theme.Padding())
	return fyne.NewSize(buttons.Width+decorationTitleMinWidth, height)
}

func (l decoratedTitleBarLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	drag, title, buttons := objects[0], objects[1], objects[2]

	buttonsSize := buttons.MinSize()
	buttons.Resize(fyne.NewSize(buttonsSize.Width, size.Height))
	buttons.Move(fyne.NewPos(size.Width-buttonsSize.Width, 0))

	dragWidth := max(size.Width-buttonsSize.Width, 0)
	drag.Resize(fyne.NewSize(dragWidth, size.Height))
	drag.Move(fyne.NewPos(0, 0))

	padding := theme.Padding()
	maxTitleWidth := max(dragWidth-2*padding, 0)
	titleWidth := maxTitleWidth
	if l.title != nil && len(l.title.Segments) > 0 {
		if segment, ok := l.title.Segments[0].(*widget.TextSegment); ok {
			// Give the label just the room its text needs so the alignment can
			// centre it on the bar rather than on the space left of the buttons.
			// A rich text reserves the theme inner padding on both sides of its
			// text, and ellipsis truncation compares against an integer width,
			// so add that padding and keep a pixel of slack for rounding.
			textWidth := fyne.MeasureText(segment.Text, theme.TextSize(), segment.Style.TextStyle).Width
			textWidth = float32(math.Ceil(float64(textWidth))) + 1 + 2*theme.Size(theme.SizeNameInnerPadding)
			if textWidth < titleWidth {
				titleWidth = textWidth
			}
		}
	}
	// Keep the title clear of the buttons, but only move it off-centre as
	// much as needed.
	x := (size.Width - titleWidth) / 2
	maxX := max(dragWidth-padding-titleWidth, padding)
	x = min(max(x, padding), maxX)
	title.Resize(fyne.NewSize(titleWidth, size.Height))
	title.Move(fyne.NewPos(x, 0))
}

// --- window buttons ---------------------------------------------------------

type decoratedButtonWidget struct {
	widget.BaseWidget

	icon    fyne.Resource
	action  func()
	close   bool
	hover   bool
	focused bool

	background *canvas.Rectangle
	iconWidget *widget.Icon
}

func decoratedButton(icon fyne.Resource, isClose bool, action func()) *decoratedButtonWidget {
	b := &decoratedButtonWidget{icon: icon, close: isClose, action: action, focused: true}
	b.ExtendBaseWidget(b)
	return b
}

func (b *decoratedButtonWidget) CreateRenderer() fyne.WidgetRenderer {
	b.background = canvas.NewRectangle(color.Transparent)
	b.background.CornerRadius = decorationButtonSize / 2
	b.iconWidget = widget.NewIcon(b.iconResource())
	return &decoratedButtonRenderer{button: b, background: b.background, icon: b.iconWidget}
}

// setFocused dims the icon while the window is inactive, matching the title
// text, without changing the title bar background.
func (b *decoratedButtonWidget) setFocused(focused bool) {
	if b.focused == focused {
		return
	}
	b.focused = focused
	if b.iconWidget != nil {
		b.iconWidget.SetResource(b.iconResource())
	}
}

func (b *decoratedButtonWidget) iconResource() fyne.Resource {
	if b.focused {
		return b.icon
	}
	return theme.NewColoredResource(b.icon, theme.ColorNamePlaceHolder)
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

func (*decoratedButtonWidget) MouseMoved(*desktop.MouseEvent) {}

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

	iconSize := fyne.NewSize(decorationButtonIconSize, decorationButtonIconSize)
	r.icon.Resize(iconSize)
	r.icon.Move(fyne.NewPos((size.Width-iconSize.Width)/2, (size.Height-iconSize.Height)/2))
}

func (*decoratedButtonRenderer) MinSize() fyne.Size {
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

func (*decoratedButtonRenderer) Destroy() {}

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

func (*decoratedDragWidget) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

func (d *decoratedDragWidget) MouseDown(*desktop.MouseEvent) {
	if d.move != nil {
		d.move()
	}
}

func (*decoratedDragWidget) MouseUp(*desktop.MouseEvent) {}

func (d *decoratedDragWidget) DoubleTapped(*fyne.PointEvent) {
	if d.maximize != nil {
		d.maximize()
	}
}

func (*decoratedDragWidget) Cursor() desktop.Cursor {
	return desktop.DefaultCursor
}

type decoratedEdgeWidget struct {
	widget.BaseWidget

	window *window
	edge   int
}

func (*decoratedEdgeWidget) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

func (e *decoratedEdgeWidget) MouseDown(*desktop.MouseEvent) {
	e.window.RequestWindowResize(e.edge)
}

func (*decoratedEdgeWidget) MouseUp(*desktop.MouseEvent) {}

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

// Object indices of the resize zones, in the order decoratedResizeOverlay adds
// them: four edges followed by the four corners.
const (
	edgeTopObject = iota
	edgeBottomObject
	edgeLeftObject
	edgeRightObject
	edgeTopLeftObject
	edgeTopRightObject
	edgeBottomLeftObject
	edgeBottomRightObject
)

func (decoratedEdgeLayout) MinSize([]fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(0, 0)
}

func (decoratedEdgeLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	const thickness float32 = 6
	const corner float32 = 12

	w, h := size.Width, size.Height
	objects[edgeTopObject].Move(fyne.NewPos(corner, 0))
	objects[edgeTopObject].Resize(fyne.NewSize(w-2*corner, thickness))
	objects[edgeBottomObject].Move(fyne.NewPos(corner, h-thickness))
	objects[edgeBottomObject].Resize(fyne.NewSize(w-2*corner, thickness))
	objects[edgeLeftObject].Move(fyne.NewPos(0, corner))
	objects[edgeLeftObject].Resize(fyne.NewSize(thickness, h-2*corner))
	objects[edgeRightObject].Move(fyne.NewPos(w-thickness, corner))
	objects[edgeRightObject].Resize(fyne.NewSize(thickness, h-2*corner))
	objects[edgeTopLeftObject].Move(fyne.NewPos(0, 0))
	objects[edgeTopLeftObject].Resize(fyne.NewSize(corner, corner))
	objects[edgeTopRightObject].Move(fyne.NewPos(w-corner, 0))
	objects[edgeTopRightObject].Resize(fyne.NewSize(corner, corner))
	objects[edgeBottomLeftObject].Move(fyne.NewPos(0, h-corner))
	objects[edgeBottomLeftObject].Resize(fyne.NewSize(corner, corner))
	objects[edgeBottomRightObject].Move(fyne.NewPos(w-corner, h-corner))
	objects[edgeBottomRightObject].Resize(fyne.NewSize(corner, corner))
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

// --- background and shadow ---------------------------------------------------

type decoratedBackgroundWidget struct {
	widget.BaseWidget

	colorName               fyne.ThemeColorName
	topLeft, topRight       float32
	bottomLeft, bottomRight float32
}

func decoratedBackground(name fyne.ThemeColorName, topLeft, topRight, bottomLeft, bottomRight float32) *decoratedBackgroundWidget {
	b := &decoratedBackgroundWidget{
		colorName:   name,
		topLeft:     topLeft,
		topRight:    topRight,
		bottomLeft:  bottomLeft,
		bottomRight: bottomRight,
	}
	b.ExtendBaseWidget(b)
	return b
}

func (b *decoratedBackgroundWidget) setRadius(radius float32) {
	if b.topLeft == radius && b.topRight == radius && b.bottomLeft == radius && b.bottomRight == radius {
		return
	}
	b.topLeft, b.topRight = radius, radius
	b.bottomLeft, b.bottomRight = radius, radius
	b.Refresh()
}

func (b *decoratedBackgroundWidget) CreateRenderer() fyne.WidgetRenderer {
	rect := canvas.NewRectangle(theme.Color(b.colorName))
	b.applyRadius(rect)
	return &decoratedBackgroundRenderer{owner: b, rect: rect}
}

// applyRadius pushes the widget radii onto the rectangle. It is called both
// when the renderer is created and on refresh, so the corners are rounded from
// the very first frame.
func (b *decoratedBackgroundWidget) applyRadius(rect *canvas.Rectangle) {
	rect.TopLeftCornerRadius = b.topLeft
	rect.TopRightCornerRadius = b.topRight
	rect.BottomLeftCornerRadius = b.bottomLeft
	rect.BottomRightCornerRadius = b.bottomRight
}

type decoratedBackgroundRenderer struct {
	owner *decoratedBackgroundWidget
	rect  *canvas.Rectangle
}

func (r *decoratedBackgroundRenderer) Layout(size fyne.Size) {
	r.rect.Resize(size)
}

func (*decoratedBackgroundRenderer) MinSize() fyne.Size {
	return fyne.NewSize(0, 0)
}

func (r *decoratedBackgroundRenderer) Refresh() {
	r.rect.FillColor = theme.Color(r.owner.colorName)
	r.owner.applyRadius(r.rect)
	r.rect.Refresh()
}

func (r *decoratedBackgroundRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.rect}
}

func (*decoratedBackgroundRenderer) Destroy() {}

type decoratedShadowWidget struct {
	widget.BaseWidget

	margin  float32
	radius  float32
	focused bool
}

func decoratedShadow(margin, radius float32) *decoratedShadowWidget {
	s := &decoratedShadowWidget{margin: margin, radius: radius, focused: true}
	s.ExtendBaseWidget(s)
	return s
}

func (s *decoratedShadowWidget) CreateRenderer() fyne.WidgetRenderer {
	layers := int(s.margin) * 2
	rects := make([]*canvas.Rectangle, 0, layers)
	for i := range layers {
		// Each layer sits half a pixel further in than the previous one, so a
		// pixel is covered by the layers of the outer part of the margin only,
		// and by all of them against the window. The alphas are chosen so the
		// stacked result peaks around 20% black at the window and fades to
		// nothing at the outer edge, like the GTK / Adwaita window shadow.
		ratio := float64(i) / float64(layers)
		alpha := uint8(1 + 5*ratio*ratio)
		rects = append(rects, canvas.NewRectangle(color.NRGBA{A: alpha}))
	}
	return &decoratedShadowRenderer{owner: s, rects: rects, margin: s.margin, radius: s.radius}
}

// setFocused tells the shadow whether the window has the focus: the shadow
// steps back when it does not, so an unfocused window reads as inactive.
func (s *decoratedShadowWidget) setFocused(focused bool) {
	if s.focused == focused {
		return
	}
	s.focused = focused
	s.Refresh()
}

type decoratedShadowRenderer struct {
	owner  *decoratedShadowWidget
	rects  []*canvas.Rectangle
	margin float32
	radius float32
}

func (r *decoratedShadowRenderer) Layout(size fyne.Size) {
	for i, rect := range r.rects {
		inset := float32(i) / 2
		rect.Move(fyne.NewPos(inset, inset))
		rect.Resize(fyne.NewSize(size.Width-2*inset, size.Height-2*inset))
		rect.CornerRadius = r.radius + (r.margin - inset)
	}
}

func (*decoratedShadowRenderer) MinSize() fyne.Size {
	return fyne.NewSize(0, 0)
}

func (r *decoratedShadowRenderer) Refresh() {
	for i, rect := range r.rects {
		// Half of the layers are dropped when the window is not focused: the
		// shadow keeps its extent but half its density. Scaling the alphas
		// instead would round the faintest ones to nothing and shrink it.
		if r.owner.focused || i%2 == 1 {
			rect.Show()
		} else {
			rect.Hide()
		}
		rect.Refresh()
	}
}

func (r *decoratedShadowRenderer) Objects() []fyne.CanvasObject {
	objects := make([]fyne.CanvasObject, len(r.rects))
	for i, rect := range r.rects {
		objects[i] = rect
	}
	return objects
}

func (*decoratedShadowRenderer) Destroy() {}
