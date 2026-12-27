package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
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
	Queries   []string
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

func NewSearcher(key string) Searcher {
	if key == "" {
		return nil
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
	b := map[string]any{"query": q.Objective, "type": "auto", "numResults": q.N, "contents": contents}
	if len(q.Queries) > 0 {
		b["type"] = "deep-lite"
		b["additionalQueries"] = q.Queries[:min(len(q.Queries), 10)]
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
