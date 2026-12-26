package model

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/michelangelogubinelli/waffle/internal/config"
)

var TierOrder = []string{"butter", "caramel", "maple"}

type Registry struct {
	cfg   config.Config
	mu    sync.Mutex
	keys  map[string]string
	facts map[string]map[string]Facts
	Warn  []string
}

func NewRegistry(cfg config.Config) *Registry {
	return &Registry{cfg: cfg, keys: map[string]string{}, facts: map[string]map[string]Facts{}}
}

func (r *Registry) Tiers() []string {
	var out []string
	for _, t := range TierOrder {
		if _, ok := r.cfg.Tiers[t]; ok {
			out = append(out, t)
		}
	}
	var extra []string
	for t := range r.cfg.Tiers {
		if !contains(TierOrder, t) {
			extra = append(extra, t)
		}
	}
	sort.Strings(extra)
	return append(out, extra...)
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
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
	r.mu.Lock()
	f, ok := r.facts[provider]
	r.mu.Unlock()
	if ok {
		return f
	}
	key, err := r.key(provider)
	if err != nil {
		return nil
	}
	f, err = LoadFacts(ctx, provider, r.cfg.Providers[provider].BaseURL, key, config.CacheDir())
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		r.Warn = append(r.Warn, "model facts: "+err.Error())
		f = map[string]Facts{}
	}
	r.facts[provider] = f
	return f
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

func (m *Model) Label() string {
	if m.Tier != "" {
		return m.Tier
	}
	return m.ID
}

func (m *Model) ProviderTag() string { return m.Provider + "/" + m.ID }
