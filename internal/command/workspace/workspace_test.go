package workspace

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

type fakeCLI struct{ out, err bytes.Buffer }

func (f *fakeCLI) Config() *config.Config   { return &config.Config{} }
func (f *fakeCLI) API() *squarecloud.Client { return cli.NewClient("test-key") }
func (f *fakeCLI) I18n() i18n.Localizer     { return i18n.NewLocalizer("en") }
func (f *fakeCLI) Err() io.Writer           { return &f.err }
func (f *fakeCLI) In() io.ReadCloser        { return io.NopCloser(strings.NewReader("")) }
func (f *fakeCLI) Out() io.Writer           { return &f.out }

// TestRequests: each command sends the body the API expects, and a command
// with nothing to change sends nothing.
func TestRequests(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		got = r.Method + " " + r.URL.Path + " " + strings.TrimSpace(string(body))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"success","response":{}}`)
	}))
	defer srv.Close()
	old := cli.BaseURL
	cli.BaseURL = srv.URL
	defer func() { cli.BaseURL = old }()

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"update", "ws1", "--name", "Team", "--icon", "rocket", "--color", "teal"}, `PATCH /workspaces {"icon":{"name":"rocket","color":"teal"},"name":"Team","workspaceId":"ws1"}`},
		{[]string{"update", "ws1", "--no-icon"}, `PATCH /workspaces {"icon":null,"workspaceId":"ws1"}`},
		{[]string{"update", "ws1"}, ""},
		{[]string{"app", "add", "ws1", "a1"}, `POST /workspaces/applications {"appId":"a1","workspaceId":"ws1"}`},
		{[]string{"app", "add", "ws1", "a1", "a2"}, `POST /workspaces/applications {"appIds":["a1","a2"],"workspaceId":"ws1"}`},
		{[]string{"db", "add", "ws1", "d1", "d2"}, `POST /workspaces/databases {"databaseIds":["d1","d2"],"workspaceId":"ws1"}`},
		{[]string{"db", "remove", "ws1", "d1"}, `DELETE /workspaces/databases {"databaseId":"d1","workspaceId":"ws1"}`},
		{[]string{"member", "add", "ws1", "CODE", "view", "--expires", "2026-12-31T12:00:00-03:00"}, `POST /workspaces/members {"code":"CODE","expires_at":"2026-12-31T15:00:00Z","group":"view","workspaceId":"ws1"}`},
		{[]string{"member", "update", "ws1", "m1", "--no-expiry", "--alerts=false"}, `PATCH /workspaces/members {"alerts":false,"expires_at":null,"memberId":"m1","workspaceId":"ws1"}`},
		{[]string{"member", "update", "ws1", "m1", "admin"}, `PATCH /workspaces/members {"group":"admin","memberId":"m1","workspaceId":"ws1"}`},
		{[]string{"member", "update", "ws1", "m1"}, ""},
	} {
		got = ""
		cmd := NewCommand(&fakeCLI{})
		cmd.SetArgs(c.args)
		cmd.SetOut(io.Discard)
		if err := cmd.Execute(); err != nil {
			t.Errorf("workspace %v: %v", c.args, err)
		}
		if got != c.want {
			t.Errorf("workspace %v sent %q, want %q", c.args, got, c.want)
		}
	}

	want := i18n.NewLocalizer("en").T("commands.workspace.member.invalid_expires", map[string]any{"Value": "soon"})
	cmd := NewCommand(&fakeCLI{})
	cmd.SetArgs([]string{"member", "update", "ws1", "m1", "--expires", "soon"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	if err := cmd.Execute(); err == nil || err.Error() != want {
		t.Errorf("--expires soon = %v, want %q", err, want)
	}
}
