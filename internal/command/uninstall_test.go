package command

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/squarecloudofc/cli/internal/build"
	"github.com/squarecloudofc/cli/internal/config"
	"github.com/squarecloudofc/cli/internal/integration"
	"github.com/squarecloudofc/cli/internal/keyring"
)

// TestMain swaps the OS keychain for an in-memory fake: no test
// may read or write the real one.
func TestMain(m *testing.M) {
	keyring.MockInit()
	os.Exit(m.Run())
}

// fakePath stands in for the user PATH in the registry.
type fakePath struct{ value string }

func (f *fakePath) Get() (string, error) { return f.value, nil }
func (f *fakePath) Set(p string) error   { f.value = p; return nil }

// fakeInstall swaps every system the uninstall touches for fakes: config
// folder and LOCALAPPDATA in a temp dir, the keychain, the registry, the
// user PATH and the deletion after exit (scheduled gets its path).
func fakeInstall(t *testing.T, reg integration.Registry, path pathStore, scheduled *string) (home string) {
	t.Helper()
	home = t.TempDir()
	// The config folder apart from LOCALAPPDATA: on Linux and macOS it is
	// <XDG_CONFIG_HOME>/squarecloud, the same name as the install folder.
	t.Setenv("APPDATA", filepath.Join(home, "config"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("LOCALAPPDATA", home)
	keyring.MockInit()

	oldSystem, oldPath, oldDelete, oldVersion := integration.System, userPath, deleteAfterExit, build.Version
	integration.System, userPath, build.Version = reg, path, "v3.2.0"
	deleteAfterExit = func(p string) error { *scheduled = p; return nil }
	t.Cleanup(func() {
		integration.System, userPath, deleteAfterExit, build.Version = oldSystem, oldPath, oldDelete, oldVersion
	})
	return home
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// TestUninstallScriptInstall: an install.ps1 install, logged in on two
// profiles with the Explorer menu added. Run as on Windows on every system,
// fakes standing in for the registry.
func TestUninstallScriptInstall(t *testing.T) {
	reg, scheduled := fakeRegistry{}, ""
	path := &fakePath{}
	home := fakeInstall(t, reg, path, &scheduled)

	bin := filepath.Join(home, "squarecloud", "bin")
	exe := filepath.Join(bin, "squarecloud.exe")
	writeFiles(t, bin, map[string]string{"squarecloud.exe": "binary"})
	path.value = `C:\Windows;` + bin + `\;D:\tools`
	if err := integration.Install(reg, integration.Values(exe, "Send to Square Cloud")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"default", "work"} {
		c, _ := config.Load(p)
		c.SetKey("key-"+p, "u1", nil, nil)
		if err := c.Save(); err != nil {
			t.Fatal(err)
		}
	}
	configDir := config.ConfigDir()

	// No terminal and no --yes: everything is listed, nothing changes.
	f := &fakeCLI{}
	err := uninstall(f, exe, "windows", false, false)
	if want := f.I18n().T("errors.confirm.no_tty"); err == nil || err.Error() != want {
		t.Fatalf("uninstall without a terminal = %v, want %q", err, want)
	}
	for _, want := range []string{exe, bin + " from your user PATH", "Send to Square Cloud", "profiles: default, work", configDir, "Open a new terminal"} {
		if !strings.Contains(f.err.String(), want) {
			t.Errorf("the list misses %q:\n%s", want, f.err.String())
		}
	}
	if !exists(exe) || !exists(configDir) || !integration.Installed(reg) || !strings.Contains(path.value, bin) || len(config.KeychainProfiles()) != 2 {
		t.Fatal("something was removed without confirmation")
	}

	f = &fakeCLI{}
	if err := uninstall(f, exe, "windows", true, false); err != nil {
		t.Fatalf("uninstall --yes = %v\n%s", err, f.out.String())
	}
	if exists(exe) || scheduled != exe+".old" || !exists(exe+".old") {
		t.Errorf("binary: exists %v, deletion scheduled for %q", exists(exe), scheduled)
	}
	if path.value != `C:\Windows;D:\tools` {
		t.Errorf("user PATH = %q", path.value)
	}
	if integration.Installed(reg) {
		t.Errorf("Explorer menu left: %v", reg)
	}
	if exists(configDir) || len(config.KeychainProfiles()) != 0 {
		t.Errorf("config folder exists %v, keys left %v", exists(configDir), config.KeychainProfiles())
	}
	if !exists(home) {
		t.Error("the folder around the config folder went too")
	}
	if out := f.out.String(); !strings.Contains(out, "Removed: "+exe) || !strings.Contains(out, "Open a new terminal") {
		t.Errorf("output:\n%s", out)
	}
}

// TestUninstallLeavesOwnedBinaries: npm, a package manager or go run own the
// binary; with --keep-config there is then nothing to remove, only a
// command to give.
func TestUninstallLeavesOwnedBinaries(t *testing.T) {
	scheduled := ""
	home := fakeInstall(t, nil, nil, &scheduled)
	c, _ := config.Load("")
	c.SetKey("key", "u1", nil, nil)
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}

	exe := filepath.Join(home, "node_modules", "@squarecloud", "cli", "bin", "squarecloud")
	f := &fakeCLI{}
	if err := uninstall(f, exe, "linux", false, true); err != nil {
		t.Fatalf("uninstall --keep-config of an npm install = %v", err)
	}
	if out := f.out.String(); !strings.Contains(out, "Nothing to remove") || !strings.Contains(out, "npm uninstall -g @squarecloud/cli") {
		t.Errorf("output:\n%s", out)
	}
	if !exists(config.ConfigDir()) || len(config.KeychainProfiles()) != 1 {
		t.Error("--keep-config removed the config")
	}

	build.Version = "development"
	f = &fakeCLI{}
	if err := uninstall(f, filepath.Join(home, "squarecloud"), "linux", true, true); err != nil || !strings.Contains(f.out.String(), "development build") {
		t.Errorf("uninstall of a development build = %v, %q", err, f.out.String())
	}
}

// TestUninstallRootFolder: a binary in a folder the user can't write to
// (older install scripts used /usr/local/bin) gets the sudo command.
func TestUninstallRootFolder(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a folder this user can't write to")
	}
	scheduled := ""
	home := fakeInstall(t, nil, nil, &scheduled)
	bin := filepath.Join(home, "bin")
	writeFiles(t, bin, map[string]string{"squarecloud": "binary"})
	if err := os.Chmod(bin, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(bin, 0755) })

	exe := filepath.Join(bin, "squarecloud")
	f := &fakeCLI{}
	err := uninstall(f, exe, runtime.GOOS, true, true)
	if want := f.I18n().T("commands.uninstall.sudo", map[string]any{"Path": exe}); err == nil || err.Error() != want {
		t.Fatalf("uninstall = %v, want %q", err, want)
	}
}

func TestRemoveBinary(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "squarecloud")
	writeFiles(t, dir, map[string]string{"squarecloud": "binary"})
	if err := removeBinary(exe, "linux"); err != nil || exists(exe) {
		t.Fatalf("removeBinary on Linux = %v, file still there: %v", err, exists(exe))
	}

	// On Windows, when the deletion can't be scheduled, the binary keeps
	// its name: uninstall can run again.
	writeFiles(t, dir, map[string]string{"squarecloud": "binary"})
	old := deleteAfterExit
	deleteAfterExit = func(string) error { return errors.New("no powershell") }
	t.Cleanup(func() { deleteAfterExit = old })
	if err := removeBinary(exe, "windows"); err == nil || !exists(exe) || exists(exe+".old") {
		t.Fatalf("removeBinary with a failed schedule = %v, exe there %v", err, exists(exe))
	}
}

func TestDropPathEntry(t *testing.T) {
	dir := `C:\Users\me\AppData\Local\squarecloud\bin`
	for _, c := range []struct {
		path, want string
		found      bool
	}{
		{`C:\Windows;` + dir, `C:\Windows`, true},
		{dir, ``, true},
		{`C:\A;C:\USERS\ME\APPDATA\LOCAL\SQUARECLOUD\BIN\;;C:\B`, `C:\A;;C:\B`, true}, // case, trailing \; the empty entry stays
		{`C:\A;` + dir + `2`, `C:\A;` + dir + `2`, false},
		{`%LOCALAPPDATA%\squarecloud\bin`, `%LOCALAPPDATA%\squarecloud\bin`, false},
		{``, ``, false},
	} {
		got, found := dropPathEntry(c.path, dir)
		if got != c.want || found != c.found {
			t.Errorf("dropPathEntry(%q) = %q, %v; want %q, %v", c.path, got, found, c.want, c.found)
		}
	}
}
