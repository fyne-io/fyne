package dialog

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	intdriver "fyne.io/fyne/v2/internal/driver"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type nativeShareWindow struct {
	fyne.Window

	accept  bool
	content fyne.ShareContent
	pos     fyne.Position
	size    fyne.Size
	calls   int
}

func (n *nativeShareWindow) ShowNativeShare(content fyne.ShareContent, pos fyne.Position, size fyne.Size) bool {
	n.calls++
	n.content = content
	n.pos = pos
	n.size = size
	return n.accept
}

func shareButtons(w fyne.Window) map[string]*widget.Button {
	found := map[string]*widget.Button{}
	top := w.Canvas().Overlays().Top()
	if top == nil {
		return found
	}

	intdriver.WalkVisibleObjectTree(top, func(o fyne.CanvasObject, _, _ fyne.Position, _ fyne.Size) bool {
		if b, ok := o.(*widget.Button); ok {
			found[b.Text] = b
		}
		return false
	}, nil)
	return found
}

func TestShowShare_Empty(t *testing.T) {
	test.NewTempApp(t)
	w := test.NewTempWindow(t, widget.NewLabel("Content"))

	ShowShare(fyne.ShareContent{Title: "Only a title"}, w)
	assert.Nil(t, w.Canvas().Overlays().Top())
}

func TestShowShare_Fallback(t *testing.T) {
	a := test.NewTempApp(t)
	w := test.NewTempWindow(t, widget.NewLabel("Content"))
	w.Resize(fyne.NewSize(300, 300))
	link, err := url.Parse("https://fyne.io/")
	require.NoError(t, err)

	ShowShare(fyne.ShareContent{Text: "Hello"}, w)
	buttons := shareButtons(w)
	assert.Contains(t, buttons, "Copy Text")
	assert.NotContains(t, buttons, "Copy Link")
	assert.Contains(t, buttons, "Send Email")
	test.Tap(buttons["Cancel"])
	assert.Nil(t, w.Canvas().Overlays().Top())

	ShowShare(fyne.ShareContent{Text: "Hello", URL: link}, w)
	buttons = shareButtons(w)
	require.Contains(t, buttons, "Copy Link")
	// wider than the content asks for, but limited by the 300 wide window
	assert.Greater(t, buttons["Copy Link"].Size().Width, buttons["Copy Link"].MinSize().Width)
	assert.Less(t, buttons["Copy Link"].Size().Width, float32(300))
	test.Tap(buttons["Copy Link"])
	assert.Equal(t, "https://fyne.io/", a.Clipboard().Content())
	assert.Nil(t, w.Canvas().Overlays().Top())

	ShowShare(fyne.ShareContent{Text: "Hello", URL: link}, w)
	test.Tap(shareButtons(w)["Copy Text"])
	assert.Equal(t, "Hello", a.Clipboard().Content())
}

func TestShowShare_Native(t *testing.T) {
	test.NewTempApp(t)
	w := &nativeShareWindow{Window: test.NewTempWindow(t, widget.NewLabel("Content")), accept: true}
	w.Resize(fyne.NewSize(300, 200))

	ShowShare(fyne.ShareContent{Text: "Hello"}, w)
	assert.Equal(t, 1, w.calls)
	assert.Equal(t, "Hello", w.content.Text)
	assert.Equal(t, fyne.NewPos(150, 100), w.pos)
	assert.Nil(t, w.Canvas().Overlays().Top())

	w.accept = false
	ShowShare(fyne.ShareContent{Text: "Hello"}, w)
	assert.Equal(t, 2, w.calls)
	assert.NotNil(t, w.Canvas().Overlays().Top())
}

func TestShareDialog_SetAnchor(t *testing.T) {
	test.NewTempApp(t)
	button := widget.NewButton("Share", nil)
	w := &nativeShareWindow{Window: test.NewTempWindow(t, button), accept: true}
	w.Resize(fyne.NewSize(300, 200))

	d := NewShare(fyne.ShareContent{Text: "Hello"}, w)
	d.SetAnchor(button)
	d.Show()
	assert.Equal(t, fyne.CurrentApp().Driver().AbsolutePositionForObject(button), w.pos)
	assert.Equal(t, button.Size(), w.size)
}

func TestShareMailURL(t *testing.T) {
	link, err := url.Parse("https://fyne.io/?a=b&c=d")
	require.NoError(t, err)

	mail := shareMailURL(fyne.ShareContent{Title: "A & B", Text: "Hello there", URL: link})
	assert.Equal(t, "mailto:?subject=A%20%26%20B&body=Hello%20there%0Ahttps%3A%2F%2Ffyne.io%2F%3Fa%3Db%26c%3Dd", mail.String())

	mail = shareMailURL(fyne.ShareContent{Text: "1+1"})
	assert.Equal(t, "mailto:?body=1%2B1", mail.String())
}

func TestShowShare_FallbackFiles(t *testing.T) {
	test.NewTempApp(t)
	w := test.NewTempWindow(t, widget.NewLabel("Content"))
	w.Resize(fyne.NewSize(400, 400))
	one := storage.NewFileURI("/tmp/one.txt")
	two := storage.NewFileURI("/tmp/two.txt")

	ShowShare(fyne.ShareContent{Files: []fyne.URI{one}}, w)
	buttons := shareButtons(w)
	assert.Contains(t, buttons, "Save As")
	assert.NotContains(t, buttons, "Save to Folder")
	assert.NotContains(t, buttons, "Copy Text")
	assert.NotContains(t, buttons, "Copy Link")
	test.Tap(buttons["Cancel"])

	ShowShare(fyne.ShareContent{Text: "Hello", Files: []fyne.URI{one, two}}, w)
	buttons = shareButtons(w)
	assert.Contains(t, buttons, "Save to Folder")
	assert.NotContains(t, buttons, "Save As")
	assert.NotContains(t, buttons, "Open With")
	assert.Contains(t, buttons, "Copy Text")
}

func TestSaveShareFile(t *testing.T) {
	test.NewTempApp(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "source.txt")
	require.NoError(t, os.WriteFile(source, []byte("shared"), 0o600))
	target := t.TempDir()
	list, err := storage.ListerForURI(storage.NewFileURI(target))
	require.NoError(t, err)

	require.NoError(t, saveShareFile(storage.NewFileURI(source), list))
	content, err := os.ReadFile(filepath.Join(target, "source.txt"))
	require.NoError(t, err)
	assert.Equal(t, "shared", string(content))

	assert.Error(t, saveShareFile(storage.NewFileURI(filepath.Join(dir, "missing.txt")), list))
	assert.NoFileExists(t, filepath.Join(target, "missing.txt"))
}
