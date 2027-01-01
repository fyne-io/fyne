package fyne

import "net/url"

// ShareContent describes the items that an app would like to share with other apps.
// It is passed to [fyne.io/fyne/v2/dialog.ShowShare] to present the system share options.
// Any of the fields may be left empty, but at least one of Text, URL or Files must be set.
//
// Since: 2.9
type ShareContent struct {
	// Title is an optional short description of the content, used as the subject
	// or heading by apps that support it.
	Title string

	// Text is the plain text to share.
	Text string

	// URL is a link to share.
	URL *url.URL

	// Files are the documents, images or other files to share.
	// The content of each must be readable through the [fyne.io/fyne/v2/storage] package.
	Files []URI
}
