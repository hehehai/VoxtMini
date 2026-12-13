package session

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hehehai/VoxtMini/internal/settings"
	"github.com/hehehai/VoxtMini/internal/store"
)

// Manager runs one session at a time. Goroutine-safe.
type Manager struct {
	cfg Config

	mu sync.Mutex
	// pub orders publication: taken before mu is released, so snapshots
	// reach OnChange in the order of their revisions.
	pub  sync.Mutex
	cur  *run
	snap Snapshot // the current (or last) session's
	rev  uint64
	last string // the last result delivered or shown, for "paste the last result"
}

// New returns a Manager; nothing runs until Start.
func New(cfg Config) *Manager {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Settings == nil {
		cfg.Settings = settings.Defaults
	}
	if cfg.Locale == nil {
		cfg.Locale = func() string { return "en" }
	}
	if cfg.Log == nil {
		cfg.Log = func(string, string) {}
	}
	if cfg.NewID == nil {
		var n int
		cfg.NewID = func() string { // Start holds m.mu
			n++
			return "s" + strconv.Itoa(n)
		}
	}
	def := func(d *time.Duration, v time.Duration) {
		if *d <= 0 {
			*d = v
		}
	}
	def(&cfg.MaxRecording, DefaultMaxRecording)
	def(&cfg.MinRecording, DefaultMinRecording)
	def(&cfg.ASRTimeout, DefaultASRTimeout)
	def(&cfg.ASRPerSecond, DefaultASRPerSecond)
	def(&cfg.AudioRetention, DefaultAudioRetention)
	def(&cfg.LLMFirstToken, DefaultLLMFirstToken)
	def(&cfg.LLMStall, DefaultLLMStall)
	def(&cfg.LLMPerChar, DefaultLLMPerChar)
	def(&cfg.LLMTimeout, DefaultLLMTimeout)
	def(&cfg.WriteTimeout, DefaultWriteTimeout)
	def(&cfg.ReadTimeout, DefaultReadTimeout)
	def(&cfg.DeliverTime, DefaultDeliverTimeout)
	def(&cfg.StopGrace, DefaultStopGrace)
	def(&cfg.WaitNote, DefaultWaitNote)
	def(&cfg.MicStartLimit, DefaultMicStartLimit)
	return &Manager{cfg: cfg, snap: Snapshot{State: Idle}}
}

// Current is the current session's snapshot (or the last one's, ended;
// Idle before the first).
func (m *Manager) Current() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.snap.clone()
}

// Last is the last result a session delivered or showed ("" for none):
// what "paste the last result" pastes.
func (m *Manager) Last() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.last
}

// SetLast remembers a result as the last one (the app reads the newest
// history entry at launch).
func (m *Manager) SetLast(text string) {
	m.mu.Lock()
	if m.last == "" {
		m.last = text
	}
	m.mu.Unlock()
}

// Start begins a session: it records at once, and resolves the services
// meanwhile. It fails with ErrBusy while a session is live.
func (m *Manager) Start(req StartRequest) (string, error) {
	m.mu.Lock()
	if m.cur != nil {
		m.mu.Unlock()
		return "", ErrBusy
	}
	at := req.At
	if at.IsZero() {
		at = m.cfg.Now()
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &run{
		m: m, id: m.cfg.NewID(), req: req, settings: m.cfg.Settings(), ctx: ctx, cancel: cancel,
		stop: make(chan struct{}),
	}
	m.cur = r
	m.snap = Snapshot{
		ID: r.id, Kind: req.Kind, State: r.firstState(), Try: req.Try, HoldBinding: req.HoldBinding,
		Target: req.Target, StartedAt: at,
	}
	if req.MicPrompt && m.snap.State == Recording {
		m.snap.Waiting = WaitPermission
	}
	if req.Kind == store.KindTranslate {
		r.target = TranslateTarget(r.settings, m.cfg.Locale(), req.TargetLanguage)
		m.snap.TargetLanguage = r.target
	}
	if t := req.Text; t != nil {
		m.snap.Raw, m.snap.Selection = strings.TrimSpace(t.Raw), t.Selection
	}
	m.publishLocked(nil)
	r.startScene()
	go r.main()
	return r.id, nil
}

// Stop ends the recording of session id; it goes on to recognition. A
// session that is not recording, or not the current one, is left alone.
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	r := m.cur
	ok := r != nil && r.id == id && m.snap.State == Recording
	m.mu.Unlock()
	if ok {
		r.stopOnce.Do(func() { close(r.stop) })
	}
}

// Cancel ends session id where it is: nothing more is delivered or kept.
func (m *Manager) Cancel(id string) {
	m.mu.Lock()
	r := m.cur
	ok := r != nil && r.id == id
	m.mu.Unlock()
	if ok {
		r.cancelled.Store(true)
		r.cancel()
	}
}

// update changes the snapshot of run r, if r is still the current,
// live session, and publishes it.
func (m *Manager) update(r *run, fn func(*Snapshot)) {
	m.mu.Lock()
	if m.cur != r {
		m.mu.Unlock()
		return
	}
	fn(&m.snap)
	m.publishLocked(nil)
}

// end makes r's session end in state st (once). Before the end is
// published, kept (when not nil) gets the final snapshot: the history
// entry exists by the time the UI sees the end.
func (m *Manager) end(r *run, st State, fn func(*Snapshot), kept func(Snapshot)) {
	m.mu.Lock()
	if m.cur != r {
		m.mu.Unlock()
		return
	}
	if fn != nil {
		fn(&m.snap)
	}
	m.snap.State = st
	m.cur = nil // keep the snapshot, not the recording or the services
	if st == Done && m.snap.Result != "" && !m.snap.Try {
		m.last = m.snap.Result
	}
	m.publishLocked(kept)
}

// publishLocked advances the revision and releases mu before calling out.
func (m *Manager) publishLocked(kept func(Snapshot)) {
	m.rev++
	m.snap.Rev = m.rev
	s := m.snap.clone()
	m.pub.Lock()
	m.mu.Unlock()
	if kept != nil {
		kept(s)
	}
	if m.cfg.OnChange != nil {
		m.cfg.OnChange(s)
	}
	m.pub.Unlock()
}
