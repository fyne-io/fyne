//go:build !((linux || openbsd || freebsd || netbsd) && !android && !wasm && !js && !tamago && !noos)

package dialog

import "fyne.io/fyne/v2"

// shareEmailFiles returns nil as we have no way to start an email with attachments on this system.
func shareEmailFiles(fyne.ShareContent) func() error {
	return nil
}

// shareOpenWith returns nil as we have no way to ask for an app to open a file on this system.
func shareOpenWith(fyne.ShareContent) func() error {
	return nil
}
