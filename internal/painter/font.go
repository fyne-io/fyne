package painter

import (
	"bytes"
	"hash/maphash"
	"image/color"
	"image/draw"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"github.com/go-text/render"
	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/math/fixed"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/async"
	"fyne.io/fyne/v2/internal/cache"
	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/theme"
)

const (
	// DefaultTabWidth is the default width in spaces
	DefaultTabWidth               = 4
	UnderlineOffsetFromBaseline   = 2
	StrikethroughToBaselineFactor = 0.75

	fontTabSpaceSize = 10
	replacementChar  = 0xfffd // that’s '�'

	// emojiVariationSelector (VS16) asks for the preceding rune to be presented as emoji rather than text.
	emojiVariationSelector = '\uFE0F'
	// keycapMark encloses the preceding rune in a key, as in "0️⃣".
	keycapMark = '\u20E3'
)

var (
	fm           *fontscan.FontMap
	fontScanLock sync.Mutex
	loaded       bool
)

var (
	shaper              = &shaping.HarfbuzzShaper{}
	fontCacheGeneration atomic.Uint64
)

func loadMap() {
	loaded = true

	fm = fontscan.NewFontMap(noopLogger{})
	err := loadSystemFonts(fm)
	if err != nil {
		fm = nil // just don't fallback
	}
}

func lookupLangFont(family string, aspect font.Aspect) *font.Face {
	fontScanLock.Lock()
	defer fontScanLock.Unlock()

	if !loaded {
		loadMap()
	}
	if fm == nil {
		return nil
	}

	fm.SetQuery(fontscan.Query{Families: []string{family}, Aspect: aspect})
	l, _ := language.NewLangID(language.NewLanguage(lang.SystemLocale().LanguageString()))
	return fm.ResolveFaceForLang(l)
}

func lookupRuneFont(r rune, family string, aspect font.Aspect) *font.Face {
	fontScanLock.Lock()
	defer fontScanLock.Unlock()

	if !loaded {
		loadMap()
	}
	if fm == nil {
		return nil
	}

	fm.SetQuery(fontscan.Query{Families: []string{family}, Aspect: aspect})
	fm.SetScript(language.LookupScript(r))
	return fm.ResolveFace(r)
}

func lookupFaces(t, fallback fyne.Resource, additional []fyne.Resource, family string, style fyne.TextStyle) (faces *dynamicFontMap) {
	f1 := loadMeasureFont(t)
	if t == fallback {
		faces = &dynamicFontMap{family: family, faces: []*font.Face{f1}}
	} else {
		f2 := loadMeasureFont(fallback)
		faces = &dynamicFontMap{family: family, faces: []*font.Face{f1, f2}}
	}

	aspect := font.Aspect{Style: font.StyleNormal}
	if style.Italic {
		aspect.Style = font.StyleItalic
	}
	if style.Bold {
		aspect.Weight = font.WeightBold
	}

	for _, added := range additional {
		faces.addFace(loadMeasureFont(added))
	}

	local := lookupLangFont(family, aspect)
	if local != nil {
		faces.addFace(local)
	}
	faces.fixed = len(faces.faces)

	return faces
}

// CachedFontFace returns a Font face held in memory. These are loaded from the current theme.
func CachedFontFace(style fyne.TextStyle, source fyne.Resource, o fyne.CanvasObject) *FontCacheItem {
	if source != nil {
		val, ok := fontCustomCache.Load(source)
		if !ok {
			face := loadMeasureFont(source)
			if face == nil {
				face = loadMeasureFont(theme.TextFont())
			}
			faces := &dynamicFontMap{family: source.Name(), faces: []*font.Face{face}, fixed: 1}

			val = &FontCacheItem{Fonts: faces}
			fontCustomCache.Store(source, val)
		}
		return val
	}

	id := cacheID{style: style}
	if o != nil { // for overridden themes get the cache key right
		id.scope = cache.WidgetScopeID(o)
	}

	val, ok := fontCache.Load(id)
	if !ok {
		th := theme.CurrentForWidget(o)
		font1 := th.Font(style)
		var faces *dynamicFontMap

		// Skip any nil fallback fonts — they can be nil when built with
		// -tags no_emoji, and the lookupFaces loop expects non-nil entries.
		var fallbacks []fyne.Resource
		if emoji := theme.DefaultEmojiFont(); emoji != nil { // TODO only one emoji - maybe others too
			fallbacks = append(fallbacks, emoji)
		}
		fallbacks = append(fallbacks, theme.DefaultSymbolFont())
		switch {
		case style.Monospace:
			faces = lookupFaces(font1, theme.DefaultTextMonospaceFont(), fallbacks, fontscan.Monospace, style)
		case style.Bold:
			if style.Italic {
				faces = lookupFaces(font1, theme.DefaultTextBoldItalicFont(), fallbacks, fontscan.SansSerif, style)
			} else {
				faces = lookupFaces(font1, theme.DefaultTextBoldFont(), fallbacks, fontscan.SansSerif, style)
			}
		case style.Italic:
			faces = lookupFaces(font1, theme.DefaultTextItalicFont(), fallbacks, fontscan.SansSerif, style)
		case style.Symbol:
			th := theme.SymbolFont()
			fallback := theme.DefaultSymbolFont()
			f1 := loadMeasureFont(th)

			if th == fallback {
				faces = &dynamicFontMap{family: fontscan.SansSerif, faces: []*font.Face{f1}, fixed: 1}
			} else {
				f2 := loadMeasureFont(fallback)
				faces = &dynamicFontMap{family: fontscan.SansSerif, faces: []*font.Face{f1, f2}, fixed: 2}
			}
		default:
			faces = lookupFaces(font1, theme.DefaultTextFont(), fallbacks, fontscan.SansSerif, style)
		}

		val = &FontCacheItem{Fonts: faces}
		fontCache.Store(id, val)
	}

	return val
}

// ClearFontCache is used to remove cached fonts in the case that we wish to re-load Font faces
func ClearFontCache() {
	fontCacheGeneration.Add(1)
	fontCache.Clear()
	fontCustomCache.Clear()
	parsedFonts.Clear()

	runBufferMut.Lock()
	clear(shapeCache)
	shaper = &shaping.HarfbuzzShaper{}
	runBufferMut.Unlock()
}

// ReleaseFontScope drops the faces cached for a theme scope that is no longer in use,
// and the strings shaped with them.
func ReleaseFontScope(scope string) {
	if scope == "" {
		return
	}
	var released []*dynamicFontMap
	fontCache.Range(func(id cacheID, item *FontCacheItem) bool {
		if id.scope == scope {
			fontCache.Delete(id)
			if faces, ok := item.Fonts.(*dynamicFontMap); ok {
				released = append(released, faces)
			}
		}
		return true
	})
	if len(released) == 0 {
		return
	}

	runBufferMut.Lock()
	maps.DeleteFunc(shapeCache, func(key shapeKey, _ *shapedString) bool {
		return slices.Contains(released, key.faces)
	})
	runBufferMut.Unlock()
}

// DrawString draws a string into an image.
func DrawString(dst draw.Image, s string, c color.Color, f shaping.Fontmap, fontSize, scale float32, style fyne.TextStyle) {
	DrawStringOffset(dst, s, c, f, fontSize, scale, style, 0)
}

// DrawStringOffset draws a string shifted left by the specified pixel offset.
func DrawStringOffset(dst draw.Image, s string, c color.Color, f shaping.Fontmap, fontSize, scale float32, style fyne.TextStyle, offset int) {
	reqColor := color.NRGBAModel.Convert(c).(color.NRGBA)
	isGrayscale := reqColor.R == reqColor.G && reqColor.G == reqColor.B

	target := dst
	if isGrayscale && reqColor.A > 0 {
		target = &desaturatingImage{Image: dst}
	}

	r := render.Renderer{
		FontSize: fontSize,
		PixScale: scale,
		Color:    c,
	}
	// we do not support newlines in string primitive yet, but the go-text now cuts the run
	s = strings.ReplaceAll(s, "\n", string([]rune{replacementChar}))

	advance := float32(0)
	walkString(f, s, float32ToFixed266(fontSize), style, &advance, scale, func(run shaping.Output, x, y float32) {
		yPix := int(math.Ceil(float64(y)))
		if len(run.Glyphs) == 1 && run.Glyphs[0].GlyphID == 0 {
			r.DrawStringAt(string([]rune{replacementChar}), target, int(x)-offset, yPix, f.ResolveFace(replacementChar))
			return
		}

		r.DrawShapedRunAt(run, target, int(x)-offset, yPix)
	})
}
	

// PlacedGlyph is one shaped glyph together with the position DrawString would
// have rasterised it at, in destination pixels.
type PlacedGlyph struct {
	Glyph shaping.Glyph
	Face  *font.Face
	// X is the pen position, Y the baseline shared by every glyph in the string.
	X, Y float32
}

// WalkGlyphs shapes s exactly as DrawString does and reports each glyph with the
// position it would be drawn at, so a caller can rasterise and cache glyphs
// individually instead of taking a bitmap of the whole run.
//
// Glyph ID 0 is reported as-is. DrawString substitutes the replacement character
// from another face for those, which this deliberately does not do: a caller that
// cannot draw a notdef should fall back to DrawString for the whole string rather
// than have this grow a second shaping path.
func WalkGlyphs(f shaping.Fontmap, s string, fontSize, scale float32, style fyne.TextStyle, cb func(PlacedGlyph)) {
	advance := float32(0)
	walkString(f, s, float32ToFixed266(fontSize), style, &advance, scale, func(run shaping.Output, x, y float32) {
		// The truncation of x and the ceiling of y mirror DrawStringOffset and
		// DrawShapedRunAt; glyphs have to land on the same pixels either way or
		// the two paths would disagree about where a string sits.
		penX := float32(int(x))
		baseline := float32(math.Ceil(float64(y)))
		for _, g := range run.Glyphs {
			cb(PlacedGlyph{
				Glyph: g,
				Face:  run.Face,
				X:     penX + fixed266ToFloat32(g.XOffset)*scale,
				Y:     baseline - fixed266ToFloat32(g.YOffset)*scale,
			})
			penX += fixed266ToFloat32(g.Advance) * scale
		}
	})
}

// RasteriseGlyph draws a single glyph into dst at the given pen position and
// baseline, using the same renderer settings as DrawString. subX shifts the
// glyph a fraction of a pixel right of x, which is how a cached bitmap carries
// the sub-pixel part of a pen position that its quad cannot.
func RasteriseGlyph(dst draw.Image, g PlacedGlyph, c color.Color, fontSize, scale float32, x, y int, subX float32) {
	r := render.Renderer{FontSize: fontSize, PixScale: scale, Color: c}
	run := shaping.Output{Face: g.Face, Glyphs: []shaping.Glyph{g.Glyph}}
	// The shaped XOffset/YOffset are already folded into the caller's x/y, so
	// they are replaced rather than applied a second time. DrawShapedRunAt scales
	// XOffset by the pixel scale, hence the division.
	run.Glyphs[0].XOffset, run.Glyphs[0].YOffset = float32ToFixed266(subX/scale), 0
	r.DrawShapedRunAt(run, dst, x, y)
}

// loadMeasureFont returns a new face for the font, which callers may use
// without locking. Faces are not safe for concurrent use, but the parsed Font
// they share is, so the parse is reused.
func loadMeasureFont(data fyne.Resource) *font.Face {
	content := data.Content()
	// Keyed by content, as a theme may return a new resource for the same font on each call.
	key := maphash.Bytes(parsedFontSeed, content)
	if ft, ok := parsedFonts.Load(key); ok {
		return font.NewFace(ft)
	}
	loaded, err := font.ParseTTF(bytes.NewReader(content))
	if err != nil {
		fyne.LogError("font load error", err)
		return nil
	}
	parsedFonts.Store(key, loaded.Font)
	return loaded
}

// MeasureString returns how far dot would advance by drawing s with f.
// Tabs are translated into a dot location change.
func MeasureString(f shaping.Fontmap, s string, textSize float32, style fyne.TextStyle) (size fyne.Size, advance float32) {
	// we do not support newlines in string primitive yet, but the go-text now cuts the run
	s = strings.ReplaceAll(s, "\n", string([]rune{replacementChar}))
	return walkString(f, s, float32ToFixed266(textSize), style, &advance, 1, func(shaping.Output, float32, float32) {})
}

// RenderedTextSize looks up how big a string would be if drawn on screen.
// It also returns the distance from top to the text baseline.
func RenderedTextSize(text string, fontSize float32, style fyne.TextStyle, source fyne.Resource) (size fyne.Size, baseline float32) {
	return RenderedTextSizeFor(nil, text, fontSize, style, source)
}

// RenderedTextSizeFor measures text in the fonts of the theme scope o is in.
func RenderedTextSizeFor(o fyne.CanvasObject, text string, fontSize float32, style fyne.TextStyle, source fyne.Resource) (size fyne.Size, baseline float32) {
	scope := ""
	if o != nil {
		scope = cache.WidgetScopeID(o)
	}
	size, base := cache.GetFontMetrics(text, fontSize, style, source, scope)
	if base != 0 {
		return size, base
	}

	size, base = measureText(text, fontSize, style, source, o)
	cache.SetFontMetrics(text, fontSize, style, source, scope, size, base)
	return size, base
}

func fixed266ToFloat32(i fixed.Int26_6) float32 {
	return float32(float64(i) / (1 << 6))
}

func float32ToFixed266(f float32) fixed.Int26_6 {
	return fixed.Int26_6(float64(f) * (1 << 6))
}

func measureText(text string, fontSize float32, style fyne.TextStyle, source fyne.Resource, o fyne.CanvasObject) (fyne.Size, float32) {
	face := CachedFontFace(style, source, o)
	return MeasureString(face.Fonts, text, fontSize, style)
}

func tabStop(spacew, x float32, tabWidth int) float32 {
	if tabWidth <= 0 {
		tabWidth = DefaultTabWidth
	}

	tabw := spacew * float32(tabWidth)
	tabs, _ := math.Modf(float64((x + tabw) / tabw))
	return tabw * float32(tabs)
}

type shapedRun struct {
	out shaping.Output
	x   float32
}

// shapedString is what the shaper made of one string: a space, which sets the
// tab width and line metrics, then the string's runs in order with the tab
// stops between them. Shaping depends on the font size alone, not the scale, so
// measuring a string and drawing it share one.
type shapedString struct {
	space shaping.Output
	steps []shapeStep
}

// shapeStep is one shaped run, or a tab stop when tab is set.
type shapeStep struct {
	out shaping.Output
	tab bool
}

type shapeKey struct {
	text  string
	faces *dynamicFontMap
	size  fixed.Int26_6
}

// shapeCacheMax caps the shaped string cache. A string is needed only until it
// has been measured and drawn, and labels that churn make new ones without end,
// so past the cap the cache is emptied and refills from the strings in use.
// 4096 strings of a dozen glyphs is about 4MB.
const shapeCacheMax = 4096

var (
	runBuffer []shapedRun
	// shapeCache holds strings shaped for measuring until they are drawn, and
	// the other way round.
	shapeCache = make(map[shapeKey]*shapedString)
	// runBufferMut guards runBuffer, shapeCache and the shared shaper.
	runBufferMut async.Mutex
)

// walkString shapes s and invokes cb once per shaped run, in left-to-right order.
// All runs share a single ascent (the max ascent of any run in the string), so that
// runs shaped in different fallback fonts (e.g. mixed-script or emoji + text)
// still align on a common baseline
func walkString(faces shaping.Fontmap, s string, textSize fixed.Int26_6, style fyne.TextStyle, advance *float32, scale float32,
	cb func(run shaping.Output, x, y float32),
) (size fyne.Size, base float32) {
	s = strings.ReplaceAll(s, "\r", "")

	runBufferMut.Lock()
	defer runBufferMut.Unlock()
	shaped := shapeString(faces, s, textSize)

	x := float32(0)
	spacew := scale * fontTabSpaceSize
	if style.Monospace {
		spacew = scale * fixed266ToFloat32(shaped.space.Advance)
	}

	maxAscent := fixed.Int26_6(0)
	collect := func(run shaping.Output, runX float32) {
		if run.LineBounds.Ascent > maxAscent {
			maxAscent = run.LineBounds.Ascent
		}
		runBuffer = append(runBuffer, shapedRun{out: run, x: runX})
	}
	for _, step := range shaped.steps {
		if step.tab {
			x = tabStop(spacew, x, style.TabWidth)
		} else {
			x = layoutRun(step.out, x, scale, collect)
		}
	}

	y := fixed266ToFloat32(maxAscent) * scale
	for _, run := range runBuffer {
		cb(run.out, run.x, y)
	}
	clear(runBuffer)
	runBuffer = runBuffer[:0]

	*advance = x
	return fyne.NewSize(*advance, fixed266ToFloat32(shaped.space.LineBounds.LineThickness())),
		fixed266ToFloat32(shaped.space.LineBounds.Ascent)
}

// shapeString returns s shaped in faces at textSize, from the cache when it has
// been shaped already. Only the painter's own font maps are cached: they are
// what every caller but tests pass, and comparable.
func shapeString(faces shaping.Fontmap, s string, textSize fixed.Int26_6) *shapedString {
	key := shapeKey{text: s, size: textSize}
	key.faces, _ = faces.(*dynamicFontMap)
	if key.faces != nil {
		if shaped, ok := shapeCache[key]; ok {
			return shaped
		}
	}

	runes := []rune(s)
	if key.faces != nil {
		faces = key.faces.pinCJK(runes)
	}

	in := shaping.Input{
		Text:      []rune{' '},
		RunStart:  0,
		RunEnd:    1,
		Direction: di.DirectionLTR,
		Face:      faces.ResolveFace(' '),
		Size:      textSize,
	}
	shaped := &shapedString{space: shaper.Shape(in)}

	in.Text = runes
	in.RunStart = 0
	in.RunEnd = len(runes)
	segmenter := &shaping.Segmenter{}
	for _, in := range splitEmojiSequences(in, faces, segmenter) {
		inEnd := in.RunEnd

		pending := false
		for i, r := range in.Text[in.RunStart:in.RunEnd] {
			if r == '\t' {
				if pending {
					in.RunEnd = i
					shaped.steps = append(shaped.steps, shapeStep{out: shaper.Shape(in)})
				}
				shaped.steps = append(shaped.steps, shapeStep{tab: true})

				in.RunStart = i + 1
				in.RunEnd = inEnd
				pending = false
			} else {
				pending = true
			}
		}

		shaped.steps = append(shaped.steps, shapeStep{out: shaper.Shape(in)})
	}

	// DrawString puts the replacement character in place of a glyph the font does
	// not have, so such a glyph has to take up the width of that character.
	replacementWidth := fixed.I(0)
	for _, step := range shaped.steps {
		for i := range step.out.Glyphs {
			if step.out.Glyphs[i].GlyphID != 0 {
				continue
			}
			if replacementWidth == 0 {
				in.Text = []rune{replacementChar}
				in.RunEnd = 1
				in.Face = faces.ResolveFace(replacementChar)
				replacementWidth = shaper.Shape(in).Advance
			}
			step.out.Glyphs[i].Advance = replacementWidth
		}
	}

	if key.faces != nil {
		if len(shapeCache) >= shapeCacheMax {
			clear(shapeCache)
		}
		shapeCache[key] = shaped
	}
	return shaped
}

// layoutRun places one shaped run with its pen at x, splitting out glyphs the
// font did not have so each can be drawn on its own, and returns the pen
// position after it.
func layoutRun(out shaping.Output, x, scale float32, cb func(shaping.Output, float32)) float32 {
	glyphs := out.Glyphs
	start := 0
	adv := fixed.I(0)
	for i, g := range out.Glyphs {
		if g.GlyphID == 0 {
			if start < i {
				out.Glyphs = glyphs[start:i]
				cb(out, x)
				x += fixed266ToFloat32(adv) * scale
			}

			out.Glyphs = glyphs[i : i+1]
			cb(out, x)
			x += fixed266ToFloat32(glyphs[i].Advance) * scale

			adv = 0
			start = i + 1
			continue
		}
		adv += g.Advance
	}

	if start < len(glyphs) {
		out.Glyphs = glyphs[start:]
		cb(out, x)
		x += fixed266ToFloat32(adv) * scale
		adv = 0
	}
	return x + fixed266ToFloat32(adv)*scale
}

// splitEmojiSequences segments in for the shaper, keeping any emoji sequence
// whole in a single face.
func splitEmojiSequences(in shaping.Input, faces shaping.Fontmap, seg *shaping.Segmenter) []shaping.Input {
	if !slices.Contains(in.Text[in.RunStart:in.RunEnd], emojiVariationSelector) {
		return seg.Split(in, faces) // by far the common case, split in one pass
	}

	var out []shaping.Input
	start := in.RunStart
	for i := start; i < in.RunEnd; {
		var face *font.Face
		length := emojiSequenceLen(in.Text, i, in.RunEnd)
		if length > 0 {
			face = resolveSequence(faces, in.Text[i:i+length])
		}
		if face == nil { // no sequence here, or none that one face draws better
			i++
			continue
		}

		if i > start {
			out = appendSplit(out, in, start, i, faces, seg)
		}
		out = appendSplit(out, in, i, i+length, fixedFontMap{face: face}, seg)

		i += length
		start = i
	}
	if start < in.RunEnd {
		out = appendSplit(out, in, start, in.RunEnd, faces, seg)
	}
	return out
}

// appendSplit segments the runes of in between start and end and adds the runs
// to out. They have to be copied out because seg reuses its buffers between
// calls.
func appendSplit(out []shaping.Input, in shaping.Input, start, end int, faces shaping.Fontmap,
	seg *shaping.Segmenter,
) []shaping.Input {
	in.RunStart, in.RunEnd = start, end
	return append(out, seg.Split(in, faces)...)
}

// emojiSequenceLen returns the length of the emoji sequence starting at index i,
// or 0 if none starts there. A sequence is a base rune and the variation
// selector asking for emoji presentation, plus the enclosing mark of a keycap.
func emojiSequenceLen(text []rune, i, end int) int {
	if i+1 >= end || text[i+1] != emojiVariationSelector {
		return 0
	}
	if i+2 < end && text[i+2] == keycapMark {
		return 3
	}
	return 2
}

// resolveSequence returns the one face to shape a whole emoji sequence in, or
// nil to leave the choice to the segmenter.
func resolveSequence(faces shaping.Fontmap, seq []rune) *font.Face {
	var candidates []*font.Face
	torn := false
	for _, r := range seq {
		if r == emojiVariationSelector {
			continue // ignorable, so the segmenter never asks for a face for it
		}

		face := faces.ResolveFace(r)
		if len(candidates) > 0 && face != candidates[0] {
			torn = true
		}
		candidates = append(candidates, face)
	}
	if !torn {
		return nil
	}

	for _, face := range candidates {
		if coversSequence(face, seq) {
			return face
		}
	}
	return nil
}

// coversSequence reports whether one face has a glyph for every rune of seq.
func coversSequence(face *font.Face, seq []rune) bool {
	for _, r := range seq {
		if _, ok := face.NominalGlyph(r); !ok {
			return false
		}
	}
	return true
}

// fixedFontMap is a [shaping.Fontmap] that answers with a single face, used to
// shape an emoji sequence whose face was already resolved as a whole.
type fixedFontMap struct {
	face *font.Face
}

func (f fixedFontMap) ResolveFace(rune) *font.Face {
	return f.face
}

// cjkFontMap is a [shaping.Fontmap] that draws CJK runes in one face.
type cjkFontMap struct {
	*dynamicFontMap
	cjk *font.Face
}

func (c cjkFontMap) ResolveFace(r rune) *font.Face {
	if isCJK(r) {
		return c.cjk
	}
	return c.dynamicFontMap.ResolveFace(r)
}

const (
	hangulJamoStart   = 0x1100 // the first CJK block, Hangul Jamo
	cjkSymbolsStart   = 0x3000
	cjkSymbolsEnd     = 0x303f
	fullwidthFormsLow = 0xff00
	fullwidthFormsHi  = 0xffef
)

// isCJK reports whether r is a Han, Hiragana, Katakana or Hangul letter, or CJK punctuation.
func isCJK(r rune) bool {
	if r < hangulJamoStart {
		return false
	}
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		r >= cjkSymbolsStart && r <= cjkSymbolsEnd || r >= fullwidthFormsLow && r <= fullwidthFormsHi
}

type FontCacheItem struct {
	Fonts shaping.Fontmap
}

type cacheID struct {
	style fyne.TextStyle
	scope string
}

var (
	fontCache       async.Map[cacheID, *FontCacheItem]
	fontCustomCache async.Map[fyne.Resource, *FontCacheItem] // for custom resources

	// parsedFonts holds each font resource parsed once. Every style's face list
	// includes the fallback and emoji fonts, and parsing the emoji font alone
	// takes several MB, so parsing per style multiplied that.
	parsedFonts    async.Map[uint64, *font.Font]
	parsedFontSeed = maphash.MakeSeed()
)

type noopLogger struct{}

func (noopLogger) Printf(string, ...any) {}

type dynamicFontMap struct {
	faces  []*font.Face
	family string
	fixed  int // how many of faces were set up with the map, before lookups added any
}

func (d *dynamicFontMap) ResolveFace(r rune) *font.Face {
	for _, f := range d.faces {
		if _, ok := f.NominalGlyph(r); ok {
			return f
		}
	}

	toAdd := lookupRuneFont(r, d.family, font.Aspect{})
	if toAdd != nil {
		d.addFace(toAdd)
		return toAdd
	}

	return d.faces[0]
}

// pinCJK returns the font map to shape text with. The CJK runes of text are
// resolved to a font each. If that gives more than one font, the map returned
// draws all of them with the first of those fonts that has every one of them,
// so a string is not split between fonts of different regional forms.
//
// d itself is returned, and each rune keeps the font it resolves to, if the
// runes come from one font, if one of them is drawn by a font set up with the
// map, or if no single font has them all. Runes that no font has are ignored.
func (d *dynamicFontMap) pinCJK(text []rune) shaping.Fontmap {
	var used []*font.Face
	var cjk []rune
	for _, r := range text {
		if !isCJK(r) {
			continue
		}

		face := d.ResolveFace(r)
		if _, ok := face.NominalGlyph(r); !ok {
			continue // no font draws it
		}
		if slices.Index(d.faces, face) < d.fixed {
			return d
		}
		if !slices.Contains(used, face) {
			used = append(used, face)
		}
		cjk = append(cjk, r)
	}
	if len(used) < 2 {
		return d
	}

	for _, face := range d.faces {
		if slices.Contains(used, face) && coversSequence(face, cjk) {
			return cjkFontMap{dynamicFontMap: d, cjk: face}
		}
	}
	return d
}

func (d *dynamicFontMap) addFace(f *font.Face) {
	d.faces = append(d.faces, f)
}

type desaturatingImage struct {
	draw.Image
}

func (d *desaturatingImage) Set(x, y int, c color.Color) {
	n := color.NRGBAModel.Convert(c).(color.NRGBA)
	lum := (299*uint32(n.R) + 587*uint32(n.G) + 114*uint32(n.B)) / 1000
	if lum > math.MaxUint8 {
		lum = math.MaxUint8
	}
	d.Image.Set(x, y, color.NRGBA{R: uint8(lum), G: uint8(lum), B: uint8(lum), A: n.A})
}
