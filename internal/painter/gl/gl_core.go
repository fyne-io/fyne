//go:build (!gles && !arm && !arm64 && !android && !ios && !mobile && !test_web_driver && !wasm) || (darwin && !mobile && !ios && !wasm && !test_web_driver)

package gl

import (
	"strings"
	"sync"
	"unsafe"

	"github.com/go-gl/gl/v2.1/gl"

	"fyne.io/fyne/v2"
)

const (
	arrayBuffer           = gl.ARRAY_BUFFER
	back                  = gl.BACK
	bitColorBuffer        = gl.COLOR_BUFFER_BIT
	bitDepthBuffer        = gl.DEPTH_BUFFER_BIT
	clampToEdge           = gl.CLAMP_TO_EDGE
	colorFormatRGBA       = gl.RGBA
	compileStatus         = gl.COMPILE_STATUS
	constantAlpha         = gl.CONSTANT_ALPHA
	float                 = gl.FLOAT
	fragmentShader        = gl.FRAGMENT_SHADER
	front                 = gl.FRONT
	glFalse               = gl.FALSE
	linkStatus            = gl.LINK_STATUS
	maxTextureSizeParam   = gl.MAX_TEXTURE_SIZE
	one                   = gl.ONE
	oneMinusConstantAlpha = gl.ONE_MINUS_CONSTANT_ALPHA
	oneMinusSrcAlpha      = gl.ONE_MINUS_SRC_ALPHA
	scissorTest           = gl.SCISSOR_TEST
	srcAlpha              = gl.SRC_ALPHA
	staticDraw            = gl.STATIC_DRAW
	texture0              = gl.TEXTURE0
	texture1              = gl.TEXTURE1
	texture2D             = gl.TEXTURE_2D
	textureMagFilter      = gl.TEXTURE_MAG_FILTER
	textureMinFilter      = gl.TEXTURE_MIN_FILTER
	textureNearest        = gl.NEAREST
	textureWrapS          = gl.TEXTURE_WRAP_S
	textureWrapT          = gl.TEXTURE_WRAP_T
	triangleStrip         = gl.TRIANGLE_STRIP
	triangles             = gl.TRIANGLES
	unsignedByte          = gl.UNSIGNED_BYTE
	vertexShader          = gl.VERTEX_SHADER
	zero                  = gl.ZERO
)

const (
	noBuffer  = Buffer(0)
	noProgram = Program(0)
	noShader  = Shader(0)
)

type (
	// Attribute represents a GL attribute
	Attribute uint32
	// Buffer represents a GL buffer
	Buffer uint32
	// Program represents a compiled GL program
	Program uint32
	// Shader represents a GL shader
	Shader uint32
	// Uniform represents a GL uniform
	Uniform int32
)

var textureFilterToGL = [...]int32{gl.LINEAR, gl.NEAREST, gl.LINEAR}

// glyphAtlasSupported enables batched atlas text; see atlas.go.
const glyphAtlasSupported = true

func (p *painter) Init() {
	p.ctx = &coreContext{}
	err := gl.Init()
	if err != nil {
		fyne.LogError("failed to initialise OpenGL", err)
		return
	}
	p.maxTextureSize = p.ctx.GetInteger(maxTextureSizeParam)

	gl.Disable(gl.DEPTH_TEST)
	gl.Enable(gl.BLEND)
	p.logError()
	p.programs = p.compilePrograms()
}

type coreContext struct{}

var _ context = (*coreContext)(nil)

func (*coreContext) ActiveTexture(textureUnit uint32) {
	gl.ActiveTexture(textureUnit)
}

func (*coreContext) AttachShader(program Program, shader Shader) {
	gl.AttachShader(uint32(program), uint32(shader))
}

func (*coreContext) BindBuffer(target uint32, buf Buffer) {
	gl.BindBuffer(target, uint32(buf))
}

func (*coreContext) BindTexture(target uint32, texture Texture) {
	gl.BindTexture(target, uint32(texture))
}

func (*coreContext) BlendColor(r, g, b, a float32) {
	gl.BlendColor(r, g, b, a)
}

func (*coreContext) BlendFunc(srcFactor, destFactor uint32) {
	gl.BlendFunc(srcFactor, destFactor)
}

func (*coreContext) BlendFuncSeparate(srcRGB, dstRGB, srcAlpha, dstAlpha uint32) {
	gl.BlendFuncSeparate(srcRGB, dstRGB, srcAlpha, dstAlpha)
}

func (*coreContext) BufferData(target uint32, points []float32, usage uint32) {
	// gl.Ptr would box the slice into an interface, an allocation per draw.
	gl.BufferData(target, 4*len(points), unsafe.Pointer(unsafe.SliceData(points)), usage) //gosec:disable G103 -- GL reads the data before this returns
}

func (*coreContext) BufferSubData(target uint32, points []float32) {
	gl.BufferSubData(target, 0, 4*len(points), unsafe.Pointer(unsafe.SliceData(points))) //gosec:disable G103 -- as for BufferData
}

func (*coreContext) Clear(mask uint32) {
	gl.Clear(mask)
}

func (*coreContext) ClearColor(r, g, b, a float32) {
	gl.ClearColor(r, g, b, a)
}

func (*coreContext) CompileShader(shader Shader) {
	gl.CompileShader(uint32(shader))
}

func (*coreContext) CreateBuffer() Buffer {
	var vbo uint32
	gl.GenBuffers(1, &vbo)
	return Buffer(vbo)
}

func (*coreContext) CreateProgram() Program {
	return Program(gl.CreateProgram())
}

func (*coreContext) CreateShader(typ uint32) Shader {
	return Shader(gl.CreateShader(typ))
}

func (*coreContext) CreateTexture() (texture Texture) {
	var tex uint32
	gl.GenTextures(1, &tex)
	return Texture(tex)
}

func (*coreContext) DeleteBuffer(buffer Buffer) {
	gl.DeleteBuffers(1, (*uint32)(&buffer))
}

func (*coreContext) DeleteProgram(program Program) {
	gl.DeleteProgram(uint32(program))
}

func (*coreContext) DeleteTexture(texture Texture) {
	tex := uint32(texture)
	gl.DeleteTextures(1, &tex)
}

func (*coreContext) Disable(capability uint32) {
	gl.Disable(capability)
}

func (*coreContext) DrawArrays(mode uint32, first, count int) {
	gl.DrawArrays(
		mode,
		int32(first), //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(count), //gosec:disable G115 -- we are definitely fine with limiting the value range here
	)
}

func (*coreContext) Enable(capability uint32) {
	gl.Enable(capability)
}

func (*coreContext) EnableVertexAttribArray(attribute Attribute) {
	gl.EnableVertexAttribArray(uint32(attribute))
}

func (*coreContext) GetAttribLocation(program Program, name string) Attribute {
	return Attribute(gl.GetAttribLocation(uint32(program), gl.Str(name+"\x00"))) //gosec:disable G115 -- the attribute location is a pointer, so unsigned is fine
}

func (*coreContext) GetError() uint32 {
	return gl.GetError()
}

func (*coreContext) GetInteger(pname uint32) int {
	var value int32
	gl.GetIntegerv(pname, &value)
	return int(value)
}

func (*coreContext) GetProgrami(program Program, param uint32) int {
	var value int32
	gl.GetProgramiv(uint32(program), param, &value)
	return int(value)
}

func (*coreContext) GetProgramInfoLog(program Program) string {
	var logLength int32
	gl.GetProgramiv(uint32(program), gl.INFO_LOG_LENGTH, &logLength)
	info := strings.Repeat("\x00", int(logLength+1))
	gl.GetProgramInfoLog(uint32(program), logLength, nil, gl.Str(info))
	return info
}

func (*coreContext) GetShaderi(shader Shader, param uint32) int {
	var value int32
	gl.GetShaderiv(uint32(shader), param, &value)
	return int(value)
}

func (*coreContext) GetShaderInfoLog(shader Shader) string {
	var logLength int32
	gl.GetShaderiv(uint32(shader), gl.INFO_LOG_LENGTH, &logLength)
	info := strings.Repeat("\x00", int(logLength+1))
	gl.GetShaderInfoLog(uint32(shader), logLength, nil, gl.Str(info))
	return info
}

func (*coreContext) GetUniformLocation(program Program, name string) Uniform {
	return Uniform(gl.GetUniformLocation(uint32(program), gl.Str(name+"\x00")))
}

func (*coreContext) LinkProgram(program Program) {
	gl.LinkProgram(uint32(program))
}

func (*coreContext) CopyTexSubImage2D(target uint32, level, xoffset, yoffset, x, y, width, height int) {
	gl.CopyTexSubImage2D(
		target,
		int32(level),   //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(xoffset), //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(yoffset), //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(x),       //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(y),       //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(width),   //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(height),  //gosec:disable G115 -- we are definitely fine with limiting the value range here
	)
}

func (*coreContext) ReadBuffer(src uint32) {
	gl.ReadBuffer(src)
}

func (*coreContext) ReadPixels(x, y, width, height int, colorFormat, typ uint32, pixels []uint8) {
	gl.ReadPixels(
		int32(x),      //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(y),      //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(width),  //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(height), //gosec:disable G115 -- we are definitely fine with limiting the value range here
		colorFormat,
		typ,
		gl.Ptr(pixels),
	)
}

func (*coreContext) Scissor(x, y, w, h int32) {
	gl.Scissor(x, y, w, h)
}

// HasStencil reports whether the framebuffer we draw on has a stencil buffer.
func (*coreContext) HasStencil() bool {
	var bits int32
	gl.GetIntegerv(gl.STENCIL_BITS, &bits)
	return bits > 0
}

// StencilWrite prepares the stencil buffer to receive a clip shape at ref.
func (*coreContext) StencilWrite(ref int32) {
	gl.Enable(gl.STENCIL_TEST)
	gl.StencilFunc(gl.ALWAYS, ref, 0xff)
	gl.StencilOp(gl.KEEP, gl.KEEP, gl.REPLACE)
}

// StencilTest starts clipping the following draws to the marked shape.
func (*coreContext) StencilTest() {
	gl.StencilFunc(gl.EQUAL, 1, 0xff)
	gl.StencilOp(gl.KEEP, gl.KEEP, gl.KEEP)
}

// StencilOff stops clipping with the stencil buffer.
func (*coreContext) StencilOff() {
	gl.Disable(gl.STENCIL_TEST)
}

func (*coreContext) ShaderSource(shader Shader, source string) {
	csources, free := gl.Strs(source + "\x00")
	defer free()
	gl.ShaderSource(uint32(shader), 1, csources, nil)
}

func (*coreContext) TexImage2D(target uint32, level, width, height int, colorFormat, typ uint32, data []uint8) {
	var ptr unsafe.Pointer
	if len(data) > 0 {
		ptr = gl.Ptr(data)
	}
	gl.TexImage2D(
		target,
		int32(level),       //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(colorFormat), //gosec:disable G115 -- colorFormat is an enum behind the scenes while the internal format is an int
		int32(width),       //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(height),      //gosec:disable G115 -- we are definitely fine with limiting the value range here
		0,
		colorFormat,
		typ,
		ptr,
	)
}

func (*coreContext) TexSubImage2D(target uint32, level, x, y, width, height int, colorFormat, typ uint32, data []uint8) {
	gl.TexSubImage2D(
		target,
		int32(level),  //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(x),      //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(y),      //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(width),  //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(height), //gosec:disable G115 -- we are definitely fine with limiting the value range here
		colorFormat,
		typ,
		gl.Ptr(data),
	)
}

func (*coreContext) TexImageBGRA2D(target uint32, level, width, height int, opaque bool, data []uint8) {
	// A texture asked for as RGBA is laid out as-is. The alpha of opaque values is passed over when sampling.
	internalFormat := int32(gl.RGBA)
	swizzle := opaque && hasTextureSwizzle()
	if opaque && !swizzle {
		internalFormat = gl.RGB // costs a conversion in some drivers
	}
	gl.TexImage2D(
		target,
		int32(level), //gosec:disable G115 -- we are fine with limiting the value range here
		internalFormat,
		int32(width),  //gosec:disable G115 -- we are fine with limiting the value range here
		int32(height), //gosec:disable G115 -- we are fine with limiting the value range here
		0,
		gl.BGRA,
		gl.UNSIGNED_BYTE,
		gl.Ptr(data),
	)
	if swizzle {
		gl.TexParameteri(target, gl.TEXTURE_SWIZZLE_A, gl.ONE)
	}
}

// hasTextureSwizzle returns whether a texture can be told to give a fixed
// value for one of its channels in place of the one stored.
var hasTextureSwizzle = sync.OnceValue(func() bool {
	extensions := gl.GoStr(gl.GetString(gl.EXTENSIONS))
	return strings.Contains(extensions, "GL_ARB_texture_swizzle") || strings.Contains(extensions, "GL_EXT_texture_swizzle")
})

func (c *coreContext) TexSubImageBGRA2D(target uint32, level, x, y, width, height int, data []uint8) {
	c.TexSubImage2D(target, level, x, y, width, height, gl.BGRA, gl.UNSIGNED_BYTE, data)
}

func (*coreContext) TexParameteri(target, param uint32, value int32) {
	gl.TexParameteri(target, param, value)
}

func (*coreContext) Uniform1f(uniform Uniform, v float32) {
	gl.Uniform1f(int32(uniform), v)
}

func (*coreContext) Uniform1fv(uniform Uniform, v []float32) {
	gl.Uniform1fv(
		int32(uniform),
		int32(len(v)), //gosec:disable G115 -- v should definitely not contain more than two billion values
		&v[0],
	)
}

func (*coreContext) Uniform1i(uniform Uniform, v int32) {
	gl.Uniform1i(int32(uniform), v)
}

func (*coreContext) Uniform2f(uniform Uniform, v0, v1 float32) {
	gl.Uniform2f(int32(uniform), v0, v1)
}

func (*coreContext) Uniform2fv(uniform Uniform, v []float32) {
	gl.Uniform2fv(
		int32(uniform),
		int32(len(v)/2), //gosec:disable G115 -- v should definitely not contain more than two billion values
		&v[0],
	)
}

func (*coreContext) Uniform4f(uniform Uniform, v0, v1, v2, v3 float32) {
	gl.Uniform4f(int32(uniform), v0, v1, v2, v3)
}

func (*coreContext) UseProgram(program Program) {
	gl.UseProgram(uint32(program))
}

func (*coreContext) VertexAttribPointerWithOffset(attribute Attribute, size int, typ uint32, normalized bool, stride, offset int) {
	gl.VertexAttribPointerWithOffset(
		uint32(attribute),
		int32(size), //gosec:disable G115 -- we are definitely fine with limiting the value range here
		typ,
		normalized,
		int32(stride), //gosec:disable G115 -- we are definitely fine with limiting the value range here
		uintptr(offset),
	)
}

func (*coreContext) Viewport(x, y, width, height int) {
	gl.Viewport(
		int32(x),      //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(y),      //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(width),  //gosec:disable G115 -- we are definitely fine with limiting the value range here
		int32(height), //gosec:disable G115 -- we are definitely fine with limiting the value range here
	)
}
