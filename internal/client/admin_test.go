package client

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func fakeAdminAPI(t *testing.T) http.Handler {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/admin/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			var body map[string]string
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode settings: %v", err)
			}
			if body["allow_registration"] != "true" {
				t.Errorf("allow_registration=%q", body["allow_registration"])
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeEnvelope(w, 200, map[string]string{
			"allow_registration": "true", "default_locale": "en",
			"oidc_client_secret_configured": "true", "guest_enabled": "false",
		})
	})
	mux.HandleFunc("/api/v1/admin/permissions/batch", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Updates []PermissionUpdate `json:"updates"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Updates) != 1 {
			t.Errorf("batch body=%+v err=%v", body, err)
			w.WriteHeader(400)
			return
		}
		if !body.Updates[0].CanView || body.Updates[0].LibraryID != "l1" {
			t.Errorf("update=%+v", body.Updates[0])
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/api/v1/admin/libraries", func(w http.ResponseWriter, _ *http.Request) {
		writeEnvelope(w, 200, []map[string]any{{
			"id": "l1", "name": "Movies", "type": "movie", "provider_id": "local",
			"source_path": "/media/movies", "item_count": 3, "movie_count": 3, "missing_count": 1,
		}})
	})
	mux.HandleFunc("/api/v1/admin/providers", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID     string         `json:"id"`
			Config map[string]any `json:"config"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode provider: %v", err)
		}
		if body.Config["bucket"] != "b1" {
			t.Errorf("config=%v", body.Config)
		}
		w.WriteHeader(http.StatusCreated)
		writeEnvelope(w, 201, map[string]any{"id": body.ID, "type": "s3", "display_name": "S3", "config": "{}", "config_valid": true})
	})
	mux.HandleFunc("/api/v1/admin/media/missing", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["library_id"] != "l1" {
				t.Errorf("library_id=%q", body["library_id"])
			}
			writeEnvelope(w, 200, map[string]any{"deleted_count": 2})
			return
		}
		writeEnvelope(w, 200, map[string]any{
			"items": []map[string]any{{"id": "x1", "type": "movie", "title": "Gone", "status": "missing", "library_id": "l1"}},
			"total": 1, "page": 1, "limit": 20,
		})
	})
	return mux
}

func TestAdminSettingsRoundTrip(t *testing.T) {
	c := NewInProcess(fakeAdminAPI(t))
	ctx := context.Background()
	got, err := c.AdminSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got["oidc_client_secret_configured"] != "true" {
		t.Fatalf("settings=%v", got)
	}
	if err := c.UpdateAdminSettings(ctx, map[string]string{"allow_registration": "true"}); err != nil {
		t.Fatal(err)
	}
}

func TestAdminBatchProvidersMissing(t *testing.T) {
	c := NewInProcess(fakeAdminAPI(t))
	ctx := context.Background()
	if err := c.AdminSetPermissionsBatch(ctx, []PermissionUpdate{{UserID: "u1", LibraryID: "l1", CanView: true}}); err != nil {
		t.Fatal(err)
	}
	p, err := c.AdminCreateProvider(ctx, "s3a", "s3", "S3", map[string]any{"bucket": "b1"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "s3a" || !p.ConfigValid {
		t.Fatalf("provider=%+v", p)
	}
	miss, err := c.AdminMissing(ctx, 1, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	if miss.Total != 1 || miss.Items[0].Title != "Gone" {
		t.Fatalf("missing=%+v", miss)
	}
	if err := c.AdminDeleteMissing(ctx, "l1"); err != nil {
		t.Fatal(err)
	}
	libs, err := c.AdminLibraries(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(libs) != 1 || libs[0].MissingCount != 1 || libs[0].ItemCount != 3 {
		t.Fatalf("libs=%+v", libs)
	}
}
