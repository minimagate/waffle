package tool

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"
)

type spySearch struct {
	extracted []string
}

func (s *spySearch) Search(context.Context, Query) (Found, error) { return Found{}, nil }
func (s *spySearch) Extract(_ context.Context, u string) (string, error) {
	s.extracted = append(s.extracted, u)
	return "extracted", nil
}

func TestWebFetchHardening(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/err":
			http.Error(w, "nope", 404)
		case "/bin":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF-1.7"))
		case "/utf8":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(strings.Repeat("é", 210000)))
		}
	}))
	defer srv.Close()

	spy := &spySearch{}
	env := NewEnv(t.TempDir(), t.TempDir())
	env.Search = spy
	var gotPage string
	env.Ask = func(_ context.Context, _, page string) (string, error) {
		gotPage = page
		return "ok", nil
	}

	args, _ := json.Marshal(map[string]any{"url": srv.URL + "/err"})
	if res := (WebFetchTool{}).Run(context.Background(), env, args); !res.IsError || len(spy.extracted) != 0 {
		t.Fatalf("private URL leaked to Extract: %+v %v", res, spy.extracted)
	}
	bargs, _ := json.Marshal(map[string]any{"url": srv.URL + "/bin"})
	if res := (WebFetchTool{}).Run(context.Background(), env, bargs); !res.IsError || !strings.Contains(res.Content, "binary") {
		t.Fatalf("binary response should fail: %+v", res)
	}
	uargs, _ := json.Marshal(map[string]any{"url": srv.URL + "/utf8", "question": "q"})
	if res := (WebFetchTool{}).Run(context.Background(), env, uargs); res.IsError || !utf8.ValidString(gotPage) {
		t.Fatalf("page UTF-8 split: %+v valid=%v", res, utf8.ValidString(gotPage))
	}
}

type recorded struct {
	path string
	body map[string]any
}

func backend(t *testing.T, reply func(path string, body map[string]any) any) (string, *[]recorded) {
	t.Helper()
	var got []recorded
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		got = append(got, recorded{r.URL.Path, body})
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(reply(r.URL.Path, body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &got
}

func TestExaSearchBody(t *testing.T) {
	base, got := backend(t, func(string, map[string]any) any {
		return map[string]any{"results": []map[string]any{{"title": "A", "url": "https://a.com", "highlights": []string{"h"}}}, "notices": []map[string]any{{"message": "query too vague"}}}
	})
	e := exa{key: "k", base: base}
	f, err := e.Search(context.Background(), Query{Objective: "goal", N: 8, Domains: []string{"a.com"}, After: "2025-03-01", Fresh: true})
	if err != nil || len(f.Results) != 1 || len(f.Notes) != 1 || f.Notes[0] != "query too vague" {
		t.Fatalf("found %+v err %v", f, err)
	}
	b := (*got)[0].body
	contents := b["contents"].(map[string]any)
	if b["type"] != "auto" || b["startPublishedDate"] != "2025-03-01T00:00:00.000Z" || b["includeDomains"].([]any)[0] != "a.com" || contents["maxAgeHours"] != float64(24) || contents["highlights"].(map[string]any)["query"] != "goal" {
		t.Fatalf("body %v", b)
	}
	for _, c := range []struct {
		q    Query
		want string
	}{
		{Query{Objective: "goal", Queries: []string{"x", "y"}, N: 5}, "deep-lite"},
		{Query{Objective: "goal", Queries: []string{"x", "y"}, N: 5, Deep: true}, "deep"},
	} {
		if _, err := e.Search(context.Background(), c.q); err != nil {
			t.Fatal(err)
		}
		last := (*got)[len(*got)-1].body
		if last["type"] != c.want || len(last["additionalQueries"].([]any)) != 2 {
			t.Fatalf("want %s, body %v", c.want, last)
		}
	}
	if len(*got) != 3 {
		t.Fatalf("one call per search, got %d", len(*got))
	}
}

func TestExaExtractReportsStatusError(t *testing.T) {
	base, _ := backend(t, func(string, map[string]any) any {
		return map[string]any{"results": []any{}, "statuses": []map[string]any{{"id": "u", "status": "error", "error": map[string]any{"tag": "CRAWL_NOT_FOUND", "httpStatusCode": 404}}}}
	})
	if _, err := (exa{key: "k", base: base}).Extract(context.Background(), "https://x.com"); err == nil || !strings.Contains(err.Error(), "CRAWL_NOT_FOUND") {
		t.Fatalf("err %v", err)
	}
}

func TestParallelSearchBody(t *testing.T) {
	base, got := backend(t, func(string, map[string]any) any {
		return map[string]any{"results": []map[string]any{{"url": "https://a.com", "title": "A", "excerpts": []string{"e"}}}}
	})
	p := parallel{key: "k", base: base}
	if _, err := p.Search(context.Background(), Query{Objective: "goal", Queries: []string{"kw"}, N: 4, Exclude: []string{"spam.com"}, After: "2025-01-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Search(context.Background(), Query{Objective: "only", N: 4}); err != nil {
		t.Fatal(err)
	}
	first, second := (*got)[0], (*got)[1]
	policy := first.body["advanced_settings"].(map[string]any)["source_policy"].(map[string]any)
	if first.path != "/v1/search" || first.body["objective"] != "goal" || first.body["search_queries"].([]any)[0] != "kw" || policy["after_date"] != "2025-01-01" || policy["exclude_domains"].([]any)[0] != "spam.com" {
		t.Fatalf("body %v", first.body)
	}
	if _, has := second.body["objective"]; has || second.body["search_queries"].([]any)[0] != "only" {
		t.Fatalf("lone query should not repeat as objective: %v", second.body)
	}
}

type fixedSearch struct {
	got Query
}

func (f *fixedSearch) Search(_ context.Context, q Query) (Found, error) {
	f.got = q
	return Found{Results: []SearchResult{{Title: "T", URL: "https://a.com", Date: "2025-06-02T00:00:00.000Z", Author: "Ada", Excerpts: []string{"one\n two"}}}, Notes: []string{"heads up"}}, nil
}
func (f *fixedSearch) Extract(context.Context, string) (string, error) { return "", nil }

func TestWebSearchTool(t *testing.T) {
	fs := &fixedSearch{}
	env := NewEnv(t.TempDir(), t.TempDir())
	env.Search = fs
	run := func(in map[string]any) Result {
		b, _ := json.Marshal(in)
		return (WebSearchTool{}).Run(context.Background(), env, b)
	}
	if res := run(map[string]any{"query": "q", "after": "last week"}); !res.IsError {
		t.Fatalf("bad date accepted: %+v", res)
	}
	res := run(map[string]any{"query": " ", "queries": []string{"a", " ", "b"}})
	if res.IsError || fs.got.Objective != "a" || len(fs.got.Queries) != 1 || fs.got.N != 10 {
		t.Fatalf("query %+v res %+v", fs.got, res)
	}
	want := "1. T\n   https://a.com (2025-06-02, Ada)\n   > one two\nNote: heads up"
	if res.Content != want {
		t.Fatalf("got %q", res.Content)
	}
}

func TestWebFetchKeepsPages(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("hello"))
	}))
	defer srv.Close()
	env := NewEnv(t.TempDir(), t.TempDir())
	args, _ := json.Marshal(map[string]any{"url": srv.URL})
	for range 2 {
		if res := (WebFetchTool{}).Run(context.Background(), env, args); res.IsError || res.Content != "hello" {
			t.Fatalf("%+v", res)
		}
	}
	if hits != 1 {
		t.Fatalf("fetched %d times", hits)
	}
}
