package api_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/france-politique/api/internal/api"
	"github.com/france-politique/api/internal/db"
)

func TestAPIEndpointsIntegration(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://an_user:an_password@localhost:5432/an_opendata?sslmode=disable"
	}
	pool, err := db.NewPool(context.Background(), dbURL)
	if err != nil {
		t.Skipf("skipping integration test (postgres unavailable): %v", err)
	}
	defer pool.Close()

	router := api.NewRouter(pool, slog.Default(), api.Config{
		CacheTTL:     60 * time.Second,
		RateLimitRPS: 100,
	})

	endpoints := []string{
		"/healthz",
		"/openapi.json",
		"/v0/deputes?legislature=17&limit=5",
		"/v0/groupes?legislature=17",
		"/v0/scrutins?legislature=17&limit=5",
		"/v0/dossiers?legislature=17&limit=5",
		"/v0/stats/classements?legislature=17&metrique=participation&limit=5",
		"/v0/stats/classements?legislature=17&metrique=loyaute&limit=5",
		"/v0/geo/france",
		"/v0/geo/circonscriptions/84/1",
	}

	for _, ep := range endpoints {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d: %s", ep, rec.Code, rec.Body.String())
		}
		var js map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &js); err != nil {
			t.Fatalf("GET %s returned invalid JSON: %v", ep, err)
		}
	}

	// Verify embedded web UI assets are served
	for _, asset := range []string{"/", "/assets/styles.css", "/assets/app.js"} {
		req := httptest.NewRequest(http.MethodGet, asset, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d: %s", asset, rec.Code, rec.Body.String())
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("GET %s returned empty body", asset)
		}
	}

	// Verify Cache HIT + ETag 304 Not Modified
	req1 := httptest.NewRequest(http.MethodGet, "/v0/groupes?legislature=17", nil)
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	etag := rec1.Header().Get("ETag")
	if etag == "" {
		t.Fatalf("expected ETag header on cached response")
	}

	req2 := httptest.NewRequest(http.MethodGet, "/v0/groupes?legislature=17", nil)
	req2.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified on matching ETag, got %d", rec2.Code)
	}
	if rec2.Header().Get("X-Cache") != "HIT" {
		t.Fatalf("expected X-Cache: HIT, got %q", rec2.Header().Get("X-Cache"))
	}
}
