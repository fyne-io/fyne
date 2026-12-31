//go:build !legacy_fynedo

package build

// DisableThreadChecks disables the thread safety checks for performance.
// Building with the legacy_fynedo tag turns the checks back on for apps not yet using fyne.Do.
const DisableThreadChecks = true
