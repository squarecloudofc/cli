package ui

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

// cmd.exe and Windows PowerShell outside Windows Terminal run in a console
// that shows escape sequences as text until a program turns their processing
// on. Render must turn it on, and again after something (bubbletea, when a
// program ends) put the console mode back. The check runs in a console of
// its own, hidden: the test's stdout is a pipe.
func TestRenderEnablesEscapeSequences(t *testing.T) {
	if os.Getenv("UI_TEST_CONSOLE") == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestRenderEnablesEscapeSequences$")
		cmd.Env = append(os.Environ(), "UI_TEST_CONSOLE=1", "NO_COLOR=", "CLICOLOR=", "TERM=")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
		var exit *exec.ExitError
		switch err := cmd.Run(); {
		case errors.As(err, &exit) && exit.ExitCode() == 3:
			t.Skip("no console here")
		case err != nil:
			t.Fatalf("Render left escape sequence processing off in the console (%v): colour codes would show as text", err)
		}
		return
	}

	console, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		os.Exit(3)
	}
	os.Stdout = console
	handle := windows.Handle(console.Fd())
	for range 2 {
		var mode uint32
		if windows.GetConsoleMode(handle, &mode) != nil ||
			windows.SetConsoleMode(handle, mode&^windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) != nil {
			os.Exit(3)
		}
		if CheckMark.String() == "✓" {
			os.Exit(3) // no colours in this console: nothing to turn on
		}
		if windows.GetConsoleMode(handle, &mode) != nil || mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING == 0 {
			os.Exit(1)
		}
	}
	os.Exit(0)
}
