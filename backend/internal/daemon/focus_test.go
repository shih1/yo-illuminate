package daemon

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNormalizeTTY(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"s002", "/dev/ttys002"},
		{"ttys003", "/dev/ttys003"},
		{"/dev/ttys003", "/dev/ttys003"},
		{"  ttys012 \n", "/dev/ttys012"},
		{"??", ""},
		{"?", ""},
		{"-", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := NormalizeTTY(tc.in); got != tc.want {
			t.Errorf("NormalizeTTY(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBuildCursorDeeplink(t *testing.T) {
	got := buildCursorDeeplink("/Users/yoshih/yo-illuminate")
	want := "cursor://file/Users/yoshih/yo-illuminate"
	if got != want {
		t.Fatalf("buildCursorDeeplink = %q, want %q", got, want)
	}
	if got := buildCursorDeeplink(""); got != "" {
		t.Fatalf("expected empty deeplink for empty cwd, got %q", got)
	}
}

func TestFocusEndpointValidation(t *testing.T) {
	srv := NewServer()
	h := srv.Handler()

	// Non-POST should return 405.
	req := httptest.NewRequest(http.MethodGet, "/api/agent/focus", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /api/agent/focus status = %d, want 405", rec.Code)
	}

	// Empty payload should return 400.
	req = httptest.NewRequest(http.MethodPost, "/api/agent/focus", bytes.NewBufferString(`{}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/agent/focus empty status = %d, want 400", rec.Code)
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if ok, _ := resp["ok"].(bool); ok {
		t.Fatalf("expected ok=false, got %v", resp)
	}
}
