package tool

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

type spySearch struct {
	extracted []string
}

func (s *spySearch) Search(context.Context, string, int) ([]SearchResult, error) { return nil, nil }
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
