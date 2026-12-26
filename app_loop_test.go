package tui

import (
	"sync/atomic"
	"testing"
	"time"
)

// blockingReader never produces input, like an idle terminal.
type blockingReader struct{ stop chan struct{} }

func (r *blockingReader) PollEvent(time.Duration) (Event, bool) { <-r.stop; return nil, false }
func (r *blockingReader) Close() error                          { return nil }
func (r *blockingReader) EnableInterrupt() error                { return nil }
func (r *blockingReader) Interrupt() error                      { close(r.stop); return nil }

func TestRun_IdleLoopWakes(t *testing.T) {
	app, _ := newInlineTestApp(20, 10, 3)
	app.reader = &blockingReader{stop: make(chan struct{})}
	app.wake = make(chan struct{}, 1)
	app.frameDuration = time.Millisecond
	app.startWatcherBridge()
	app.startEventMerge()

	var frames atomic.Int32
	app.preRenderHook = func() { frames.Add(1) }

	done := make(chan error, 1)
	go func() { done <- app.Run() }()

	waitFrames := func(want int32, after string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for frames.Load() < want {
			if time.Now().After(deadline) {
				t.Fatalf("after %s: %d frames, want %d", after, frames.Load(), want)
			}
			time.Sleep(time.Millisecond)
		}
	}

	waitFrames(1, "start")
	time.Sleep(20 * time.Millisecond) // let the loop go idle

	app.MarkDirty()
	waitFrames(2, "MarkDirty from another goroutine")
	time.Sleep(20 * time.Millisecond)

	app.QueueUpdate(app.MarkDirty)
	waitFrames(3, "QueueUpdate")
	time.Sleep(20 * time.Millisecond)

	app.Stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after Stop while idle")
	}
}
