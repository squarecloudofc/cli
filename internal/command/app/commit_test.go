package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/squarecloudofc/cli/i18n"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

// TestCommitSnapshot: `commit --snapshot` commits only after the snapshot
// was taken; a failed snapshot, one that never shows up or a zip the API
// would refuse stops it.
func TestCommitSnapshot(t *testing.T) {
	oldWait, oldPoll := snapshotWait, snapshotPoll
	snapshotWait, snapshotPoll = 200*time.Millisecond, time.Millisecond
	t.Cleanup(func() { snapshotWait, snapshotPoll = oldWait, oldPoll })

	en := i18n.NewLocalizer("en")
	small := filepath.Join(t.TempDir(), "app.zip")
	if err := os.WriteFile(small, []byte("zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(t.TempDir(), "big.zip")
	if err := os.WriteFile(big, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(big, maxCommitBytes+1); err != nil {
		t.Fatal(err)
	}

	const before = `{"name":"a1_javascript_manual","version_id":"v-before","modified":"2026-12-12T01:00:00Z"}`
	const daily = `{"name":"a1_javascript_automatic","version_id":"v-daily","modified":"2026-12-12T09:00:00Z"}`
	const taken = `{"name":"a1_javascript_manual","version_id":"v-taken","modified":"2026-12-12T10:00:00Z"}`
	listing := func(snaps ...string) string {
		return `{"status":"success","response":[` + strings.Join(snaps, ",") + `]}`
	}
	pending := `{"status":"error","code":"SNAPSHOT_PROCESSING"}`

	for _, c := range []struct {
		name       string
		file       string
		snapshot   bool
		status     int      // of the snapshot POST
		body       string   // of the snapshot POST
		listings   []string // successive GET answers, the last one repeated
		wantCommit bool
		wantErr    string
		wantOut    string
	}{
		{name: "without the flag", wantCommit: true},
		{name: "snapshot taken", snapshot: true, status: 200, body: `{"status":"success","response":{"url":"https://example.test/s.zip?secret-sig","key":"secret-sig"}}`, wantCommit: true, wantOut: en.T("commands.app.commit.snapshot.taken")},
		{
			// The API percent-encodes the version in the link: printed decoded,
			// as the listing and `rollback --version-id` have it.
			name: "snapshot taken, its version printed for the rollback", snapshot: true, status: 200,
			body:       `{"status":"success","response":{"url":"https://example.test/s.zip?Signature=secret-sig&versionId=v%2B9%3D","key":"Signature=secret-sig&versionId=v%2B9%3D"}}`,
			wantCommit: true,
			wantOut:    "squarecloud app rollback a1 --version-id v+9=",
		},
		{
			// The listing the API refreshes later shows it: newer than the
			// newest one taken on request before, an automatic one ignored.
			name: "still being taken, then listed", snapshot: true, status: 202, body: pending,
			listings:   []string{listing(before, daily), listing(before, daily), listing(before, daily, taken)},
			wantCommit: true,
			wantOut:    "squarecloud app rollback a1 --version-id v-taken",
		},
		{
			name: "still being taken, never listed", snapshot: true, status: 202, body: pending,
			listings: []string{listing(before, daily)},
			wantErr:  en.T("commands.app.commit.snapshot.pending"),
		},
		{
			// A key without snapshots:read, or storage that cannot list.
			name: "still being taken, the listing unreadable", snapshot: true, status: 202, body: pending,
			listings: []string{`{"status":"error","code":"SNAPSHOTS_UNAVAILABLE"}`},
			wantErr:  "SNAPSHOTS_UNAVAILABLE",
		},
		{name: "daily limit", snapshot: true, status: 429, body: `{"status":"error","code":"DAILY_SNAPSHOTS_LIMIT_REACHED"}`, wantErr: "DAILY_SNAPSHOTS_LIMIT_REACHED"},
		{name: "a zip over the cap spends no snapshot", file: big, snapshot: true, wantErr: "100 MB"},
	} {
		t.Run(c.name, func(t *testing.T) {
			snapshots, commits, lists := 0, 0, 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "POST /apps/a1/snapshots":
					snapshots++
					w.WriteHeader(c.status)
					_, _ = w.Write([]byte(c.body))
				case "GET /apps/a1/snapshots":
					_, _ = w.Write([]byte(c.listings[min(lists, len(c.listings)-1)]))
					lists++
				case "POST /apps/a1/commit":
					commits++
					_, _ = w.Write([]byte(`{"status":"success"}`))
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()

			file := c.file
			if file == "" {
				file = small
			}
			f := &fakeCLI{api: squarecloud.New("key", squarecloud.WithBaseURL(srv.URL))}
			err := runCommitCommand(context.Background(), f, &CommitOptions{ApplicationID: "a1", FileName: file, Snapshot: c.snapshot})

			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("commit = %v, want success", err)
			case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
				t.Fatalf("commit = %v, want %q", err, c.wantErr)
			}
			if want := map[bool]int{true: 1}[c.snapshot && c.file == ""]; snapshots != want {
				t.Errorf("snapshot requests = %d, want %d", snapshots, want)
			}
			if want := map[bool]int{true: 1}[c.wantCommit]; commits != want {
				t.Errorf("commits = %d, want %d", commits, want)
			}
			if !strings.Contains(f.out.String(), c.wantOut) {
				t.Errorf("output %q, want %q", f.out.String(), c.wantOut)
			}
			if c.status == 429 && !strings.Contains(f.err.String(), en.T("commands.app.commit.snapshot.failed")) {
				t.Errorf("stderr %q, want the line that says nothing was committed", f.err.String())
			}
			if c.status == 202 && err != nil && !strings.Contains(f.err.String()+err.Error(), en.T("commands.app.commit.snapshot.pending")) {
				t.Errorf("stderr %q and %v, want the line that says nothing was committed", f.err.String(), err)
			}
			// The snapshot's download link is a bearer URL: never printed.
			if strings.Contains(f.out.String()+f.err.String(), "secret-sig") {
				t.Errorf("the download link was printed:\n%s%s", f.out.String(), f.err.String())
			}
		})
	}
}
