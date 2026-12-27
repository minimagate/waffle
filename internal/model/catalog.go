package model

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var CatalogURL = "https://models.dev/api.json"

type catalogModel struct {
	Reasoning  bool `json:"reasoning"`
	Attachment bool `json:"attachment"`
	Modalities struct {
		Input []string `json:"input"`
	} `json:"modalities"`
	Cost struct {
		Input      float64 `json:"input"`
		Output     float64 `json:"output"`
		CacheRead  float64 `json:"cache_read"`
		CacheWrite float64 `json:"cache_write"`
		Tiers      []struct {
			Input      float64 `json:"input"`
			Output     float64 `json:"output"`
			CacheRead  float64 `json:"cache_read"`
			CacheWrite float64 `json:"cache_write"`
			Tier       struct {
				Type string `json:"type"`
				Size int    `json:"size"`
			} `json:"tier"`
		} `json:"tiers"`
	} `json:"cost"`
	Limit struct {
		Context int `json:"context"`
		Output  int `json:"output"`
	} `json:"limit"`
}

type catalogProvider struct {
	Models map[string]catalogModel `json:"models"`
}

type catalog struct {
	mu       sync.Mutex
	loaded   bool
	failedAt time.Time
	data     map[string]catalogProvider
	err      error
	cache    string
}

func (c *catalog) load(ctx context.Context) (map[string]catalogProvider, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loaded || c.err != nil && time.Since(c.failedAt) < time.Minute {
		return c.data, c.err
	}
	func() {
		path := filepath.Join(c.cache, "models.dev.json")
		var body []byte
		if st, err := os.Stat(path); err == nil && time.Since(st.ModTime()) < 24*time.Hour && st.Size() > 0 {
			body, _ = os.ReadFile(path)
		}
		if len(body) == 0 {
			if b, err := fetchCatalog(ctx); err == nil {
				body = b
				writeCache(c.cache, path, b)
			} else if s, rerr := os.ReadFile(path); rerr == nil && len(s) > 0 {
				body = s
			} else {
				c.err = err
				return
			}
		}
		c.err = json.Unmarshal(body, &c.data)
	}()
	if c.loaded = c.err == nil; !c.loaded {
		c.failedAt = time.Now()
	}
	return c.data, c.err
}

func fetchCatalog(ctx context.Context) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", CatalogURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, &statusError{Code: resp.StatusCode, Body: resp.Status}
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<20))
}

func (c *catalog) lookup(ctx context.Context, provider, id string) (catalogModel, bool) {
	data, err := c.load(ctx)
	if err != nil || data == nil {
		return catalogModel{}, false
	}
	if p, ok := data[provider]; ok {
		if m, ok := p.Models[id]; ok {
			return m, true
		}
	}
	return catalogModel{}, false
}

func (f *Facts) fill(m catalogModel) {
	if f.Context == 0 {
		f.Context = m.Limit.Context
	}
	if f.Output == 0 {
		f.Output = m.Limit.Output
	}
	if f.PriceIn == 0 && f.PriceOut == 0 {
		f.PriceIn, f.PriceOut = m.Cost.Input, m.Cost.Output
		f.PriceCacheRead, f.PriceCacheWrite = m.Cost.CacheRead, m.Cost.CacheWrite
		for _, t := range m.Cost.Tiers {
			if t.Tier.Type == "context" && t.Tier.Size > 0 {
				f.Tiers = append(f.Tiers, PriceTier{Above: t.Tier.Size, In: t.Input, Out: t.Output, CacheRead: t.CacheRead, CacheWrite: t.CacheWrite})
			}
		}
	}
	if !f.Vision {
		for _, x := range m.Modalities.Input {
			if x == "image" {
				f.Vision = true
			}
		}
	}
	if m.Reasoning && len(f.Efforts) == 0 {
		f.Efforts = []string{"low", "medium", "high"}
	}
}
