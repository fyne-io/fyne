//go:build android

package mobile

/*
#include <stdbool.h>
#include <stdlib.h>

bool showShare(uintptr_t jni_env, uintptr_t ctx, char *title, char *text);
bool showShareFiles(uintptr_t jni_env, uintptr_t ctx, char *title, char *text, char *paths, char *mime);
*/
import "C"

import (
	"strings"
	"unsafe"

	"fyne.io/fyne/v2"
	intdriver "fyne.io/fyne/v2/internal/driver"
	"fyne.io/fyne/v2/internal/driver/mobile/app"
)

// nativeShare opens the Android share sheet, which is not attached to an anchor.
func nativeShare(content fyne.ShareContent, _, _, _, _ float32) bool {
	var titleStr *C.char
	if content.Title != "" {
		titleStr = C.CString(content.Title)
		defer C.free(unsafe.Pointer(titleStr))
	}
	// Android apps expect a link to be part of the shared text
	var textStr *C.char
	if text := intdriver.ShareText(content); text != "" {
		textStr = C.CString(text)
		defer C.free(unsafe.Pointer(textStr))
	}

	shown := false
	if len(content.Files) == 0 {
		err := app.RunOnJVM(func(_, env, ctx uintptr) error {
			shown = bool(C.showShare(C.uintptr_t(env), C.uintptr_t(ctx), titleStr, textStr))
			return nil
		})
		return err == nil && shown
	}

	// files cannot be passed to other apps by path, they are copied to the folder that our
	// content provider serves, which is the same on the Java side as our temporary directory
	paths, err := intdriver.ShareFilePaths(content.Files, true)
	if err != nil {
		fyne.LogError("Unable to prepare files to share", err)
		return false
	}
	pathsStr := C.CString(strings.Join(paths, "\n"))
	defer C.free(unsafe.Pointer(pathsStr))
	mimeStr := C.CString(intdriver.ShareFileMimeType(content.Files))
	defer C.free(unsafe.Pointer(mimeStr))

	err = app.RunOnJVM(func(_, env, ctx uintptr) error {
		shown = bool(C.showShareFiles(C.uintptr_t(env), C.uintptr_t(ctx), titleStr, textStr, pathsStr, mimeStr))
		return nil
	})
	return err == nil && shown
}
