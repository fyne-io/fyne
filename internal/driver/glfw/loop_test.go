//go:build !no_glfw && !mobile

package glfw

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// BenchmarkRunOnMain measures the cost of calling a function
// on the main thread.
func BenchmarkRunOnMain(b *testing.B) {
	f := func() {}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		runOnMain(f)
	}
}

// BenchmarkRunOnDraw measures the cost of calling a function
// on the draw thread.
func BenchmarkRunOnDraw(b *testing.B) {
	f := func() {}
	w := createWindow("Test")
	w.create()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.RunWithContext(f)
	}
}

// Goroutines calling fyne.Do while the app quits must not panic, block or run functions themselves (#6636).
func TestMainQueue_AddWhileStopping(t *testing.T) {
	q := newMainQueue()

	calls := 0 // not atomic, the race detector fails the test if functions run off the queue
	quit := make(chan struct{})
	var callers sync.WaitGroup
	for i := 0; i < 10; i++ {
		callers.Add(1)
		go func(wait bool) {
			defer callers.Done()
			for {
				select {
				case <-quit:
					return
				default:
					q.add(func() { calls++ }, wait)
				}
			}
		}(i%2 == 0)
	}

	// stand in for the main loop for a moment, then stop like runGL does on quit
	loopEnd := time.After(50 * time.Millisecond)
	for looping := true; looping; {
		select {
		case f := <-q.funcs.Out():
			f.f()
			if f.done != nil {
				f.done <- struct{}{}
			}
		case <-loopEnd:
			looping = false
		}
	}
	q.stop()

	time.Sleep(50 * time.Millisecond) // keep calling after the queue stopped
	close(quit)

	finished := make(chan struct{})
	go func() {
		callers.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("callers blocked after the queue stopped")
	}
	assert.NotZero(t, calls)
}

func TestMainQueue_AddAfterStop(t *testing.T) {
	q := newMainQueue()
	q.stop()

	called := false
	q.add(func() { called = true }, true)
	q.add(func() { called = true }, false)
	assert.False(t, called)
}
