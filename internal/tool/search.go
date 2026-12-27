package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type SearchResult struct {
	Title    string
	URL      string
	Date     string
	Author   string
	Excerpts []string
}

type Query struct {
	Objective string
	N         int
	Domains   []string
	Exclude   []string
	After     string
	Fresh     bool
	Deep      bool
}

type Found struct {
	Results []SearchResult
	Notes   []string
}

type Searcher interface {
	Search(ctx context.Context, q Query) (Found, error)
	Extract(ctx context.Context, url string) (string, error)
}

func NewSearcher(provider, key string) Searcher {
	if key == "" {
		return nil
	}
	switch provider {
	case "brave":
		return brave{key: key, base: "https://api.search.brave.com"}
	case "tavily":
		return tavily{key: key, base: "https://api.tavily.com"}
	}
	return exa{key: key, base: "https://api.exa.ai"}
}

const excerptChars = 1500

var webClient = &http.Client{Timeout: 150 * time.Second}

func postJSON(ctx context.Context, u string, headers map[string]string, body any, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", u, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := webClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	rb, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(rb[:min(len(rb), 500)])))
	}
	return json.Unmarshal(rb, out)
}

type exa struct{ key, base string }

func (e exa) headers() map[string]string { return map[string]string{"x-api-key": e.key} }

type exaResult struct {
	Title         string   `json:"title"`
	URL           string   `json:"url"`
	PublishedDate string   `json:"publishedDate"`
	Author        string   `json:"author"`
	Highlights    []string `json:"highlights"`
}

type exaNotice struct {
	Message string `json:"message"`
}

func (e exa) body(q Query) map[string]any {
	contents := map[string]any{"highlights": map[string]any{"maxCharacters": excerptChars, "query": q.Objective}}
	if q.Fresh {
		contents["maxAgeHours"] = 24
	}
	b := map[string]any{"query": q.Objective, "type": "lite", "numResults": q.N, "contents": contents}
	if q.Fresh {
		b["type"] = "auto"
	}
	if q.Deep {
		b["type"] = "deep"
	}
	if len(q.Domains) > 0 {
		b["includeDomains"] = q.Domains
	}
	if len(q.Exclude) > 0 {
		b["excludeDomains"] = q.Exclude
	}
	if q.After != "" {
		b["startPublishedDate"] = q.After + "T00:00:00.000Z"
	}
	return b
}

func (e exa) Search(ctx context.Context, q Query) (Found, error) {
	var out struct {
		Results []exaResult `json:"results"`
		Notices []exaNotice `json:"notices"`
	}
	if err := postJSON(ctx, e.base+"/search", e.headers(), e.body(q), &out); err != nil {
		return Found{}, err
	}
	var f Found
	for _, r := range out.Results {
		f.Results = append(f.Results, SearchResult{Title: r.Title, URL: r.URL, Date: r.PublishedDate, Author: r.Author, Excerpts: r.Highlights})
	}
	for _, n := range out.Notices {
		if n.Message != "" {
			f.Notes = append(f.Notes, n.Message)
		}
	}
	return f, nil
}

func (e exa) Extract(ctx context.Context, u string) (string, error) {
	var out struct {
		Results []struct {
			Text string `json:"text"`
		} `json:"results"`
		Statuses []struct {
			Status string `json:"status"`
			Error  *struct {
				Tag            string `json:"tag"`
				HTTPStatusCode int    `json:"httpStatusCode"`
			} `json:"error"`
		} `json:"statuses"`
	}
	err := postJSON(ctx, e.base+"/contents", e.headers(), map[string]any{"urls": []string{u}, "text": true}, &out)
	if err != nil {
		return "", err
	}
	if len(out.Statuses) > 0 && out.Statuses[0].Error != nil {
		return "", fmt.Errorf("%s (HTTP %d)", out.Statuses[0].Error.Tag, out.Statuses[0].Error.HTTPStatusCode)
	}
	if len(out.Results) == 0 || out.Results[0].Text == "" {
		return "", errors.New("no content")
	}
	return out.Results[0].Text, nil
}

type brave struct{ key, base string }

func (b brave) Search(ctx context.Context, q Query) (Found, error) {
	query := q.Objective
	for _, d := range q.Domains {
		query += " site:" + d
	}
	for _, d := range q.Exclude {
		query += " -site:" + d
	}
	v := url.Values{"q": {query}, "count": {fmt.Sprint(min(q.N, 20))}, "extra_snippets": {"true"}}
	switch {
	case q.Fresh:
		v.Set("freshness", "pd")
	case q.After != "":
		v.Set("freshness", q.After+"to"+time.Now().UTC().Format("2006-01-02"))
	}
	req, err := http.NewRequestWithContext(ctx, "GET", b.base+"/res/v1/web/search?"+v.Encode(), nil)
	if err != nil {
		return Found{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", b.key)
	resp, err := webClient.Do(req)
	if err != nil {
		return Found{}, err
	}
	defer resp.Body.Close()
	rb, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return Found{}, err
	}
	if resp.StatusCode != 200 {
		return Found{}, fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(rb[:min(len(rb), 500)])))
	}
	var out struct {
		Web struct {
			Results []struct {
				Title         string   `json:"title"`
				URL           string   `json:"url"`
				Description   string   `json:"description"`
				PageAge       string   `json:"page_age"`
				ExtraSnippets []string `json:"extra_snippets"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(rb, &out); err != nil {
		return Found{}, err
	}
	var f Found
	for _, r := range out.Web.Results {
		ex := append([]string{stripTags(r.Description)}, r.ExtraSnippets...)
		f.Results = append(f.Results, SearchResult{Title: stripTags(r.Title), URL: r.URL, Date: r.PageAge, Excerpts: clipExcerpts(ex)})
	}
	return f, nil
}

func (brave) Extract(context.Context, string) (string, error) {
	return "", errors.New("brave cannot read pages")
}

type tavily struct{ key, base string }

func (t tavily) headers() map[string]string {
	return map[string]string{"Authorization": "Bearer " + t.key}
}

func (t tavily) Search(ctx context.Context, q Query) (Found, error) {
	body := map[string]any{"query": q.Objective, "max_results": min(q.N, 20), "search_depth": "basic"}
	if q.Deep {
		body["search_depth"] = "advanced"
	}
	if q.Fresh {
		body["time_range"] = "day"
	}
	if q.After != "" {
		body["start_date"] = q.After
	}
	if len(q.Domains) > 0 {
		body["include_domains"] = q.Domains
	}
	if len(q.Exclude) > 0 {
		body["exclude_domains"] = q.Exclude
	}
	var out struct {
		Results []struct {
			Title         string `json:"title"`
			URL           string `json:"url"`
			Content       string `json:"content"`
			PublishedDate string `json:"published_date"`
		} `json:"results"`
	}
	if err := postJSON(ctx, t.base+"/search", t.headers(), body, &out); err != nil {
		return Found{}, err
	}
	var f Found
	for _, r := range out.Results {
		f.Results = append(f.Results, SearchResult{Title: r.Title, URL: r.URL, Date: r.PublishedDate, Excerpts: clipExcerpts([]string{r.Content})})
	}
	return f, nil
}

func (t tavily) Extract(ctx context.Context, u string) (string, error) {
	var out struct {
		Results []struct {
			RawContent string `json:"raw_content"`
		} `json:"results"`
	}
	if err := postJSON(ctx, t.base+"/extract", t.headers(), map[string]any{"urls": []string{u}}, &out); err != nil {
		return "", err
	}
	if len(out.Results) == 0 || out.Results[0].RawContent == "" {
		return "", errors.New("no content")
	}
	return out.Results[0].RawContent, nil
}

var tagRe = regexp.MustCompile(`<[^>]+>`)

func stripTags(s string) string { return html.UnescapeString(tagRe.ReplaceAllString(s, "")) }

func clipExcerpts(xs []string) []string {
	var out []string
	for _, x := range xs {
		x = strings.TrimSpace(x)
		if x == "" {
			continue
		}
		if r := []rune(x); len(r) > excerptChars {
			x = string(r[:excerptChars]) + "…"
		}
		out = append(out, x)
	}
	return out
}
