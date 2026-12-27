package server_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLogin_RejectsOversizedBody(t *testing.T) {
	srv := newTestServer(t)

	body := `{"email":"` + strings.Repeat("a", 64<<10) + `","password":"pass"}`
	req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(body))
	w := httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}
