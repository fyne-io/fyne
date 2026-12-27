//go:build !ci && !test

package painter_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/painter"
)

func TestHangul(t *testing.T) {
	if !systemHasFontForHangul() {
		t.Skip("no system font with Hangul glyphs is installed")
	}

	got := painter.CachedFontFace(fyne.TextStyle{}, nil, nil)
	f := got.Fonts.ResolveFace('안')
	gid, ok := f.Cmap.Lookup('안')
	assert.True(t, ok)
	assert.NotZero(t, gid)
}

// systemHasFontForHangul reports whether fontconfig knows of a font for hangul.
// Where fontconfig is not available we assume the OS ships one, so the test still runs.
func systemHasFontForHangul() bool {
	_, err := exec.LookPath("fc-list")
	if err != nil {
		return true
	}

	out, err := exec.Command("fc-list", ":lang=ko").Output()
	if err != nil {
		return true
	}
	return strings.TrimSpace(string(out)) != ""
}
