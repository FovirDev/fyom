package service

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateLoopbackRedirectURI(t *testing.T) {
	valid := []string{
		"http://127.0.0.1:54321/callback",
		"http://localhost:3000/cb",
		"http://[::1]:8080/cb",
	}
	for _, uri := range valid {
		assert.NoError(t, ValidateLoopbackRedirectURI(uri), uri)
	}
	invalid := []string{
		"",
		"https://127.0.0.1:8080/cb",
		"http://example.com/cb",
		"http://127.0.0.1:8080/cb?x=1",
		"http://user@127.0.0.1:8080/cb",
		"http://127.0.0.1:8080/cb#frag",
		"/callback",
		"http://10.0.0.5:8080/cb",
	}
	for _, uri := range invalid {
		assert.Error(t, ValidateLoopbackRedirectURI(uri), uri)
	}
}

func TestNativeOIDCFlow(t *testing.T) {
	idp := newFakeIDP(t, map[string]interface{}{
		"sub":                "sub-native-1",
		"preferred_username": "nativeuser",
	})
	svc, _ := setupOIDCService(t, idp, nil)
	ctx := context.Background()

	authURL, state, err := svc.NativeAuthorizationURL(ctx, "http://127.0.0.1:54321/callback")
	require.NoError(t, err)
	require.NotEmpty(t, state)

	parsed, err := url.Parse(authURL)
	require.NoError(t, err)
	assert.Equal(t, "http://127.0.0.1:54321/callback", parsed.Query().Get("redirect_uri"))
	assert.NotEmpty(t, parsed.Query().Get("code_challenge"))
	assert.Equal(t, state, parsed.Query().Get("state"))

	// The fake IdP must echo the pending nonce in the ID token.
	svc.nativeMu.Lock()
	entry := svc.nativePending[state]
	svc.nativeMu.Unlock()
	idp.nonce = entry.nonce

	token, user, err := svc.NativeExchange(ctx, "fake-code", state)
	require.NoError(t, err)
	assert.NotEmpty(t, token)
	require.NotNil(t, user)
	assert.Equal(t, "nativeuser", user.Username)

	// Single-use: replaying the same state fails.
	_, _, err = svc.NativeExchange(ctx, "fake-code", state)
	assert.Error(t, err)
}

func TestNativeOIDCFlowExpiredAndUnknownState(t *testing.T) {
	idp := newFakeIDP(t, map[string]interface{}{"sub": "sub-x"})
	svc, _ := setupOIDCService(t, idp, nil)
	ctx := context.Background()

	_, state, err := svc.NativeAuthorizationURL(ctx, "http://localhost:3000/cb")
	require.NoError(t, err)

	svc.nativeMu.Lock()
	entry := svc.nativePending[state]
	entry.expires = time.Now().Add(-time.Minute)
	svc.nativePending[state] = entry
	svc.nativeMu.Unlock()

	idp.nonce = entry.nonce
	_, _, err = svc.NativeExchange(ctx, "fake-code", state)
	assert.Error(t, err)

	_, _, err = svc.NativeExchange(ctx, "fake-code", "never-issued")
	assert.Error(t, err)
}
