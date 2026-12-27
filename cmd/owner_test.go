package main_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	main "github.com/nsmeds/livery-stable/cmd"
	"github.com/nsmeds/livery-stable/db"
	"github.com/nsmeds/livery-stable/store"
)

// setUpOwnerTest points the command at the test database and returns a store
// for checking results, plus an email that is removed when the test ends.
func setUpOwnerTest(t *testing.T) (*store.Store, string) {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5433/livery_stable_test?sslmode=disable"
	}
	t.Setenv("DATABASE_URL", dbURL)
	// Creating an owner must not depend on server-only configuration.
	t.Setenv("JWT_SECRET", "")

	if err := db.Migrate(dbURL); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	pool, err := db.Connect(context.Background(), dbURL)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	email := fmt.Sprintf("owner-%s@example.com", uuid.New().String()[:8])
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DELETE FROM users WHERE email = $1", email); err != nil {
			t.Logf("cleanup: %v", err)
		}
		pool.Close()
	})
	return store.New(pool), email
}

func runCreateOwner(email, stdin string) (string, error) {
	ctx, cancel := context.WithCancel(context.Background())
	var stdout bytes.Buffer
	args := []string{"livery-stable", "create-owner", "--email", email}
	err := main.Run(ctx, cancel, args, strings.NewReader(stdin), &stdout, io.Discard)
	return stdout.String(), err
}

func TestCreateOwner(t *testing.T) {
	st, email := setUpOwnerTest(t)
	password := "a long  password "

	stdout, err := runCreateOwner(email, password+"\n")
	if err != nil {
		t.Fatalf("create-owner: %v", err)
	}

	user, err := st.GetUserByEmail(context.Background(), email)
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if user.Role != string(store.RoleAdmin) {
		t.Errorf("role = %q, want %q", user.Role, store.RoleAdmin)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		t.Errorf("stored hash does not match password: %v", err)
	}
	if strings.Contains(stdout, password) {
		t.Error("output should not contain the password")
	}
}

func TestCreateOwner_ExistingEmailIsUnchanged(t *testing.T) {
	st, email := setUpOwnerTest(t)
	original, err := st.CreateUser(context.Background(), email, "original-hash", store.RoleMember)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	if _, err := runCreateOwner(email, "another long password\n"); err == nil {
		t.Fatal("expected an error for an existing email, got nil")
	}

	user, err := st.GetUserByEmail(context.Background(), email)
	if err != nil {
		t.Fatalf("GetUserByEmail: %v", err)
	}
	if *user != *original {
		t.Error("existing account should be unchanged")
	}
}

func TestCreateOwner_InvalidInput(t *testing.T) {
	_, email := setUpOwnerTest(t)

	cases := []struct {
		name, email, stdin string
	}{
		{"missing email", "", "a long password\n"},
		{"malformed email", "not-an-email", "a long password\n"},
		{"email with display name", "Owner <" + email + ">", "a long password\n"},
		{"missing password", email, ""},
		{"short password", email, "short\n"},
		{"password over bcrypt limit", email, strings.Repeat("x", 73) + "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := runCreateOwner(tc.email, tc.stdin); err == nil {
				t.Error("expected an error, got nil")
			}
		})
	}
}

func TestRun_RejectsUnknownCommand(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	args := []string{"livery-stable", "create-ownr"}
	err := main.Run(ctx, cancel, args, strings.NewReader(""), io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "create-ownr") {
		t.Errorf("err = %v, want it to name the unknown command", err)
	}
}
