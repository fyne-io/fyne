package mobile

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/driver/mobile/app"
	"fyne.io/fyne/v2/test"
)

func Test_mobileDriver_handleOpen(t *testing.T) {
	a := test.NewTempApp(t)
	var events []string
	a.Lifecycle().SetOnStarted(func() {
		events = append(events, "started")
	})
	a.Lifecycle().SetOnOpened(func(uris []fyne.URI) {
		for _, u := range uris {
			events = append(events, u.String())
		}
	})

	d := &driver{}
	d.handleOpen(app.OpenEvent{URIs: []string{"file:///tmp/early.txt"}})
	assert.Empty(t, events, "nothing should be opened before the app has started")

	d.onStart()
	require.Equal(t, []string{"started", "file:///tmp/early.txt"}, events)

	d.handleOpen(app.OpenEvent{URIs: []string{"file:///tmp/a.txt", "file:///tmp/b.txt"}})
	assert.Equal(t, []string{"file:///tmp/a.txt", "file:///tmp/b.txt"}, events[2:])

	a.Lifecycle().SetOnOpened(nil)
	d.handleOpen(app.OpenEvent{URIs: []string{"file:///tmp/ignored.txt"}})
	assert.Len(t, events, 4)
}
