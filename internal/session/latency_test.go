package session

// An opt-in, headless local-ASR probe. Replay a bundled synthetic clip
// at microphone pace; no microphone, LLM, clipboard, UI or history writes.
import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hehehai/VoxtMini/internal/asr"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
	"github.com/hehehai/VoxtMini/internal/omni"
	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

type pacedClip []byte

func (pcm pacedClip) Record(ctx context.Context, id string, _ proto.CaptureParams, emit func(AudioEvent)) (proto.CaptureResult, error) {
	const frameBytes = asr.BytesPerSecond / 10
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	frames := 0
	for len(pcm) > 0 {
		select {
		case <-ctx.Done():
			return proto.CaptureResult{}, ctx.Err()
		case <-tick.C:
		}
		if frames == 0 {
			emit(AudioEvent{Started: &proto.CaptureStartedParams{Job: id, SampleRate: asr.SampleRate}})
		}
		n := min(frameBytes, len(pcm))
		emit(AudioEvent{PCM: &proto.PCMParams{Job: id, Seq: frames, Data: pcm[:n:n]}})
		frames++
		pcm = pcm[n:]
	}
	return proto.CaptureResult{Reason: proto.CaptureStopped, Frames: frames}, nil
}

func (pacedClip) Stop(context.Context, string) error { return nil }

func TestLocalPreviewLatency(t *testing.T) {
	dir := os.Getenv("VOXTMINI_EVAL_ASR_FAST_DIR")
	if dir == "" {
		t.Skip("set VOXTMINI_EVAL_ASR_FAST_DIR to a local Qwen3-ASR 0.6B snapshot")
	}
	bin, err := omni.Locate("", true)
	if err != nil {
		t.Fatal(err)
	}
	wav, err := os.ReadFile("../../testdata/eval/zh-plain-1.wav")
	if err != nil {
		t.Fatal(err)
	}
	pcm, rate, ch, err := asr.ReadWAV(wav)
	if err != nil || ch != 1 || rate != asr.SampleRate {
		t.Fatalf("clip: %d Hz %d channels: %v", rate, ch, err)
	}
	rt := omni.NewRuntime(omni.Config{Binary: bin})
	defer rt.Close()
	a, err := omni.NewASR(rt, omni.ASRFast, dir)
	if err != nil {
		t.Fatal(err)
	}
	prefs := settings.Defaults()
	prefs.General.MainLanguage = "zh"
	prefs.Features.Transcribe.Enhance = false
	for _, run := range []string{"first", "warm-1", "warm-2"} {
		var first time.Time
		done := make(chan Snapshot, 1)
		m := New(Config{
			Audio:    pacedClip(pcm),
			Settings: func() settings.Settings { return prefs },
			Resolve:  func(context.Context, ModelNeeds, settings.Settings) (Services, error) { return Services{ASR: a}, nil },
			OnChange: func(s Snapshot) {
				if first.IsZero() && strings.TrimSpace(s.Partial) != "" {
					first = time.Now()
				}
				if s.State.Ended() {
					done <- s
				}
			},
		})
		id, err := m.Start(StartRequest{Kind: store.KindTranscribe, Try: true})
		if err != nil {
			t.Fatal(err)
		}
		select {
		case s := <-done:
			if s.State != Done || s.Result == "" || first.IsZero() {
				t.Fatalf("%s: %s, first=%v, problem=%v", run, s.State, first, s.Problem)
			}
			t.Logf("%s: audio=%v first-preview=%v after-end=%v result=%q", run, s.Timings.Audio, first.Sub(s.StartedAt).Round(time.Millisecond), time.Since(s.StoppedAt).Round(time.Millisecond), s.Result)
		case <-time.After(90 * time.Second):
			m.Cancel(id)
			t.Fatal("session timeout")
		}
	}
}
