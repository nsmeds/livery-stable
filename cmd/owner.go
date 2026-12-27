package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/mail"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/term"

	"github.com/nsmeds/livery-stable/db"
	"github.com/nsmeds/livery-stable/store"
)

const createOwnerCommand = "create-owner"

const minPasswordLength = 12

// createOwner creates an admin account. Registration isn't exposed over HTTP,
// so this command is the only way to add a user who can log in. The password
// is read from stdin rather than a flag to keep it out of shell history and
// process listings.
func createOwner(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet(createOwnerCommand, flag.ContinueOnError)
	flags.SetOutput(stderr)
	email := flags.String("email", "", "email address the owner will log in with")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}

	if addr, err := mail.ParseAddress(*email); err != nil || addr.Address != *email {
		return errors.New("--email must be a valid email address")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL environment variable is required")
	}

	password, err := readPassword(stdin, stderr)
	if err != nil {
		return fmt.Errorf("could not read password: %w", err)
	}
	if utf8.RuneCountInString(password) < minPasswordLength {
		return fmt.Errorf("password must be at least %d characters", minPasswordLength)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("could not hash password: %w", err)
	}

	if err := db.Migrate(dbURL); err != nil {
		return fmt.Errorf("migration failed: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		return fmt.Errorf("could not connect to database: %w", err)
	}
	defer pool.Close()

	if _, err := store.New(pool).CreateUser(ctx, *email, string(hash), store.RoleAdmin); err != nil {
		return fmt.Errorf("could not create owner: %w", err)
	}
	fmt.Fprintf(stdout, "created owner %s\n", *email)
	return nil
}

// readPassword prompts without echoing when stdin is a terminal, and
// otherwise reads a single line so the command can be scripted.
func readPassword(stdin io.Reader, prompt io.Writer) (string, error) {
	if f, ok := stdin.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		fmt.Fprint(prompt, "Password: ")
		password, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(prompt)
		return string(password), err
	}

	line, err := bufio.NewReader(stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
