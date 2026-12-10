package command

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
	"github.com/squarecloudofc/cli/internal/build"
	"github.com/squarecloudofc/cli/internal/cli"
	"github.com/squarecloudofc/cli/internal/cmdutil"
	"github.com/squarecloudofc/cli/internal/config"
	"github.com/squarecloudofc/cli/internal/integration"
	"github.com/squarecloudofc/cli/internal/ui"
	"github.com/squarecloudofc/cli/internal/updater"
)

// pathStore is the user PATH as saved, %VARIABLES% unexpanded.
type pathStore interface {
	Get() (string, error)
	// Set saves it and tells Explorer, so new terminals get it.
	Set(path string) error
}

// Set on Windows (uninstall_windows.go); tests use fakes.
var (
	// userPath is nil where install.ps1 never ran.
	userPath pathStore
	// deleteAfterExit has path deleted once this process has ended.
	deleteAfterExit func(path string) error
)

// NewUninstallCommand removes what the CLI put on this computer.
func NewUninstallCommand(squareCli cli.SquareCLI) *cobra.Command {
	var yes, keepConfig bool

	cmd := &cobra.Command{
		Use:         "uninstall",
		Short:       squareCli.I18n().T("metadata.commands.uninstall.short"),
		Annotations: map[string]string{"skipAuthCheck": "true"},
		Args:        cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			exe, err := os.Executable()
			if err == nil {
				exe, err = filepath.EvalSymlinks(exe)
			}
			if err != nil {
				return err
			}
			return uninstall(squareCli, exe, runtime.GOOS, yes, keepConfig)
		},
	}

	cmd.Flags().BoolVarP(&yes, "yes", "y", false, squareCli.I18n().T("metadata.flags.yes"))
	cmd.Flags().BoolVar(&keepConfig, "keep-config", false, squareCli.I18n().T("metadata.flags.keep_config"))
	return cmd
}

// step is one thing uninstall removes; note, if any, is printed once done.
type step struct {
	item, note string
	run        func() error
}

// uninstall lists what goes and what is left to the person, asks, then
// removes, in this order: the Explorer menu, the saved keys and config
// folder, the user PATH entry, and the binary at exe last, so a failure
// always leaves a CLI to run uninstall again with.
func uninstall(squareCli cli.SquareCLI, exe, goos string, yes, keepConfig bool) error {
	t := squareCli.I18n()
	var steps []step
	var todo []string

	if integration.System != nil && integration.Installed(integration.System) {
		steps = append(steps, step{item: t.T("commands.uninstall.item.explorer"), run: func() error {
			return integration.Uninstall(integration.System)
		}})
	}

	if !keepConfig {
		if profiles := config.KeychainProfiles(); len(profiles) > 0 {
			steps = append(steps, step{item: t.T("commands.uninstall.item.keys", map[string]any{"Profiles": strings.Join(profiles, ", ")}), run: func() error {
				for _, p := range profiles {
					if err := config.DeleteKey(p); err != nil {
						return err
					}
				}
				return nil
			}})
		}
		if dir := config.ConfigDir(); dir != "" {
			if _, err := os.Stat(dir); err == nil {
				steps = append(steps, step{item: t.T("commands.uninstall.item.config", map[string]any{"Path": dir}), run: config.RemoveDir})
			}
		}
	}

	// npm, the system package manager and go run own their binary: say how
	// to remove it instead of deleting a file they track.
	switch updater.InstallMethod(exe, build.Version) {
	case "dev":
		todo = append(todo, t.T("commands.uninstall.todo.dev", map[string]any{"Path": exe}))
	case "npm":
		todo = append(todo, t.T("commands.uninstall.todo.npm"))
	case "deb":
		todo = append(todo, t.T("commands.uninstall.todo.deb"))
	case "rpm":
		todo = append(todo, t.T("commands.uninstall.todo.rpm"))
	default:
		if dir := filepath.Dir(exe); userPath != nil && isInstallScriptDir(dir) {
			path, err := userPath.Get()
			item := t.T("commands.uninstall.item.path", map[string]any{"Dir": dir})
			if err != nil {
				return errors.New(t.T("commands.uninstall.failed", map[string]any{"Item": item, "Error": err.Error()}))
			}
			if rest, found := dropPathEntry(path, dir); found {
				steps = append(steps, step{item: item, run: func() error { return userPath.Set(rest) }})
				todo = append(todo, t.T("commands.uninstall.todo.terminal", map[string]any{"Dir": dir}))
			}
		}
		binary := step{item: exe, run: func() error { return removeBinary(exe, goos) }}
		if goos == "windows" {
			binary.note = t.T("commands.uninstall.binary_pending")
		}
		steps = append(steps, binary)
	}

	if len(steps) == 0 {
		fmt.Fprintln(squareCli.Out(), t.T("commands.uninstall.nothing"))
		printList(squareCli.Out(), t.T("commands.uninstall.todo.header"), todo)
		return nil
	}

	if !yes {
		items := make([]string, len(steps))
		for i, s := range steps {
			items[i] = s.item
		}
		printList(squareCli.Err(), t.T("commands.uninstall.will_remove"), items)
		printList(squareCli.Err(), t.T("commands.uninstall.todo.header"), todo)
	}
	if err := cmdutil.Confirm(squareCli, t.T("commands.uninstall.confirm"), yes); err != nil {
		return err
	}

	for _, s := range steps {
		switch err := s.run(); {
		case err == nil:
		case s.item == exe && goos != "windows" && errors.Is(err, fs.ErrPermission):
			// A folder of root's: older install scripts used /usr/local/bin.
			return errors.New(t.T("commands.uninstall.sudo", map[string]any{"Path": exe}))
		default:
			return errors.New(t.T("commands.uninstall.failed", map[string]any{"Item": s.item, "Error": err.Error()}))
		}
		fmt.Fprintf(squareCli.Out(), "%s %s\n", ui.CheckMark, t.T("commands.uninstall.removed", map[string]any{"Item": s.item}))
		if s.note != "" {
			fmt.Fprintf(squareCli.Out(), "  %s\n", s.note)
		}
	}
	printList(squareCli.Out(), t.T("commands.uninstall.todo.header"), todo)
	return nil
}

// printList prints header and one line per item; nothing without items.
func printList(w io.Writer, header string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintln(w, header)
	for _, item := range items {
		fmt.Fprintf(w, "  - %s\n", item)
	}
}

// isInstallScriptDir reports whether dir is where install.ps1 installs by
// default. ponytail: only that folder leaves the user PATH; one picked with
// SQUARECLOUD_INSTALL_DIR may hold other programs, so its entry stays.
func isInstallScriptDir(dir string) bool {
	local := os.Getenv("LOCALAPPDATA")
	return local != "" && samePath(dir, filepath.Join(local, "squarecloud", "bin"))
}

// samePath compares Windows paths: case-insensitive, trailing separator
// ignored.
func samePath(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(a, `\/`), strings.TrimRight(b, `\/`))
}

// dropPathEntry returns path without its entries for dir, every other entry
// kept as it was, and whether there was one. ponytail: entries are compared
// as written; install.ps1 writes the full path, never %LOCALAPPDATA%.
func dropPathEntry(path, dir string) (string, bool) {
	var kept []string
	found := false
	for _, entry := range strings.Split(path, ";") {
		if samePath(entry, dir) {
			found = true
			continue
		}
		kept = append(kept, entry)
	}
	return strings.Join(kept, ";"), found
}

// removeBinary deletes exe. Windows can't delete a running program but can
// rename it, as upgrade does: there exe becomes exe+".old", which
// deleteAfterExit removes once this process has ended. If that can't be
// arranged, exe gets its name back, so uninstall can be run again.
func removeBinary(exe, goos string) error {
	if goos != "windows" {
		return os.Remove(exe)
	}
	old := exe + ".old"
	_ = os.Remove(old) // left by upgrade
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := deleteAfterExit(old); err != nil {
		_ = os.Rename(old, exe)
		return err
	}
	return nil
}
