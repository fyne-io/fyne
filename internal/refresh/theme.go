// Package refresh coordinates refresh passes that are managed by the framework.
package refresh

import "sync/atomic"

var themeDepth atomic.Int32

// BeginThemeRefresh starts a theme refresh pass and returns a function that ends it.
func BeginThemeRefresh() func() {
	themeDepth.Add(1)
	return func() {
		themeDepth.Add(-1)
	}
}

// IsThemeRefreshing reports whether a theme refresh pass is active.
func IsThemeRefreshing() bool {
	return themeDepth.Load() > 0
}
