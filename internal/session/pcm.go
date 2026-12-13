package session

import (
	"context"
	"slices"
	"sync"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// pcmBuffer is a session's recording: PCM appended as the helper sends
// it, read by the stream feeder as it grows, and whole at the end.
type pcmBuffer struct {
	mu     sync.Mutex
	data   []byte
	closed bool
	signal chan struct{} // one pending wake-up for the single feeder
}

func newPCMBuffer() *pcmBuffer {
	return &pcmBuffer{signal: make(chan struct{}, 1)}
}

func (b *pcmBuffer) append(p []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || len(p) == 0 {
		return
	}
	// Start at a second, then double. Ordinary append grows large buffers
	// by only 25%, copying the recording repeatedly on the helper reader.
	if n := len(b.data) + len(p); n > cap(b.data) {
		buf := make([]byte, len(b.data), max(asr.BytesPerSecond, 2*cap(b.data), n))
		copy(buf, b.data)
		b.data = buf
	}
	b.data = append(b.data, p...)
	select {
	case b.signal <- struct{}{}:
	default:
	}
}

// close ends the recording: nothing more is appended.
func (b *pcmBuffer) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.closed {
		b.closed = true
		close(b.signal)
	}
}

// bytes is the recording so far (shared: do not modify).
func (b *pcmBuffer) bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clip(b.data)
}

// next waits until there is audio after off, or the end, and returns it
// with whether the recording ended (then the audio is all there is).
func (b *pcmBuffer) next(ctx context.Context, off int) ([]byte, bool, error) {
	for {
		b.mu.Lock()
		data, closed := slices.Clip(b.data), b.closed
		b.mu.Unlock()
		if off < len(data) || closed {
			return data[min(off, len(data)):], closed, nil
		}
		select {
		case <-b.signal:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
}
