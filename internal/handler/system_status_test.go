package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/fyom-org/fyom/internal/repository"
	"github.com/fyom-org/fyom/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystemStatusGuestEnabled(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := repository.Open(filepath.Join(tmpDir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	userRepo := repository.NewUserRepository(db)
	settingRepo := repository.NewSystemSettingRepository(db)
	libPermRepo := repository.NewLibraryPermissionRepository(db)
	authService := service.NewAuthService(userRepo, libPermRepo, "test-secret", 24)
	h := NewSystemHandler(settingRepo, authService, userRepo)

	guestEnabled := func() bool {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/system/status", nil)
		rec := httptest.NewRecorder()
		h.Status(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var env struct {
			Data struct {
				GuestEnabled bool `json:"guest_enabled"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		return env.Data.GuestEnabled
	}

	// No guest account yet.
	assert.False(t, guestEnabled())

	// Guest exists but starts disabled (EnsureGuest default).
	require.NoError(t, userRepo.EnsureGuest(context.Background()))
	assert.False(t, guestEnabled())

	guest, err := userRepo.GetGuest(context.Background())
	require.NoError(t, err)
	require.NotNil(t, guest)

	// Enabled.
	require.NoError(t, userRepo.SetDisabled(context.Background(), guest.ID, false))
	assert.True(t, guestEnabled())

	// Disabled again.
	require.NoError(t, userRepo.SetDisabled(context.Background(), guest.ID, true))
	assert.False(t, guestEnabled())
}
