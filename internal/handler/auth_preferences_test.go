package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/fyom-org/fyom/internal/middleware"
	"github.com/fyom-org/fyom/internal/repository"
)

func TestNormalizePreferredAudioLangs(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "", true},
		{"JA, en-US, zh", "ja,en,zh", true},
		{"en,en,fr", "en,fr", true},
		{" zh-CN , ja ", "zh,ja", true},
		{"english", "", false},
		{"e1", "", false},
		{"en-", "", false},
		{"en,toolongcode", "", false},
		{"a,b,c,d,e,f,g,h,i", "", false},
	}
	for _, tc := range cases {
		got, ok := normalizeLangList(tc.in)
		assert.Equal(t, tc.ok, ok, "input %q", tc.in)
		assert.Equal(t, tc.want, got, "input %q", tc.in)
	}
}

func TestUpdatePreferencesAudioLangs(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := repository.Open(filepath.Join(tmpDir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	userRepo := repository.NewUserRepository(db)
	libPermRepo := repository.NewLibraryPermissionRepository(db)
	settingRepo := repository.NewSystemSettingRepository(db)
	authHandler := NewAuthHandler(userRepo, libPermRepo, settingRepo, "test-secret", 24)

	r := chi.NewRouter()
	r.Post("/api/v1/auth/register", authHandler.Register)
	r.Post("/api/v1/auth/login", authHandler.Login)
	r.Group(func(r chi.Router) {
		r.Use(middleware.AuthMiddlewareWithUserRepo("test-secret", userRepo))
		r.Put("/api/v1/auth/me/preferences", authHandler.UpdatePreferences)
	})

	call := func(method, path, token string, body map[string]interface{}) (int, []byte) {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			require.NoError(t, json.NewEncoder(&buf).Encode(body))
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code, rec.Body.Bytes()
	}

	status, raw := call(http.MethodPost, "/api/v1/auth/register", "", map[string]interface{}{
		"username": "alice", "password": "secret1",
	})
	require.Equal(t, http.StatusCreated, status, string(raw))
	var registered struct {
		Data struct {
			AccessToken string `json:"access_token"`
			User        struct {
				ID                  string `json:"id"`
				PreferredAudioLangs string `json:"preferred_audio_langs"`
			} `json:"user"`
		} `json:"data"`
	}
	status, raw = call(http.MethodPost, "/api/v1/auth/login", "", map[string]interface{}{
		"username": "alice", "password": "secret1",
	})
	require.Equal(t, http.StatusOK, status, string(raw))
	require.NoError(t, json.Unmarshal(raw, &registered))
	token := registered.Data.AccessToken
	require.NotEmpty(t, token)

	status, raw = call(http.MethodPut, "/api/v1/auth/me/preferences", token, map[string]interface{}{
		"preferred_language": "ja", "preferred_audio_langs": "JA, en-US, zh",
	})
	require.Equal(t, http.StatusOK, status, string(raw))
	var updated struct {
		Data struct {
			User struct {
				PreferredLanguage      string `json:"preferred_language"`
				PreferredAudioLangs    string `json:"preferred_audio_langs"`
				PreferredSubtitleLangs string `json:"preferred_subtitle_langs"`
			} `json:"user"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(raw, &updated))
	assert.Equal(t, "ja", updated.Data.User.PreferredLanguage)
	assert.Equal(t, "ja,en,zh", updated.Data.User.PreferredAudioLangs)

	// Absent audio field leaves the stored value untouched.
	status, raw = call(http.MethodPut, "/api/v1/auth/me/preferences", token, map[string]interface{}{
		"preferred_language": "en",
	})
	require.Equal(t, http.StatusOK, status, string(raw))
	require.NoError(t, json.Unmarshal(raw, &updated))
	assert.Equal(t, "ja,en,zh", updated.Data.User.PreferredAudioLangs)

	// Subtitle preferences follow the same contract.
	status, raw = call(http.MethodPut, "/api/v1/auth/me/preferences", token, map[string]interface{}{
		"preferred_language": "en", "preferred_subtitle_langs": "ZH, ja",
	})
	require.Equal(t, http.StatusOK, status, string(raw))
	require.NoError(t, json.Unmarshal(raw, &updated))
	assert.Equal(t, "zh,ja", updated.Data.User.PreferredSubtitleLangs)
	assert.Equal(t, "ja,en,zh", updated.Data.User.PreferredAudioLangs)

	status, _ = call(http.MethodPut, "/api/v1/auth/me/preferences", token, map[string]interface{}{
		"preferred_language": "en", "preferred_subtitle_langs": "english",
	})
	assert.Equal(t, http.StatusBadRequest, status)

	// Invalid token list is rejected.
	status, _ = call(http.MethodPut, "/api/v1/auth/me/preferences", token, map[string]interface{}{
		"preferred_language": "en", "preferred_audio_langs": "english",
	})
	assert.Equal(t, http.StatusBadRequest, status)

	user, err := userRepo.GetByID(context.Background(), registered.Data.User.ID)
	require.NoError(t, err)
	require.NotNil(t, user)
	assert.Equal(t, "ja,en,zh", user.PreferredAudioLangs)
	assert.Equal(t, "zh,ja", user.PreferredSubtitleLangs)
}
