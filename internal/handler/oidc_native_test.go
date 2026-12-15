package handler

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type nativeStartResponse struct {
	Data struct {
		AuthURL string `json:"auth_url"`
		State   string `json:"state"`
	} `json:"data"`
}

func postJSON(t *testing.T, url string, body map[string]string) (int, []byte) {
	t.Helper()
	data, err := json.Marshal(body)
	require.NoError(t, err)
	resp, err := http.Post(url, "application/json", bytes.NewReader(data))
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, raw
}

func TestOIDCHandlerNativeFlow(t *testing.T) {
	idp := newFakeIDPForHandler(t)
	srv := setupOIDCHandlerServer(t, idp, true)

	// Non-loopback redirect URIs are rejected.
	status, _ := postJSON(t, srv.URL+"/api/v1/auth/oidc/native/start", map[string]string{
		"redirect_uri": "https://example.com/cb",
	})
	assert.Equal(t, http.StatusBadRequest, status)

	status, raw := postJSON(t, srv.URL+"/api/v1/auth/oidc/native/start", map[string]string{
		"redirect_uri": "http://127.0.0.1:54321/callback",
	})
	require.Equal(t, http.StatusOK, status, string(raw))
	var started nativeStartResponse
	require.NoError(t, json.Unmarshal(raw, &started))
	require.NotEmpty(t, started.Data.AuthURL)
	require.NotEmpty(t, started.Data.State)

	// The IdP redirects back to the loopback URI with code + state.
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Get(started.Data.AuthURL)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusFound, resp.StatusCode)
	location, err := url.Parse(resp.Header.Get("Location"))
	require.NoError(t, err)
	code := location.Query().Get("code")
	require.NotEmpty(t, code)
	assert.Equal(t, started.Data.State, location.Query().Get("state"))

	// Finish exchanges the code for a normal session payload.
	status, raw = postJSON(t, srv.URL+"/api/v1/auth/oidc/native/finish", map[string]string{
		"code": code, "state": started.Data.State,
	})
	require.Equal(t, http.StatusOK, status, string(raw))
	var payload struct {
		Data struct {
			AccessToken string `json:"access_token"`
			User        struct {
				Username string `json:"username"`
			} `json:"user"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(raw, &payload))
	assert.NotEmpty(t, payload.Data.AccessToken)
	assert.Equal(t, "handleruser", payload.Data.User.Username)

	// State is single-use.
	status, _ = postJSON(t, srv.URL+"/api/v1/auth/oidc/native/finish", map[string]string{
		"code": code, "state": started.Data.State,
	})
	assert.Equal(t, http.StatusUnauthorized, status)
}

func TestOIDCHandlerNativeDisabled(t *testing.T) {
	idp := newFakeIDPForHandler(t)
	srv := setupOIDCHandlerServer(t, idp, false)

	status, _ := postJSON(t, srv.URL+"/api/v1/auth/oidc/native/start", map[string]string{
		"redirect_uri": "http://127.0.0.1:54321/callback",
	})
	assert.Equal(t, http.StatusNotFound, status)

	status, _ = postJSON(t, srv.URL+"/api/v1/auth/oidc/native/finish", map[string]string{
		"code": "x", "state": "y",
	})
	assert.Equal(t, http.StatusNotFound, status)
}
