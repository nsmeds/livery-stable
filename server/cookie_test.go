package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSessionCookie_SecureMatchesOriginalScheme(t *testing.T) {
	cases := []struct {
		name           string
		forwardedProto string
		wantSecure     bool
	}{
		{"behind HTTPS proxy", "https", true},
		{"behind HTTP proxy", "http", false},
		{"direct HTTP", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := newTestServer(t)
			email := uniqueEmail()
			t.Cleanup(func() { deleteUserByEmail(t, email) })
			createUser(t, email, "password123")

			send := func(path string, body []byte, session *http.Cookie) *http.Cookie {
				t.Helper()
				req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
				if tc.forwardedProto != "" {
					req.Header.Set("X-Forwarded-Proto", tc.forwardedProto)
				}
				if session != nil {
					req.AddCookie(session)
				}
				w := httptest.NewRecorder()
				srv.Handler.ServeHTTP(w, req)
				cookies := w.Result().Cookies()
				if len(cookies) != 1 {
					t.Fatalf("%s: status = %d, got %d cookies, want 1", path, w.Code, len(cookies))
				}
				return cookies[0]
			}

			body, _ := json.Marshal(map[string]string{"email": email, "password": "password123"})
			login := send("/auth/login", body, nil)
			if login.Secure != tc.wantSecure {
				t.Errorf("login cookie Secure = %v, want %v", login.Secure, tc.wantSecure)
			}

			logout := send("/auth/logout", nil, login)
			if logout.Secure != tc.wantSecure {
				t.Errorf("logout cookie Secure = %v, want %v", logout.Secure, tc.wantSecure)
			}
			if logout.MaxAge >= 0 {
				t.Errorf("logout cookie MaxAge = %d, want it expired", logout.MaxAge)
			}
		})
	}
}
