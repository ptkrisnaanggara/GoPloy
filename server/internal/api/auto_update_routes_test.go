package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAutoUpdateRoutes(t *testing.T) {
	router, _ := setupTestRouter(t)

	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/system/auto-update", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Fatalf("default: %d %s", w.Code, w.Body.String())
	}

	for _, bad := range []string{`{}`, `{"enabled":true,"hour":24}`, `nope`} {
		w = httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/v1/system/auto-update", strings.NewReader(bad)))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("%s must be refused: %d", bad, w.Code)
		}
	}

	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/api/v1/system/auto-update", strings.NewReader(`{"enabled":true,"hour":20}`)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"hour":20`) || !strings.Contains(w.Body.String(), `"enabled":true`) {
		t.Fatalf("save: %d %s", w.Code, w.Body.String())
	}
}
