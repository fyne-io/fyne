//go:build ios

package mobile

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework UIKit

#include <stdlib.h>

void showShare(char *title, char *text, char *url, float x, float y, float width, float height);
*/
import "C"

import (
	"unsafe"

	"fyne.io/fyne/v2"
)

// nativeShare presents the iOS activity view, anchored to the area given as fractions of the screen.
func nativeShare(content fyne.ShareContent, x, y, width, height float32) bool {
	var titleStr, textStr, urlStr *C.char
	if content.Title != "" {
		titleStr = C.CString(content.Title)
		defer C.free(unsafe.Pointer(titleStr))
	}
	if content.Text != "" {
		textStr = C.CString(content.Text)
		defer C.free(unsafe.Pointer(textStr))
	}
	if content.URL != nil {
		urlStr = C.CString(content.URL.String())
		defer C.free(unsafe.Pointer(urlStr))
	}

	C.showShare(titleStr, textStr, urlStr, C.float(x), C.float(y), C.float(width), C.float(height))
	return true
}
