package ui

import (
	"os"

	"golang.org/x/sys/windows"
)

// enableEscapeSequences turns on escape sequence processing in stdout's
// console. The console of cmd.exe and Windows PowerShell (outside Windows
// Terminal) leaves it off, and shows colour codes as text. lipgloss v1 turned
// it on at the first render; here every render checks, because bubbletea
// puts the console mode back when a program ends.
func enableEscapeSequences() {
	console := windows.Handle(os.Stdout.Fd())
	var mode uint32
	if windows.GetConsoleMode(console, &mode) == nil && mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING == 0 {
		_ = windows.SetConsoleMode(console, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	}
}
