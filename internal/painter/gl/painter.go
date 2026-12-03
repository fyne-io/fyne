// Package gl provides a full Fyne render implementation using system OpenGL libraries.
package gl

import (
	"fmt"
	"image"
	"image/color"
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/internal"
	"fyne.io/fyne/v2/internal/driver"
	paint "fyne.io/fyne/v2/internal/painter"
	"fyne.io/fyne/v2/theme"
)

// Painter defines the functionality of our OpenGL based renderer
type Painter interface {
	// Init tell a new painter to initialize, usually called after a context is available
	Init()
	// Capture requests that the specified canvas be drawn to an in-memory image
	Capture(fyne.Canvas) image.Image
	// Clear tells our painter to prepare a fresh paint
	Clear()
	// Free is used to indicate that a certain canvas object is no longer needed
	Free(fyne.CanvasObject)
	// MaxTextureSize returns the largest texture dimension supported by the GL driver, or 0 if not yet known
	MaxTextureSize() int
	// Paint a single fyne.CanvasObject but not its children.
	Paint(fyne.CanvasObject, fyne.Position, fyne.Size, *internal.ClipItem)
	// PaintOpaque marks the area, rounded by radius, as fully opaque without
	// changing its colour. Client-side decorated windows draw a shadow in a
	// transparent margin, and the window body must not become translucent when
	// something translucent (a modal backdrop, a highlight) is painted on it.
	PaintOpaque(fyne.Position, fyne.Size, float32)
	// StartRoundedClip clips the following paints to the rounded area, and
	// reports whether it could: the caller falls back to a rectangular clip
	// when it cannot.
	StartRoundedClip(fyne.Position, fyne.Size, float32) bool
	// StopRoundedClip ends the clip started by StartRoundedClip.
	StopRoundedClip()
	// SetFrameBufferScale tells us when we have more than 1 framebuffer pixel for each output pixel
	SetFrameBufferScale(float32)
	// SetOutputSize is used to change the resolution of our output viewport
	SetOutputSize(int, int)
	// StartClipping tells us that the following paint actions should be clipped to the specified area.
	StartClipping(fyne.Position, fyne.Size)
	// StopClipping stops clipping paint actions.
	StopClipping()
}

// NewPainter creates a new GL based renderer for the provided canvas.
// If it is a master painter it will also initialize OpenGL
func NewPainter(c fyne.Canvas, ctx driver.WithContext) Painter {
	p := &painter{canvas: c, contextProvider: ctx}
	p.SetFrameBufferScale(1.0)
	return p
}

type painter struct {
	blend               blendMode // how the next oblong draw blends
	atlas               paint.GlyphAtlas
	atlasTex            Texture
	atlasTexValid       bool       // whether atlasTex has been allocated
	blurKernel          blurKernel // cached 1D kernel texture on GPU
	blurSnap            blurSnap   // cached texture for GPU-side blur snapshot
	canvas              fyne.Canvas
	clippedTextTextures map[*canvas.Text]clippedTextTexture
	contextProvider     driver.WithContext
	ctx                 context
	fbHeight            int                           // current framebuffer height in pixels
	glyphPending        []float32                     // queued batch vertices, glyphVertexFloats each
	imageSizes          map[*canvas.Image]image.Point // pixel size each image texture was uploaded at
	linePending         []float32                     // queued line vertices, lineVertexFloats each
	maxTextureSize      int
	opaqueRect          *canvas.Rectangle // reused by PaintOpaque
	pixScale            float32           // pre-calculate scale*texScale for each draw
	programs            *programs
	quadScratch         []paint.GlyphQuad       // one string's glyph quads, reused
	shaderPrograms      map[string]*shaderState // lazily compiled programs for user shaders, keyed by Shader.Name
	stats               drawStats               // FYNE_GL_DEBUG counters
	texScale            float32
	pixels              []uint8   // updateImageTexture's upload buffer, reused
	vertices            []float32 // updateBuffer's upload buffer, reused
	viewportOffsetY     int       // y of the viewport within the framebuffer (GL origin)
}

// Declare conformity to Painter interface
var _ Painter = (*painter)(nil)

// blendMode selects how a draw combines with what is already in the
// framebuffer. Most draws blend normally; the two others are used by the
// window decoration passes, which must not change the colour they cover.
type blendMode int

const (
	// blendNormal draws the object onto the framebuffer.
	blendNormal blendMode = iota
	// blendAdditive adds both channels: a black fill saturates the alpha only.
	blendAdditive
	// blendStencil draws nothing, the stencil buffer is written anyway.
	blendStencil
)

// stencilClipper is implemented by the contexts whose framebuffer has a stencil
// buffer, which the GL core one does. Others fall back to a rectangular clip.
type stencilClipper interface {
	// HasStencil reports whether a stencil buffer is available.
	HasStencil() bool
	// StencilWrite prepares the stencil buffer to receive a clip shape at ref.
	StencilWrite(ref int32)
	// StencilTest starts clipping the following draws to the marked shape.
	StencilTest()
	// StencilOff stops clipping with the stencil buffer.
	StencilOff()
}

func (p *painter) Clear() {
	if glDebug {
		p.startFrame()
	}
	// Anything still queued belongs to a frame that is about to be wiped.
	p.glyphPending = p.glyphPending[:0]
	p.linePending = p.linePending[:0]
	if os.Getenv("FYNE_TRANSPARENT") != "" {
		p.ctx.ClearColor(0, 0, 0, 0)
	} else {
		r, g, b, a := theme.Color(theme.ColorNameBackground).RGBA()
		p.ctx.ClearColor(float32(r)/max16bit, float32(g)/max16bit, float32(b)/max16bit, float32(a)/max16bit)
	}
	p.ctx.Clear(bitColorBuffer | bitDepthBuffer)
	p.logError()
}

func (p *painter) Free(obj fyne.CanvasObject) {
	// Shader programs are immutable and compiled once per Shader.Name, living for
	// the lifetime of the GL context like the built-in shader programs. They are
	// deliberately not freed here: Free is also called for every object on each
	// Refresh (see Canvas.FreeDirtyTextures), so freeing would recompile the
	// program - and reset its animation clock - every single frame.
	if text, ok := obj.(*canvas.Text); ok {
		p.freeClippedTextTexture(text)
	}
	p.freeTexture(obj)
}

func (p *painter) MaxTextureSize() int {
	return p.maxTextureSize
}

func (p *painter) Paint(obj fyne.CanvasObject, pos fyne.Position, frame fyne.Size, clip *internal.ClipItem) {
	if !obj.Visible() {
		return
	}

	size := obj.Size()
	var clipPos fyne.Position
	var clipSize fyne.Size
	if clip != nil {
		clipPos, clipSize = clip.Rect()
	} else {
		clipSize = frame
	}
	if pos.Y > clipPos.Y+clipSize.Height || pos.Y+size.Height < clipPos.Y ||
		pos.X > clipPos.X+clipSize.Width || pos.X+size.Width < clipPos.X {
		return
	}

	if !glDebug {
		p.drawObject(obj, pos, frame, clip)
		return
	}
	draws, batches := p.stats.draws, p.stats.batches
	p.drawObject(obj, pos, frame, clip)
	// A batch flushed while drawing obj carried earlier objects, not obj.
	p.countDraws(obj, p.stats.draws-draws-(p.stats.batches-batches))
}

// PaintOpaque marks the area as fully opaque, leaving the colour that was
// painted there untouched.
//
// The surface of a client-side decorated window has an alpha channel: its
// margin is transparent so the compositor can blend the shadow drawn there.
// The window body is opaque, but blending a translucent colour over it lowers
// the destination alpha as well as its colour, so anything translucent the
// application paints (a modal backdrop, a selection, a highlight) would make
// the desktop show through the window. A black fill blended additively adds
// nothing to the colour and saturates the alpha channel back to 1.
func (p *painter) PaintOpaque(pos fyne.Position, size fyne.Size, radius float32) {
	if size.Width <= 0 || size.Height <= 0 {
		return
	}
	p.drawShape(pos, size, radius, blendAdditive)
}

// StartRoundedClip clips the following paints to the rounded area, and reports
// whether it could. It marks the shape in the stencil buffer: a scissor only
// describes a rectangle, and the corners of a client-side decorated window must
// keep the shadow drawn in the margin instead of whatever is painted over the
// window, such as the blurred backdrop of a modal dialog.
func (p *painter) StartRoundedClip(pos fyne.Position, size fyne.Size, radius float32) bool {
	if size.Width <= 0 || size.Height <= 0 {
		return false
	}
	stencil, ok := p.ctx.(stencilClipper)
	if !ok || !stencil.HasStencil() {
		return false
	}

	// Mark nothing on the whole surface, then the shape itself: the paint that
	// follows is clipped to the area that was marked with 1. Both draws leave
	// the colour channels untouched.
	stencil.StencilWrite(0)
	p.drawShape(fyne.NewPos(0, 0), p.canvas.Size(), 0, blendStencil)
	stencil.StencilWrite(1)
	p.drawShape(pos, size, radius, blendStencil)
	stencil.StencilTest()
	return true
}

// StopRoundedClip ends the clip started by [painter.StartRoundedClip].
func (p *painter) StopRoundedClip() {
	if stencil, ok := p.ctx.(stencilClipper); ok {
		stencil.StencilOff()
	}
}

// drawShape draws an opaque rounded rectangle, blended according to mode. The
// window decoration passes use it to reach the alpha or the stencil buffer
// without changing the colour painted on the window.
func (p *painter) drawShape(pos fyne.Position, size fyne.Size, radius float32, mode blendMode) {
	// Only the size is read from the object, its shadow is not drawn.
	if p.opaqueRect == nil {
		p.opaqueRect = canvas.NewRectangle(color.NRGBA{A: 0xff})
	}
	p.opaqueRect.Resize(size)

	p.blend = mode
	p.drawOblong(p.opaqueRect, p.opaqueRect.FillColor, color.Transparent, 0, radius, radius, radius, radius, 0, canvas.Shadow{}, pos, p.canvas.Size())
	p.blend = blendNormal
}

// blendStraightAlpha blends a straight (non premultiplied) colour over the
// destination, with the alpha channel composited as a_src + a_dst(1-a_src).
//
// Using SRC_ALPHA for the alpha factor as well would compute
// a_src² + a_dst(1-a_src): invisible on an opaque surface, but the surface of a
// client-side decorated window has an alpha channel for the shadow in its
// margin, and every translucent draw would then make the window itself lose
// opacity.
func (p *painter) blendStraightAlpha() {
	p.ctx.BlendFuncSeparate(srcAlpha, oneMinusSrcAlpha, one, oneMinusSrcAlpha)
}

func (p *painter) SetFrameBufferScale(scale float32) {
	p.texScale = scale
	p.pixScale = p.canvas.Scale() * p.texScale
}

func (p *painter) SetOutputSize(_ int, height int) {
	p.fbHeight = height

	// glViewport's origin is the bottom-left, so anchor the viewport to the top
	// of the drawable - otherwise a smaller viewport sits at the bottom and
	// the content jumps while resizing.
	paintedWidth := int(float32(p.canvas.Size().Width) * p.pixScale)
	paintedHeight := int(float32(p.canvas.Size().Height) * p.pixScale)
	p.viewportOffsetY = height - paintedHeight
	p.ctx.Viewport(0, p.viewportOffsetY, paintedWidth, paintedHeight)
	p.logError()
}

func (p *painter) SetUniform1f(pState programState, name string, v float32) {
	u := p.getUniformLocation(pState, name)
	if u.prev[0] == v {
		return
	}
	u.prev[0] = v
	p.ctx.Uniform1f(u.ref, v)
}

func (p *painter) SetUniform1i(pState programState, name string, v int32) {
	u := p.getUniformLocation(pState, name)
	fv := float32(v)
	if u.prev[0] == fv {
		return
	}
	u.prev[0] = fv
	p.ctx.Uniform1i(u.ref, v)
}

func (p *painter) SetUniform1fv(pState programState, name string, v []float32) {
	u := p.getUniformLocation(pState, name)
	if float32SlicesEqual(u.prevv, v) {
		return
	}
	u.prevv = append(u.prevv[:0], v...)
	p.ctx.Uniform1fv(u.ref, v)
}

func (p *painter) SetUniform2f(pState programState, name string, v0, v1 float32) {
	u := p.getUniformLocation(pState, name)
	if u.prev[0] == v0 && u.prev[1] == v1 {
		return
	}
	u.prev[0] = v0
	u.prev[1] = v1
	p.ctx.Uniform2f(u.ref, v0, v1)
}

func (p *painter) SetUniform2fv(pState programState, name string, v []float32) {
	u := p.getUniformLocation(pState, name)
	if float32SlicesEqual(u.prevv, v) {
		return
	}
	u.prevv = append(u.prevv[:0], v...)
	p.ctx.Uniform2fv(u.ref, v)
}

func (p *painter) SetUniform4f(pState programState, name string, v0, v1, v2, v3 float32) {
	u := p.getUniformLocation(pState, name)
	if u.prev[0] == v0 && u.prev[1] == v1 && u.prev[2] == v2 && u.prev[3] == v3 {
		return
	}
	u.prev[0] = v0
	u.prev[1] = v1
	u.prev[2] = v2
	u.prev[3] = v3
	p.ctx.Uniform4f(u.ref, v0, v1, v2, v3)
}

func (p *painter) StartClipping(pos fyne.Position, size fyne.Size) {
	p.FlushGlyphs() // queued quads belong to the outgoing scissor rectangle
	x := p.textureScale(pos.X)
	// the scissor uses framebuffer coordinates, so shift it by the viewport offset
	y := p.textureScale(p.canvas.Size().Height-pos.Y-size.Height) + float32(p.viewportOffsetY)
	w := p.textureScale(size.Width)
	h := p.textureScale(size.Height)
	// must be positive, just clamp to 0
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	p.ctx.Scissor(int32(x), int32(y), int32(w), int32(h))
	p.ctx.Enable(scissorTest)
	p.logError()
}

func (p *painter) StopClipping() {
	p.FlushGlyphs() // as in StartClipping: draw under the rectangle still in force
	p.ctx.Disable(scissorTest)
	p.logError()
}

func (p *painter) UpdateVertexArray(pState programState, name string, size, stride, offset int) {
	a := p.enableAttribArray(pState, name)

	p.ctx.VertexAttribPointerWithOffset(a, size, float, false, stride*floatSize, offset*floatSize)
	p.logError()
}

func (p *painter) compilePrograms() *programs {
	return &programs{
		arbitraryPolygon: programState{
			ref:        p.mustCreateProgram(shaderVertPassthrough2D, shaderFragArbitraryPolygon),
			buff:       p.createBuffer(coordinatesSizeRectangle),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
		arc: programState{
			ref:        p.mustCreateProgram(shaderVertPassthrough2D, shaderFragArc),
			buff:       p.createBuffer(coordinatesSizeRectangle),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
		bezierCurve: programState{
			ref:        p.mustCreateProgram(shaderVertPassthrough2D, shaderFragBezierCurve),
			buff:       p.createBuffer(coordinatesSizeRectangle),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
		blur: programState{
			ref:        p.mustCreateProgram(shaderVertTexturedPassthrough2D, shaderFragBlur),
			buff:       p.createBuffer(coordinatesSizeRectangleWithTexture),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
		ellipse: programState{
			ref:        p.mustCreateProgram(shaderVertPassthrough2D, shaderFragEllipse),
			buff:       p.createBuffer(coordinatesSizeRectangle),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
		glyph: programState{
			ref:        p.mustCreateProgram(shaderVertGlyph, shaderFragGlyph),
			buff:       p.createBuffer(6 * glyphVertexFloats),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
		line: programState{
			ref:        p.mustCreateProgram(shaderVertLine, shaderFragLine),
			buff:       p.createBuffer(coordinatesSizeLine),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
		polygon: programState{
			ref:        p.mustCreateProgram(shaderVertPassthrough2D, shaderFragPolygon),
			buff:       p.createBuffer(coordinatesSizeRectangle),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
		rectangle: programState{
			ref:        p.mustCreateProgram(shaderVertPassthrough2D, shaderFragRectangle),
			buff:       p.createBuffer(coordinatesSizeRectangle),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
		roundRectangle: programState{
			ref:        p.mustCreateProgram(shaderVertPassthrough2D, shaderFragRoundRectangle),
			buff:       p.createBuffer(coordinatesSizeRectangle),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
		simple: programState{
			ref:        p.mustCreateProgram(shaderVertTexturedPassthrough2D, shaderFragSimple),
			buff:       p.createBuffer(coordinatesSizeRectangleWithTexture),
			uniforms:   make(map[string]*uniformState),
			attributes: make(map[string]Attribute),
		},
	}
}

func (p *painter) compileShader(source string, shaderType uint32) (Shader, error) {
	shader := p.ctx.CreateShader(shaderType)

	p.ctx.ShaderSource(shader, source)
	p.logError()
	p.ctx.CompileShader(shader)
	p.logError()

	info := p.ctx.GetShaderInfoLog(shader)
	if p.ctx.GetShaderi(shader, compileStatus) == glFalse {
		return noShader, fmt.Errorf("failed to compile OpenGL shader:\n%s\n>>> SHADER SOURCE\n%s\n<<< SHADER SOURCE", info, source)
	}

	// The info is probably a null terminated string.
	// An empty info has been seen as "\x00" or "\x00\x00".
	if len(info) > 0 && info != "\x00" && info != "\x00\x00" {
		fmt.Printf("OpenGL shader compilation output:\n%s\n>>> SHADER SOURCE\n%s\n<<< SHADER SOURCE\n", info, source)
	}

	return shader, nil
}

// createProgram compiles and links the given vertex and fragment shader sources into a program.
func (p *painter) createProgram(vertexSrc, fragmentSrc []byte) (Program, error) {
	vertShader, err := p.compileShader(string(vertexSrc), vertexShader)
	if err != nil {
		return noProgram, err
	}
	fragShader, err := p.compileShader(string(fragmentSrc), fragmentShader)
	if err != nil {
		return noProgram, err
	}

	prog := p.ctx.CreateProgram()
	p.ctx.AttachShader(prog, vertShader)
	p.ctx.AttachShader(prog, fragShader)
	p.ctx.LinkProgram(prog)

	info := p.ctx.GetProgramInfoLog(prog)
	if p.ctx.GetProgrami(prog, linkStatus) == glFalse {
		return noProgram, fmt.Errorf("failed to link OpenGL program:\n%s", info)
	}

	// The info is probably a null terminated string.
	// An empty info has been seen as "\x00" or "\x00\x00".
	if len(info) > 0 && info != "\x00" && info != "\x00\x00" {
		fmt.Printf("OpenGL program linking output:\n%s\n", info)
	}

	if glErr := p.ctx.GetError(); glErr != 0 {
		return noProgram, fmt.Errorf("failed to link OpenGL program; error code: %x", glErr)
	}

	p.ctx.UseProgram(prog)

	return prog, nil
}

func (p *painter) enableAttribArray(pState programState, name string) Attribute {
	a, ok := pState.attributes[name]
	if !ok {
		a = p.ctx.GetAttribLocation(pState.ref, name)
		p.ctx.EnableVertexAttribArray(a)
		pState.attributes[name] = a
	}

	return a
}

func (p *painter) getUniformLocation(pState programState, name string) *uniformState {
	u, ok := pState.uniforms[name]
	if !ok {
		u = &uniformState{ref: p.ctx.GetUniformLocation(pState.ref, name)}
		pState.uniforms[name] = u
	}

	return u
}

func (p *painter) logError() {
	logGLError(p.ctx.GetError)
}

func (p *painter) mustCreateProgram(vertexSrc, fragmentSrc []byte) Program {
	prog, err := p.createProgram(vertexSrc, fragmentSrc)
	if err != nil {
		panic(err)
	}

	return prog
}

type blurKernel struct {
	radius   float32
	tex      Texture
	texValid bool // whether tex has been allocated
}

type blurSnap struct {
	height   int
	tex      Texture
	texValid bool // whether tex has been allocated
	width    int
}

type programState struct {
	ref        Program
	buff       Buffer
	uniforms   map[string]*uniformState
	attributes map[string]Attribute
}

type programs struct {
	arbitraryPolygon programState
	arc              programState
	bezierCurve      programState
	blur             programState
	ellipse          programState
	glyph            programState
	line             programState
	polygon          programState
	rectangle        programState
	roundRectangle   programState
	simple           programState
}

// shaderState caches a user shader's compiled program and uploaded textures.
// valid is false when the source failed to compile, so we can record the
// failure without comparing the (not always comparable) program reference.
type shaderState struct {
	program  programState
	valid    bool
	textures map[string]*shaderTexture // uploaded textures, keyed by uniform name
}

// shaderTexture is a GPU texture uploaded for a shader, remembering the source
// image so we only re-upload when it is replaced.
type shaderTexture struct {
	tex Texture
	src image.Image
}

type uniformState struct {
	ref   Uniform
	prev  [4]float32
	prevv []float32
}

func float32SlicesEqual(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
