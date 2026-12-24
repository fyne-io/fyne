//go:build mobile && (!windows || !ci)

package mobile

import (
	"testing"
	"time"

	"fyne.io/fyne/v2"

	"github.com/stretchr/testify/assert"
)

func TestTouchVelocityAt120Hz(t *testing.T) {
	drv := &driver{}
	start := time.Unix(0, 0)
	drv.beginTouch(fyne.NewPos(0, 0), start)
	for i := 1; i <= 10; i++ {
		drv.recordTouch(fyne.NewPos(0, -float32(i)*2.5), start.Add(time.Duration(i)*time.Second/120))
	}

	velocity := drv.endTouch(fyne.NewPos(0, -25), start.Add(10*time.Second/120))
	assert.InDelta(t, -300, float64(velocity.DY), 1)
	assert.InDelta(t, 0, float64(velocity.DX), 0.001)
}

func TestTouchVelocityExpiresAfterPause(t *testing.T) {
	drv := &driver{}
	start := time.Unix(0, 0)
	drv.beginTouch(fyne.NewPos(0, 0), start)
	drv.recordTouch(fyne.NewPos(0, -2.5), start.Add(8*time.Millisecond))

	stale := drv.endTouch(fyne.NewPos(0, -2.5), start.Add(150*time.Millisecond))
	assert.Equal(t, fyne.Delta{}, stale)
}

func TestTouchVelocityIgnoresReleasePosition(t *testing.T) {
	drv := &driver{}
	start := time.Unix(0, 0)
	drv.beginTouch(fyne.NewPos(0, 0), start)
	for i := 1; i <= 10; i++ {
		drv.recordTouch(fyne.NewPos(0, -float32(i)*2.5), start.Add(time.Duration(i)*time.Second/120))
	}

	// A small backward move at release must not reverse the fling direction.
	velocity := drv.endTouch(fyne.NewPos(0, -24), start.Add(11*time.Second/120))
	assert.InDelta(t, -300, float64(velocity.DY), 1)
	assert.InDelta(t, 0, float64(velocity.DX), 0.001)
}
