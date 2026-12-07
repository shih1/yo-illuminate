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

func TestUnifiedRefreshFastAndFullModes(t *testing.T) {
	srv := NewServer()
	handler := srv.Handler()

	// Invalid mode returns 400.
	reqBad := httptest.NewRequest(http.MethodPost, "/api/refresh?mode=bogus", nil)
	recBad := httptest.NewRecorder()
	handler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid mode, got %d", recBad.Code)
	}

	// Fast mode succeeds and returns mode="fast" without clearing slow snapshot.
	reqFast := httptest.NewRequest(http.MethodPost, "/api/refresh?mode=fast", nil)
	recFast := httptest.NewRecorder()
	handler.ServeHTTP(recFast, reqFast)
	if recFast.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/refresh?mode=fast, got %d: %s", recFast.Code, recFast.Body.String())
	}
	var fastResp struct {
		OK      bool                  `json:"ok"`
		Mode    string                `json:"mode"`
		Payload types.HudStatePayload `json:"payload"`
	}
	if err := json.Unmarshal(recFast.Body.Bytes(), &fastResp); err != nil {
		t.Fatalf("decode fast refresh response: %v", err)
	}
	if !fastResp.OK || fastResp.Mode != "fast" || !fastResp.Payload.OK {
		t.Fatalf("unexpected fast refresh response: %+v", fastResp)
	}

	// Full mode succeeds and returns mode="full".
	reqFull := httptest.NewRequest(http.MethodPost, "/api/refresh?mode=full", nil)
	recFull := httptest.NewRecorder()
	handler.ServeHTTP(recFull, reqFull)
	if recFull.Code != http.StatusOK {
		t.Fatalf("expected 200 for POST /api/refresh?mode=full, got %d: %s", recFull.Code, recFull.Body.String())
	}
	var fullResp struct {
		OK      bool                  `json:"ok"`
		Mode    string                `json:"mode"`
		Payload types.HudStatePayload `json:"payload"`
	}
	if err := json.Unmarshal(recFull.Body.Bytes(), &fullResp); err != nil {
		t.Fatalf("decode full refresh response: %v", err)
	}
	if !fullResp.OK || fullResp.Mode != "full" || !fullResp.Payload.OK {
		t.Fatalf("unexpected full refresh response: %+v", fullResp)
	}
}
