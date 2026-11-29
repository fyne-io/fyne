// Package refresh coordinates refresh passes that are managed by the framework.
package refresh

var themeRefreshDepth int

// BeginThemeRefresh starts a theme refresh pass and returns a function that ends it.
func BeginThemeRefresh() func() {
	themeRefreshDepth++
	return func() {
		themeRefreshDepth--
	}
}

// IsThemeRefreshing reports whether a theme refresh pass is active.
func IsThemeRefreshing() bool {
	return themeRefreshDepth > 0
}
