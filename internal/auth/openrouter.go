package auth

import (
	"context"
	"errors"
	"net/url"
)

var OpenRouterBase = "https://openrouter.ai"

func OpenRouter(ctx context.Context, say func(string)) (string, error) {
	cb, err := Listen(3000)
	if err != nil {
		return "", err
	}
	pk := NewPKCE()
	callback := cb.Redirect() + "?state=" + url.QueryEscape(cb.State())
	u := OpenRouterBase + "/auth?" + url.Values{
		"callback_url":          {callback},
		"code_challenge":        {pk.Challenge},
		"code_challenge_method": {"S256"},
	}.Encode()
	Browse(u, say)
	code, err := cb.Wait(ctx)
	if err != nil {
		return "", err
	}
	var out struct {
		Key string `json:"key"`
	}
	if err := postJSON(ctx, OpenRouterBase+"/api/v1/auth/keys", map[string]string{"code": code, "code_verifier": pk.Verifier, "code_challenge_method": "S256"}, &out); err != nil {
		return "", err
	}
	if out.Key == "" {
		return "", errors.New("OpenRouter returned no key")
	}
	return out.Key, nil
}
