package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/squarecloudofc/cli/i18n"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

// TestCommitSnapshot: `commit --snapshot` commits only after the snapshot
// was taken; a failed or unfinished snapshot stops it.
func TestCommitSnapshot(t *testing.T) {
	en := i18n.NewLocalizer("en")
	file := filepath.Join(t.TempDir(), "app.zip")
	if err := os.WriteFile(file, []byte("zip"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name       string
		snapshot   bool
		status     int // of the snapshot POST
		body       string
		wantCommit bool
		wantErr    string
	}{
		{name: "without the flag", wantCommit: true},
		{name: "snapshot taken", snapshot: true, status: 200, body: `{"status":"success","response":{"url":"https://example.test/s.zip?secret-sig","key":"secret-sig"}}`, wantCommit: true},
		{name: "still being taken", snapshot: true, status: 202, body: `{"status":"error","code":"SNAPSHOT_PROCESSING"}`, wantErr: en.T("commands.app.commit.snapshot.pending")},
		{name: "daily limit", snapshot: true, status: 429, body: `{"status":"error","code":"DAILY_SNAPSHOTS_LIMIT_REACHED"}`, wantErr: "DAILY_SNAPSHOTS_LIMIT_REACHED"},
	} {
		t.Run(c.name, func(t *testing.T) {
			snapshots, commits := 0, 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "POST /apps/a1/snapshots":
					snapshots++
					w.WriteHeader(c.status)
					_, _ = w.Write([]byte(c.body))
				case "POST /apps/a1/commit":
					commits++
					_, _ = w.Write([]byte(`{"status":"success"}`))
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()

			f := &fakeCLI{api: squarecloud.New("key", squarecloud.WithBaseURL(srv.URL))}
			err := runCommitCommand(context.Background(), f, &CommitOptions{ApplicationID: "a1", FileName: file, Snapshot: c.snapshot})

			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("commit = %v, want success", err)
			case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
				t.Fatalf("commit = %v, want %q", err, c.wantErr)
			}
			if want := map[bool]int{true: 1}[c.snapshot]; snapshots != want {
				t.Errorf("snapshot requests = %d, want %d", snapshots, want)
			}
			if want := map[bool]int{true: 1}[c.wantCommit]; commits != want {
				t.Errorf("commits = %d, want %d", commits, want)
			}
			if c.status == 429 && !strings.Contains(f.err.String(), en.T("commands.app.commit.snapshot.failed")) {
				t.Errorf("stderr %q, want the line that says nothing was committed", f.err.String())
			}
			// The snapshot's download link is a bearer URL: never printed.
			if strings.Contains(f.out.String()+f.err.String(), "secret-sig") {
				t.Errorf("the download link was printed:\n%s%s", f.out.String(), f.err.String())
			}
		})
	}
}
