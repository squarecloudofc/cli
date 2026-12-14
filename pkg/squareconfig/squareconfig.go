package squareconfig

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

var (
	// SquareConfigNames in the order the platform reads them on upload (the
	// cluster's controllers/apps/upload.js): squarecloud.app, then
	// squarecloud.config when the first is missing or empty. The extension
	// picks in the same order.
	SquareConfigNames    = []string{"squarecloud.app", "squarecloud.config"}
	readSquareConfigFile = new(sync.Once)
	filename             = ""
)

// GetDefaultConfig is the name init writes when there is none: on macOS a
// ".app" is an application bundle to Finder.
func GetDefaultConfig() string {
	if runtime.GOOS == "darwin" {
		return SquareConfigNames[1]
	}

	return SquareConfigNames[0]
}

// FileIn is the config file of the project in dir ("" for the current
// folder): the first of SquareConfigNames with content, as on the platform,
// else the first that exists, else GetDefaultConfig; found is whether it
// exists. What the CLI reads and validates, and what init overwrites.
func FileIn(dir string) (name string, found bool) {
	name = GetDefaultConfig()
	for _, n := range SquareConfigNames {
		info, err := os.Stat(filepath.Join(dir, n))
		if err != nil {
			continue
		}
		if info.Mode().IsRegular() && info.Size() > 0 {
			return n, true
		}
		if !found {
			name, found = n, true
		}
	}
	return name, found
}

func GetConfigFile() string {
	readSquareConfigFile.Do(func() { filename, _ = FileIn("") })
	return filename
}
