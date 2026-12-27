package auth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/minimagate/waffle/internal/config"
)

type fakeAS struct {
	mu         sync.Mutex
	challenge  string
	issued     int
	refreshed  int
	registered int
	resource   string
}

func (f *fakeAS) server(t *testing.T) *httptest.Server {
	var srv *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		want := fmt.Sprintf("Bearer access-%d", f.issued)
		f.mu.Unlock()
		if r.Header.Get("Authorization") != want || f.issued == 0 {
			w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+srv.URL+`/.well-known/oauth-protected-resource/mcp", scope="tools"`)
			http.Error(w, "unauthorized", 401)
			return
		}
		w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{}}`))
	})
	mux.HandleFunc("/.well-known/oauth-protected-resource/mcp", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"resource": srv.URL + "/mcp", "authorization_servers": []string{srv.URL + "/as"}})
	})
	mux.HandleFunc("/.well-known/oauth-authorization-server/as", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"issuer": srv.URL + "/as", "authorization_endpoint": srv.URL + "/as/authorize", "token_endpoint": srv.URL + "/as/token", "registration_endpoint": srv.URL + "/as/register"})
	})
	mux.HandleFunc("/as/register", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RedirectURIs []string `json:"redirect_uris"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		if len(req.RedirectURIs) != 1 || !strings.HasPrefix(req.RedirectURIs[0], "http://127.0.0.1:") {
			http.Error(w, "bad redirect", 400)
			return
		}
		f.mu.Lock()
		f.registered++
		f.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"client_id": "cid"})
	})
	mux.HandleFunc("/as/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != "cid" || q.Get("code_challenge_method") != "S256" || q.Get("scope") != "tools" || q.Get("resource") != srv.URL+"/mcp" {
			http.Error(w, "bad authorize "+r.URL.RawQuery, 400)
			return
		}
		f.mu.Lock()
		f.challenge = q.Get("code_challenge")
		f.mu.Unlock()
		http.Redirect(w, r, q.Get("redirect_uri")+"?code=c1&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("/as/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		f.resource = r.Form.Get("resource")
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if r.Form.Get("code") != "c1" || base64.RawURLEncoding.EncodeToString(sum[:]) != f.challenge || r.Form.Get("client_id") != "cid" {
				http.Error(w, `{"error":"invalid_grant"}`, 400)
				return
			}
		case "refresh_token":
			if r.Form.Get("refresh_token") != "refresh" {
				http.Error(w, `{"error":"invalid_grant"}`, 400)
				return
			}
			f.refreshed++
		}
		f.issued++
		json.NewEncoder(w).Encode(map[string]any{"access_token": fmt.Sprintf("access-%d", f.issued), "refresh_token": "refresh", "expires_in": 3600, "token_type": "Bearer"})
	})
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestMCPLoginDiscoversRegistersAndRefreshes(t *testing.T) {
	t.Setenv("WAFFLE_HOME", t.TempDir())
	f := &fakeAS{}
	srv := f.server(t)
	Open = func(u string) error {
		go func() {
			resp, err := http.Get(u)
			if err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
	t.Cleanup(func() { Open = func(string) error { return nil } })
	cfg := config.MCP{URL: srv.URL + "/mcp"}
	tok, err := LoginMCP(context.Background(), "docs", cfg, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if tok.AccessToken != "access-1" || tok.RefreshToken != "refresh" || f.registered != 1 || f.resource != srv.URL+"/mcp" {
		t.Fatalf("token %+v, registered %d, resource %q", tok, f.registered, f.resource)
	}
	stored, ok := Stored("docs", cfg.URL)
	if !ok || stored.AccessToken != "access-1" {
		t.Fatalf("stored %+v %v", stored, ok)
	}
	if _, ok := Stored("docs", "https://other/mcp"); ok {
		t.Fatal("a token for one url served another")
	}
	again, err := Refresh(context.Background(), "docs", stored)
	if err != nil || again.AccessToken != "access-2" || f.refreshed != 1 {
		t.Fatalf("refresh %+v %v", again, err)
	}
	bad := again
	bad.RefreshToken = "stale"
	bad.AccessToken = "access-2"
	if err := config.StoreMCP("docs", bad); err != nil {
		t.Fatal(err)
	}
	if _, err := Refresh(context.Background(), "docs", bad); err != ErrLogin {
		t.Fatalf("a rejected refresh asks for login: %v", err)
	}
	if _, err := LoginMCP(context.Background(), "docs", cfg, func(string) {}); err != nil || f.registered > 2 {
		t.Fatalf("second login: %v, registered %d", err, f.registered)
	}
}

func TestCallbackIgnoresAWrongState(t *testing.T) {
	cb, err := Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for _, state := range []string{"wrong", cb.State()} {
			resp, err := http.Get(cb.Redirect() + "?code=c-" + state + "&state=" + url.QueryEscape(state))
			if err == nil {
				resp.Body.Close()
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if code, err := cb.Wait(ctx); err != nil || code != "c-"+cb.State() {
		t.Fatalf("a stray callback ended the login: %q %v", code, err)
	}
}

func TestLoginRefusesAResourceForAnotherServer(t *testing.T) {
	if covers("https://api.example.com", "https://mcp.evil.test/mcp") || !covers("https://mcp.linear.app", "https://mcp.linear.app/mcp") || !covers("https://x.test/mcp/", "https://x.test/mcp") {
		t.Fatal("covers")
	}
	if SecureURL("http://auth.example.com/token") == nil || SecureURL("http://127.0.0.1:9/token") != nil {
		t.Fatal("secureEndpoint")
	}
}

func TestOpenRouterLogin(t *testing.T) {
	var verifier string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth":
			cb := r.URL.Query().Get("callback_url")
			http.Redirect(w, r, cb+"&code=orc", http.StatusFound)
		case "/api/v1/auth/keys":
			var b map[string]string
			json.NewDecoder(r.Body).Decode(&b)
			if b["code"] != "orc" || b["code_verifier"] == "" {
				http.Error(w, "bad", 400)
				return
			}
			verifier = b["code_verifier"]
			w.Write([]byte(`{"key":"sk-or-1"}`))
		}
	}))
	defer srv.Close()
	OpenRouterBase = srv.URL
	Open = func(u string) error {
		go func() {
			if resp, err := http.Get(u); err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
	t.Cleanup(func() { Open = func(string) error { return nil } })
	key, err := OpenRouter(context.Background(), func(string) {})
	if err != nil || key != "sk-or-1" || verifier == "" {
		t.Fatalf("key %q %v", key, err)
	}
}
