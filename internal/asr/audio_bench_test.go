package asr

import "testing"

func BenchmarkRechunk(b *testing.B) {
	frame := make([]byte, BytesPerSecond/10)
	r := Rechunk{Size: len(frame)}
	b.ReportAllocs()
	for b.Loop() {
		r.Add(frame)
	}
}
