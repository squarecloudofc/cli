package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/squarecloudofc/cli/internal/cli"
	"github.com/squarecloudofc/cli/internal/config"
)

// A failed request is not a logout: whoami said "You are not logged in"
// before a rate limit or a dropped connection.
func TestWhoamiFailedRequest(t *testing.T) {
	t.Setenv(cli.APIKeyEnv, "key")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"status":"error","code":"RATE_LIMITED"}`))
	}))
	defer srv.Close()
	old := cli.BaseURL
	cli.BaseURL = srv.URL
	defer func() { cli.BaseURL = old }()

	f := &fakeCLI{cfg: &config.Config{}}
	cmd := NewWhoamiCommand(f)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(nil)
	if err := cmd.Execute(); err == nil || f.err.Len() != 0 {
		t.Fatalf("whoami = %v, stderr %q; want the error alone", err, f.err.String())
	}
}

func TestDaysUntilReadsMilliseconds(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	expiry := now.Add(30*24*time.Hour + time.Hour).UnixMilli()
	if got := daysUntil(expiry, now); got != 30 {
		t.Fatalf("daysUntil = %d, want 30", got)
	}
}

func TestSpacedCode(t *testing.T) {
	if got := spacedCode("ABCD2345"); got != "A B C D - 2 3 4 5" {
		t.Fatalf("spacedCode = %q", got)
	}
}
