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

type WebSearchTool struct{}

func (WebSearchTool) Name() string   { return "web_search" }
func (WebSearchTool) Effect() Effect { return Read }
func (WebSearchTool) Description() string {
	return "Search the web. Returns ranked results with titles, URLs, dates and excerpts. Put the goal in query as a sentence. For a simple lookup, that is all. Add 2 or 3 short keyword phrasings in queries only when the question is broad or a search came back thin: they run a slower search that costs more. Narrow with domains, exclude_domains and after; set fresh for news, prices and releases, and deep for hard or obscure questions. Make independent searches together in one reply, and cite the URLs you use."
}
func (WebSearchTool) Schema() json.RawMessage {
	return schema(`"query":{"type":"string","description":"The goal, as a natural-language sentence"},`+
		`"queries":{"type":"array","items":{"type":"string"},"description":"Only for broad questions or thin results: 2 or 3 short keyword searches run alongside query"},`+
		`"domains":{"type":"array","items":{"type":"string"},"description":"Only these sites, such as docs.python.org or github.com/owner/repo"},`+
		`"exclude_domains":{"type":"array","items":{"type":"string"}},`+
		`"after":{"type":"string","description":"Only pages published on or after this date, YYYY-MM-DD"},`+
		`"fresh":{"type":"boolean","description":"Read pages fetched within a day instead of older cached copies; slower"},`+
		`"deep":{"type":"boolean","description":"A slower, more thorough search"},`+
		`"max_results":{"type":"integer"}`, "query")
}

func cleanList(xs []string) []string {
	var out []string
	for _, x := range xs {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

func (WebSearchTool) Run(ctx context.Context, env *Env, input json.RawMessage) Result {
	var in struct {
		Query   string   `json:"query"`
		Queries []string `json:"queries"`
		Domains []string `json:"domains"`
		Exclude []string `json:"exclude_domains"`
		After   string   `json:"after"`
		Fresh   bool     `json:"fresh"`
		Deep    bool     `json:"deep"`
		Max     int      `json:"max_results"`
	}
	if err := decode(input, &in); err != nil {
		return Errorf("%v", err)
	}
	if env.Search == nil {
		return Errorf("web search has no key: set EXA_API_KEY, or key_env or key_cmd under [web] in the config")
	}
	q := Query{Objective: strings.TrimSpace(in.Query), Queries: cleanList(in.Queries), Domains: cleanList(in.Domains), Exclude: cleanList(in.Exclude), After: strings.TrimSpace(in.After), Fresh: in.Fresh, Deep: in.Deep, N: in.Max}
	if q.Objective == "" {
		if len(q.Queries) == 0 {
			return Errorf("query is empty")
		}
		q.Objective, q.Queries = q.Queries[0], q.Queries[1:]
	}
	if q.After != "" {
		if _, err := time.Parse("2006-01-02", q.After); err != nil {
			return Errorf("after must be a date like 2025-01-31, not %q", q.After)
		}
	}
	if q.N <= 0 {
		q.N = 8
		if len(q.Queries) > 0 {
			q.N = 10
		}
	}
	q.N = min(q.N, 20)
	wait := 45 * time.Second
	if q.Deep {
		wait = 120 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	found, err := env.Search.Search(ctx, q)
	if err != nil {
		return Errorf("search: %v", err)
	}
	var sb strings.Builder
	if len(found.Results) == 0 {
		sb.WriteString("No results.\n")
	}
	for i, r := range found.Results {
		fmt.Fprintf(&sb, "%d. %s\n   %s", i+1, r.Title, r.URL)
		var meta []string
		if d := shortDate(r.Date); d != "" {
			meta = append(meta, d)
		}
		if r.Author != "" {
			meta = append(meta, r.Author)
		}
		if len(meta) > 0 {
			fmt.Fprintf(&sb, " (%s)", strings.Join(meta, ", "))
		}
		sb.WriteString("\n")
		for _, e := range r.Excerpts {
			e = strings.Join(strings.Fields(e), " ")
			fmt.Fprintf(&sb, "   > %s\n", e)
		}
	}
	for _, n := range found.Notes {
		fmt.Fprintf(&sb, "Note: %s\n", n)
	}
	return Result{Content: Clip(strings.TrimRight(sb.String(), "\n"))}
}

func shortDate(d string) string {
	if t, err := time.Parse(time.RFC3339, d); err == nil {
		return t.UTC().Format("2006-01-02")
	}
	return d
}

type WebFetchTool struct{}

func (WebFetchTool) Name() string   { return "web_fetch" }
func (WebFetchTool) Effect() Effect { return Read }
func (WebFetchTool) Description() string {
	return "Fetch a URL as markdown. PDFs, and pages that block or fail a plain fetch, are read through the search backend. With a question, a small model reads the whole page and returns only the answer, which keeps long pages out of your context: prefer that. Fetch several URLs together in one reply."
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
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	extract := func(at *url.URL, why error) (string, error) {
		if env.Search == nil {
			return "", why
		}
		pub, ok := publicExtractURL(at)
		if !ok {
			return "", why
		}
		md, err := env.Search.Extract(ctx, pub)
		if err != nil || strings.TrimSpace(md) == "" {
			return "", why
		}
		return blankLines.ReplaceAllString(strings.TrimSpace(md), "\n\n"), nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; waffle)")
	req.Header.Set("Accept", "text/html,text/markdown,text/plain;q=0.9,*/*;q=0.5")
	resp, err := fetchClient.Do(req)
	if err != nil {
		return extract(u, err)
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
		return extract(finalURL, fmt.Errorf("%s", resp.Status))
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.HasPrefix(ct, "application/pdf") || bytes.HasPrefix(body, []byte("%PDF-")) {
		return extract(finalURL, fmt.Errorf("unsupported binary content (a PDF of %d bytes, and the search backend could not read it)", len(body)))
	}
	if strings.HasPrefix(ct, "image/") || strings.HasPrefix(ct, "audio/") || strings.HasPrefix(ct, "video/") || strings.HasPrefix(ct, "application/zip") || strings.HasPrefix(ct, "application/octet-stream") || bytes.IndexByte(body[:min(len(body), 8000)], 0) >= 0 {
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
	md, ok := env.page(in.URL)
	if !ok {
		var err error
		md, err = fetchMarkdown(ctx, env, in.URL)
		if err != nil {
			return Errorf("fetch %s: %v", in.URL, err)
		}
		env.keepPage(in.URL, md)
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

func (e *Env) page(u string) (string, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	md, ok := e.pages[u]
	return md, ok
}

func (e *Env) keepPage(u, md string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pages == nil || len(e.pages) >= 64 {
		e.pages = map[string]string{}
	}
	e.pages[u] = md
}
