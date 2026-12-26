package model

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/minimagate/waffle/internal/config"
)

var TierOrder = []string{"butter", "caramel", "maple"}

type Registry struct {
	cfg     config.Config
	mu      sync.Mutex
	keys    map[string]string
	facts   map[string]map[string]Facts
	loading map[string]chan struct{}
	warn    []string
}

func NewRegistry(cfg config.Config) *Registry {
	return &Registry{
		cfg:     cfg,
		keys:    map[string]string{},
		facts:   map[string]map[string]Facts{},
		loading: map[string]chan struct{}{},
	}
}

func (r *Registry) Warnings() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.warn...)
}

func (r *Registry) key(provider string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if k, ok := r.keys[provider]; ok {
		return k, nil
	}
	p, ok := r.cfg.Providers[provider]
	if !ok {
		return "", fmt.Errorf("unknown provider %q", provider)
	}
	k, err := config.Key(p.KeyEnv, p.KeyCmd)
	if err != nil {
		return "", fmt.Errorf("provider %s: %w", provider, err)
	}
	r.keys[provider] = k
	return k, nil
}

func (r *Registry) providerFacts(ctx context.Context, provider string) map[string]Facts {
	for {
		r.mu.Lock()
		if f, ok := r.facts[provider]; ok {
			r.mu.Unlock()
			return f
		}
		if ch, ok := r.loading[provider]; ok {
			r.mu.Unlock()
			select {
			case <-ch:
				continue
			case <-ctx.Done():
				return nil
			}
		}
		ch := make(chan struct{})
		r.loading[provider] = ch
		r.mu.Unlock()

		key, kerr := r.key(provider)
		if kerr != nil {
			r.mu.Lock()
			delete(r.loading, provider)
			close(ch)
			r.mu.Unlock()
			return nil
		}
		f, err := loadFacts(ctx, provider, r.cfg.Providers[provider].BaseURL, key, config.CacheDir())
		r.mu.Lock()
		delete(r.loading, provider)
		if err != nil {
			r.warn = append(r.warn, "model facts: "+err.Error())
			f = map[string]Facts{}
		}
		r.facts[provider] = f
		close(ch)
		r.mu.Unlock()
		return f
	}
}

func (r *Registry) Resolve(ctx context.Context, name string) (*Model, error) {
	slug, tier := name, ""
	if s, ok := r.cfg.Tiers[name]; ok {
		slug, tier = s, name
	}
	provider, id, ok := strings.Cut(slug, "/")
	if !ok {
		return nil, fmt.Errorf("%q is neither a tier nor a provider/model slug", name)
	}
	p, ok := r.cfg.Providers[provider]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q in %q", provider, slug)
	}
	key, err := r.key(provider)
	if err != nil {
		return nil, err
	}
	facts := r.providerFacts(ctx, provider)[id]
	if o, ok := r.cfg.Models[id]; ok {
		if o.ReasoningEffort != "" {
			facts.Effort = o.ReasoningEffort
			if len(facts.Efforts) == 0 {
				facts.Efforts = []string{o.ReasoningEffort}
			}
		}
		if o.Context > 0 {
			facts.Context = o.Context
		}
		if o.Vision != nil {
			facts.Vision = *o.Vision
		}
		if o.PriceIn != nil {
			facts.PriceIn = *o.PriceIn
		}
		if o.PriceOut != nil {
			facts.PriceOut = *o.PriceOut
		}
	}
	if !facts.SpeaksChat() {
		return nil, fmt.Errorf("%s is served only through %s, not Chat Completions", slug, strings.Join(facts.APIs, ", "))
	}
	if facts.Context == 0 {
		facts.Context = 128000
	}
	return &Model{Tier: tier, Slug: slug, Provider: provider, ID: id, BaseURL: p.BaseURL, Key: key, Facts: facts, Effort: facts.Effort}, nil
}

func (m *Model) ProviderTag() string { return m.Provider + "/" + m.ID }
