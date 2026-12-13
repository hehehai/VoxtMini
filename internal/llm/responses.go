package llm

import (
	"net/http"
	"strings"
)

// Responses is the OpenAI Responses API transport (POST {base}/responses,
// GET {base}/models), for a service that offers it (Preset.Responses:
// OpenAI, xAI, Volcengine Ark, DashScope, a custom server). System
// messages become instructions, the others input; nothing is stored (store:false); the
// API has no stop sequences or seed, so Request.Stop and Seed are not sent.
type Responses struct {
	httpTransport
}

// minOutputTokens is OpenAI's smallest max_output_tokens (a lower value is
// refused; llm.Probe asks for 8).
const minOutputTokens = 16

// NewResponses returns a Responses API backend for p (a resolved preset).
// client nil means http.DefaultClient; secrets may be nil for a keyless
// local server.
func NewResponses(p Preset, client *http.Client, secrets Secrets) *Responses {
	p.Transport = TransportResponses
	return &Responses{httpTransport: httpTransport{preset: p, client: client, secrets: secrets}}
}

func (r *httpTransport) responsesBody(b map[string]any, req Request, store bool) {
	var system []string
	input := make([]Message, 0, len(req.Messages))
	for _, m := range req.Messages {
		if m.Role == System {
			system = append(system, m.Content)
			continue
		}
		input = append(input, m)
	}
	b["input"], b["stream"] = input, req.OnDelta != nil
	if store {
		b["store"] = false
	}
	if instr := strings.TrimSpace(strings.Join(system, "\n\n")); instr != "" {
		b["instructions"] = instr
	}
	if req.MaxTokens > 0 {
		b["max_output_tokens"] = max(req.MaxTokens, minOutputTokens)
	}
	if searches(r.search, req) {
		b["tools"] = []any{map[string]any{"type": "web_search"}}
	}
}
