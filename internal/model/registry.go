package model

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/minimagate/waffle/internal/config"
)

type Registry struct {
	cfg     config.Config
	catalog *catalog
	mu      sync.Mutex
	keys    map[string]string
	facts   map[string]map[string]Facts
	loading map[string]chan struct{}
	warn    []string
}

func NewRegistry(cfg config.Config) *Registry {
	return &Registry{
		cfg:     cfg,
		catalog: &catalog{cache: config.CacheDir()},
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
	k, err := config.Key("provider:"+provider, p.KeyEnv, p.KeyCmd)
	if config.NoKeySource(err) {
		k, err = "", nil
	}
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
		p := r.cfg.Providers[provider]
		auth := map[string]string{}
		switch {
		case key == "":
		case p.Anthropic():
			auth["x-api-key"], auth["anthropic-version"] = key, "2023-06-01"
		default:
			auth["Authorization"] = "Bearer " + key
		}
		for k, v := range p.Headers {
			auth[k] = v
		}
		f, err := loadFacts(ctx, provider, p.BaseURL, auth, config.CacheDir())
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

func (r *Registry) Slug(name string) (slug, alias string, err error) {
	name = strings.TrimSpace(name)
	seen := map[string]bool{}
	alias = ""
	for {
		s, ok := r.cfg.Models[name]
		if !ok || s == "" {
			break
		}
		if seen[name] {
			return "", "", fmt.Errorf("model alias %q refers to itself", name)
		}
		seen[name] = true
		if alias == "" {
			alias = name
		}
		name = s
	}
	if name == config.FastModel && alias == "" {
		if _, ok := r.cfg.Models[config.MainModel]; ok {
			s, _, err := r.Slug(config.MainModel)
			return s, config.FastModel, err
		}
	}
	if _, _, ok := strings.Cut(name, "/"); !ok {
		if name == config.MainModel || name == config.FastModel {
			return "", "", fmt.Errorf("no model set: run waffle login, or set models.main in %s", config.Path())
		}
		return "", "", fmt.Errorf("%q is neither a model alias nor a provider/model slug", name)
	}
	return name, alias, nil
}

func (r *Registry) Resolve(ctx context.Context, name string) (*Model, error) {
	slug, tier, err := r.Slug(name)
	if err != nil {
		return nil, err
	}
	provider, id, _ := strings.Cut(slug, "/")
	p, ok := r.cfg.Providers[provider]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q in %q", provider, slug)
	}
	key, err := r.key(provider)
	if err != nil {
		return nil, err
	}
	facts := r.providerFacts(ctx, provider)[id]
	if p.Catalog != "" && (facts.Context == 0 || (facts.PriceIn == 0 && facts.PriceOut == 0)) {
		if cm, ok := r.catalog.lookup(ctx, p.Catalog, id); ok {
			facts.fill(cm)
		}
	}
	o, ok := r.cfg.ModelInfo[slug]
	if !ok {
		o, ok = r.cfg.ModelInfo[id]
	}
	if ok {
		if o.ReasoningEffort != "" {
			facts.Effort = o.ReasoningEffort
			if len(facts.Efforts) == 0 {
				facts.Efforts = []string{o.ReasoningEffort}
			}
		}
		if o.Context > 0 {
			facts.Context = o.Context
		}
		if o.Output > 0 {
			facts.Output = o.Output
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
		if o.PriceCacheRead != nil {
			facts.PriceCacheRead = *o.PriceCacheRead
		}
		if o.PriceCacheWrite != nil {
			facts.PriceCacheWrite = *o.PriceCacheWrite
		}
		if o.PriceIn != nil || o.PriceOut != nil || o.PriceCacheRead != nil || o.PriceCacheWrite != nil {
			facts.Tiers = nil
		}
	}
	if !p.Anthropic() && !facts.SpeaksChat() {
		return nil, fmt.Errorf("%s is served only through %s, not Chat Completions", slug, strings.Join(facts.APIs, ", "))
	}
	if facts.Context == 0 {
		facts.Context = 128000
	}
	api := p.API
	if api == "" {
		api = "openai"
	}
	return &Model{Tier: tier, Slug: slug, Provider: provider, ID: id, BaseURL: p.BaseURL, Key: key, Facts: facts, Effort: facts.Effort,
		Wire: Wire{API: api, Headers: p.Headers, SessionHeader: p.SessionHeader, CacheKey: p.CacheKey, MaxTokensField: p.MaxTokensField}}, nil
}

func (r *Registry) Aliases() []string {
	var out []string
	for k, v := range r.cfg.Models {
		if v != "" {
			out = append(out, k)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		rank := func(s string) int {
			switch s {
			case config.FastModel:
				return 0
			case config.MainModel:
				return 1
			}
			return 2
		}
		if rank(out[i]) != rank(out[j]) {
			return rank(out[i]) < rank(out[j])
		}
		return out[i] < out[j]
	})
	return out
}

func (m *Model) ProviderTag() string { return m.Provider + "/" + m.ID }

func (r *Registry) ModelIDs(ctx context.Context, provider string) []string {
	var out []string
	for id := range r.providerFacts(ctx, provider) {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}
