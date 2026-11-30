package dialog

import (
	"mime"
	"strings"

	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/storage"
)

// preferredExtensions names the extension to use for types that have several, where the first
// that the mime package lists, in alphabetical order, is not the one people expect to see.
var preferredExtensions = map[string]string{
	"image/jpeg": ".jpg",
	"text/html":  ".html",
	"text/plain": ".txt",
}

// defaultSaveName is what a file is called when the app did not say with SetFileName: "Untitled",
// as a new document is on most systems, with an extension taken from the filter where it names one,
// so that what is saved opens as the kind of file it is.
func defaultSaveName(filter storage.FileFilter) string {
	name := lang.L("Untitled")
	switch f := filter.(type) {
	case *storage.ExtensionFileFilter:
		if len(f.Extensions) > 0 {
			return name + f.Extensions[0]
		}
	case *storage.MimeTypeFileFilter:
		for _, t := range f.MimeTypes {
			// a wildcard such as image/* names no one extension
			if strings.Contains(t, "*") {
				continue
			}
			if ext, ok := preferredExtensions[t]; ok {
				return name + ext
			}
			if exts, err := mime.ExtensionsByType(t); err == nil && len(exts) > 0 {
				return name + exts[0]
			}
		}
	}
	return name
}
