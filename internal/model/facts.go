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
	Context         int
	Efforts         []string
	Effort          string
	Vision          bool
	PriceIn         float64
	PriceOut        float64
	PriceCacheRead  float64
	PriceCacheWrite float64
	Output          int
	Multipliers     []Multiplier
	ReasoningField  string
	APIs            []string
	Thinking        []string
	Tiers           []PriceTier
}

type PriceTier struct {
	Above                          int
	In, Out, CacheRead, CacheWrite float64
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
	above := 0
	for _, t := range f.Tiers {
		if u.In > t.Above && t.Above > above {
			above = t.Above
			f.PriceIn, f.PriceOut, f.PriceCacheRead, f.PriceCacheWrite = t.In, t.Out, t.CacheRead, t.CacheWrite
		}
	}
	fresh := u.In - u.CacheRead - u.CacheWrite
	if fresh < 0 {
		fresh = 0
	}
	cachePrice := f.PriceCacheRead
	if cachePrice == 0 {
		cachePrice = f.PriceIn
	}
	writePrice := f.PriceCacheWrite
	if writePrice == 0 {
		writePrice = f.PriceIn
	}
	c := float64(fresh)*f.PriceIn + float64(u.CacheRead)*cachePrice + float64(u.CacheWrite)*writePrice + float64(u.Out)*f.PriceOut
	return c / 1e6 * f.Factor(t)
}

type wireModel struct {
	ID         string `json:"id"`
	Modalities struct {
		Input []string `json:"input"`
	} `json:"modalities"`
	Capabilities struct {
		Reasoning struct {
			Effort []string `json:"effort"`
		} `json:"reasoning"`
		Effort     map[string]json.RawMessage `json:"effort"`
		ImageInput struct {
			Supported bool `json:"supported"`
		} `json:"image_input"`
		Thinking struct {
			Types map[string]struct {
				Supported bool `json:"supported"`
			} `json:"types"`
		} `json:"thinking"`
	} `json:"capabilities"`
	MaxInput  int `json:"max_input_tokens"`
	MaxOutput int `json:"max_tokens"`
	Limit     struct {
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
		Context:        w.Limit.Context,
		Output:         w.Limit.Output,
		Efforts:        w.Capabilities.Reasoning.Effort,
		PriceIn:        w.Cost.Text.Input.Price,
		PriceOut:       w.Cost.Text.Output.Price,
		PriceCacheRead: w.Cost.Text.Input.Cache.Read,
	}
	for _, m := range w.Modalities.Input {
		if strings.HasPrefix(m, "image") {
			f.Vision = true
		}
	}
	if w.Capabilities.ImageInput.Supported {
		f.Vision = true
	}
	if f.Context == 0 {
		f.Context = w.MaxInput
	}
	if f.Output == 0 {
		f.Output = w.MaxOutput
	}
	for _, level := range []string{"low", "medium", "high", "xhigh", "max"} {
		var s struct {
			Supported bool `json:"supported"`
		}
		if raw, ok := w.Capabilities.Effort[level]; ok && json.Unmarshal(raw, &s) == nil && s.Supported {
			f.Efforts = append(f.Efforts, level)
		}
	}
	for _, t := range []string{"adaptive", "enabled"} {
		if w.Capabilities.Thinking.Types[t].Supported {
			f.Thinking = append(f.Thinking, t)
		}
	}
	for name := range w.API {
		f.APIs = append(f.APIs, name)
	}
	slices.Sort(f.APIs)
	if a, ok := w.API["chat-completions"]; ok && a.Compatibility.ReasoningField != "" {
		f.ReasoningField = a.Compatibility.ReasoningField
	} else {
		for _, name := range f.APIs {
			if rf := w.API[name].Compatibility.ReasoningField; rf != "" {
				f.ReasoningField = rf
				break
			}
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

func loadFacts(ctx context.Context, provider, baseURL string, auth map[string]string, cacheDir string) (map[string]Facts, error) {
	query := ""
	if _, ok := auth["x-api-key"]; ok {
		query = "?limit=1000"
	}
	path := filepath.Join(cacheDir, "models-"+provider+".json")
	var body []byte
	if st, err := os.Stat(path); err == nil && time.Since(st.ModTime()) < 24*time.Hour && st.Size() > 0 {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			body = b
		}
	}
	fresh := false
	if len(body) == 0 {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(baseURL, "/")+"/models"+query, nil)
		if err != nil {
			return nil, err
		}
		for k, v := range auth {
			req.Header.Set(k, v)
		}
		req.Header.Set("User-Agent", UserAgent())
		stale := func(orig error) ([]byte, error) {
			if s, rerr := os.ReadFile(path); rerr == nil && len(s) > 0 {
				return s, nil
			}
			return nil, orig
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			if body, err = stale(err); err != nil {
				return nil, err
			}
		} else {
			b, rerr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
			resp.Body.Close()
			switch {
			case rerr != nil:
				if body, err = stale(rerr); err != nil {
					return nil, err
				}
			case resp.StatusCode != 200:
				herr := fmt.Errorf("models %s: %s: %s", provider, resp.Status, strings.TrimSpace(string(b)))
				if body, err = stale(herr); err != nil {
					return nil, err
				}
			default:
				body, fresh = b, true
			}
		}
	}
	var list struct {
		Data []wireModel `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	if fresh {
		writeCache(cacheDir, path, body)
	}
	out := map[string]Facts{}
	for _, w := range list.Data {
		out[w.ID] = w.facts()
	}
	return out, nil
}

func writeCache(dir, path string, data []byte) {
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, ".models-*.tmp")
	if err != nil {
		return
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return
	}
	if tmp.Close() != nil {
		os.Remove(name)
		return
	}
	if os.Rename(name, path) != nil {
		os.Remove(name)
	}
}
