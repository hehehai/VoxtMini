package omni

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/omni/omnitest"
	"github.com/hehehai/VoxtMini/internal/vad"
)

// said is a text of n words.
func said(n int) string { return strings.Repeat("话", n) + "。" }

// dictation is a "嗯", a pause, then n stretches of 10 s of speech, each
// followed by half a second of silence.
func dictation(n int) []byte {
	pcm := append(tone(500*time.Millisecond, 0.3), silence(700*time.Millisecond)...)
	for range n {
		pcm = append(append(pcm, tone(10*time.Second, 0.3)...), silence(500*time.Millisecond)...)
	}
	return pcm
}

// shortASR is the fake's ASR with Silero.
func shortASR(t *testing.T, o omnitest.Opts) (*fake, *ASR) {
	t.Helper()
	o.Delay = max(o.Delay, 10*time.Millisecond)
	f := newFake(t, o, nil)
	v, err := NewVAD(f.rt, f.model(VADSilero))
	if err != nil {
		t.Fatal(err)
	}
	return f, f.asr(t, ASRAccurate).WithVAD(v)
}

// liveResult is what a live session of pcm ends with, the preview having
// heard all of it.
func liveResult(t *testing.T, a *ASR, pcm []byte) asr.Result {
	t.Helper()
	st, err := a.Open(t.Context(), asr.StreamRequest{Lang: "zh", Hints: []string{"VoxtMini"}})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := st.(*live)
	for _, part := range asr.Frames(pcm, 10*time.Second, sampleRate) {
		if err := st.Send(part); err != nil {
			t.Fatal(err)
		}
		eventually(t, "the preview", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.queued == 0 })
	}
	eventually(t, "a partial", func() bool { return st.(asr.Salvager).Salvage() != "" })
	if err := st.Finish(); err != nil {
		t.Fatal(err)
	}
	evs := drain(t, st)
	last := evs[len(evs)-1]
	if last.Kind != asr.EventFinal {
		t.Fatalf("last %+v", last)
	}
	return last.Result
}

// TestShortFinalRepaired: 43 s of speech that came out as "嗯。" is
// recognised again in pieces cut in its pauses, each a request of its own
// without the preview's encodings.
func TestShortFinalRepaired(t *testing.T) {
	t.Parallel()
	f, a := shortASR(t, omnitest.Opts{Texts: []string{"嗯。", "嗯，", said(40)}, RealtimeSession: fakeSession})
	pcm := dictation(4)
	res := liveResult(t, a, pcm)
	finals := f.records("final")
	if len(finals) < 5 || res.Text != "嗯，"+strings.Repeat(said(40), len(finals)-2) || res.Short || res.Live || res.Duration != asr.Duration(pcm, sampleRate) {
		t.Fatalf("%d requests, result %+v", len(finals), res)
	}
	if n := len(f.records("vad-timestamps")); n != 1 {
		t.Errorf("%d looks for the speech", n)
	}
	total := 0
	for i, r := range finals[1:] {
		if r.Fields["language"] != "zh" || r.Fields["prompt"] != "VoxtMini" || r.Samples > samplesOf(repairMax) {
			t.Errorf("piece %d: %+v", i+1, r)
		}
		if total += r.Samples; r.Samples > sampleRate && total*2 < len(pcm) && !slices.Equal(pcm[total*2-320:total*2+320], silence(20*time.Millisecond)) {
			t.Errorf("piece %d ends in speech, at %v", i+1, pcmDuration(total*2))
		}
	}
	if !f.logged("only 0 words for 40.") || !f.logged("took the new text (complete)") || f.logged("话") {
		t.Error("the log does not say what happened, or has the text")
	}
}

// The preview's handoff goes with the first request only.
func TestShortFinalHandoff(t *testing.T) {
	t.Parallel()
	f, a := shortASR(t, omnitest.Opts{Texts: []string{"嗯。", said(40)}, RealtimeSession: fakeSession})
	if res := liveResult(t, a, dictation(2)); res.Short || asr.SpokenUnits(res.Text) < 80 {
		t.Fatalf("result %+v", res)
	}
	for i, r := range f.records("final") {
		if _, ok := r.Fields["realtime_session"]; ok != (i == 0) {
			t.Errorf("request %d: handoff %v", i+1, ok)
		}
	}
	if !f.logged("preview handoff true") {
		t.Error("the log does not say the preview's encodings were used")
	}
}

// TestShortFinalPreview: pieces no better leave the live preview's text
// when it has clearly more, else the first text; both say Short.
func TestShortFinalPreview(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		preview, text string
		live          bool
	}{
		{said(100), said(100), true},
		{"嗯，好。", "嗯。", false},
	} {
		_, a := shortASR(t, omnitest.Opts{Texts: []string{"嗯。"}, Preview: tc.preview})
		if res := liveResult(t, a, dictation(4)); res.Text != tc.text || res.Live != tc.live || !res.Short {
			t.Errorf("%q: %+v", tc.preview, res)
		}
	}
}

// TestShortFinalFile: a whole recording (Retry, MCP) has the same guard;
// ordinary, short and silent ones cost no request more.
func TestShortFinalFile(t *testing.T) {
	t.Parallel()
	pauses := silence(44 * time.Second)
	copy(pauses[20*asr.BytesPerSecond:], tone(4*time.Second, 0.3))
	for _, tc := range []struct {
		name        string
		o           omnitest.Opts
		pcm         []byte
		text        string
		short       bool
		finals, vad int // finals < 0: at least so many
	}{
		{"repaired", omnitest.Opts{Texts: []string{"嗯。", said(40)}}, dictation(4), "", false, -4, 1},
		{"still short", omnitest.Opts{Text: "嗯。"}, dictation(4), "嗯。", true, -4, 1},
		{"no text at all", omnitest.Opts{Text: " "}, dictation(4), "", true, -4, 1},
		{"ordinary", omnitest.Opts{Text: said(60)}, dictation(4), said(60), false, 1, 0},
		{"few words, long pauses", omnitest.Opts{Text: "好的，就这样。"}, pauses, "好的，就这样。", false, 1, 1},
		{"a short 嗯", omnitest.Opts{Text: "嗯。"}, tone(3*time.Second, 0.3), "嗯。", false, 1, 0},
		{"a short 好的", omnitest.Opts{Text: "好的。"}, tone(7*time.Second, 0.3), "好的。", false, 1, 0},
		{"a number read out", omnitest.Opts{Text: "13812345678"}, tone(12*time.Second, 0.3), "13812345678", false, 1, 0},
		{"an echo on silence", omnitest.Opts{Text: " ", Echo: true}, silence(20 * time.Second), "", false, 2, 1},
		{"the pieces fail", omnitest.Opts{Text: "嗯。", FailFrom: 2}, dictation(4), "嗯。", true, 2, 1},
		{"the last pieces fail", omnitest.Opts{Texts: []string{"嗯。", said(40)}, FailFrom: 4}, dictation(4), said(40) + said(40), true, 4, 1},
		{"Silero fails", omnitest.Opts{Texts: []string{"嗯。", said(40)}, Mode: omnitest.ModeVADError}, dictation(4), "", false, -4, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, a := shortASR(t, tc.o)
			res, err := a.Transcribe(t.Context(), asr.FileRequest{Audio: tc.pcm, Lang: "zh", Hints: []string{"VoxtMini", "MLX"}})
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "repaired" || tc.name == "Silero fails" {
				tc.text = strings.Repeat(said(40), len(f.records("final"))-1)
			}
			if res.Text != tc.text || res.Short != tc.short {
				t.Errorf("result %+v", res)
			}
			if n := len(f.records("final")); n != tc.finals && (tc.finals > 0 || n < -tc.finals) {
				t.Errorf("%d Finals, want %d", n, tc.finals)
			}
			if n := len(f.records("vad-timestamps")); n != tc.vad {
				t.Errorf("%d looks for the speech, want %d", n, tc.vad)
			}
		})
	}
}

// A repair takes at most half of the time left, so that the first text
// still comes; a cancelled one is a cancelled Final.
func TestShortFinalStopped(t *testing.T) {
	t.Parallel()
	f, a := shortASR(t, omnitest.Opts{Texts: []string{"嗯。", said(40)}, Delay: 700 * time.Millisecond})
	if _, err := a.Transcribe(t.Context(), asr.FileRequest{Audio: tone(time.Second, 0.3)}); err != nil {
		t.Fatal(err) // the servers are up
	}
	if _, err := a.vad.Speech(t.Context(), tone(time.Second, 0.3), sampleRate); err != nil {
		t.Fatal(err)
	}
	a = a.WithFirstText("嗯。")
	ctx, cancel := context.WithTimeout(t.Context(), 1900*time.Millisecond)
	defer cancel()
	res, err := a.Transcribe(ctx, asr.FileRequest{Audio: dictation(4)})
	if err != nil || res.Text != "嗯。" || !res.Short {
		t.Errorf("out of time: %+v, %v", res, err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	had := len(f.records("final"))
	go func() {
		for len(f.records("final")) < had+2 && ctx.Err() == nil {
			time.Sleep(10 * time.Millisecond)
		}
		cancel()
	}()
	if res, err := a.Transcribe(ctx, asr.FileRequest{Audio: dictation(4)}); asr.KindOf(err) != asr.KindCancelled {
		t.Errorf("cancelled: %+v, %v", res, err)
	}
}

// TestShortPiece: in a long session, a background piece or the rest after
// the pieces that comes out too short is repaired on its own.
func TestShortPiece(t *testing.T) {
	t.Parallel()
	run := func(texts ...string) (*fake, asr.Result) {
		f, a := shortASR(t, omnitest.Opts{Texts: texts, Preview: said(200)})
		// One piece of 11.5 to 22 s, then the rest.
		a = a.WithPieces(Pieces{After: 22 * time.Second, Min: 11 * time.Second, Target: 22 * time.Second, Max: 22 * time.Second})
		st, err := a.Open(t.Context(), asr.StreamRequest{})
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		sendAll(t, st, dictation(3))
		eventually(t, "a piece", func() bool { return piecesDone(st) == 1 })
		if err := st.Finish(); err != nil {
			t.Fatal(err)
		}
		evs := drain(t, st)
		return f, evs[len(evs)-1].Result
	}
	// The piece: "嗯。", then its own pieces and the rest.
	f, res := run("嗯。", said(40))
	if n := asr.SpokenUnits(res.Text); n < 120 || res.Short || res.Live || strings.Contains(res.Text, "嗯") {
		t.Errorf("piece: %d words, %+v", n, res)
	}
	if !f.logged("took the new text") {
		t.Error("the piece was not repaired")
	}
	// The rest.
	f, res = run(said(60), "嗯。", said(40))
	if n := asr.SpokenUnits(res.Text); n < 60+80 || !strings.HasPrefix(res.Text, said(60)) || res.Short || !f.logged("took the new text") {
		t.Errorf("rest: %d words, %+v", n, res)
	}
	// The rest stays short: the preview has the whole session.
	if _, res = run(said(60), "嗯。"); res.Text != said(200) || !res.Short || !res.Live {
		t.Errorf("rest still short: %+v", res)
	}
}

// TestSalvageShortPiece: pieces that lack speech the preview has do not
// win over it.
func TestSalvageShortPiece(t *testing.T) {
	t.Parallel()
	s := &live{pc: &pieces{done: 200, texts: []string{said(60), "嗯。"}, owed: 15}, previewed: 200}
	s.asm.apply(1, 0, said(63), true)
	if got := s.Salvage(); got != said(60)+"嗯。" {
		t.Errorf("a preview no better: %q", got)
	}
	s.asm.apply(2, 0, said(130), true)
	if got := s.Salvage(); got != said(130) {
		t.Errorf("a fuller preview: %q", got)
	}
}

func TestCutPauses(t *testing.T) {
	t.Parallel()
	tun := qwenTuning()
	at := func(s float64) int { return int(s * sampleRate) }
	pcm := silence(40 * time.Second)
	segs := []vad.Segment{{Start: at(0), End: at(0.6)}, {Start: at(4), End: at(9)}, {Start: at(9.5), End: at(12)}, {Start: at(30), End: at(39)}}
	got := cutPauses(pcm, segs, tun)
	// The first pause, though 12–30 s is the longest; the silence there is
	// no piece of its own.
	if len(got) < 3 || got[0] != (vad.Segment{Start: 0, End: at(2.3)}) || got[len(got)-1].End != at(40) {
		t.Errorf("pieces %v", got)
	}
	for i, p := range got {
		if speechTime(segs, p.Start, p.End) == 0 || p.End-p.Start > samplesOf(repairMax) || i > 0 && p.Start < got[i-1].End {
			t.Errorf("piece %d: %v", i, p)
		}
	}
	// No pause at all, of every length a repair may get: still two pieces
	// or more, nothing lost.
	for sec := 8; sec <= 60; sec++ {
		pcm := tone(time.Duration(sec)*time.Second, 0.3)
		all := []vad.Segment{{Start: 0, End: len(pcm) / 2}}
		got := cutPauses(pcm, all, tun)
		if n := speechTime(got, 0, len(pcm)/2); len(got) < 2 || n != time.Duration(sec)*time.Second {
			t.Errorf("%d s: %v", sec, got)
		}
	}
}

// TestLeastSpokenEval: every eval clip has several times the words
// asr.LeastSpoken asks of its speech (docs/eval.md "A Final far too
// short"; the speech by the energy detector, Silero needs a Mac).
func TestLeastSpokenEval(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../testdata/eval/clips.json")
	if err != nil {
		t.Fatal(err)
	}
	var set struct{ Clips []struct{ ID, Text string } }
	if err := json.Unmarshal(raw, &set); err != nil || len(set.Clips) == 0 {
		t.Fatal(err)
	}
	for _, c := range set.Clips {
		wav, err := os.ReadFile(filepath.Join("../../testdata/eval", c.ID+".wav"))
		if err != nil {
			t.Fatal(err)
		}
		pcm, _, _, err := asr.ReadWAV(wav)
		if err != nil {
			t.Fatal(err)
		}
		speech := speechTime(vad.Analyze(pcm, sampleRate, vad.Params{}).Segments, 0, len(pcm)/2)
		rate := float64(asr.SpokenUnits(c.Text)) / speech.Seconds()
		t.Logf("%-12s %5.2f s, %5.2f s of speech, %.2f words a second of it", c.ID, asr.Duration(pcm, sampleRate).Seconds(), speech.Seconds(), rate)
		if rate < 3*0.5 {
			t.Errorf("%s: %.2f words a second", c.ID, rate)
		}
	}
}
