package painter

import (
	"testing"

	"github.com/go-text/typesetting/language"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/internal/cache"
	"fyne.io/fyne/v2/theme"
)

type scopeFontTheme struct {
	fyne.Theme
	font fyne.Resource
}

func (f scopeFontTheme) Font(fyne.TextStyle) fyne.Resource { return f.font }

// newResourceTheme builds a new resource on every Font call, as a theme loading its font on demand does.
type newResourceTheme struct {
	fyne.Theme
	calls *int
}

func (n newResourceTheme) Font(fyne.TextStyle) fyne.Resource {
	*n.calls++
	return fyne.NewStaticResource("loaded.ttf", theme.DefaultTextFont().Content())
}

func TestCachedFontFace_ReusesLocaleAcrossStylesAndScopes(t *testing.T) {
	useHanFonts(t)
	ClearFontCache()
	t.Cleanup(ClearFontCache)
	require.False(t, fontLangLoaded)

	regular := CachedFontFace(fyne.TextStyle{}, nil, nil)
	require.True(t, fontLangLoaded)
	systemLang := fontLang

	// Use a different valid language to detect when a lookup overwrites the cache.
	cached, _ := language.NewLangID("ja")
	if cached == systemLang {
		cached, _ = language.NewLangID("en")
	}
	fontLang = cached
	bold := CachedFontFace(fyne.TextStyle{Bold: true}, nil, nil)
	require.NotSame(t, regular, bold)
	assert.Equal(t, cached, fontLang)

	text := canvas.NewText("text", nil)
	scope := cache.OverrideTheme(text, theme.DefaultTheme())
	scoped := CachedFontFace(fyne.TextStyle{}, nil, text)
	require.NotSame(t, regular, scoped)
	rescope(text, theme.DefaultTheme(), scope)
	require.NotSame(t, scoped, CachedFontFace(fyne.TextStyle{}, nil, text))
	assert.Equal(t, cached, fontLang)

	ClearFontCache()
	require.False(t, fontLangLoaded)
	CachedFontFace(fyne.TextStyle{}, nil, nil)
	require.True(t, fontLangLoaded)
	assert.Equal(t, systemLang, fontLang)
}

func TestCachedFontFace_OverrideScopesShareFaces(t *testing.T) {
	ClearFontCache()
	CachedFontFace(fyne.TextStyle{}, nil, canvas.NewText("app", nil))
	parsed := mapLength(&parsedFonts)

	a, b := canvas.NewText("a", nil), canvas.NewText("b", nil)
	cache.OverrideTheme(a, scopeFontTheme{theme.DefaultTheme(), theme.DefaultTextFont()})
	cache.OverrideTheme(b, scopeFontTheme{theme.DefaultTheme(), theme.DefaultTextFont()})
	CachedFontFace(fyne.TextStyle{}, nil, a)
	CachedFontFace(fyne.TextStyle{}, nil, b)

	assert.Equal(t, parsed, mapLength(&parsedFonts))
}

func TestCachedFontFace_RefreshedOverrideFreesOldFaces(t *testing.T) {
	ClearFontCache()
	text := canvas.NewText("text", nil)
	th := scopeFontTheme{theme.DefaultTheme(), theme.DefaultTextFont()}
	scope := cache.OverrideTheme(text, th)
	CachedFontFace(fyne.TextStyle{Bold: true}, nil, text)
	entries := mapLength(&fontCache)

	for range 50 {
		scope = rescope(text, th, scope)
		CachedFontFace(fyne.TextStyle{Bold: true}, nil, text)
	}
	assert.Equal(t, entries, mapLength(&fontCache))
}

func TestCachedFontFace_ThemeWithNewResourcePerCall(t *testing.T) {
	ClearFontCache()
	calls := 0
	text := canvas.NewText("text", nil)
	th := newResourceTheme{theme.DefaultTheme(), &calls}
	scope := cache.OverrideTheme(text, th)

	first := CachedFontFace(fyne.TextStyle{}, nil, text)
	for range 100 {
		assert.Same(t, first, CachedFontFace(fyne.TextStyle{}, nil, text))
	}
	assert.Equal(t, 1, calls)

	entries, parsed := mapLength(&fontCache), mapLength(&parsedFonts)
	for range 50 {
		scope = rescope(text, th, scope)
		CachedFontFace(fyne.TextStyle{}, nil, text)
	}
	assert.Equal(t, entries, mapLength(&fontCache))
	assert.Equal(t, parsed, mapLength(&parsedFonts))
}

func TestCachedFontFace_RefreshedOverrideReusesParsedFonts(t *testing.T) {
	ClearFontCache()
	text := canvas.NewText("text", nil)
	th := scopeFontTheme{theme.DefaultTheme(), theme.DefaultTextFont()}
	scope := cache.OverrideTheme(text, th)
	first := CachedFontFace(fyne.TextStyle{}, nil, text).Fonts.(*dynamicFontMap)

	rescope(text, th, scope)
	refreshed := CachedFontFace(fyne.TextStyle{}, nil, text).Fonts.(*dynamicFontMap)
	require.NotSame(t, first, refreshed)
	for i, face := range first.faces {
		assert.True(t, face.Font == refreshed.faces[i].Font, "font %d was parsed again", i)
	}
}

func TestReleaseFontScope_DropsShapedStrings(t *testing.T) {
	ClearFontCache()
	text := canvas.NewText("text", nil)
	scope := cache.OverrideTheme(text, scopeFontTheme{theme.DefaultTheme(), theme.DefaultTextFont()})
	scoped := CachedFontFace(fyne.TextStyle{}, nil, text)
	app := CachedFontFace(fyne.TextStyle{}, nil, nil)
	MeasureString(scoped.Fonts, "scoped", 14, fyne.TextStyle{})
	MeasureString(app.Fonts, "app", 14, fyne.TextStyle{})
	require.Len(t, shapeCache, 2)

	ReleaseFontScope(scope)
	assert.Len(t, shapeCache, 1)
	assert.Contains(t, shapeCache, shapeKey{text: "app", faces: app.Fonts.(*dynamicFontMap), size: float32ToFixed266(14)})
}

// rescope does what ThemeOverride does on each Refresh.
func rescope(o fyne.CanvasObject, th fyne.Theme, old string) string {
	scope := cache.OverrideTheme(o, th)
	ReleaseFontScope(old)
	return scope
}

func mapLength[K comparable, V any](m interface{ Range(func(K, V) bool) }) (n int) {
	m.Range(func(K, V) bool { n++; return true })
	return n
}
