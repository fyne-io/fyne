//go:build darwin

package glfw

/*
#import <stdbool.h>

void setDisableDisplaySleep(bool);
double doubleClickInterval();
void watchSystemWake();
void updateNSGLContext(void *context);
*/
import "C"

import "time"

// wakeDriver is the driver whose windows are refreshed when the system wakes.
var wakeDriver *gLDriver

// watchSystemWake arranges for windows to be re-synced and redrawn when the system wakes.
func (d *gLDriver) watchSystemWake() {
	if wakeDriver == nil {
		C.watchSystemWake()
	}
	wakeDriver = d
}

// systemDidWake is called on the main thread after the system or its displays wake.
//
//export systemDidWake
func systemDidWake() {
	d := wakeDriver
	if d == nil {
		return
	}

	for _, win := range d.AllWindows() {
		w, _ := win.(*window)
		if w == nil || w.closing || !w.visible || w.viewport == nil {
			continue
		}

		if ctx := w.viewport.GetNSGLContext(); ctx != nil {
			C.updateNSGLContext(ctx)
		}
		refreshWindow(w)
	}
}

func setDisableScreenBlank(disable bool) {
	C.setDisableDisplaySleep(C.bool(disable))
}

func (*gLDriver) DoubleTapDelay() time.Duration {
	millis := int64(float64(C.doubleClickInterval()) * 1000)
	return time.Duration(millis) * time.Millisecond
}
