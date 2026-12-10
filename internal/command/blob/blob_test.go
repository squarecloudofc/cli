package blob

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/squarecloudofc/cli/i18n"
	"github.com/squarecloudofc/cli/internal/blob"
	"github.com/squarecloudofc/cli/internal/cli"
	"github.com/squarecloudofc/cli/internal/config"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

type fakeCLI struct{ out, err bytes.Buffer }

func (f *fakeCLI) Config() *config.Config   { return &config.Config{} }
func (f *fakeCLI) API() *squarecloud.Client { return nil }
func (f *fakeCLI) I18n() i18n.Localizer     { return i18n.NewLocalizer("en") }
func (f *fakeCLI) Err() io.Writer           { return &f.err }
func (f *fakeCLI) In() io.ReadCloser        { return io.NopCloser(strings.NewReader("")) } // not a terminal
func (f *fakeCLI) Out() io.Writer           { return &f.out }

// run executes `blob args...` against a fake Blob service answering body
// to every request; it returns the request count.
func run(t *testing.T, body string, args ...string) (*fakeCLI, int, error) {
	t.Helper()
	t.Setenv(cli.APIKeyEnv, "test-key")
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	old := blob.BaseURL
	blob.BaseURL = srv.URL + "/v1"
	t.Cleanup(func() { blob.BaseURL = old })

	f := &fakeCLI{}
	cmd := NewCommand(f)
	cmd.PersistentFlags().Bool("json", false, "") // global on the real root
	cmd.SetArgs(args)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	err := cmd.Execute()
	return f, calls, err
}

// Only the link goes to stdout, so $(squarecloud blob url <id>) works.
func TestURLPrintsOnlyTheLink(t *testing.T) {
	f, _, err := run(t, `{"status":"success","response":{"url":"https://blob.example/d/abc","expires_at":"2026-11-16T10:00:00Z","private":true}}`, "url", "u/a_h.png")
	if err != nil {
		t.Fatal(err)
	}
	if f.out.String() != "https://blob.example/d/abc\n" {
		t.Fatalf("stdout = %q", f.out.String())
	}
	if !strings.Contains(f.err.String(), "2026-11-16") {
		t.Fatalf("stderr = %q, want the expiry", f.err.String())
	}
}

func TestListJSONIsAnArray(t *testing.T) {
	f, _, err := run(t, `{"status":"success","response":{"objects":[]}}`, "list", "--json")
	if err != nil || strings.TrimSpace(f.out.String()) != "[]" {
		t.Fatalf("list --json: err %v, stdout %q", err, f.out.String())
	}
}

func TestDeleteAsksFirst(t *testing.T) {
	_, calls, err := run(t, `{"status":"success"}`, "delete", "u/a.png")
	if want := i18n.NewLocalizer("en").T("errors.confirm.no_tty"); err == nil || err.Error() != want {
		t.Fatalf("delete without -y = %v, want %q", err, want)
	}
	if calls != 0 {
		t.Fatalf("%d requests before the confirmation", calls)
	}
	if _, calls, err := run(t, `{"status":"success"}`, "delete", "u/a.png", "-y"); err != nil || calls != 1 {
		t.Fatalf("delete -y: err %v, %d requests", err, calls)
	}
}

// stats --json prints the record as sent, and with overage on the ceiling is
// overage.limit, not the included storage.
func TestStats(t *testing.T) {
	const record = `{"usage":{"objects":2,"storage":1500000000},"plan":{"included":1000000000,"legacy":null,"anchorDay":5},"overage":{"enabled":true,"cap":4000000000,"suspended":false,"limit":5000000000,"max_gb":null}}`
	f, _, err := run(t, `{"status":"success","response":`+record+`}`, "stats", "--json")
	if err != nil || !strings.Contains(f.out.String(), `"anchorDay": 5`) {
		t.Fatalf("stats --json: err %v, stdout %q", err, f.out.String())
	}

	f, _, err = run(t, `{"status":"success","response":`+record+`}`, "stats")
	want := i18n.NewLocalizer("en").T("commands.blob.stats.storage_overage", map[string]any{"Used": "1.50 GB", "Limit": "5.00 GB", "Included": "1.00 GB"})
	if err != nil || !strings.Contains(f.out.String(), want) {
		t.Fatalf("stats: err %v, stdout %q, want %q", err, f.out.String(), want)
	}
}

// Every plan gets the downloads line, reset time in local time; with nothing
// stored the byte limit is 0 and left out.
func TestStatsDownloads(t *testing.T) {
	resets := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC).Local().Format("15:04")
	for _, tc := range []struct{ downloads, want string }{
		{`{"bytes":1200000000,"count":3401,"limit_bytes":13500000000,"limit_count":50000,"resets_at":"2026-12-11T00:00:00.000Z"}`,
			"Downloads today: 1.20 GB of 13.50 GB · 3401 of 50000 · resets at " + resets + "\n"},
		{`{"bytes":0,"count":0,"limit_bytes":0,"limit_count":50000,"resets_at":"2026-12-11T00:00:00Z"}`,
			"Downloads today: 0 Bytes · 0 of 50000 · resets at " + resets + "\n"},
	} {
		record := `{"usage":{"objects":0,"storage":0},"plan":{"included":1000000000},"overage":{"enabled":false},"downloads":` + tc.downloads + `}`
		f, _, err := run(t, `{"status":"success","response":`+record+`}`, "stats")
		if err != nil || !strings.HasSuffix(f.out.String(), tc.want) {
			t.Fatalf("stats: err %v, stdout %q, want it to end with %q", err, f.out.String(), tc.want)
		}
	}
}
