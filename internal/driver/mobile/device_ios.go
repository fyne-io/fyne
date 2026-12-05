//go:build ios

package mobile

/*
#include <TargetConditionals.h>
#include <stdbool.h>

static inline bool targetIsTV(void) { return TARGET_OS_TV; }
*/
import "C"

import "fyne.io/fyne/v2"

func init() {
	isTV = bool(C.targetIsTV())
}

const tapYOffset = -8.0 // to compensate for how we hold our fingers on the device

func (*device) SystemScaleForWindow(_ fyne.Window) float32 {
	if currentDPI >= 600 { // a TV with 4K output
		return 4
	} else if currentDPI >= 450 {
		return 3
	} else if currentDPI >= 340 {
		return 2.5
	}
	return 2
}
