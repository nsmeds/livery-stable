package main_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	main "github.com/nsmeds/livery-stable/cmd"
)

func setServerEnv(t *testing.T) {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5433/livery_stable_test?sslmode=disable"
	}
	t.Setenv("DATABASE_URL", dbURL)
	t.Setenv("JWT_SECRET", "test-jwt-secret-for-testing-only")
	t.Setenv("STORAGE_DIR", t.TempDir())
}

func serverArgs(t *testing.T, addr string) []string {
	t.Helper()
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split %q: %v", addr, err)
	}
	return []string{"livery-stable", "--host", host, "--port", port}
}

// waitFor polls until condition holds, failing the test after 10 seconds.
func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRun_ShutdownWaitsForActiveRequest(t *testing.T) {
	setServerEnv(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find free port: %v", err)
	}
	addr := ln.Addr().String()
	ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	args := serverArgs(t, addr)
	runErr := make(chan error, 1)
	go func() {
		runErr <- main.Run(ctx, cancel, args, strings.NewReader(""), io.Discard, io.Discard)
	}()

	var conn net.Conn
	waitFor(t, "server to accept connections", func() bool {
		conn, err = net.Dial("tcp", addr)
		return err == nil
	})
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))

	// The server replies "100 Continue" once the handler starts reading the
	// body, which proves the request is active before shutdown begins.
	body := `{"email":"nobody@example.com","password":"wrong"}`
	fmt.Fprintf(conn, "POST /auth/login HTTP/1.1\r\nHost: %s\r\nContent-Length: %s\r\nExpect: 100-continue\r\n\r\n",
		addr, strconv.Itoa(len(body)))
	reader := bufio.NewReader(conn)
	line, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(line, "100 Continue") {
		t.Fatalf("waiting for 100 Continue: line = %q, err = %v", line, err)
	}
	if _, err := reader.ReadString('\n'); err != nil {
		t.Fatalf("reading end of 100 Continue: %v", err)
	}

	cancel()
	waitFor(t, "server to stop accepting connections", func() bool {
		c, err := net.Dial("tcp", addr)
		if err == nil {
			c.Close()
		}
		return err != nil
	})
	select {
	case err := <-runErr:
		t.Fatalf("Run returned with a request still active: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	if _, err := io.WriteString(conn, body); err != nil {
		t.Fatalf("finish request: %v", err)
	}
	resp, err := http.ReadResponse(reader, nil)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}

	select {
	case err := <-runErr:
		if err != nil {
			t.Errorf("Run: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("Run did not return after the active request finished")
	}
}

func TestRun_ReturnsErrorWhenPortIsTaken(t *testing.T) {
	setServerEnv(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	args := serverArgs(t, ln.Addr().String())
	err = main.Run(ctx, cancel, args, strings.NewReader(""), io.Discard, io.Discard)
	if err == nil {
		t.Error("expected an error when the port is taken, got nil")
	}
}
