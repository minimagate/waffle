package model

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Multiplier struct {
	Days   []string
	Ranges [][2]string
	Factor float64
}

type Facts struct {
	Name           string
	Context        int
	Output         int
	Efforts        []string
	Effort         string
	Vision         bool
	Tools          bool
	PriceIn        float64
	PriceOut       float64
	PriceCacheRead float64
	Multipliers    []Multiplier
	ReasoningField string
	APIs           []string
}

func (f Facts) SpeaksChat() bool {
	return len(f.APIs) == 0 || slices.Contains(f.APIs, "chat-completions")
}

func (f Facts) Factor(t time.Time) float64 {
	u := t.UTC()
	day := strings.ToLower(u.Weekday().String()[:3])
	hm := u.Format("15:04")
	for _, m := range f.Multipliers {
		if len(m.Days) > 0 && !slices.Contains(m.Days, day) {
			continue
		}
		for _, r := range m.Ranges {
			if hm >= r[0] && hm < r[1] {
				return m.Factor
			}
		}
	}
	return 1
}

func (f Facts) Cost(u Usage, t time.Time) float64 {
	if u.HasCost {
		return u.Cost
	}
	fresh := u.In - u.CacheRead
	if fresh < 0 {
		fresh = 0
	}
	c := float64(fresh)*f.PriceIn + float64(u.CacheRead)*f.PriceCacheRead + float64(u.Out)*f.PriceOut
	return c / 1e6 * f.Factor(t)
}

type wireModel struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Modalities struct {
		Input []string `json:"input"`
	} `json:"modalities"`
	Capabilities struct {
		Tools struct {
			Supported bool `json:"supported"`
		} `json:"tools"`
		Reasoning struct {
			Supported bool     `json:"supported"`
			Effort    []string `json:"effort"`
		} `json:"reasoning"`
	} `json:"capabilities"`
	Limit struct {
		Context int `json:"context"`
		Output  int `json:"output"`
	} `json:"limit"`
	Cost struct {
		Text struct {
			Input struct {
				Price float64 `json:"price"`
				Cache struct {
					Read float64 `json:"read"`
				} `json:"cache"`
			} `json:"input"`
			Output struct {
				Price float64 `json:"price"`
			} `json:"output"`
		} `json:"text"`
		Multipliers []struct {
			When struct {
				UTCDays struct {
					In []string `json:"in"`
				} `json:"utc_days"`
				Any []struct {
					All []struct {
						UTCHours struct {
							Gte string `json:"gte"`
							Lt  string `json:"lt"`
						} `json:"utc_hours"`
					} `json:"all"`
				} `json:"any"`
			} `json:"when"`
			Factor float64 `json:"factor"`
		} `json:"multipliers"`
	} `json:"cost"`
	API map[string]struct {
		Compatibility struct {
			ReasoningField string `json:"reasoning_field"`
		} `json:"compatibility"`
	} `json:"api"`
}

func (w wireModel) facts() Facts {
	f := Facts{
		Name:           w.Name,
		Context:        w.Limit.Context,
		Output:         w.Limit.Output,
		Efforts:        w.Capabilities.Reasoning.Effort,
		Tools:          w.Capabilities.Tools.Supported,
		PriceIn:        w.Cost.Text.Input.Price,
		PriceOut:       w.Cost.Text.Output.Price,
		PriceCacheRead: w.Cost.Text.Input.Cache.Read,
	}
	for _, m := range w.Modalities.Input {
		if strings.HasPrefix(m, "image") {
			f.Vision = true
		}
	}
	for name, a := range w.API {
		f.APIs = append(f.APIs, name)
		if a.Compatibility.ReasoningField != "" {
			f.ReasoningField = a.Compatibility.ReasoningField
		}
	}
	for _, m := range w.Cost.Multipliers {
		mm := Multiplier{Days: m.When.UTCDays.In, Factor: m.Factor}
		for _, a := range m.When.Any {
			var lo, hi string
			for _, c := range a.All {
				if c.UTCHours.Gte != "" {
					lo = c.UTCHours.Gte
				}
				if c.UTCHours.Lt != "" {
					hi = c.UTCHours.Lt
				}
			}
			if lo == "" {
				lo = "00:00"
			}
			if hi == "" {
				hi = "24:00"
			}
			mm.Ranges = append(mm.Ranges, [2]string{lo, hi})
		}
		if len(mm.Ranges) == 0 {
			mm.Ranges = [][2]string{{"00:00", "24:00"}}
		}
		f.Multipliers = append(f.Multipliers, mm)
	}
	if len(f.Efforts) > 0 {
		f.Effort = defaultEffort(f.Efforts)
	}
	return f
}

func defaultEffort(levels []string) string {
	for _, want := range []string{"high", "medium", "xhigh", "max", "low"} {
		if slices.Contains(levels, want) {
			return want
		}
	}
	return levels[0]
}

func LoadFacts(ctx context.Context, provider, baseURL, key, cacheDir string) (map[string]Facts, error) {
	path := filepath.Join(cacheDir, "models-"+provider+".json")
	var body []byte
	if st, err := os.Stat(path); err == nil && time.Since(st.ModTime()) < 24*time.Hour {
		body, _ = os.ReadFile(path)
	}
	if body == nil {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(baseURL, "/")+"/models", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("User-Agent", UserAgent())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			if stale, rerr := os.ReadFile(path); rerr == nil {
				body = stale
			} else {
				return nil, err
			}
		} else {
			defer resp.Body.Close()
			b, err := io.ReadAll(resp.Body)
			if err != nil {
				return nil, err
			}
			if resp.StatusCode != 200 {
				return nil, fmt.Errorf("models %s: %s: %s", provider, resp.Status, strings.TrimSpace(string(b)))
			}
			body = b
			_ = os.MkdirAll(cacheDir, 0o755)
			_ = os.WriteFile(path, b, 0o644)
		}
	}
	var list struct {
		Data []wireModel `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	out := map[string]Facts{}
	for _, w := range list.Data {
		out[w.ID] = w.facts()
	}
	return out, nil
}
