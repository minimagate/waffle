package model

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRetries(t *testing.T) {
	retryDelay = time.Millisecond
	t.Cleanup(func() { retryDelay = 700 * time.Millisecond })
	for _, c := range []struct {
		name     string
		codes    []int
		attempts int32
		fails    string
	}{
		{"rate limit then success", []int{429, 429}, 3, ""},
		{"server error then success", []int{502}, 2, ""},
		{"a bad request is not retried", []int{400}, 1, "400"},
		{"an unauthorized key is not retried", []int{401}, 1, "401"},
		{"four server errors give up", []int{500, 500, 500, 500, 500}, 4, "500"},
	} {
		var n atomic.Int32
		var session string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			i := int(n.Add(1)) - 1
			session = r.Header.Get("x-opencode-session")
			if i < len(c.codes) {
				http.Error(w, fmt.Sprintf(`{"error":{"message":"status %d"}}`, c.codes[i]), c.codes[i])
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		}))
		r, err := (&Model{Slug: "test/m", ID: "m", BaseURL: srv.URL, Wire: Wire{SessionHeader: "x-opencode-session"}}).Complete(context.Background(), Request{Session: "s-1"})
		srv.Close()
		if got := n.Load(); got != c.attempts {
			t.Errorf("%s: %d attempts, want %d", c.name, got, c.attempts)
		}
		if session != "s-1" {
			t.Errorf("%s: session header %q", c.name, session)
		}
		switch {
		case c.fails == "" && (err != nil || r.Text != "ok"):
			t.Errorf("%s: %q %v", c.name, r.Text, err)
		case c.fails != "" && (err == nil || !strings.Contains(err.Error(), c.fails)):
			t.Errorf("%s: error %v", c.name, err)
		}
	}
}

func TestRetryStopsWhenCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "busy", 503)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := (&Model{Slug: "test/m", ID: "m", BaseURL: srv.URL}).Complete(ctx, Request{})
	if err == nil || time.Since(start) > 2*time.Second {
		t.Errorf("a cancelled call kept retrying: %v after %v", err, time.Since(start))
	}
}

func TestLowEffort(t *testing.T) {
	for _, c := range []struct {
		efforts []string
		want    string
	}{
		{[]string{"none", "high"}, "none"},
		{[]string{"low", "high", "max"}, "low"},
		{[]string{"minimal", "low"}, "minimal"},
		{[]string{"high"}, ""},
		{nil, ""},
	} {
		if got := (&Model{Facts: Facts{Efforts: c.efforts}}).LowEffort(); got != c.want {
			t.Errorf("%v: %q, want %q", c.efforts, got, c.want)
		}
	}
}
