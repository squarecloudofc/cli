package cmdutil

import (
	"context"
	"errors"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/squarecloudofc/cli/i18n"
	"github.com/squarecloudofc/cli/internal/cli"
	"github.com/squarecloudofc/cli/pkg/squareconfig"
	"github.com/squarecloudofc/cli/pkg/squareignore"
)

// What the platform refuses on upload. Memory is in MB; a site is an
// application with SUBDOMAIN.
const (
	MinMemory, MinSiteMemory, MaxMemory = 256, 512, 32 * 1024
	maxStart, maxDescription            = 256, 280
)

var (
	safeMain = regexp.MustCompile(`^[a-zA-Z0-9_./-]{1,32}$`)
	// Plus at least one word character, checked apart: Go has no lookahead.
	appName        = regexp.MustCompile(`^[\w\- ]{1,32}$`)
	word           = regexp.MustCompile(`\w`)
	subdomainLabel = regexp.MustCompile(`^[a-zA-Z0-9]([-a-zA-Z0-9]{0,61}[a-zA-Z0-9])?$`)
)

// ValidMain, ValidStart, ValidDisplayName and ValidSubdomain are the
// platform's rules for the values of those keys, which init asks for.
func ValidMain(s string) bool        { return safeMain.MatchString(s) }
func ValidStart(s string) bool       { return jsLen(s) <= maxStart }
func ValidDisplayName(s string) bool { return appName.MatchString(s) && word.MatchString(s) }
func ValidSubdomain(s string) bool   { return subdomainLabel.MatchString(s) }

// languages is what the platform runs: RUNTIME names, MAIN extensions (or whole names),
// and the files one of which the app must bring.
var languages = []struct{ runtimes, extensions, deps []string }{
	{[]string{"nodejs", "javascript"}, []string{"js", "jsx", "mjsx", "cjsx", "mjs", "cjs"}, []string{"package.json"}},
	{[]string{"typescript"}, []string{"ts", "tsx", "mtsx", "ctsx", "mts", "cts"}, []string{"package.json"}},
	{[]string{"python"}, []string{"py"}, []string{"requirements.txt", "pyproject.toml"}},
	{[]string{"dotnet", "csharp", "c#"}, []string{"cs", "csproj", "sln", "dll"}, nil},
	{[]string{"elixir"}, []string{"ex", "exs"}, []string{"mix.exs"}},
	{[]string{"java"}, []string{"jar", "pom.xml", "build.gradle", "build.gradle.kts"}, nil},
	{[]string{"rust"}, []string{"rs"}, []string{"Cargo.toml"}},
	{[]string{"ruby"}, []string{"rb"}, []string{"Gemfile"}},
	{[]string{"php"}, []string{"php"}, nil},
	{[]string{"go", "golang"}, []string{"go"}, []string{"go.mod", "go.work"}},
	{[]string{"static", "html"}, []string{"html"}, nil},
}

// CheckUpload fails, before anything is zipped or sent, when the platform
// would refuse dir as a new application: its config file, as the platform
// reads it from the zip, and the files that file names. With an account the
// key can read, the memory is also checked against the plan's free memory.
func CheckUpload(ctx context.Context, squareCli cli.SquareCLI, dir string) error {
	ignore, _, err := squareignore.Load(dir)
	if err != nil {
		return err
	}
	available := -1 // unknown: a key without account access still uploads
	if me, err := squareCli.API().Account.Me(ctx); err == nil {
		available = me.User.Plan.Memory.Available
	}

	t := squareCli.I18n()
	problems := checkProject(dir, ignore, available, t)
	if len(problems) == 0 {
		return nil
	}
	return errors.New(t.T("commands.app.upload.invalid.title") + "\n  - " + strings.Join(problems, "\n  - "))
}

// checkProject is CheckUpload's rules, every one that fails, in the
// platform's order. available < 0 skips the plan.
func checkProject(dir string, ignore *squareignore.Matcher, available int, t i18n.Localizer) (problems []string) {
	// The zip's file that has content wins, squarecloud.app first.
	name, content := "", ""
	for _, n := range squareconfig.SquareConfigNames {
		if data, err := os.ReadFile(filepath.Join(dir, n)); err == nil && len(data) > 0 && ignore.Includes(n, false) {
			name, content = n, string(data)
			break
		}
	}
	if name == "" {
		return []string{t.T("commands.app.upload.invalid.missing_config")}
	}

	// KEY=value lines, trimmed, split at the first "="; a repeated key keeps
	// its last value.
	config := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		key, value, _ := strings.Cut(strings.TrimFunc(line, jsSpace), "=")
		config[key] = value
	}
	inZip := func(rel string) bool {
		rel = path.Clean(rel)
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(rel)))
		return filepath.IsLocal(rel) && err == nil && info.Mode().IsRegular() && info.Size() > 0 && ignore.Includes(rel, false)
	}

	for _, key := range []string{"MEMORY", "DISPLAY_NAME", "VERSION"} {
		if config[key] == "" {
			problems = append(problems, t.T("commands.app.upload.invalid.missing", map[string]any{"Key": key, "File": name}))
		}
	}
	main, runtime := config["MAIN"], config["RUNTIME"]
	if main == "" && runtime == "" {
		problems = append(problems, t.T("commands.app.upload.invalid.missing_main", map[string]any{"File": name}))
	}
	if main != "" && !ValidMain(main) {
		problems = append(problems, t.T("commands.app.upload.invalid.main_name"))
	}
	if !ValidStart(config["START"]) {
		problems = append(problems, t.T("commands.app.upload.invalid.start"))
	}

	if raw := config["MEMORY"]; raw != "" {
		minimum := MinMemory
		if _, site := config["SUBDOMAIN"]; site { // even empty, as on the platform
			minimum = MinSiteMemory
		}
		// ponytail: JavaScript's Number() also reads hex ("0x200"); nobody
		// writes MEMORY that way.
		f, err := strconv.ParseFloat(strings.TrimFunc(raw, jsSpace), 64)
		memory := math.Round(f) // the platform's toFixed(0)
		switch {
		case err != nil || !(memory >= float64(minimum) && memory <= MaxMemory):
			problems = append(problems, t.T("commands.app.upload.invalid.memory", map[string]any{"Min": minimum, "Max": MaxMemory}))
		case available >= 0 && int(memory) > available:
			problems = append(problems, t.T("commands.app.upload.invalid.memory_plan", map[string]any{"Memory": int(memory), "Available": available}))
		}
	}
	if display := strings.TrimFunc(config["DISPLAY_NAME"], jsSpace); display != "" && !ValidDisplayName(display) {
		problems = append(problems, t.T("commands.app.upload.invalid.display_name"))
	}
	if jsLen(config["DESCRIPTION"]) > maxDescription {
		problems = append(problems, t.T("commands.app.upload.invalid.description"))
	}

	// The language: RUNTIME, else MAIN's extension, then the file it needs.
	var deps []string
	known := false
	if runtime != "" {
		for _, l := range languages {
			if slices.Contains(l.runtimes, strings.ToLower(runtime)) {
				deps, known = l.deps, true
				break
			}
		}
		if !known {
			var all []string
			for _, l := range languages {
				all = append(all, l.runtimes...)
			}
			problems = append(problems, t.T("commands.app.upload.invalid.runtime", map[string]any{"List": strings.Join(all, ", ")}))
		}
	} else if main != "" && ValidMain(main) {
		if !inZip(main) {
			problems = append(problems, t.T("commands.app.upload.invalid.main_file", map[string]any{"Main": main}))
		}
		ext := main[strings.LastIndex(main, ".")+1:]
		for _, l := range languages {
			if strings.Contains(main, ".") && (slices.Contains(l.extensions, ext) || slices.Contains(l.extensions, main)) {
				deps, known = l.deps, true
				break
			}
		}
		if !known {
			problems = append(problems, t.T("commands.app.upload.invalid.main_type", map[string]any{"Main": main}))
		}
	}
	if version := strings.ToLower(config["VERSION"]); version != "" && version != "recommended" && version != "latest" {
		problems = append(problems, t.T("commands.app.upload.invalid.version"))
	}
	if deps != nil && !slices.ContainsFunc(deps, inZip) {
		problems = append(problems, t.T("commands.app.upload.invalid.dependency", map[string]any{"Files": strings.Join(deps, ", ")}))
	}

	// The platform also refuses a reserved or taken subdomain: only it knows.
	if sub := config["SUBDOMAIN"]; sub != "" && !ValidSubdomain(strings.Split(sub, ".")[0]) {
		problems = append(problems, t.T("commands.app.upload.invalid.subdomain"))
	}
	return problems
}

// jsSpace is what JavaScript's trim() removes: Unicode spaces and the BOM.
func jsSpace(r rune) bool { return unicode.IsSpace(r) || r == '\uFEFF' }

// jsLen is JavaScript's length of s, in UTF-16 units, as the platform counts.
func jsLen(s string) (n int) {
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
