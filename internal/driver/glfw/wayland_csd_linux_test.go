//go:build ((x11 && wayland) || (!x11 && !wayland)) && linux && !wasm && !test_web_driver

package glfw

import "testing"

func TestForcePlatform(t *testing.T) {
	tests := []struct {
		name     string
		platform string
		want     string
	}{
		{name: "auto", platform: "", want: platformAuto},
		{name: "explicit x11", platform: platformX11, want: platformX11},
		{name: "explicit wayland", platform: platformWayland, want: platformWayland},
		{name: "unknown ignored", platform: "other", want: platformAuto},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("WAYLAND_DISPLAY", "wayland-test")
			t.Setenv("DISPLAY", ":99")
			t.Setenv("FYNE_PLATFORM", tt.platform)
			if got := forcePlatform(); got != tt.want {
				t.Fatalf("forcePlatform() = %q, want %q", got, tt.want)
			}
		})
	}
}
