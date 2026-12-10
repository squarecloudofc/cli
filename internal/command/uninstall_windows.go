//go:build windows

package command

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"

	"github.com/squarecloudofc/cli/internal/integration"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func init() {
	userPath = registryPath{}
	deleteAfterExit = deleteWhenGone
}

// registryPath is HKEY_CURRENT_USER\Environment\Path, where install.ps1
// adds its folder.
type registryPath struct{}

func (registryPath) Get() (string, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	path, _, err := k.GetStringValue("Path") // raw: %VARIABLES% stay as written
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	return path, err
}

// Set keeps the value's type (REG_EXPAND_SZ from install.ps1) and deletes
// it when nothing is left.
func (registryPath) Set(path string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	_, typ, err := k.GetStringValue("Path")
	switch {
	case err != nil:
	case path == "":
		err = k.DeleteValue("Path")
	case typ == registry.SZ:
		err = k.SetStringValue("Path", path)
	default:
		err = k.SetExpandStringValue("Path", path)
	}
	if err != nil {
		return err
	}

	// Tell Explorer the environment changed, so terminals opened from now on
	// get the new PATH; install.ps1 does the same through .NET.
	const hwndBroadcast, wmSettingChange, smtoAbortIfHung = 0xffff, 0x001A, 0x0002
	env, _ := windows.UTF16PtrFromString("Environment")
	_, _, _ = sendMessageTimeout.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 5000, 0)
	return nil
}

var sendMessageTimeout = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")

// deleteScript waits for the CLI ($env:SQ_PID) to exit, then deletes
// $env:SQ_FILE, retrying for a while if something (an antivirus scan) still
// holds it. Both come in through the environment, never as script text.
const deleteScript = `Wait-Process -Id $env:SQ_PID -ErrorAction SilentlyContinue
for ($i = 0; $i -lt 20 -and (Test-Path -LiteralPath $env:SQ_FILE); $i++) {
    Remove-Item -LiteralPath $env:SQ_FILE -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 500
}`

// deleteWhenGone starts a hidden PowerShell, in its own console and process
// group so closing the terminal or Ctrl+C doesn't stop it, that deletes path
// once this process has ended.
func deleteWhenGone(path string) error {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-EncodedCommand", integration.EncodeCommand(deleteScript))
	cmd.Env = append(os.Environ(), "SQ_PID="+strconv.Itoa(os.Getpid()), "SQ_FILE="+path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
