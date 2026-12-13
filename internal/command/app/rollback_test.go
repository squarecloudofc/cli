package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/squarecloudofc/cli/i18n"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

func TestPickSnapshot(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 12, h, 0, 0, 0, time.UTC) }
	// In name order, as storage lists them: the newest is not first or last.
	snaps := []squarecloud.Snapshot{
		{Name: "a1", VersionID: "v-legacy", Modified: at(4)},
		{Name: "a1_javascript_automatic", VersionID: "v-auto", Modified: at(3)},
		{Name: "a1_javascript_manual", VersionID: "v-new", Modified: at(5)},
		{Name: "a1_javascript_manual", VersionID: "v-old", Modified: at(1)},
	}

	for _, c := range []struct {
		name, versionID, want string // want "" = none found
		snaps                 []squarecloud.Snapshot
	}{
		{name: "the newest by date", snaps: snaps, want: "v-new"},
		// The daily automatic snapshot of the bad commit is newer than the one
		// taken before it: the one taken on request wins.
		{name: "a manual one over a newer automatic one", snaps: []squarecloud.Snapshot{
			{Name: "a1_javascript_manual", VersionID: "v-before", Modified: at(1)},
			{Name: "a1_javascript_automatic", VersionID: "v-after", Modified: at(4)},
		}, want: "v-before"},
		{name: "no manual one: the newest of any origin", snaps: snaps[:2], want: "v-legacy"},
		{name: "a chosen version", snaps: snaps, versionID: "v-old", want: "v-old"},
		{name: "an unknown version", snaps: snaps, versionID: "v-x"},
		{name: "no snapshots"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := pickSnapshot(c.snaps, c.versionID)
			if ok != (c.want != "") || got.VersionID != c.want {
				t.Fatalf("pickSnapshot = %q, %v; want %q", got.VersionID, ok, c.want)
			}
		})
	}
}

// TestRollbackCommand drives `app rollback` against a fake API: it lists the
// app's snapshots and restores the one picked, or restores nothing.
func TestRollbackCommand(t *testing.T) {
	en := i18n.NewLocalizer("en")
	listing := `[
		{"name":"a1_javascript_manual","version_id":"v-old","modified":"2026-12-12T01:00:00Z","size":2048},
		{"name":"a1_javascript_automatic","version_id":"v-new","modified":"2026-12-12T05:00:00Z","size":4096}
	]`

	for _, c := range []struct {
		name, listing string
		args          []string
		wantRestore   map[string]string // the POST body; nil = no restore
		wantOut       string
		wantErr       string
	}{
		{
			name: "the latest snapshot taken on request", listing: listing, args: []string{"a1", "--yes"},
			wantRestore: map[string]string{"snapshotId": "a1_javascript_manual", "versionId": "v-old"},
			wantOut:     "2026-12-12 01:00:00 UTC",
		},
		{
			name: "a chosen version", listing: listing, args: []string{"a1", "--yes", "--version-id", "v-new"},
			wantRestore: map[string]string{"snapshotId": "a1_javascript_automatic", "versionId": "v-new"},
			wantOut:     "2026-12-12 05:00:00 UTC",
		},
		{
			name: "an unknown version", listing: listing, args: []string{"a1", "--yes", "--version-id", "v-x"},
			wantErr: en.T("commands.app.rollback.version_not_found", map[string]any{"Id": "a1", "Version": "v-x"}),
		},
		{
			name: "no snapshots", listing: `[]`, args: []string{"a1", "--yes"},
			wantErr: en.T("commands.app.rollback.none", map[string]any{"Id": "a1"}),
		},
		{
			// Confirmations fail closed: no terminal and no --yes.
			name: "unconfirmed", listing: listing, args: []string{"a1"},
			wantErr: en.T("errors.confirm.no_tty"),
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			var restored map[string]string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /apps/a1/snapshots":
					_, _ = w.Write([]byte(`{"status":"success","response":` + c.listing + `}`))
				case "POST /apps/a1/snapshots/restore":
					_ = json.NewDecoder(r.Body).Decode(&restored)
					_, _ = w.Write([]byte(`{"status":"success"}`))
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()

			f := &fakeCLI{api: squarecloud.New("key", squarecloud.WithBaseURL(srv.URL))}
			cmd := NewRollbackCommand(f)
			cmd.SetArgs(c.args)
			err := cmd.ExecuteContext(context.Background())

			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("rollback = %v, want success", err)
			case c.wantErr != "" && (err == nil || err.Error() != c.wantErr):
				t.Fatalf("rollback = %v, want %q", err, c.wantErr)
			}
			if c.wantRestore == nil && restored != nil {
				t.Fatalf("restored %v, want no restore", restored)
			}
			for k, v := range c.wantRestore {
				if restored[k] != v {
					t.Errorf("restore body %s = %q, want %q", k, restored[k], v)
				}
			}
			if c.wantRestore != nil && !strings.Contains(f.out.String(), c.wantOut) {
				t.Errorf("output %q, want the snapshot's date %q", f.out.String(), c.wantOut)
			}
			if c.wantRestore != nil && !strings.Contains(f.out.String(), en.T("commands.snapshot.restore.success")) {
				t.Errorf("output %q, want the restore's success", f.out.String())
			}
		})
	}
}
