package main_test

import (
	"context"
	"io"
	"strings"
	"testing"

	main "github.com/nsmeds/livery-stable/cmd"
)

// Falling back to local disk when R2 is only partly configured would lose
// uploads on a host with temporary storage.
func TestRun_RejectsPartialR2Config(t *testing.T) {
	setServerEnv(t)
	t.Setenv("R2_ACCOUNT_ID", "account")
	t.Setenv("R2_ACCESS_KEY_ID", "key")
	t.Setenv("R2_SECRET_ACCESS_KEY", "do-not-print")
	t.Setenv("R2_BUCKET", "")

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // stop at once if the server starts anyway
	err := main.Run(ctx, cancel, serverArgs(t, "127.0.0.1:0"), strings.NewReader(""), io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "R2_BUCKET") {
		t.Fatalf("err = %v, want it to name the missing setting", err)
	}
	if strings.Contains(err.Error(), "do-not-print") {
		t.Error("error should not contain secret values")
	}
}
