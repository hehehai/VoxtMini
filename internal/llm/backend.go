package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// Transports: how a backend talks to its service (Preset.Transport,
// BackendInfo.Transport).
const (
	TransportOpenAI    = "openai"    // OpenAI-compatible chat completions
	TransportAnthropic = "anthropic" // the Anthropic Messages API
	TransportResponses = "responses" // the OpenAI Responses API (ProviderConfig.API "responses")
)

// NewBackend builds the HTTP backend of a remote service (remote models,
// docs/remote-models.md): its preset's transport, or the Responses API
// when cfg.API asks for it, over client (the family's proxy) with the key
// from secrets. Web search is
// on when cfg.WebSearch is and the service supports it on that transport
// (SearchSupported); it then applies to SkillRewrite requests only.
func NewBackend(cfg ProviderConfig, client *http.Client, secrets Secrets) (Backend, error) {
	p, err := cfg.Resolve()
	if err != nil {
		return nil, err
	}
	search := cfg.WebSearch && SearchSupported(p, "")
	switch p.Transport {
	case TransportOpenAI:
		b := NewOpenAI(p, client, secrets)
		b.search = search
		return b, nil
	case TransportAnthropic:
		b := NewAnthropic(p, client, secrets)
		b.search = search
		return b, nil
	case TransportResponses:
		b := NewResponses(p, client, secrets)
		b.search = search
		return b, nil
	}
	return nil, newErr(CodeConfig, "provider", p.ID, "field", "transport")
}

// ModelInfo is one entry of a remote service's model list.
type ModelInfo struct {
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"` // a display name, when the service gives one
	OwnedBy       string `json:"ownedBy,omitempty"`
	ContextLength int    `json:"contextLength,omitempty"`
}

// ModelLister is a backend that lists its service's models (every remote
// backend NewBackend returns).
type ModelLister interface {
	Models(ctx context.Context) ([]ModelInfo, error)
}

// Models lists the provider's models (GET {base}/models), or the preset's
// static list.
func (o *httpTransport) Models(ctx context.Context) ([]ModelInfo, error) {
	if o.preset.ModelsPath == "" {
		return staticModels(o.preset), nil
	}
	url := o.preset.BaseURL + o.preset.ModelsPath
	anthropic := o.preset.Transport == TransportAnthropic
	if anthropic {
		url += "?limit=1000"
	}
	resp, err := o.send(ctx, http.MethodGet, url, nil, "", 0)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	decode := func(dst any) error {
		if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(dst); err != nil {
			e := newErr(CodeBadResponse, "provider", o.preset.ID, "detail", "models")
			e.Err = err
			return e
		}
		return nil
	}
	if anthropic {
		var r struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := decode(&r); err != nil {
			return nil, err
		}
		out := make([]ModelInfo, len(r.Data))
		for i, m := range r.Data {
			out[i] = ModelInfo{ID: m.ID, OwnedBy: "anthropic"}
		}
		return out, nil
	}
	var r struct {
		Data []struct {
			ID            string `json:"id"`
			OwnedBy       string `json:"owned_by"`
			ContextLength int    `json:"context_length"`
		} `json:"data"`
	}
	if err := decode(&r); err != nil {
		return nil, err
	}
	out := make([]ModelInfo, 0, len(r.Data))
	for _, m := range r.Data {
		out = append(out, ModelInfo{ID: strings.TrimPrefix(m.ID, "models/"), OwnedBy: m.OwnedBy, ContextLength: m.ContextLength})
	}
	return out, nil
}

func staticModels(p Preset) []ModelInfo {
	out := make([]ModelInfo, len(p.Models))
	for i, m := range p.Models {
		out[i] = ModelInfo{ID: m}
	}
	return out
}
