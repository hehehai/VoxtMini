package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// A whole number of 100 ms helper frames, so a feeder keeping up with
// capture can always read a frame in place.
const pcmBlockSize = 3 * asr.BytesPerSecond

// pcmBuffer is a session's recording. Append never moves earlier audio
// on the helper's reader goroutine. Block headers and the first n bytes
// are immutable, so readers can join or write a snapshot without the lock.
type pcmBuffer struct {
	mu     sync.Mutex
	blocks [][]byte
	n      int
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
	for len(p) > 0 {
		at := b.n % pcmBlockSize
		if at == 0 {
			b.blocks = append(b.blocks, make([]byte, pcmBlockSize))
		}
		wrote := copy(b.blocks[len(b.blocks)-1][at:], p)
		b.n += wrote
		p = p[wrote:]
	}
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

func (b *pcmBuffer) snapshot() (blocks [][]byte, n int, closed bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.blocks, b.n, b.closed
}

func (b *pcmBuffer) size() int {
	_, n, _ := b.snapshot()
	return n
}

// read returns all available audio from off, read-only. Only a backlog
// spanning blocks (or a whole file for recognition) needs a copy.
func (b *pcmBuffer) read(off int) ([]byte, bool) {
	blocks, n, closed := b.snapshot()
	if off >= n {
		return nil, closed
	}
	blocks = blocks[off/pcmBlockSize:]
	first := blocks[0][off%pcmBlockSize:]
	if size := n - off; size <= len(first) {
		return first[:size:size], closed
	}
	data := make([]byte, n-off)
	at := copy(data, first)
	for _, block := range blocks[1:] {
		at += copy(data[at:], block)
	}
	return data, closed
}

// next waits until there is audio after off, or the end, and returns it
// with whether the recording ended (then the audio is all there is).
func (b *pcmBuffer) next(ctx context.Context, off int) ([]byte, bool, error) {
	for {
		if data, closed := b.read(off); len(data) > 0 || closed {
			return data, closed, nil
		}
		select {
		case <-b.signal:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
	}
}

// save writes only a new recording. A failed write or close must not
// leave a partial WAV behind, or disturb an existing recording.
func (b *pcmBuffer) save(dir, name string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	blocks, n, _ := b.snapshot()
	if tail := n % pcmBlockSize; tail != 0 {
		blocks = slices.Clone(blocks) // clip the last header, not the shared one
		last := len(blocks) - 1
		blocks[last] = blocks[last][:tail:tail]
	}
	if err := errors.Join(asr.WriteWAV(f, blocks, asr.SampleRate), f.Close()); err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
