package glfw

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/internal/app"
)

// opened tells the app that it has been asked to open the given resources.
// Requests that arrive before the app has started are held until it has, as the system
// can deliver them while the driver is still being set up.
// This must be called on the main goroutine.
func (d *gLDriver) opened(uris []fyne.URI) {
	if len(uris) == 0 {
		return
	}
	if !d.started {
		d.pendingOpen = append(d.pendingOpen, uris...)
		return
	}

	if f := fyne.CurrentApp().Lifecycle().(*app.Lifecycle).OnOpened(); f != nil {
		f(uris)
	}
}

// openedAtLaunch marks the app as started and reports everything it was launched to open,
// from the command line and from any requests the system has sent already.
func (d *gLDriver) openedAtLaunch() {
	uris := append(app.URIsFromArguments(app.FileArguments()), d.pendingOpen...)
	d.pendingOpen = nil
	d.started = true

	d.opened(uris)
}
