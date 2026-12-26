package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"

	htmltomarkdown "github.com/JohannesKaufmann/html-to-markdown/v2"
	"github.com/JohannesKaufmann/html-to-markdown/v2/converter"
)

type Asker func(ctx context.Context, question, page string) (string, error)

type SearchResult struct {
	Title    string
	URL      string
	Date     string
	Excerpts []string
}

type Searcher interface {
	Search(ctx context.Context, query string, n int) ([]SearchResult, error)
	Extract(ctx context.Context, url string) (string, error)
}

func NewSearcher(backend, key string) Searcher {
	if key == "" {
		return nil
	}
	switch backend {
	case "exa":
		return exa{key: key}
	default:
		return parallel{key: key}
	}
}

var webClient = &http.Client{Timeout: 30 * time.Second}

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

type parallel struct{ key string }

func (p parallel) headers() map[string]string {
	return map[string]string{"x-api-key": p.key, "parallel-beta": "search-extract-2025-10-10"}
}

func (p parallel) Search(ctx context.Context, query string, n int) ([]SearchResult, error) {
	var out struct {
		Results []struct {
			URL         string   `json:"url"`
			Title       string   `json:"title"`
			PublishDate string   `json:"publish_date"`
			Excerpts    []string `json:"excerpts"`
		} `json:"results"`
	}
	err := postJSON(ctx, "https://api.parallel.ai/v1beta/search", p.headers(), map[string]any{
		"objective": query, "search_queries": []string{query}, "max_results": n,
		"excerpts": map[string]any{"max_chars_per_result": 1500},
	}, &out)
	var res []SearchResult
	for _, r := range out.Results {
		res = append(res, SearchResult{Title: r.Title, URL: r.URL, Date: r.PublishDate, Excerpts: r.Excerpts})
	}
	return res, err
}

func (p parallel) Extract(ctx context.Context, u string) (string, error) {
	var out struct {
		Results []struct {
			FullContent string `json:"full_content"`
		} `json:"results"`
	}
	err := postJSON(ctx, "https://api.parallel.ai/v1beta/extract", p.headers(), map[string]any{
		"urls": []string{u}, "full_content": true, "excerpts": false,
	}, &out)
	if err != nil {
		return "", err
	}
	if len(out.Results) == 0 {
		return "", errors.New("no content")
	}
	return out.Results[0].FullContent, nil
}

type exa struct{ key string }

func (e exa) Search(ctx context.Context, query string, n int) ([]SearchResult, error) {
	var out struct {
		Results []struct {
			Title         string   `json:"title"`
			URL           string   `json:"url"`
			PublishedDate string   `json:"publishedDate"`
			Highlights    []string `json:"highlights"`
		} `json:"results"`
	}
	err := postJSON(ctx, "https://api.exa.ai/search", map[string]string{"x-api-key": e.key}, map[string]any{
		"query": query, "numResults": n, "contents": map[string]any{"highlights": map[string]any{"numSentences": 4, "highlightsPerUrl": 3}},
	}, &out)
	var res []SearchResult
	for _, r := range out.Results {
		res = append(res, SearchResult{Title: r.Title, URL: r.URL, Date: r.PublishedDate, Excerpts: r.Highlights})
	}
	return res, err
}

func (e exa) Extract(ctx context.Context, u string) (string, error) {
	var out struct {
		Results []struct {
			Text string `json:"text"`
		} `json:"results"`
	}
	err := postJSON(ctx, "https://api.exa.ai/contents", map[string]string{"x-api-key": e.key}, map[string]any{"urls": []string{u}, "text": true}, &out)
	if err != nil {
		return "", err
	}
	if len(out.Results) == 0 {
		return "", errors.New("no content")
	}
	return out.Results[0].Text, nil
}

type WebSearchTool struct{}

func (WebSearchTool) Name() string   { return "web_search" }
func (WebSearchTool) Effect() Effect { return Read }
func (WebSearchTool) Description() string {
	return "Search the web. Returns ranked results with titles, URLs, dates and excerpts. Cite the URLs you use. Today's date is " + time.Now().Format("2006-01-02") + "."
}
func (WebSearchTool) Schema() json.RawMessage {
	return schema(`"query":{"type":"string","description":"What you want to find, in natural language"},"max_results":{"type":"integer"}`, "query")
}

func (WebSearchTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Query string `json:"query"`
		Max   int    `json:"max_results"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	if env.Search == nil {
		return Errorf("web search has no key: set PARALLEL_API_KEY (or [web] key_env / key_cmd)")
	}
	n := in.Max
	if n <= 0 {
		n = 8
	} else if n > 15 {
		n = 15
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := env.Search.Search(ctx, in.Query, n)
	if err != nil {
		return Errorf("search: %v", err)
	}
	if len(res) == 0 {
		return Result{Content: "No results."}
	}
	var sb strings.Builder
	for i, r := range res {
		fmt.Fprintf(&sb, "%d. %s\n   %s", i+1, r.Title, r.URL)
		if r.Date != "" {
			fmt.Fprintf(&sb, " (%s)", r.Date)
		}
		sb.WriteString("\n")
		for _, e := range r.Excerpts {
			e = strings.Join(strings.Fields(e), " ")
			fmt.Fprintf(&sb, "   > %s\n", e)
		}
	}
	return Result{Content: Clip(sb.String())}
}

type WebFetchTool struct{}

func (WebFetchTool) Name() string   { return "web_fetch" }
func (WebFetchTool) Effect() Effect { return Read }
func (WebFetchTool) Description() string {
	return "Fetch a URL as markdown. With a question, a small model reads the page and returns only the answer, which keeps long pages out of your context: prefer that."
}
func (WebFetchTool) Schema() json.RawMessage {
	return schema(`"url":{"type":"string"},"question":{"type":"string"}`, "url")
}

func isLocalHost(host string) bool {
	if host == "" {
		return true
	}
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
	}
	return false
}

func publicExtractURL(u *url.URL) (string, bool) {
	if u == nil || u.Scheme != "http" && u.Scheme != "https" {
		return "", false
	}
	host := u.Hostname()
	if isLocalHost(host) || net.ParseIP(host) != nil {
		return "", false
	}
	clean := *u
	clean.User = nil
	return clean.String(), true
}

var fetchClient = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		if len(via) > 0 && !isLocalHost(via[0].URL.Hostname()) && isLocalHost(req.URL.Hostname()) {
			return fmt.Errorf("redirect to local address %s blocked", req.URL.Hostname())
		}
		return nil
	},
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{Timeout: 10 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
			host, _, _ := net.SplitHostPort(address)
			if ip := net.ParseIP(host); ip != nil && (ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()) {
				return fmt.Errorf("%s is a link-local address, which web_fetch never contacts", host)
			}
			return nil
		}}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
	},
}

var blankLines = regexp.MustCompile(`\n{3,}`)

func fetchMarkdown(ctx context.Context, env *Env, raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("not an http(s) URL: %s", raw)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; waffle)")
	req.Header.Set("Accept", "text/html,text/markdown,text/plain;q=0.9,*/*;q=0.5")
	resp, err := fetchClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return "", err
	}
	finalURL := u
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL
	}
	if resp.StatusCode >= 400 {
		if env.Search != nil {
			if pub, ok := publicExtractURL(finalURL); ok {
				if md, err := env.Search.Extract(ctx, pub); err == nil && md != "" {
					return md, nil
				}
			}
		}
		return "", fmt.Errorf("%s", resp.Status)
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "audio/") || strings.HasPrefix(ct, "video/") || strings.HasPrefix(ct, "application/pdf") || strings.HasPrefix(ct, "application/zip") || strings.HasPrefix(ct, "application/octet-stream") || bytes.IndexByte(body[:min(len(body), 8000)], 0) >= 0 {
		return "", fmt.Errorf("unsupported binary content (%s, %d bytes)", ct, len(body))
	}
	text := string(body)
	if strings.Contains(ct, "html") || strings.HasPrefix(strings.TrimSpace(strings.ToLower(text)), "<!doctype html") || strings.Contains(text[:min(len(text), 500)], "<html") {
		md, err := htmltomarkdown.ConvertString(text, converter.WithDomain(finalURL.Scheme+"://"+finalURL.Host))
		if err == nil {
			text = md
		}
		if len(strings.TrimSpace(text)) < 400 && env.Search != nil {
			if pub, ok := publicExtractURL(finalURL); ok {
				if md, err := env.Search.Extract(ctx, pub); err == nil && len(md) > len(text) {
					text = md
				}
			}
		}
	}
	return blankLines.ReplaceAllString(strings.TrimSpace(text), "\n\n"), nil
}

func (WebFetchTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		URL      string `json:"url"`
		Question string `json:"question"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	md, err := fetchMarkdown(ctx, env, in.URL)
	if err != nil {
		return Errorf("fetch %s: %v", in.URL, err)
	}
	if in.Question != "" && env.Ask != nil {
		page := md
		if len(page) > 400000 {
			page = page[:runeStart(page, 400000)]
		}
		ans, err := env.Ask(ctx, in.Question, page)
		if err != nil {
			return Errorf("answering from %s: %v", in.URL, err)
		}
		return Result{Content: ans + "\n\nSource: " + in.URL}
	}
	return Result{Content: Clip(md)}
}
