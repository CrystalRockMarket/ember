package llm

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/CrystalRockMarket/ember/internal/config"
)

// Tier selects which model handles a request.
type Tier int

const (
	Fast Tier = iota
	Strong
)

// Router picks an endpoint, falls back when one is down, and enforces
// the hourly call budget for background work.
type Router struct {
	cfg   *config.Config
	mu    sync.Mutex
	calls []time.Time
	Spent Usage
}

func NewRouter(cfg *config.Config) *Router { return &Router{cfg: cfg} }

var ErrBudget = errors.New("hourly model-call budget reached (llm.max_calls_per_hour)")
var ErrNoModel = errors.New("no model configured: add DEEPSEEK_API_KEY to /etc/ember/secrets.env or set up a local model (ember local assess)")

func (r *Router) endpoint(t Tier) Endpoint {
	c := r.cfg.LLM
	to := time.Duration(c.TimeoutSeconds) * time.Second
	if c.Escalate == "always" {
		t = Strong
	}
	if c.Escalate == "never" {
		t = Fast
	}
	if t == Strong && c.StrongModel != "" {
		return Endpoint{Label: "strong", BaseURL: c.BaseURL, Model: c.StrongModel, APIKey: c.APIKey, Timeout: to * 2}
	}
	return Endpoint{Label: "fast", BaseURL: c.BaseURL, Model: c.FastModel, APIKey: c.APIKey, Timeout: to}
}

func (r *Router) local() Endpoint {
	c := r.cfg.LLM
	return Endpoint{Label: "local", BaseURL: c.LocalURL, Model: c.LocalModel, Timeout: time.Duration(c.TimeoutSeconds) * 3 * time.Second}
}

// Available reports whether any model can be used.
func (r *Router) Available() bool {
	return r.cfg.LLM.Enabled && ((r.cfg.LLM.APIKey != "" && r.cfg.LLM.FastModel != "") || r.local().Ready())
}

// Describe names the model that would handle a tier.
func (r *Router) Describe(t Tier) string {
	if r.cfg.LLM.PreferLocal && r.local().Ready() {
		return "local " + r.cfg.LLM.LocalModel
	}
	if r.cfg.LLM.APIKey == "" && r.local().Ready() {
		return "local " + r.cfg.LLM.LocalModel
	}
	return r.endpoint(t).Model
}

// Chat runs one completion. background=true counts against the budget.
func (r *Router) Chat(ctx context.Context, t Tier, msgs []Message, tools []Tool, background bool) (Message, string, error) {
	if !r.cfg.LLM.Enabled {
		return Message{}, "", errors.New("llm.enabled = false")
	}
	if background && !r.take() {
		return Message{}, "", ErrBudget
	}
	var order []Endpoint
	cloud := r.endpoint(t)
	loc := r.local()
	if r.cfg.LLM.PreferLocal && loc.Ready() {
		order = append(order, loc)
	}
	if r.cfg.LLM.APIKey != "" && cloud.Ready() {
		order = append(order, cloud)
		if t == Strong { // strong model down? the fast one is better than nothing
			order = append(order, r.endpoint(Fast))
		}
	}
	if !r.cfg.LLM.PreferLocal && loc.Ready() {
		order = append(order, loc)
	}
	if len(order) == 0 {
		return Message{}, "", ErrNoModel
	}
	var lastErr error
	for _, ep := range order {
		m, u, err := ep.Chat(ctx, msgs, tools)
		if err == nil {
			r.mu.Lock()
			r.Spent.PromptTokens += u.PromptTokens
			r.Spent.CompletionTokens += u.CompletionTokens
			r.Spent.TotalTokens += u.TotalTokens
			r.mu.Unlock()
			return m, ep.Model, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	return Message{}, "", lastErr
}

func (r *Router) take() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	cut := time.Now().Add(-time.Hour)
	k := 0
	for _, t := range r.calls {
		if t.After(cut) {
			r.calls[k] = t
			k++
		}
	}
	r.calls = r.calls[:k]
	if r.cfg.LLM.MaxCallsPerHour > 0 && len(r.calls) >= r.cfg.LLM.MaxCallsPerHour {
		return false
	}
	r.calls = append(r.calls, time.Now())
	return true
}
