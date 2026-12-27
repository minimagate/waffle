package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/minimagate/waffle/internal/config"
)

type Token struct {
	Server       string    `json:"server"`
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	ExpiresAt    time.Time `json:"expires_at,omitzero"`
	ClientID     string    `json:"client_id"`
	ClientSecret string    `json:"client_secret,omitempty"`
	BasicAuth    bool      `json:"basic_auth,omitempty"`
	TokenURL     string    `json:"token_url"`
	Resource     string    `json:"resource,omitempty"`
	Scope        string    `json:"scope,omitempty"`
	Redirect     string    `json:"redirect,omitempty"`
}

func (t Token) Expired() bool {
	return !t.ExpiresAt.IsZero() && time.Now().Add(30*time.Second).After(t.ExpiresAt)
}

type resourceMeta struct {
	Resource             string   `json:"resource"`
	AuthorizationServers []string `json:"authorization_servers"`
	ScopesSupported      []string `json:"scopes_supported"`
}

type serverMeta struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RegistrationEndpoint  string   `json:"registration_endpoint"`
	ScopesSupported       []string `json:"scopes_supported"`
	ChallengeMethods      []string `json:"code_challenge_methods_supported"`
}

var paramRe = regexp.MustCompile(`(\w+)="([^"]*)"`)

func challenge(h http.Header) (metadata, scope string) {
	for _, v := range h.Values("WWW-Authenticate") {
		for _, m := range paramRe.FindAllStringSubmatch(v, -1) {
			switch m[1] {
			case "resource_metadata":
				metadata = m[2]
			case "scope":
				scope = m[2]
			}
		}
	}
	return metadata, scope
}

func covers(resource, server string) bool {
	r, s := canonical(resource), canonical(server)
	ru, err1 := url.Parse(r)
	su, err2 := url.Parse(s)
	if err1 != nil || err2 != nil || ru.Scheme != su.Scheme || ru.Host != su.Host {
		return false
	}
	return su.Path == ru.Path || ru.Path == "" || strings.HasPrefix(su.Path, strings.TrimSuffix(ru.Path, "/")+"/")
}

func canonical(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
	u.Fragment, u.RawQuery = "", ""
	return strings.TrimSuffix(u.String(), "/")
}

func probe(ctx context.Context, server string) (http.Header, int, error) {
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"waffle","version":"0"}}}`
	req, err := http.NewRequestWithContext(ctx, "POST", server, strings.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := Client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	resp.Body.Close()
	return resp.Header, resp.StatusCode, nil
}

func wellKnown(base *url.URL, name string) []string {
	origin := base.Scheme + "://" + base.Host
	path := strings.TrimSuffix(base.EscapedPath(), "/")
	var out []string
	if path != "" {
		out = append(out, origin+"/.well-known/"+name+path)
	}
	return append(out, origin+"/.well-known/"+name)
}

func discover(ctx context.Context, server string) (resourceMeta, serverMeta, string, error) {
	su, err := url.Parse(server)
	if err != nil || su.Host == "" {
		return resourceMeta{}, serverMeta{}, "", fmt.Errorf("bad server url %q", server)
	}
	h, _, err := probe(ctx, server)
	if err != nil {
		return resourceMeta{}, serverMeta{}, "", err
	}
	metaURL, scope := challenge(h)
	var rm resourceMeta
	candidates := wellKnown(su, "oauth-protected-resource")
	if metaURL != "" {
		candidates = append([]string{metaURL}, candidates...)
	}
	for _, c := range candidates {
		if getJSON(ctx, c, &rm) == nil && len(rm.AuthorizationServers) > 0 {
			break
		}
		rm = resourceMeta{}
	}
	issuer := su.Scheme + "://" + su.Host
	if len(rm.AuthorizationServers) > 0 {
		issuer = rm.AuthorizationServers[0]
	}
	iu, err := url.Parse(issuer)
	if err != nil || iu.Host == "" {
		return rm, serverMeta{}, scope, fmt.Errorf("bad authorization server %q", issuer)
	}
	var sm serverMeta
	var tries []string
	tries = append(tries, wellKnown(iu, "oauth-authorization-server")...)
	tries = append(tries, wellKnown(iu, "openid-configuration")...)
	if p := strings.TrimSuffix(iu.EscapedPath(), "/"); p != "" {
		tries = append(tries, iu.Scheme+"://"+iu.Host+p+"/.well-known/openid-configuration")
	}
	for _, t := range tries {
		if getJSON(ctx, t, &sm) == nil && sm.AuthorizationEndpoint != "" && sm.TokenEndpoint != "" {
			break
		}
		sm = serverMeta{}
	}
	if sm.AuthorizationEndpoint == "" {
		root := iu.Scheme + "://" + iu.Host
		sm = serverMeta{AuthorizationEndpoint: root + "/authorize", TokenEndpoint: root + "/token", RegistrationEndpoint: root + "/register"}
	}
	return rm, sm, scope, nil
}

type registered struct {
	ClientID                string `json:"client_id"`
	ClientSecret            string `json:"client_secret"`
	TokenEndpointAuthMethod string `json:"token_endpoint_auth_method"`
}

func register(ctx context.Context, endpoint, redirect string) (registered, error) {
	if endpoint == "" {
		return registered{}, errors.New("the server does not let clients register themselves; set client_id for it in settings")
	}
	var r registered
	err := postJSON(ctx, endpoint, map[string]any{
		"client_name":                "Waffle",
		"redirect_uris":              []string{redirect},
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	}, &r)
	if err == nil && r.ClientID == "" {
		err = errors.New("registration returned no client_id")
	}
	return r, err
}

type tokenReply struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
}

func (t *Token) apply(r tokenReply) {
	t.AccessToken = r.AccessToken
	if r.RefreshToken != "" {
		t.RefreshToken = r.RefreshToken
	}
	t.TokenType = r.TokenType
	t.ExpiresAt = time.Time{}
	if r.ExpiresIn > 0 {
		t.ExpiresAt = time.Now().Add(time.Duration(r.ExpiresIn) * time.Second)
	}
	if r.Scope != "" {
		t.Scope = r.Scope
	}
}

func (t Token) exchange(ctx context.Context, form url.Values) (tokenReply, error) {
	user, pass := "", ""
	if t.ClientSecret != "" && t.BasicAuth {
		user, pass = t.ClientID, t.ClientSecret
	} else {
		form.Set("client_id", t.ClientID)
		if t.ClientSecret != "" {
			form.Set("client_secret", t.ClientSecret)
		}
	}
	if t.Resource != "" {
		form.Set("resource", t.Resource)
	}
	var r tokenReply
	err := postForm(ctx, t.TokenURL, form, user, pass, &r)
	if err == nil && r.AccessToken == "" {
		err = errors.New("the token endpoint returned no access token")
	}
	return r, err
}

func LoginMCP(ctx context.Context, name string, cfg config.MCP, say func(string)) (Token, error) {
	if cfg.URL == "" {
		return Token{}, fmt.Errorf("%s runs locally; only remote servers log in", name)
	}
	cfg.URL, _ = config.ExpandVars(cfg.URL)
	if err := SecureURL(cfg.URL); err != nil {
		return Token{}, err
	}
	rm, sm, scope, err := discover(ctx, cfg.URL)
	if err != nil {
		return Token{}, err
	}
	if rm.Resource != "" && !covers(rm.Resource, cfg.URL) {
		return Token{}, fmt.Errorf("%s says its tokens are for %s, which is not the server; Waffle will not log in", name, rm.Resource)
	}
	for _, e := range []string{sm.AuthorizationEndpoint, sm.TokenEndpoint, sm.RegistrationEndpoint} {
		if err := SecureURL(e); err != nil {
			return Token{}, err
		}
	}
	var old Token
	config.StoredMCP(name, &old)
	port := 0
	if u, err := url.Parse(old.Redirect); err == nil && old.Server == cfg.URL && cfg.ClientID == "" {
		fmt.Sscanf(u.Port(), "%d", &port)
	}
	cb, err := Listen(port)
	if err != nil {
		return Token{}, err
	}
	defer cb.Close()
	t := Token{Server: cfg.URL, TokenURL: sm.TokenEndpoint, Resource: canonical(cfg.URL), Redirect: cb.Redirect()}
	if rm.Resource != "" {
		t.Resource = rm.Resource
	}
	switch {
	case cfg.ClientID != "":
		t.ClientID, t.ClientSecret = cfg.ClientID, cfg.ClientSecret
	case old.ClientID != "" && old.Server == cfg.URL && old.Redirect == cb.Redirect():
		t.ClientID, t.ClientSecret, t.BasicAuth = old.ClientID, old.ClientSecret, old.BasicAuth
	default:
		r, err := register(ctx, sm.RegistrationEndpoint, cb.Redirect())
		if err != nil {
			return Token{}, err
		}
		t.ClientID, t.ClientSecret, t.BasicAuth = r.ClientID, r.ClientSecret, r.TokenEndpointAuthMethod == "client_secret_basic"
	}
	scopes := strings.Join(cfg.Scopes, " ")
	if scopes == "" {
		scopes = scope
	}
	if scopes == "" {
		scopes = strings.Join(rm.ScopesSupported, " ")
	}
	pk := NewPKCE()
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {t.ClientID},
		"redirect_uri":          {cb.Redirect()},
		"code_challenge":        {pk.Challenge},
		"code_challenge_method": {"S256"},
		"state":                 {cb.State()},
		"resource":              {t.Resource},
	}
	if scopes != "" {
		q.Set("scope", scopes)
	}
	sep := "?"
	if strings.Contains(sm.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	Browse(sm.AuthorizationEndpoint+sep+q.Encode(), say)
	wait, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	code, err := cb.Wait(wait)
	if err != nil {
		return Token{}, err
	}
	r, err := t.exchange(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {cb.Redirect()}, "code_verifier": {pk.Verifier}})
	if err != nil {
		return Token{}, err
	}
	t.apply(r)
	return t, config.StoreMCP(name, t)
}

var refreshMu sync.Mutex

func Refresh(ctx context.Context, name string, t Token) (Token, error) {
	refreshMu.Lock()
	defer refreshMu.Unlock()
	out := t
	err := config.UpdateMCP(name, func(raw json.RawMessage) (any, error) {
		var cur Token
		if raw != nil && json.Unmarshal(raw, &cur) == nil && cur.Server == t.Server {
			if cur.AccessToken != t.AccessToken && !cur.Expired() {
				out = cur
				return cur, nil
			}
			out = cur
		}
		if out.RefreshToken == "" || out.TokenURL == "" {
			return nil, ErrLogin
		}
		r, err := out.exchange(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {out.RefreshToken}})
		if err != nil {
			var he *HTTPError
			if errors.As(err, &he) && he.Code >= 400 && he.Code < 500 {
				return nil, ErrLogin
			}
			return nil, err
		}
		out.apply(r)
		return out, nil
	})
	return out, err
}

var ErrLogin = errors.New("needs login")

func Stored(name, server string) (Token, bool) {
	var t Token
	if !config.StoredMCP(name, &t) || t.AccessToken == "" || t.Server != server {
		return Token{}, false
	}
	return t, true
}
