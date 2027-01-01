package driver_test

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/driver"
	"fyne.io/fyne/v2/storage"
	_ "fyne.io/fyne/v2/test"
)

func TestShareText(t *testing.T) {
	link, err := url.Parse("https://fyne.io/")
	require.NoError(t, err)

	assert.Equal(t, "Hello", driver.ShareText(fyne.ShareContent{Text: "Hello"}))
	assert.Equal(t, "https://fyne.io/", driver.ShareText(fyne.ShareContent{URL: link}))
	assert.Equal(t, "Hello\nhttps://fyne.io/", driver.ShareText(fyne.ShareContent{Text: "Hello", URL: link}))
	assert.Empty(t, driver.ShareText(fyne.ShareContent{Title: "Title"}))
}

func TestShareHasContent(t *testing.T) {
	assert.False(t, driver.ShareHasContent(fyne.ShareContent{Title: "Title"}))
	assert.True(t, driver.ShareHasContent(fyne.ShareContent{Text: "Hello"}))
	assert.True(t, driver.ShareHasContent(fyne.ShareContent{URL: &url.URL{Scheme: "https", Host: "fyne.io"}}))
	assert.True(t, driver.ShareHasContent(fyne.ShareContent{Files: []fyne.URI{storage.NewFileURI("/tmp/a.txt")}}))
}

func TestShareFileMimeType(t *testing.T) {
	png := storage.NewFileURI("/tmp/a.png")
	jpg := storage.NewFileURI("/tmp/b.jpg")
	txt := storage.NewFileURI("/tmp/c.txt")

	assert.Equal(t, "*/*", driver.ShareFileMimeType(nil))
	assert.Equal(t, "image/png", driver.ShareFileMimeType([]fyne.URI{png}))
	assert.Equal(t, "image/png", driver.ShareFileMimeType([]fyne.URI{png, png}))
	assert.Equal(t, "image/*", driver.ShareFileMimeType([]fyne.URI{png, jpg}))
	assert.Equal(t, "*/*", driver.ShareFileMimeType([]fyne.URI{png, jpg, txt}))
}

func TestShareFilePaths(t *testing.T) {
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp) // windows
	source := filepath.Join(t.TempDir(), "note.txt")
	require.NoError(t, os.WriteFile(source, []byte("shared"), 0o600))
	files := []fyne.URI{storage.NewFileURI(source), storage.NewFileURI(source)}

	paths, err := driver.ShareFilePaths(files, false)
	require.NoError(t, err)
	assert.Equal(t, []string{source, source}, paths)
	assert.NoDirExists(t, filepath.Join(temp, driver.ShareFolderName))

	paths, err = driver.ShareFilePaths(files, true)
	require.NoError(t, err)
	require.Len(t, paths, 2)
	assert.NotEqual(t, paths[0], paths[1])
	for _, path := range paths {
		assert.False(t, filepath.IsAbs(path))
		assert.Equal(t, "note.txt", filepath.Base(path))

		content, err := os.ReadFile(filepath.Join(temp, driver.ShareFolderName, path))
		require.NoError(t, err)
		assert.Equal(t, "shared", string(content))
	}

	_, err = driver.ShareFilePaths([]fyne.URI{storage.NewFileURI(filepath.Join(temp, "missing.txt"))}, true)
	assert.Error(t, err)
}
