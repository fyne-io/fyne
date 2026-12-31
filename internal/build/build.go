// Package build contains information about they type of build currently running.
package build

// MigratedToFyneDo reports whether the app uses the fyne.Do threading model.
// This is always true unless the app was built with the temporary legacy_fynedo tag.
func MigratedToFyneDo() bool {
	return DisableThreadChecks
}
