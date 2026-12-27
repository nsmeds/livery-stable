package main_test

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	main "github.com/nsmeds/livery-stable/cmd"
)

// A database that accepts connections but never answers must not block startup
// forever. Canceling the context stands in for the connection timeout.
func TestCreateOwner_StopsWaitingForUnresponsiveDatabase(t *testing.T) {
	// Connections are accepted by the OS but never read from.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()
	t.Setenv("DATABASE_URL", "postgres://user:pass@"+listener.Addr().String()+"/db?sslmode=disable")

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	args := []string{"livery-stable", "create-owner", "--email", "owner@example.com"}
	done := make(chan error, 1)
	go func() {
		done <- main.Run(ctx, cancel, args, strings.NewReader("a long password\n"), io.Discard, io.Discard)
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Error("expected an error, got nil")
		}
	case <-time.After(5 * time.Second):
		t.Error("still waiting for the database after the context ended")
	}
}
