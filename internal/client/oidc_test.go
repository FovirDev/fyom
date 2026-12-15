package client

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
)

func fakeNativeOIDCAPI(t *testing.T) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/auth/oidc/native/start", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			RedirectURI string `json:"redirect_uri"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode start: %v", err)
		}
		if body.RedirectURI != "http://127.0.0.1:54321/callback" {
			t.Errorf("redirect_uri=%q", body.RedirectURI)
		}
		writeEnvelope(w, 200, map[string]any{
			"auth_url": "https://idp.example/authorize?state=s1", "state": "s1", "expires_in": 300,
		})
	})
	mux.HandleFunc("/api/v1/auth/oidc/native/finish", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Code  string `json:"code"`
			State string `json:"state"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Code != "abc" || body.State != "s1" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(401)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 401, "message": "bad", "error_code": "unauthorized"})
			return
		}
		writeEnvelope(w, 200, map[string]any{
			"access_token": "tok-native", "token_type": "Bearer", "expires_in": 86400,
			"user": map[string]any{"id": "u9", "username": "nativeuser", "role": "user"},
		})
	})
	return mux
}

func TestNativeOIDCStartFinish(t *testing.T) {
	c := NewInProcess(fakeNativeOIDCAPI(t))
	ctx := context.Background()

	started, err := c.NativeOIDCStart(ctx, "http://127.0.0.1:54321/callback")
	if err != nil {
		t.Fatal(err)
	}
	if started.State != "s1" || started.AuthURL == "" {
		t.Fatalf("started=%+v", started)
	}

	if _, err := c.NativeOIDCExchange(ctx, "wrong", "s1"); err == nil {
		t.Fatal("bad code must fail")
	} else {
		var apiErr *APIError
		if !errors.As(err, &apiErr) || !apiErr.IsUnauthorized() {
			t.Fatalf("want unauthorized, got %v", err)
		}
	}

	data, err := c.NativeOIDCExchange(ctx, "abc", "s1")
	if err != nil {
		t.Fatal(err)
	}
	if data.EffectiveToken() != "tok-native" || c.Token() != "tok-native" {
		t.Fatalf("token not stored: %q", c.Token())
	}
	if data.User == nil || data.User.Username != "nativeuser" {
		t.Fatalf("user=%+v", data.User)
	}
}
