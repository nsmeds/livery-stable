package server_test

import (
	"bytes"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsmeds/livery-stable/server"
	"github.com/nsmeds/livery-stable/storage"
	"github.com/nsmeds/livery-stable/store"
)

func TestUploadFile_LogsStorageFailure(t *testing.T) {
	// A regular file as the storage root makes every write fail.
	root := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(root, nil, 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	fsStore := storage.NewFilesystemStore(root)
	deleter := server.NewDeleter(fsStore)
	t.Cleanup(deleter.Close)
	cfg := server.Config{JWTSecret: testJWTSecret, Storage: fsStore}
	srv := server.New("localhost", 0, store.New(testPool), deleter, cfg)

	email := uniqueEmail()
	t.Cleanup(func() { deleteUserByEmail(t, email) })
	cookie := createUserAndLogin(t, srv, email, "password123")

	var logs bytes.Buffer
	originalOutput := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(originalOutput) })

	rec := uploadHelper(t, srv, cookie, "song.wav", wavFixture(4410))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if !strings.Contains(logs.String(), "not a directory") {
		t.Errorf("log = %q, want it to include the cause", logs.String())
	}
	if strings.Contains(rec.Body.String(), "not a directory") {
		t.Error("response should not expose the cause")
	}
}
