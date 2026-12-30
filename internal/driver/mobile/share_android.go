//go:build android

package mobile

/*
#include <stdbool.h>
#include <stdlib.h>

bool showShare(uintptr_t jni_env, uintptr_t ctx, char *title, char *text);
*/
import "C"

import (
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
	textStr := C.CString(intdriver.ShareText(content))
	defer C.free(unsafe.Pointer(textStr))

	shown := false
	err := app.RunOnJVM(func(_, env, ctx uintptr) error {
		shown = bool(C.showShare(C.uintptr_t(env), C.uintptr_t(ctx), titleStr, textStr))
		return nil
	})
	return err == nil && shown
}
