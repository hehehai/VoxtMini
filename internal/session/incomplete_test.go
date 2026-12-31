package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// TestIncomplete: a text far too short for its speech goes on, with a
// warning that says so (or that the live text is used), and the entry
// keeps the recording for Retry. The local models judge their own texts;
// of the others' only fillers from many seconds of speech are.
func TestIncomplete(t *testing.T) {
	live := "明天下午三点我们开会，讨论预算。"
	speechy := &fakeVAD{speaks: func(int) bool { return true }}
	for _, tc := range []struct {
		name   string
		prov   asr.Provider
		vad    *fakeVAD
		quiet  bool // hardly any speech
		frames int
		raw    string
		result string
		kind   asr.Kind // the problem's error
		fine   bool     // no problem at all
	}{
		{"still short", &fakeStreamer{final: "嗯。", short: true}, speechy, false, 5, "嗯。", "嗯。", asr.KindIncomplete, false},
		{"the live text", &fakeStreamer{final: live, short: true, live: true}, speechy, false, 5, live, live, "", false},
		{"no text of the speech", &fakeStreamer{final: " ", short: true, silent: true}, speechy, false, 5, "", "", asr.KindIncomplete, false},
		{"a file", &fakeFile{text: "嗯。", short: true}, speechy, false, 5, "嗯。", "嗯。", asr.KindIncomplete, false},
		{"another model, only a filler", &fakeStreamer{final: "嗯。"}, nil, false, 95, "嗯。", "嗯。", asr.KindIncomplete, false},
		{"another model, a file, only a filler", &fakeFile{text: "Um."}, nil, false, 95, "Um.", "Um.", asr.KindIncomplete, false},
		{"another model, a word", &fakeStreamer{final: "好。"}, nil, false, 95, "好。", "好。", "", true},
		{"another model, hardly any speech", &fakeStreamer{final: "嗯。"}, nil, true, 95, "嗯。", "嗯。", "", true},
		{"another model, a short recording", &fakeStreamer{final: "嗯。"}, nil, false, 20, "嗯。", "嗯。", "", true},
		{"the local model found it right", &fakeStreamer{final: "嗯。"}, speechy, false, 95, "嗯。", "嗯。", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.prov, nil, nil)
			if tc.vad != nil {
				h.vadModel = &fakeVAD{speaks: tc.vad.speaks}
			}
			if tc.quiet {
				h.audio.speaks = func(n int) bool { return n < 10 }
			}
			id := h.start()
			h.speak(id, tc.frames)
			end := h.rec.wait(t)
			if end.State != Done || end.Raw != tc.raw || end.Result != tc.result || end.Inserted != (tc.result != "") || end.Recording == tc.fine {
				t.Fatalf("end %+v", end)
			}
			es := h.hist.all()
			if len(es) != 1 || es[0].Status != store.StatusDone || (es[0].Error == "") != tc.fine || (es[0].Audio == "") != tc.fine || writeFileForTest(t, h.hist.dir, id+".wav") == tc.fine {
				t.Fatalf("entries %+v", es)
			}
			if tc.fine {
				if end.Problem != nil {
					t.Errorf("problem %+v", end.Problem)
				}
				return
			}
			if p := end.Problem; p == nil || p.Code != ProblemASR || !p.Degraded || asr.KindOf(p.Err) != tc.kind {
				t.Errorf("problem %+v", p)
			}
			if es[0].AudioUntil.IsZero() {
				t.Error("the recording has no end")
			}
		})
	}
}

// TestRetryIncomplete: a retry whose text is still far too short keeps
// the recording, and the entry's own text unless the new one has more.
func TestRetryIncomplete(t *testing.T) {
	for _, tc := range []struct {
		name, had, text, raw string
		status               store.Status
	}{
		{"no better", "明天下午开会。", "嗯。", "明天下午开会。", store.StatusFailed},
		{"more", "嗯。", "明天下午。", "明天下午。", store.StatusDone},
		{"the entry had none", "", "嗯。", "嗯。", store.StatusDone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, e := retryHarness(t, &fakeFile{text: tc.text, short: true}, nil, false)
			e.RawText, e.Result = tc.had, tc.had
			out, err := h.m.Retry(t.Context(), RetryRequest{Entry: e})
			if (err != nil) != (tc.status == store.StatusFailed) || err != nil && asr.KindOf(err) != asr.KindIncomplete {
				t.Fatalf("error %v", err)
			}
			if out.Status != tc.status || out.RawText != tc.raw || out.Result != tc.raw || out.Error == "" || out.Audio != e.Audio || !out.AudioUntil.Equal(e.AudioUntil) {
				t.Fatalf("entry %+v", out)
			}
			if !writeFileForTest(t, h.hist.dir, "e1.wav") {
				t.Error("the recording went")
			}
		})
	}
	t.Run("another model, only a filler", func(t *testing.T) {
		h, e := retryHarness(t, &fakeFile{text: "嗯。"}, nil, false)
		pcm := append(make([]byte, asr.BytesPerSecond), tone(12*asr.BytesPerSecond, 220, 0.14)...)
		if err := os.WriteFile(filepath.Join(h.hist.dir, "e1.wav"), asr.WAV(pcm, asr.SampleRate), 0o644); err != nil {
			t.Fatal(err)
		}
		e.AudioUntil = time.Now().Add(time.Hour)
		if out, err := h.m.Retry(t.Context(), RetryRequest{Entry: e}); err != nil || out.Error == "" || out.Audio != e.Audio {
			t.Fatalf("entry %+v, %v", out, err)
		}
	})
}

// TestRewriteNoInstruction: an instruction that stays only fillers from
// seconds of speech never reaches the language model, with a selection or
// without: the session fails, the entry keeps the recording and the
// selection for Retry. Any word, the live text and a short "嗯" go on.
func TestRewriteNoInstruction(t *testing.T) {
	short := &fakeStreamer{final: "嗯。", short: true}
	for _, tc := range []struct {
		name, sel string
		prov      *fakeStreamer
		stops     bool
	}{
		{"a selection", "Hey team.", short, true},
		{"no selection", "", short, true},
		{"a word", "Hey team.", &fakeStreamer{final: "嗯，短。", short: true}, false},
		{"the live text", "Hey team.", &fakeStreamer{final: "改短一点。", short: true, live: true}, false},
		{"a short 嗯", "Hey team.", &fakeStreamer{final: "嗯。"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := &fakeLLM{text: "Team."}
			h := newHarness(t, tc.prov, model, func(c *Config, _ *settings.Settings) {
				c.Select = &fakeSelector{text: tc.sel, delay: 100 * time.Millisecond} // later than the recognition
			})
			id, err := h.m.Start(StartRequest{Kind: store.KindRewrite, Target: slack})
			if err != nil {
				t.Fatal(err)
			}
			h.speak(id, 5)
			end := h.rec.wait(t)
			es := h.hist.all()
			if len(es) != 1 || len(h.text.pastes()) != 0 {
				t.Fatalf("entries %+v, pasted %q", es, h.text.pastes())
			}
			if n := len(model.requests()); (n == 0) != tc.stops {
				t.Errorf("%d requests to the language model", n)
			}
			if !tc.stops {
				if end.State != Done || end.Result != "Team." || !end.Card {
					t.Errorf("end %+v", end)
				}
				return
			}
			if p := end.Problem; end.State != Failed || end.Card || end.Result != "" || !end.Recording || p == nil || !p.Degraded || asr.KindOf(p.Err) != asr.KindIncomplete {
				t.Fatalf("end %+v", end)
			}
			e := es[0]
			if e.Status != store.StatusFailed || e.Audio == "" || e.AudioUntil.IsZero() || e.SourceText != tc.sel || e.PromptText != "嗯。" || e.Result != "" {
				t.Fatalf("entry %+v", e)
			}
			// Retry: still no instruction, then one.
			h.asr = &fakeFile{text: "嗯。", short: true}
			e, err = h.m.Retry(t.Context(), RetryRequest{Entry: e})
			if asr.KindOf(err) != asr.KindIncomplete || e.Audio == "" || len(model.requests()) != 0 {
				t.Fatalf("retried %+v, %v", e, err)
			}
			h.asr = &fakeFile{text: "改短一点。"}
			e, err = h.m.Retry(t.Context(), RetryRequest{Entry: e})
			if err != nil || e.Status != store.StatusDone || e.Result != "Team." || e.PromptText != "改短一点。" || e.Audio != "" || len(model.requests()) != 1 {
				t.Fatalf("retried %+v, %v", e, err)
			}
		})
	}
	// Nor when the entry had no text at all.
	h, e := retryHarness(t, &fakeFile{text: "嗯。", short: true}, &fakeLLM{text: "x"}, false)
	e.Kind = store.KindRewrite
	if out, err := h.m.Retry(t.Context(), RetryRequest{Entry: e}); asr.KindOf(err) != asr.KindIncomplete || out.Result != "" || out.Audio == "" {
		t.Errorf("entry %+v, %v", out, err)
	}
}
