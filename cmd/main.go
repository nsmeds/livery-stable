package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nsmeds/livery-stable/db"
	"github.com/nsmeds/livery-stable/server"
	"github.com/nsmeds/livery-stable/storage"
	"github.com/nsmeds/livery-stable/store"
)

// shutdownTimeout is how long active requests get to finish once the server is
// told to stop. The hosting platform's own kill timeout must be longer.
const shutdownTimeout = 30 * time.Second

// dbConnectTimeout allows for a paused Fly Managed Postgres database, which can
// take up to 25 seconds to wake.
const dbConnectTimeout = 40 * time.Second

// newStorage selects a Cloudflare R2-backed store when its credentials are
// present in the environment, and otherwise falls back to a local
// filesystem store for dev and CI. Setting only some of the R2 variables is an
// error, since falling back could put uploads on temporary storage.
func newStorage(ctx context.Context) (storage.Store, error) {
	accountID := os.Getenv("R2_ACCOUNT_ID")
	accessKeyID := os.Getenv("R2_ACCESS_KEY_ID")
	secretAccessKey := os.Getenv("R2_SECRET_ACCESS_KEY")
	bucket := os.Getenv("R2_BUCKET")

	r2Vars := []string{"R2_ACCOUNT_ID", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY", "R2_BUCKET"}
	var missing []string
	for _, name := range r2Vars {
		if os.Getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 && len(missing) < len(r2Vars) {
		return nil, fmt.Errorf("incomplete R2 configuration: missing %s", strings.Join(missing, ", "))
	}

	if len(missing) == 0 {
		return storage.NewR2Store(ctx, storage.R2Config{
			AccountID:       accountID,
			AccessKeyID:     accessKeyID,
			SecretAccessKey: secretAccessKey,
			Bucket:          bucket,
		})
	}

	dir := os.Getenv("STORAGE_DIR")
	if dir == "" {
		dir = "./data/uploads"
	}
	return storage.NewFilesystemStore(dir), nil
}

// openDatabase connects and then applies migrations. Connecting first means
// that waiting for a paused or unresponsive database is limited by ctx, which
// db.Migrate doesn't accept.
func openDatabase(ctx context.Context, dbURL string) (*pgxpool.Pool, error) {
	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		return nil, fmt.Errorf("could not connect to database: %w", err)
	}
	if err := db.Migrate(dbURL); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migration failed: %w", err)
	}
	return pool, nil
}

func Run(ctx context.Context, cancel context.CancelFunc, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	defer cancel()

	if len(args) > 1 && args[1] == createOwnerCommand {
		return createOwner(ctx, args[2:], stdin, stdout, stderr)
	}

	defaultHost := "localhost"
	defaultPort := 8080

	flags := flag.NewFlagSet("livery-stable", flag.ContinueOnError)
	flags.SetOutput(stderr)
	host := flags.String("host", defaultHost, "hostname for server")
	port := flags.Int("port", defaultPort, "port for server")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unknown command %q", flags.Arg(0))
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL environment variable is required")
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		return errors.New("JWT_SECRET environment variable is required")
	}

	connectCtx, connectCancel := context.WithTimeout(context.Background(), dbConnectTimeout)
	defer connectCancel()
	pool, err := openDatabase(connectCtx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	st := store.New(pool)

	storageStore, err := newStorage(ctx)
	if err != nil {
		return fmt.Errorf("could not initialize storage: %w", err)
	}
	deleter := server.NewDeleter(storageStore)

	cfg := server.Config{JWTSecret: []byte(jwtSecret), Storage: storageStore}
	srv := server.New(*host, *port, st, deleter, cfg)

	serveErr := make(chan error, 1)
	fmt.Fprintln(stdout, "starting server ...")
	go func() {
		serveErr <- srv.ListenAndServe()
	}()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(signals)
	select {
	case err := <-serveErr:
		deleter.Close()
		return fmt.Errorf("could not start server: %w", err)
	case <-ctx.Done():
		fmt.Fprintln(stdout, "terminating: context canceled")
	case s := <-signals:
		fmt.Fprintln(stdout, "terminating: signal received "+s.String())
	}
	// Restore default handling so a second signal exits immediately.
	signal.Stop(signals)

	// ctx may already be canceled here, so the grace period for active
	// requests needs a context of its own.
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer shutdownCancel()
	shutdownErr := srv.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		srv.Close()
	}
	deleter.Close()
	if shutdownErr != nil {
		return fmt.Errorf("could not finish active requests before shutdown: %w", shutdownErr)
	}

	return nil
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	if err := Run(ctx, cancel, os.Args, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "%s\n", err)
		os.Exit(1)
	}
}
