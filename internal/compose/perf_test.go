package compose

import (
	"fmt"
	"testing"
)

func BenchmarkBuildDictation(b *testing.B) {
	for _, n := range []int{0, 30, 5000} {
		b.Run(fmt.Sprintf("terms-%d", n), func(b *testing.B) {
			in := Input{Task: Transcribe, Cleanup: true, MainLanguage: "zh", Text: "今天用 voxt 10 和 voxt 20。"}
			for i := range n {
				in.Glossary = append(in.Glossary, Term{Term: fmt.Sprintf("Voxt%d", i), Aliases: []string{fmt.Sprintf("voice %d", i)}})
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Build(in); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
