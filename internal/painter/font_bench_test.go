package painter

import (
	"testing"

	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/internal/cache"
	"fyne.io/fyne/v2/theme"
)

// Warm up the system font map so the benchmark measures repeated lookups.
func BenchmarkLookupLangFont(b *testing.B) {
	aspect := font.Aspect{Style: font.StyleNormal}
	lookupLangFont(fontscan.SansSerif, aspect)
	if fm == nil {
		b.Skip("system font map unavailable")
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		lookupLangFont(fontscan.SansSerif, aspect)
	}
}

// Each refresh replaces the scope even when the theme uses the same font.
func BenchmarkCachedFontFace_RefreshedOverride(b *testing.B) {
	text := canvas.NewText("text", nil)
	th := theme.DefaultTheme()
	scope := cache.OverrideTheme(text, th)
	style := fyne.TextStyle{}
	CachedFontFace(style, nil, text)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		scope = rescope(text, th, scope)
		CachedFontFace(style, nil, text)
	}
	b.StopTimer()
	ReleaseFontScope(scope)
}
