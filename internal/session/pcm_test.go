package session

import (
	"bytes"
	"context"
	"fmt"
	"testing"
)

// One helper frame per read: the feeder normally keeps up with the mic.
func BenchmarkPCMBuffer(b *testing.B) {
	for _, seconds := range []int{3, 60} {
		b.Run(fmt.Sprintf("%ds", seconds), func(b *testing.B) {
			ctx := b.Context()
			frames := seconds * 10
			b.SetBytes(int64(frames * len(frame)))
			b.ReportAllocs()
			for b.Loop() {
				pcm := newPCMBuffer()
				off := 0
				for range frames {
					pcm.append(frame)
					chunk, _, _ := pcm.next(ctx, off)
					off += len(chunk)
				}
				pcm.close()
				if off != len(pcm.bytes()) {
					b.Fatal("missed audio")
				}
			}
		})
	}
}

func TestPCMBuffer(t *testing.T) {
	pcm := newPCMBuffer()
	first := bytes.Clone(frame)
	pcm.append(first)
	clear(first) // the helper may reuse its input
	chunk, closed, err := pcm.next(t.Context(), 0)
	if err != nil || closed || !bytes.Equal(chunk, frame) || cap(chunk) != len(chunk) {
		t.Fatal("the feeder did not get a protected view of the first frame")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := pcm.next(ctx, len(chunk)); err != context.Canceled {
		t.Fatalf("waiting for audio: %v", err)
	}
	for range 100 {
		pcm.append(quietFrame)
	}
	pcm.close()
	pcm.append(frame) // late events are ignored
	rest, closed, err := pcm.next(t.Context(), len(chunk))
	if err != nil || !closed || !bytes.Equal(rest, bytes.Repeat(quietFrame, 100)) {
		t.Fatal("lost or extra audio after the first frame")
	}
	if !bytes.Equal(append(chunk, rest...), pcm.bytes()) {
		t.Fatal("the feed differed from the recording")
	}
}
