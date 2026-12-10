//go:build !windows

package ui

// enableEscapeSequences is only needed in the Windows console.
func enableEscapeSequences() {}
