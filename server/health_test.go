package server_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nsmeds/livery-stable/server"
	"github.com/nsmeds/livery-stable/storage"
	"github.com/nsmeds/livery-stable/store"
)

func getHealth(srv *server.Server) int {
	w := httptest.NewRecorder()
	srv.Handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	return w.Code
}

func TestHealth(t *testing.T) {
	if got := getHealth(newTestServer(t)); got != http.StatusOK {
		t.Errorf("status = %d, want %d", got, http.StatusOK)
	}
}

func TestHealth_DatabaseUnavailable(t *testing.T) {
	pool, err := pgxpool.NewWithConfig(context.Background(), testPool.Config())
	if err != nil {
		t.Fatalf("create pool: %v", err)
	}
	pool.Close()

	fsStore := storage.NewFilesystemStore(t.TempDir())
	deleter := server.NewDeleter(fsStore)
	t.Cleanup(deleter.Close)
	srv := server.New("localhost", 0, store.New(pool), deleter, server.Config{JWTSecret: testJWTSecret, Storage: fsStore})

	if got := getHealth(srv); got != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want %d", got, http.StatusServiceUnavailable)
	}
}
