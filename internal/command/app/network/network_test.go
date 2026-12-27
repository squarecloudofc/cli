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
	return run(t, records, "dns", "app1")
}

// run executes `network args...` against an API answering response.
func run(t *testing.T, response string, args ...string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"success","response":`+response+`}`)
	}))
	defer srv.Close()
	old := cli.BaseURL
	cli.BaseURL = srv.URL
	defer func() { cli.BaseURL = old }()

	f := &fakeCLI{}
	cmd := NewCommand(f)
	cmd.SetArgs(args)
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

// "@" removes the domain: no "Custom domain @ configured", no DNS records to
// create.
func TestDomainRemoval(t *testing.T) {
	en := i18n.NewLocalizer("en")
	out := run(t, "null", "domain", "@", "--app", "app1")
	if !strings.Contains(out, en.T("commands.app.network.domain.removed")) || strings.Contains(out, "@") || strings.Contains(out, "dns") {
		t.Fatalf("domain @ printed %q", out)
	}
	if out := run(t, "null", "domain", "www.example.com", "--app", "app1"); !strings.Contains(out, en.T("commands.app.network.domain.hint")) {
		t.Fatalf("domain www.example.com printed %q", out)
	}
}
