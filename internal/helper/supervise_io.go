package helper

import (
	"bytes"
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"fmt"
	"sort"
	"time"

	"github.com/hehehai/VoxtMini/internal/core"
	"github.com/hehehai/VoxtMini/internal/helper/proto"
)

func isClosed(ch chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

// handleLine routes the helper's stdout: responses to their calls, a job's
// notifications to its call's notify, others to OnNotify, log lines to
// the log.
func (p *proc) handleLine(line []byte) {
	at := time.Now()
	if p.pcmCalls.Load() > 0 && bytes.Contains(line, []byte(`"`+proto.MethodCapturePCM+`"`)) && p.handlePCM(line) {
		return
	}
	m, err := proto.Decode(line)
	if err != nil {
		p.Tail.Add("stdout: " + string(line))
		return
	}
	switch m.Kind() {
	case proto.KindResponse:
		p.mu.Lock()
		c := p.pending[m.ID]
		delete(p.pending, m.ID)
		p.mu.Unlock()
		if c != nil {
			c.resp, c.answered = m, at
			close(c.done)
		}
	case proto.KindNotification:
		var ref struct {
			Job string `json:"job"`
		}
		m.DecodeParams(&ref)
		if m.Method == proto.MethodLog {
			p.log(m)
		}
		var c *call
		if ref.Job != "" {
			p.mu.Lock()
			c = p.pending[ref.Job]
			p.mu.Unlock()
		}
		switch {
		case c != nil:
			if c.notify != nil {
				c.notify(m)
			}
		case ref.Job != "":
			// A job that answered already (or was never ours): dropped.
		case m.Method != proto.MethodLog && p.s.cfg.OnNotify != nil:
			p.s.cfg.OnNotify(m)
		}
	}
}

// handlePCM decodes the frame and its routing key in one pass, without
// copying the base64 into a RawMessage. The substring is only a hint:
// require exactly a notification (no id, result or error), with no duplicate
// or unknown keys. Anything else takes the normal path, including its more
// permissive decoding and its handling of malformed lines.
func (p *proc) handlePCM(line []byte) bool {
	var frame struct {
		Method string          `json:"method"`
		Params proto.PCMParams `json:"params"`
	}
	if err := jsonv2.Unmarshal(line, &frame, jsonv2.RejectUnknownMembers(true)); err != nil {
		return false
	}
	if frame.Method != proto.MethodCapturePCM || frame.Params.Job == "" {
		return false
	}
	p.mu.Lock()
	c := p.pending[frame.Params.Job]
	p.mu.Unlock()
	if c == nil {
		return true // late frame
	}
	if c.pcm == nil {
		return false
	}
	c.pcm(&frame.Params)
	return true
}

func (p *proc) log(m proto.Message) {
	var lp proto.LogParams
	if m.DecodeParams(&lp) != nil {
		return
	}
	level := core.Severity(lp.Level)
	switch level {
	case core.SeverityDebug, core.SeverityInfo, core.SeverityWarning, core.SeverityError:
	default:
		level = core.SeverityInfo
	}
	p.s.emit(core.LogEntry{Time: time.Now(), Level: level, Source: LogSource, Message: lp.Message})
}

// emit hands a log line to Config.Log, or the bus.
func (s *supervisor) emit(e core.LogEntry) {
	if s.cfg.Log != nil {
		s.cfg.Log(e)
		return
	}
	s.cfg.Bus.Publish(core.LogAppended{Entry: e})
}

func (p *proc) isClosed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

func (p *proc) running() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var ids []string
	for id, c := range p.pending {
		if proto.IsJob(c.method) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

// killFor kills the process for a reason of the supervisor's; exited
// reports it (and restarts it unless noRestart).
func (p *proc) killFor(reason FailReason, msg string, noRestart bool) {
	p.mu.Lock()
	if p.failReason == "" {
		p.failReason, p.failErr, p.noRestart = reason, msg, noRestart
	}
	p.mu.Unlock()
	p.Kill()
}

func (p *proc) write(m proto.Message) error {
	line, err := proto.Encode(m)
	if err != nil {
		return err
	}
	if len(line) > proto.MaxLine {
		return fmt.Errorf("request of %d bytes is over the protocol's limit", len(line))
	}
	if err := p.WriteLine(line); err != nil {
		return fmt.Errorf("writing to the helper: %v: %w", err, ErrExited)
	}
	return nil
}

// call sends a request and waits for its response (see Supervisor.Call),
// filling in tr's phases after Ready.
func (p *proc) call(ctx context.Context, id, method string, params any, c *call, tr *Trace) (json.RawMessage, error) {
	if id == "" {
		id = fmt.Sprintf("c%d", p.s.ctrlID.Add(1))
	}
	tr.ID = id
	req, err := proto.NewRequest(id, method, params)
	if err != nil {
		return nil, fmt.Errorf("%s params: %w", method, err)
	}
	if c == nil {
		c = &call{}
	}
	c.method, c.done = method, make(chan struct{})
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil, ErrExited
	}
	if _, dup := p.pending[id]; dup {
		p.mu.Unlock()
		return nil, fmt.Errorf("request id %s is already in flight: %w", id, core.ErrInvalid)
	}
	if c.pcm != nil {
		p.pcmCalls.Add(1)
		defer p.pcmCalls.Add(-1)
	}
	p.pending[id] = c
	p.mu.Unlock()
	if err := p.write(req); err != nil {
		p.drop(id)
		return nil, err
	}
	tr.Written = time.Since(tr.Start)

	select {
	case <-c.done:
		tr.answered(c)
		return c.result()
	case <-ctx.Done():
	}
	if !proto.IsJob(method) {
		p.drop(id)
		return nil, ctx.Err()
	}
	// Ask the helper to stop the job; it answers the job with "cancelled".
	go func() {
		cctx, cancel := context.WithTimeout(context.Background(), p.s.cfg.CancelGrace)
		defer cancel()
		p.call(cctx, "", proto.MethodJobCancel, proto.CancelParams{Job: id}, nil, &Trace{Start: time.Now()})
	}()
	grace := time.NewTimer(p.s.cfg.CancelGrace)
	defer grace.Stop()
	select {
	case <-c.done:
	case <-grace.C:
		p.s.cfg.Logf("helper: job %s did not stop within %s of being cancelled: restarting the helper", id, p.s.cfg.CancelGrace)
		p.killFor(FailStuck, fmt.Sprintf("job %s did not stop within %s of being cancelled", id, p.s.cfg.CancelGrace), false)
		<-c.done
	}
	tr.answered(c)
	return c.result()
}

func (p *proc) drop(id string) {
	p.mu.Lock()
	delete(p.pending, id)
	p.mu.Unlock()
}
