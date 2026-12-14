package cmdutil

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/squarecloudofc/cli/i18n"
	"github.com/squarecloudofc/cli/pkg/squareignore"
)

// keysOnly answers each message with its name, and missing:<KEY> for a
// required key, so a case lists what failed.
type keysOnly struct{ i18n.Localizer }

func (keysOnly) T(key string, data ...map[string]any) string {
	name := strings.TrimPrefix(key, "commands.app.upload.invalid.")
	if name == "missing" {
		return "missing:" + data[0]["Key"].(string)
	}
	return name
}

func writeProject(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func problems(t *testing.T, files map[string]string, available int) []string {
	t.Helper()
	dir := writeProject(t, files)
	ignore, _, err := squareignore.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return checkProject(dir, ignore, available, keysOnly{})
}

// TestSharedCases: the CLI refuses what the platform refuses on upload, and
// only that. The VS Code extension runs the same file.
func TestSharedCases(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "config-check.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name     string
			Files    map[string]string
			Problems []string
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			if got := problems(t, c.Files, -1); !slices.Equal(got, c.Problems) {
				t.Errorf("problems = %q, want %q", got, c.Problems)
			}
		})
	}
}

// TestCheckProject: what only the CLI does, picking the config file the
// platform picks and reading the plan.
func TestCheckProject(t *testing.T) {
	const bot = "MAIN=index.js\nMEMORY=256\nVERSION=recommended\nDISPLAY_NAME=My bot\n"
	with := func(more ...string) map[string]string {
		out := map[string]string{"index.js": "x", "package.json": "{}"}
		for i := 0; i < len(more); i += 2 {
			out[more[i]] = more[i+1]
		}
		return out
	}

	for _, c := range []struct {
		name      string
		files     map[string]string
		available int
		want      []string
	}{
		{name: "no config file", files: with(), want: []string{"missing_config"}},
		{name: "an empty squarecloud.app gives way to squarecloud.config", files: with("squarecloud.app", "", "squarecloud.config", bot)},
		{name: "squarecloud.app wins over squarecloud.config", files: with("squarecloud.app", strings.Replace(bot, "256", "100", 1), "squarecloud.config", bot), want: []string{"memory"}},
		{name: "a config left out of the zip is not there", files: with("squarecloud.app", "MEMORY=1", "squarecloud.config", bot, "squarecloud.ignore", "squarecloud.app\n")},
		{name: "more MEMORY than the plan has free", files: with("squarecloud.app", strings.Replace(bot, "256", "1024", 1)), available: 512, want: []string{"memory_plan"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			available := c.available
			if available == 0 {
				available = -1
			}
			if got := problems(t, c.files, available); !slices.Equal(got, c.want) {
				t.Errorf("problems = %q, want %q", got, c.want)
			}
		})
	}

	// The messages carry their numbers.
	dir := writeProject(t, map[string]string{"squarecloud.app": "RUNTIME=static\nMEMORY=256\nVERSION=latest\nDISPLAY_NAME=site\nSUBDOMAIN=site\n"})
	en := i18n.NewLocalizer("en")
	got := checkProject(dir, squareignore.New(), -1, en)
	if want := en.T("commands.app.upload.invalid.memory", map[string]any{"Min": 512, "Max": 32768}); !slices.Equal(got, []string{want}) || !strings.Contains(want, "512") {
		t.Errorf("problems = %q, want %q", got, want)
	}
}
