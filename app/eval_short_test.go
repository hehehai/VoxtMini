package main

// TestEvalShortFinal: the guard against a Final far too short for its
// speech (behavior.md 3.7b) on real models. No known audio makes the model
// fail, so its first answers are replaced by "嗯。" (omni.WithFirstText);
// the speech Silero finds, the cuts and the recognition in pieces are
// real. Each clip is recognised as a file and as a live session in real
// time, as usual and with the forced answer: the repaired text must be
// complete, and the usual runs must not have been touched. A clip of 25 s
// goes to the Final with the preview's encodings, 44 s is the user's, the
// long ones have background pieces.
// VOXTMINI_EVAL_ASR=asr.fast,… picks the models (asr.accurate by
// default), VOXTMINI_EVAL_QUICK=1 leaves the long clips out; the report is
// short-final.md.

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/eval"
	"github.com/hehehai/VoxtMini/internal/models"
	"github.com/hehehai/VoxtMini/internal/omni"
)

func TestEvalShortFinal(t *testing.T) {
	e := evalSetup(t)
	clips := []eval.Clip{synthLong(e.set, 25*time.Second), synthLong(e.set, 44*time.Second)}
	clips[0].ID, clips[1].ID = "synth-25", "synth-44"
	if !e.quick {
		for _, c := range e.set.All() {
			if c.Set == "long" {
				clips = append(clips, c)
			}
		}
	}
	exe, _ := os.Executable()
	server, err := omni.Locate(exe, true)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	repairs := 0
	rt := omni.NewRuntime(omni.Config{Binary: server, Log: func(level, msg string) {
		if strings.Contains(msg, "recognised again in") {
			mu.Lock()
			repairs++
			mu.Unlock()
		}
		if level != "debug" {
			t.Logf("omni %s: %s", level, msg)
		}
	}})
	defer rt.Close()
	silero, err := omni.NewVAD(rt, e.dir(t, models.VADSilero))
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{models.ASRAccurate}
	if env := strings.TrimSpace(os.Getenv("VOXTMINI_EVAL_ASR")); env != "" {
		ids = strings.Split(env, ",")
	}
	tb := table{head: []string{"model", "clip", "audio", "way", "first answer", "error", "wait for the text", "repairs", "short", "live"}}
	for _, id := range ids {
		a, err := omni.NewASR(rt, id, e.dir(t, id))
		if err != nil {
			t.Fatal(err)
		}
		a = a.WithVAD(silero)
		if _, err := a.Transcribe(t.Context(), asr.FileRequest{Audio: clips[0].PCM[:asr.BytesPerSecond*3], Lang: "zh"}); err != nil {
			t.Fatalf("%s: %v", id, err) // warm: the server loads
		}
		for _, c := range clips {
			for _, way := range []string{"file", "live"} {
				if way == "live" && !a.Caps().Stream {
					continue // Whisper
				}
				var usual float64
				for _, forced := range []bool{false, true} {
					m, first := a, "the model's"
					if forced {
						m, first = a.WithFirstText("嗯。"), "嗯。"
					}
					mu.Lock()
					repairs = 0
					mu.Unlock()
					var res asr.Result
					if way == "file" {
						res, err = m.Transcribe(t.Context(), asr.FileRequest{Audio: c.PCM, Lang: "zh", Hints: e.set.Dictionary})
					} else {
						res, err = asr.StreamAll(t.Context(), m, asr.StreamRequest{Lang: "zh", Hints: e.set.Dictionary}, c.PCM, asr.Feed{Pace: 1})
					}
					if err != nil {
						t.Fatalf("%s %s %s: %v", id, c.ID, way, err)
					}
					mu.Lock()
					n := repairs
					mu.Unlock()
					rate := eval.Compare(c.Text, res.Text).Rate()
					tb.add(id, c.ID, c.Duration().Round(time.Second), way, first, pct(rate), ms(res.Latency), n, res.Short, res.Live)
					t.Logf("%s %s %s, forced %v: %s\n%s", id, c.ID, way, forced, pct(rate), res.Text)
					switch {
					case !forced:
						usual = rate
						if n > 0 || res.Short {
							t.Errorf("%s %s %s: an ordinary text was taken for a short one", id, c.ID, way)
						}
					case n == 0 || res.Short || rate > usual+0.10:
						t.Errorf("%s %s %s: not repaired: %d repairs, short %v, error %s (%s as usual)", id, c.ID, way, n, res.Short, pct(rate), pct(usual))
					}
				}
			}
		}
		rt.Unload(id)
	}
	e.report(t, "short-final.md", tb.String())
}
