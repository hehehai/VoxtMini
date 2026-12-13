package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/hehehai/VoxtMini/internal/asr"
)

// One helper frame per read: the feeder normally keeps up with the mic.
func BenchmarkPCMBuffer(b *testing.B) {
	for _, seconds := range []int{3, 60, 600} {
		b.Run(fmt.Sprintf("%ds", seconds), func(b *testing.B) {
			ctx := b.Context()
			frames := seconds * 10
			b.SetBytes(int64(frames * len(frame)))
			b.ReportAllocs()
			var retained int
			for b.Loop() {
				pcm := newPCMBuffer()
				off := 0
				for range frames {
					pcm.append(frame)
					chunk, _, _ := pcm.next(ctx, off)
					off += len(chunk)
				}
				pcm.close()
				retained = len(pcm.blocks) * pcmBlockSize
				if off != pcm.size() {
					b.Fatal("missed audio")
				}
			}
			b.ReportMetric(float64(retained), "retained-B")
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
	if whole, _ := pcm.read(0); !bytes.Equal(append(chunk, rest...), whole) {
		t.Fatal("the feed differed from the recording")
	}
}

func TestPCMBlockBoundaries(t *testing.T) {
	pcm := newPCMBuffer()
	want := make([]byte, 3*pcmBlockSize+18)
	for i := range want {
		want[i] = byte(i % 251)
	}
	pcm.append(want[:pcmBlockSize-1])
	pcm.append(want[pcmBlockSize-1:]) // straddles three boundaries in one append
	for _, off := range []int{0, pcmBlockSize - 1, pcmBlockSize, 3 * pcmBlockSize, len(want) - 1} {
		got, closed, err := pcm.next(t.Context(), off)
		if err != nil || closed || !bytes.Equal(got, want[off:]) || cap(got) != len(got) {
			t.Fatalf("offset %d: got %d bytes, closed %v, err %v", off, len(got), closed, err)
		}
	}
	pcm.close()
	if got, closed, err := pcm.next(t.Context(), len(want)); err != nil || !closed || len(got) != 0 {
		t.Fatalf("end: %d bytes, closed %v, err %v", len(got), closed, err)
	}
}

func TestPCMRecording(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "audio")
	pcm := newPCMBuffer()
	for _, size := range []int{pcmBlockSize, pcmBlockSize + 16} {
		pcm.append(bytes.Repeat([]byte{byte(size)}, size))
		name := fmt.Sprintf("%d.wav", size)
		want, _ := pcm.read(0)
		if err := pcm.save(dir, name); err != nil {
			t.Fatal(err)
		}
		pcm.append(frame)
		if err := pcm.save(dir, name); !errors.Is(err, os.ErrExist) {
			t.Fatalf("saving over a recording: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Equal(data, asr.WAV(want, asr.SampleRate)) {
			t.Fatalf("saved recording changed or incomplete: %v", err)
		}
	}
}
