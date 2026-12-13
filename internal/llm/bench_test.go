package llm

import (
	"strings"
	"testing"
)

func BenchmarkOpenAIStream(b *testing.B) {
	body := strings.Repeat("data: {\"choices\":[{\"delta\":{\"content\":\"word\"}}]}\n\n", 500) + "data: [DONE]\n\n"
	o := NewOpenAI(Preset{}, nil, nil)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := o.readStream(b.Context(), strings.NewReader(body), func(string) {}, 0); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkThinkFilter(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		f := thinkFilter{emit: func(string) {}}
		f.write("<think>")
		for range 4000 {
			f.write("word ")
		}
		f.write("</think>answer")
	}
}
