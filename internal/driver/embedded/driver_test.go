package embedded_test

import (
	"image"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/embedded"
	intNoos "fyne.io/fyne/v2/internal/driver/embedded"
	_ "fyne.io/fyne/v2/test" // for test app initialization
)

func TestNoOSDriver(t *testing.T) {
	count := 0
	render := func(image.Image) {
		count++
	}
	queue := make(chan embedded.Event, 1)
	size := func() fyne.Size {
		return fyne.NewSquareSize(100)
	}
	d := intNoos.NewNoOSDriver(render, func(f func()) { f() }, queue, size)

	go func() {
		time.Sleep(100 * time.Millisecond)
		close(queue)
	}()
	d.Run()
	assert.Equal(t, 0, count)

	queue = make(chan embedded.Event, 1)
	d = intNoos.NewNoOSDriver(render, func(f func()) { f() }, queue, size)
	_ = d.CreateWindow("Test")
	go func() {
		time.Sleep(100 * time.Millisecond)
		close(queue)
	}()
	d.Run()
	assert.Equal(t, 1, count)

	count = 0
	queue = make(chan embedded.Event, 1)
	d = intNoos.NewNoOSDriver(render, func(f func()) { f() }, queue, size)
	w := d.CreateWindow("Test")
	keyed := make(chan bool)
	w.Canvas().SetOnTypedKey(func(*fyne.KeyEvent) {
		keyed <- true
	})
	go func() {
		queue <- &embedded.CharacterEvent{
			Rune: 'a',
		}
		queue <- &embedded.KeyEvent{
			Name: fyne.KeyEscape,
		}
		<-keyed
		close(queue)
	}()
	d.Run()
	assert.Equal(t, 3, count)
}

func stoppedDriver(t *testing.T) fyne.Driver {
	t.Helper()

	events := make(chan embedded.Event, 1)
	d := intNoos.NewNoOSDriver(func(image.Image) {}, func(f func()) { f() }, events,
		func() fyne.Size { return fyne.NewSquareSize(100) })
	_ = d.CreateWindow("Test")

	close(events) // a nil event tells the driver to quit
	d.Run()

	return d
}

func TestNoOSDriver_QuitLeavesNoGoroutine(t *testing.T) {
	stoppedDriver(t) // warm up, so one-off setup is not counted below

	start := runtime.NumGoroutine()
	for i := 0; i < 5; i++ {
		stoppedDriver(t)
	}

	deadline := time.Now().Add(5 * time.Second)
	for runtime.NumGoroutine() > start && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}

	assert.LessOrEqual(t, runtime.NumGoroutine(), start, "quitting the driver leaked goroutines")
}

func TestNoOSDriver_DoFromGoroutineAfterQuit(t *testing.T) {
	d := stoppedDriver(t)

	for _, wait := range []bool{false, true} {
		ran := make(chan struct{})
		go func() {
			d.DoFromGoroutine(func() { close(ran) }, wait)
		}()

		select {
		case <-ran:
		case <-time.After(5 * time.Second):
			t.Fatalf("DoFromGoroutine(wait=%t) blocked after the driver had quit", wait)
		}
	}
}
