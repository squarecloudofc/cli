package squareignore

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestSharedCases runs testdata/ignore-match.json, which the VS Code
// extension's test/fixtures holds byte for byte: both tools must zip the
// same files.
func TestSharedCases(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "ignore-match.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Defaults []string
		Cases    []struct {
			Name  string
			Rules []string
			Paths map[string]bool
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(Defaults, fixture.Defaults) {
		t.Fatalf("Defaults = %q, the shared fixture has %q", Defaults, fixture.Defaults)
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			m := New(c.Rules...)
			for path, want := range c.Paths {
				rel, isDir := strings.CutSuffix(path, "/")
				if got := m.Includes(rel, isDir); got != want {
					t.Errorf("rules %q: %q included = %v, want %v", c.Rules, path, got, want)
				}
			}
		})
	}
}

func TestLoad(t *testing.T) {
	write := func(t *testing.T, dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("squarecloud.ignore is read, a legacy file next to it is not", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, FileName, "\xef\xbb\xbfsecret.txt\r\n")
		write(t, dir, ".squareignore", "other.txt\n")

		m, legacy, err := Load(dir)
		if err != nil || legacy != "" {
			t.Fatalf("Load = %v, legacy %q", err, legacy)
		}
		if !m.Match("secret.txt", false) || m.Match("other.txt", false) {
			t.Fatal("rules must come from squarecloud.ignore only")
		}
	})

	t.Run("a legacy file alone is reported, never read", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, "square.ignore", "late.txt\n")
		write(t, dir, ".squareignore", "early.txt\n")

		m, legacy, err := Load(dir)
		if err != nil || legacy != ".squareignore" {
			t.Fatalf("Load = %v, legacy %q", err, legacy)
		}
		if m.Match("early.txt", false) || m.Match("late.txt", false) || !m.Match("node_modules", true) {
			t.Fatal("only the defaults may apply")
		}
	})

	t.Run("no file: defaults only", func(t *testing.T) {
		m, legacy, err := Load(t.TempDir())
		if err != nil || legacy != "" {
			t.Fatalf("Load = %v, legacy %q", err, legacy)
		}
		if !m.Match("node_modules", true) || m.Match("index.js", false) {
			t.Fatal("defaults not applied")
		}
	})
}
