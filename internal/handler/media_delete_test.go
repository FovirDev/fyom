package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fyom-org/fyom/internal/middleware"
	"github.com/fyom-org/fyom/internal/model"
	"github.com/fyom-org/fyom/internal/repository"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupMediaDeleteTestRouter(t *testing.T) (*repository.DB, *repository.MediaRepository, http.Handler) {
	t.Helper()

	tmpDir := t.TempDir()
	db, err := repository.Open(filepath.Join(tmpDir, "fyom.db"), 5, 2, 60)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	userRepo := repository.NewUserRepository(db)
	require.NoError(t, userRepo.Create(context.Background(), &model.User{
		ID:       "test-user-id",
		Username: "testuser",
		Password: "hash",
		Role:     "admin",
	}))

	mediaRepo := repository.NewMediaRepository(db)
	mediaHandler := NewMediaHandler(nil, db, mediaRepo, nil, nil, nil, nil, slog.Default(), nil)

	r := chi.NewRouter()
	r.Use(middleware.ErrorHandler())
	r.Group(func(r chi.Router) {
		r.Use(middleware.AuthMiddlewareWithUserRepo("test-secret", userRepo))
		r.Delete("/api/v1/library/{id}", mediaHandler.Delete)
	})
	return db, mediaRepo, r
}

func TestMediaDelete_ShowCascadesEpisodesAndProgress(t *testing.T) {
	db, repo, router := setupMediaDeleteTestRouter(t)
	ctx := context.Background()

	seedAdminMediaItem(t, db, repo, newAdminMediaItem("show-1", "show", "Deletable Show"), "2024-01-01T00:00:00Z")
	ep := newAdminMediaItem("ep-1", "episode", "Deletable Episode")
	ep.ParentID, ep.Season, ep.Episode = "show-1", repository.IntPtr(1), repository.IntPtr(1)
	seedAdminMediaItem(t, db, repo, ep, "2024-01-02T00:00:00Z")
	seedAdminMediaItem(t, db, repo, newAdminMediaItem("movie-1", "movie", "Deletable Movie"), "2024-01-03T00:00:00Z")

	for _, id := range []string{"show-1", "ep-1", "movie-1"} {
		_, err := db.ExecContext(ctx, "INSERT INTO watch_progress (user_id, media_item_id, position, duration, finished, updated_at) VALUES ('test-user-id', ?, 10, 100, 0, '2024-01-04T00:00:00Z')", id)
		require.NoError(t, err)
	}

	deleteViaLibrary := func(id string) int {
		w := httptest.NewRecorder()
		req, err := http.NewRequest(http.MethodDelete, "/api/v1/library/"+id, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+makeTestTokenWithRole("test-secret", "admin"))
		router.ServeHTTP(w, req)
		return w.Code
	}

	// Regression: deleting a show through the library endpoint used to
	// fail with an FK error on the episodes' parent_id.
	assert.Equal(t, http.StatusNoContent, deleteViaLibrary("show-1"))
	for _, id := range []string{"show-1", "ep-1"} {
		got, err := repo.Get(ctx, id)
		require.NoError(t, err)
		assert.Nil(t, got, "%s should be deleted with the show cascade", id)
		var n int
		require.NoError(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM watch_progress WHERE media_item_id = ?", id).Scan(&n))
		assert.Equal(t, 0, n)
	}

	assert.Equal(t, http.StatusNoContent, deleteViaLibrary("movie-1"))
}

func TestAdminDeleteMissing_ScopesToLibraryAndRejectsMalformedBody(t *testing.T) {
	db, repo, router := setupAdminMediaTestRouter(t)
	ctx := context.Background()

	missingLib1 := newAdminMediaItem("miss-lib1", "movie", "Missing One")
	seedAdminMediaItem(t, db, repo, missingLib1, "2024-01-01T00:00:00Z")
	missingLib2 := newAdminMediaItem("miss-lib2", "movie", "Missing Two")
	missingLib2.LibraryID = "lib-2"
	seedAdminMediaItem(t, db, repo, missingLib2, "2024-01-02T00:00:00Z")
	available := newAdminMediaItem("avail-1", "movie", "Still There")
	seedAdminMediaItem(t, db, repo, available, "2024-01-03T00:00:00Z")
	_, err := db.ExecContext(ctx, "UPDATE media_items SET status = 'missing' WHERE id IN ('miss-lib1', 'miss-lib2')")
	require.NoError(t, err)

	adminReq := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		req, err := http.NewRequest(method, "/api/v1/admin/media/missing"+path, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer "+makeTestTokenWithRole("test-secret", "admin"))
		router.ServeHTTP(w, req)
		return w
	}
	deletedCount := func(w *httptest.ResponseRecorder) int {
		var resp struct {
			Data struct {
				DeletedCount int `json:"deleted_count"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		return resp.Data.DeletedCount
	}
	stillExists := func(id string) bool {
		got, err := repo.Get(ctx, id)
		require.NoError(t, err)
		return got != nil
	}

	// A malformed body must not degrade into deleting every library's
	// missing items.
	w := adminReq(http.MethodDelete, "", "{not json")
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.True(t, stillExists("miss-lib1"))
	assert.True(t, stillExists("miss-lib2"))

	// Scoped delete removes only the requested library's items.
	w = adminReq(http.MethodDelete, "", `{"library_id":"lib-1"}`)
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, deletedCount(w))
	assert.False(t, stillExists("miss-lib1"))
	assert.True(t, stillExists("miss-lib2"))
	assert.True(t, stillExists("avail-1"))

	// Empty body = delete all remaining missing items.
	w = adminReq(http.MethodDelete, "", "")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 1, deletedCount(w))
	assert.False(t, stillExists("miss-lib2"))

	// ListMissing clamps limit and encodes items as [] (not null).
	w = adminReq(http.MethodGet, "?limit=500", "")
	require.Equal(t, http.StatusOK, w.Code)
	var listResp struct {
		Data struct {
			Items []model.MediaItem `json:"items"`
			Limit int               `json:"limit"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &listResp))
	assert.Equal(t, 100, listResp.Data.Limit)
	assert.NotNil(t, listResp.Data.Items)
	assert.Empty(t, listResp.Data.Items)
}
