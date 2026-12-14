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
	"github.com/squarecloudofc/cli/pkg/squareconfig"
	"github.com/squarecloudofc/sdk-api-go/v4"
)

// TestUploadChecksFirst: a project the platform would refuse fails before
// it is zipped or sent; a valid one goes up.
func TestUploadChecksFirst(t *testing.T) {
	en := i18n.NewLocalizer("en")
	for _, c := range []struct {
		name, memory string
		wantErr      string
	}{
		{name: "more memory than the plan has free", memory: "1024", wantErr: en.T("commands.app.upload.invalid.memory_plan", map[string]any{"Memory": 1024, "Available": 512})},
		{name: "valid", memory: "512"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			config := "MAIN=index.js\nMEMORY=" + c.memory + "\nVERSION=recommended\nDISPLAY_NAME=bot\n"
			for name, content := range map[string]string{"squarecloud.app": config, "index.js": "x", "package.json": "{}"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			t.Chdir(dir)

			uploads := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.Method + " " + r.URL.Path {
				case "GET /users/me":
					_, _ = w.Write([]byte(`{"status":"success","response":{"user":{"plan":{"memory":{"limit":1024,"available":512,"used":512}}}}}`))
				case "POST /apps":
					uploads++
					_, _ = w.Write([]byte(`{"status":"success","response":{"id":"a1","name":"bot","ram":512,"cpu":1,"language":{"name":"javascript","version":"recommended"}}}`))
				default:
					t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer srv.Close()

			f := &fakeCLI{api: squarecloud.New("key", squarecloud.WithBaseURL(srv.URL))}
			options := &UploadOptions{ConfigFile: squareconfig.New(filepath.Join(dir, "squarecloud.app"))}
			err := runUploadCommand(context.Background(), f, options, false)

			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) || uploads != 0 {
					t.Fatalf("upload = %v after %d uploads, want %q and none", err, uploads, c.wantErr)
				}
				if strings.Contains(f.out.String(), en.T("commands.app.upload.states.compressing")) {
					t.Error("the project was zipped")
				}
				return
			}
			if err != nil || uploads != 1 {
				t.Fatalf("upload = %v after %d uploads, want one", err, uploads)
			}
		})
	}
}
