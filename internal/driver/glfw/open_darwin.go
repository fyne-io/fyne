//go:build darwin

package glfw

/*
void listenForOpenedURLs();
*/
import "C"

import (
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/storage"
)

// listenForOpen asks macOS to tell us about the files and URLs this app should open.
func listenForOpen() {
	C.listenForOpenedURLs()
}

//export openedURLs
func openedURLs(urls **C.char, count C.int) {
	d, ok := fyne.CurrentApp().Driver().(*gLDriver)
	if !ok {
		return
	}

	uris := make([]fyne.URI, 0, int(count))
	for _, str := range unsafe.Slice(urls, int(count)) {
		u, err := storage.ParseURI(C.GoString(str))
		if err != nil {
			fyne.LogError("Could not parse URL to open", err)
			continue
		}
		uris = append(uris, u)
	}
	d.opened(uris)
}
