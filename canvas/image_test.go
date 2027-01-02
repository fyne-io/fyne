package canvas_test

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/stretchr/testify/assert"
)

func TestImage_AlphaDefault(t *testing.T) {
	img := &canvas.Image{}

	assert.Equal(t, 1.0, img.Alpha())
}

func TestImage_TranslucencyDefault(t *testing.T) {
	img := &canvas.Image{}

	assert.Equal(t, 0.0, img.Translucency)
}

func TestImage_RefreshBlank(t *testing.T) {
	img := &canvas.Image{}
	img.Resize(fyne.NewSize(64, 64))
	img.Refresh()
	assert.Nil(t, img.Image)

	img.Resource = theme.HomeIcon()
	img.Refresh()
	assert.NotNil(t, img.Image)

	img.Image = nil
	img.Resource = nil
	img.Refresh()
	assert.Nil(t, img.Image)
}

func TestImage_MinSizeLoadsSourceOnce(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	dir := t.TempDir()
	img := canvas.NewImageFromFile(filepath.Join(dir, "missing.png"))
	for i := 0; i < 10; i++ {
		img.MinSize()
	}
	assert.Equal(t, 1, strings.Count(buf.String(), "Failed to load image"), buf.String())

	img.File = filepath.Join(dir, "other.png")
	for i := 0; i < 10; i++ {
		img.MinSize()
	}
	assert.Equal(t, 2, strings.Count(buf.String(), "Failed to load image"), buf.String())
}

func TestImage_RefreshRetriesFailedLoad(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	img := canvas.NewImageFromFile(filepath.Join(t.TempDir(), "missing.png"))
	for i := 0; i < 10; i++ {
		img.Refresh()
	}
	assert.Equal(t, 1, strings.Count(buf.String(), "Failed to load image"), buf.String())
}

func TestImage_LogsFailureOncePerSource(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	path := filepath.Join(t.TempDir(), "missing.png")
	for i := 0; i < 5; i++ {
		canvas.NewImageFromFile(path).Refresh()
	}
	assert.Equal(t, 1, strings.Count(buf.String(), "Failed to load image"), buf.String())
}

func TestImage_LogsFailureAgainAfterSuccess(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	dir := t.TempDir()
	path := filepath.Join(dir, "flaky.png")
	canvas.NewImageFromFile(path).Refresh()
	assert.Equal(t, 1, strings.Count(buf.String(), "Failed to load image"), buf.String())

	assert.NoError(t, os.WriteFile(path, readTestData(t, "../theme/icons/fyne.png"), 0o600))
	canvas.NewImageFromFile(path).Refresh()

	assert.NoError(t, os.Remove(path))
	canvas.NewImageFromFile(path).Refresh()
	assert.Equal(t, 2, strings.Count(buf.String(), "Failed to load image"), buf.String())
}

func TestImage_AutomaticPathsDoNotRetryFailedLoad(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	img := canvas.NewImageFromFile(filepath.Join(t.TempDir(), "missing.png"))
	for i := 0; i < 10; i++ {
		img.MinSize()
		img.Aspect()
		img.Resize(fyne.NewSize(float32(i+1), float32(i+1)))
	}
	assert.Equal(t, 1, strings.Count(buf.String(), "Failed to load image"), buf.String())
}

func TestImage_MinSizeLoadsResourceWithoutName(t *testing.T) {
	res := &countingResource{name: "", content: readTestData(t, "../theme/testdata/cancel_Paths.svg")}
	img := canvas.NewImageFromResource(res)
	img.MinSize()

	assert.NotZero(t, res.reads)
}

func TestImage_MinSizeRetriesChangedResourceWithSameName(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	broken := &countingResource{name: "same-name.png", content: []byte("not an image")}
	img := canvas.NewImageFromResource(broken)
	img.MinSize()
	assert.Equal(t, 1, strings.Count(buf.String(), "Failed to load image"), buf.String())

	fixed := &countingResource{name: "same-name.png", content: readTestData(t, "../theme/icons/fyne.png")}
	img.Resource = fixed
	img.MinSize()

	assert.Equal(t, 1, strings.Count(buf.String(), "Failed to load image"), buf.String())
	assert.NotZero(t, fixed.reads)
}

func TestImage_AutomaticPathsDoNotReloadSuccessfulSource(t *testing.T) {
	res := &countingResource{name: "success-no-reload.svg", content: readTestData(t, "../theme/testdata/cancel_Paths.svg")}
	img := canvas.NewImageFromResource(res)
	img.Resize(fyne.NewSize(64, 64))
	img.Refresh()
	initial := res.reads

	for i := 0; i < 10; i++ {
		img.MinSize()
		img.Aspect()
		img.Resize(fyne.NewSize(float32(64+i), 64))
	}
	assert.Equal(t, initial, res.reads)

	img.Refresh()
	assert.Equal(t, initial+1, res.reads)
}

func TestImage_ResizeDoesNotRetryFailedLoad(t *testing.T) {
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	img := canvas.NewImageFromFile(filepath.Join(t.TempDir(), "missing.png"))
	img.Refresh()

	for i := 1; i <= 10; i++ {
		img.Resize(fyne.NewSize(float32(i), float32(i)))
	}
	assert.Equal(t, 1, strings.Count(buf.String(), "Failed to load image"), buf.String())
}

func TestImage_ResizeOriginalLoadsAfterZeroSizeAttempt(t *testing.T) {
	res := &countingResource{name: "original.png", content: readTestData(t, "../theme/icons/fyne.png")}
	img := canvas.NewImageFromResource(res)
	img.FillMode = canvas.ImageFillOriginal
	img.Aspect()
	img.MinSize()
	img.Resize(fyne.NewSize(100, 100))
	assert.NotNil(t, img.Image)
}

func TestNewImageFromFile(t *testing.T) {
	pwd, _ := os.Getwd()
	path := filepath.Join(filepath.Dir(pwd), "theme", "icons", "fyne.png")

	img := canvas.NewImageFromFile(path)
	assert.NotNil(t, img)
	assert.Equal(t, path, img.File)
}

func TestNewImageFromReader(t *testing.T) {
	pwd, _ := os.Getwd()
	path := filepath.Join(filepath.Dir(pwd), "theme", "icons", "fyne.png")
	read, err := os.Open(path)
	assert.NoError(t, err)
	defer read.Close()

	img := canvas.NewImageFromReader(read, "fyne.png")
	assert.NotNil(t, img)
	assert.Equal(t, "", img.File)
	assert.NotNil(t, img.Resource)
	assert.Equal(t, "fyne.png", img.Resource.Name())

	img.FillMode = canvas.ImageFillOriginal

	size := img.MinSize()
	assert.Equal(t, float32(512), size.Width)
	assert.Equal(t, float32(512), size.Height)
}

func TestNewImageFromURI_File(t *testing.T) {
	pwd, _ := os.Getwd()
	path := filepath.Join(filepath.Dir(pwd), "theme", "icons", "fyne.png")

	if runtime.GOOS == "windows" {
		path = strings.ReplaceAll(path, "\\", "/")
	}

	img := canvas.NewImageFromURI(storage.NewFileURI(path))
	assert.NotNil(t, img)
	assert.Equal(t, path, img.File)

	img.FillMode = canvas.ImageFillOriginal

	size := img.MinSize()
	assert.Equal(t, float32(512), size.Width)
	assert.Equal(t, float32(512), size.Height)
}

func TestNewImageFromURI_HTTP(t *testing.T) {
	pwd, _ := os.Getwd()
	path := filepath.Join(filepath.Dir(pwd), "theme", "icons", "fyne.png")
	f, _ := os.ReadFile(path)

	// start a test server to test http calls
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f, err := os.ReadFile(path)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Write(f)
	}))
	defer ts.Close()

	// http is mounted in Fyne test handlers by default
	url, _ := storage.ParseURI(ts.URL)
	img := canvas.NewImageFromURI(url)
	assert.NotNil(t, img)
	assert.Equal(t, "", img.File)
	assert.NotNil(t, img.Resource)
	assert.Equal(t, url.Authority(), img.Resource.Name())
	assert.Equal(t, f, img.Resource.Content())

	img.FillMode = canvas.ImageFillOriginal

	size := img.MinSize()
	assert.Equal(t, float32(512), size.Width)
	assert.Equal(t, float32(512), size.Height)
}

func TestImage_CornerRadius(t *testing.T) {
	pwd, _ := os.Getwd()
	path := filepath.Join(filepath.Dir(pwd), "theme", "icons", "fyne.png")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Fatal("source image not found")
	}

	i := &canvas.Image{
		File:         path,
		CornerRadius: 25,
	}
	c := software.NewCanvas()
	c.SetContent(i)
	c.Resize(fyne.NewSize(120, 120))

	test.AssertRendersToImage(t, "image_rounded_corners.png", c)

	i.CornerRadius = canvas.RadiusMaximum
	c.Resize(fyne.NewSize(60, 60))
	test.AssertRendersToImage(t, "image_fully_rounded_corners.png", c)

	i.FillMode = canvas.ImageFillCover
	i.CornerRadius = 20
	c.Resize(fyne.NewSize(60, 100))
	test.AssertRendersToImage(t, "image_cover_rounded_corners.png", c)
}

func readTestData(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type countingResource struct {
	name    string
	content []byte
	reads   int
}

func (r *countingResource) Name() string {
	return r.name
}

func (r *countingResource) Content() []byte {
	r.reads++
	return r.content
}
