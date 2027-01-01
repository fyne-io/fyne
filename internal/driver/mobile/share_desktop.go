//go:build !ios && !android

package mobile

import "fyne.io/fyne/v2"

// nativeShare is not available for mobile simulator runs
func nativeShare(fyne.ShareContent, float32, float32, float32, float32) bool {
	return false
}
