//go:build ios

package app

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Foundation

#include <stdbool.h>
#include <stdlib.h>
#include <TargetConditionals.h>

static inline bool isTV(void) { return TARGET_OS_TV; }

char *userDefaultsString(const char *key);
void setUserDefaultsString(const char *key, const char *value);
*/
import "C"

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"unsafe"

	"fyne.io/fyne/v2/internal/app"
)

// preferencesUserDefaultsKey is where the preferences are kept in the user defaults on tvOS.
const preferencesUserDefaultsKey = "fyne-preferences.json"

// storagePath returns the location of the settings storage
func (p *preferences) storagePath() string {
	ret := filepath.Join(p.app.storageRoot(), "preferences.json")
	return ret
}

// storageRoot returns the location of the app storage
func (a *fyneApp) storageRoot() string {
	return app.RootConfigDir() // we are in a sandbox, so no app ID added to this path
}

// storageWriter returns where the preferences are saved to. An app on tvOS has no
// files that are sure to remain, anything it writes can be removed when it is not
// running, so there the preferences are kept in the user defaults instead.
func (p *preferences) storageWriter() (writeSyncCloser, error) {
	if bool(C.isTV()) {
		return &userDefaultsWriter{}, nil
	}
	return p.storageWriterForPath(p.storagePath())
}

func (p *preferences) storageReader() (io.ReadCloser, error) {
	if !bool(C.isTV()) {
		return p.storageReaderForPath(p.storagePath())
	}

	key := C.CString(preferencesUserDefaultsKey)
	defer C.free(unsafe.Pointer(key))
	value := C.userDefaultsString(key)
	if value == nil {
		return nil, errEmptyPreferencesStore
	}
	defer C.free(unsafe.Pointer(value))

	return io.NopCloser(strings.NewReader(C.GoString(value))), nil
}

func (p *preferences) watch() {
	// no-op on mobile
}

// userDefaultsWriter collects what is written and stores it in the user defaults.
type userDefaultsWriter struct {
	bytes.Buffer
}

func (w *userDefaultsWriter) Sync() error {
	key := C.CString(preferencesUserDefaultsKey)
	defer C.free(unsafe.Pointer(key))
	value := C.CString(w.String())
	defer C.free(unsafe.Pointer(value))

	C.setUserDefaultsString(key, value)
	return nil
}

func (w *userDefaultsWriter) Close() error {
	return w.Sync()
}
