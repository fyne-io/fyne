//go:build ios

package mobile

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation -framework UIKit

#include <stdlib.h>

void showShare(char *title, char *text, char *url, char *files, float x, float y, float width, float height);
*/
import "C"

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"fyne.io/fyne/v2"
	intdriver "fyne.io/fyne/v2/internal/driver"
)

// nativeShare presents the iOS activity view, anchored to the area given as fractions of the screen.
func nativeShare(content fyne.ShareContent, x, y, width, height float32) bool {
	var titleStr, textStr, urlStr, filesStr *C.char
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

	if len(content.Files) > 0 {
		// files from a document picker are only readable through storage, so we share copies
		paths, err := intdriver.ShareFilePaths(content.Files, true)
		if err != nil {
			fyne.LogError("Unable to prepare files to share", err)
			return false
		}

		root := filepath.Join(os.TempDir(), intdriver.ShareFolderName)
		for i, path := range paths {
			paths[i] = filepath.Join(root, path)
		}
		filesStr = C.CString(strings.Join(paths, "\n"))
		defer C.free(unsafe.Pointer(filesStr))
	}

	C.showShare(titleStr, textStr, urlStr, filesStr, C.float(x), C.float(y), C.float(width), C.float(height))
	return true
}
