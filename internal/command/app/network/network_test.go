package network

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/squarecloudofc/cli/i18n"
	"github.com/squarecloudofc/cli/internal/cli"
	"github.com/squarecloudofc/cli/internal/config"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

type fakeCLI struct{ out bytes.Buffer }

func (f *fakeCLI) Config() *config.Config   { return &config.Config{} }
func (f *fakeCLI) API() *squarecloud.Client { return cli.NewClient("test-key") }
func (f *fakeCLI) I18n() i18n.Localizer     { return i18n.NewLocalizer("en") }
func (f *fakeCLI) Err() io.Writer           { return io.Discard }
func (f *fakeCLI) In() io.ReadCloser        { return io.NopCloser(strings.NewReader("")) }
func (f *fakeCLI) Out() io.Writer           { return &f.out }

func dns(t *testing.T, records string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"success","response":`+records+`}`)
	}))
	defer srv.Close()
	old := cli.BaseURL
	cli.BaseURL = srv.URL
	defer func() { cli.BaseURL = old }()

	f := &fakeCLI{}
	cmd := NewCommand(f)
	cmd.SetArgs([]string{"dns", "app1"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	return f.out.String()
}

// TestDNSReady: optional records and the fallback never hold the domain back.
func TestDNSReady(t *testing.T) {
	en := i18n.NewLocalizer("en")
	ready := en.T("commands.app.network.dns.ready")

	out := dns(t, `[
		{"type":"cname","name":"app.example.com","value":"x","status":"active","proxied":true},
		{"type":"txt","name":"_acme","value":"y","status":"pending","optional":true,"observed":"absent"},
		{"type":"cname","name":"_acme-challenge","value":"z","status":"pending","fallback":true}]`)
	if !strings.Contains(out, ready) || !strings.Contains(out, en.T("commands.app.network.dns.optional")) || !strings.Contains(out, en.T("commands.app.network.dns.observed.absent")) {
		t.Fatalf("stdout = %q, want ready with the notes", out)
	}

	out = dns(t, `[{"type":"txt","name":"_acme","value":"y","status":"pending","observed":"mismatch"}]`)
	if strings.Contains(out, ready) || !strings.Contains(out, en.T("commands.app.network.dns.pending", map[string]any{"Count": 1})) {
		t.Fatalf("stdout = %q, want 1 pending", out)
	}
}
