package model

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

type Question struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
	Criteria     any    `json:"criteria,omitempty"`
}

type Answer struct {
	Type   string   `json:"type"`
	Noul   *float64 `json:"noul"`
	Choice string   `json:"choice"`
}

type Decision struct {
	Answers map[string]Answer
	Usage   Usage
	Cost    float64
}

type Decider struct {
	Slug    string
	ID      string
	BaseURL string
	Key     string
}

func (r *Registry) Decider(name string) (*Decider, error) {
	provider, id, ok := strings.Cut(name, "/")
	if !ok {
		return nil, fmt.Errorf("%q is not a provider/model slug", name)
	}
	p, ok := r.cfg.Providers[provider]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q in %q", provider, name)
	}
	key, err := r.key(provider)
	if err != nil {
		return nil, err
	}
	return &Decider{Slug: name, ID: id, BaseURL: p.BaseURL, Key: key}, nil
}

func (d *Decider) Decide(ctx context.Context, state string, questions map[string]Question) (Decision, error) {
	body, err := json.Marshal(map[string]any{"model": d.ID, "state": state, "questions": questions})
	if err != nil {
		return Decision{}, err
	}
	hr, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(d.BaseURL, "/")+"/decisions", bytes.NewReader(body))
	if err != nil {
		return Decision{}, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Authorization", "Bearer "+d.Key)
	hr.Header.Set("User-Agent", UserAgent())
	resp, err := httpClient.Do(hr)
	if err != nil {
		return Decision{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Decision{}, err
	}
	var out struct {
		Answers map[string]Answer `json:"answers"`
		Usage   struct {
			Input int     `json:"input_tokens"`
			Cost  float64 `json:"cost"`
		} `json:"usage"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return Decision{}, fmt.Errorf("%s: %s", resp.Status, clipBody(raw))
	}
	if msg := providerError(out.Error); msg != "" || resp.StatusCode != http.StatusOK {
		if msg == "" {
			msg = clipBody(raw)
		}
		return Decision{}, fmt.Errorf("%s: %s", resp.Status, msg)
	}
	return Decision{Answers: out.Answers, Usage: Usage{In: out.Usage.Input}, Cost: out.Usage.Cost}, nil
}

func clipBody(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) <= 300 {
		return s
	}
	n := 300
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
