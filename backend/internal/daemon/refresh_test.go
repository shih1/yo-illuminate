package daemon

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"yo-illuminate/backend/internal/types"
)

func TestS1RefreshEndpoint(t *testing.T) {
	srv := NewServer()
	handler := srv.Handler()

	// GET should be rejected with 405 Method Not Allowed.
	reqGet := httptest.NewRequest(http.MethodGet, "/api/s1/refresh", nil)
	recGet := httptest.NewRecorder()
	handler.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET /api/s1/refresh, got %d", recGet.Code)
	}

	// POST should succeed and return ok, refreshedCount, and payload.
	reqPost := httptest.NewRequest(http.MethodPost, "/api/s1/refresh", nil)
	recPost := httptest.NewRecorder()
	handler.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/s1/refresh, got %d: %s", recPost.Code, recPost.Body.String())
	}

	var resp struct {
		OK             bool                  `json:"ok"`
		RefreshedCount int                   `json:"refreshedCount"`
		Payload        types.HudStatePayload `json:"payload"`
	}
	if err := json.Unmarshal(recPost.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode refresh response: %v", err)
	}
	if !resp.OK {
		t.Fatalf("expected ok=true in refresh response")
	}
	if !resp.Payload.OK {
		t.Fatalf("expected payload.ok=true in refresh response")
	}
	if resp.RefreshedCount < 0 {
		t.Fatalf("expected non-negative refreshedCount, got %d", resp.RefreshedCount)
	}
}
