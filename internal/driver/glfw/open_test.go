package glfw

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"
)

func TestGLDriver_opened(t *testing.T) {
	previous := fyne.CurrentApp()
	t.Cleanup(func() { fyne.SetCurrentApp(previous) })

	a := test.NewApp()
	var opened [][]fyne.URI
	a.Lifecycle().SetOnOpened(func(uris []fyne.URI) {
		opened = append(opened, uris)
	})

	early := storage.NewFileURI("/tmp/early.txt")
	late := storage.NewFileURI("/tmp/late.txt")

	d := &gLDriver{}
	d.opened([]fyne.URI{early})
	assert.Empty(t, opened, "nothing should be opened before the app has started")

	d.openedAtLaunch()
	assert.Equal(t, [][]fyne.URI{{early}}, opened)

	d.opened([]fyne.URI{late})
	d.opened(nil)
	assert.Equal(t, [][]fyne.URI{{early}, {late}}, opened)
}
