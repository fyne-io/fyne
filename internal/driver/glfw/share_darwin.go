//go:build darwin

package glfw

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework AppKit

#include <stdlib.h>

void showShare(void *window, char *text, char *url, float x, float y, float width, float height);
*/
import "C"

import (
	"unsafe"

	"fyne.io/fyne/v2"
	intdriver "fyne.io/fyne/v2/internal/driver"
)

var _ intdriver.NativeSharer = (*window)(nil)

// ShowNativeShare presents the macOS sharing picker next to the anchor area.
// The picker has no place for a title so only the text and link are passed.
func (w *window) ShowNativeShare(content fyne.ShareContent, pos fyne.Position, size fyne.Size) bool {
	view := w.view()
	if view == nil {
		return false
	}

	var textStr, urlStr *C.char
	if content.Text != "" {
		textStr = C.CString(content.Text)
		defer C.free(unsafe.Pointer(textStr))
	}
	if content.URL != nil {
		urlStr = C.CString(content.URL.String())
		defer C.free(unsafe.Pointer(urlStr))
	}

	x, y, width, height := intdriver.ShareAnchorFraction(w.canvas, pos, size)
	C.showShare(view.GetCocoaWindow(), textStr, urlStr, C.float(x), C.float(y), C.float(width), C.float(height))
	return true
}
