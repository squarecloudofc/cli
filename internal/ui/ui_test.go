package ui

import (
	"os"
	"testing"
)

// The colours lipgloss v1 drew, in a terminal; nothing when stdout is piped
// or NO_COLOR is set. TTY_FORCE stands in for a terminal.
func TestColours(t *testing.T) {
	// Run from a terminal, go test can hand it to the test as stdout: the
	// "piped" case would then see a terminal.
	stdout := os.Stdout
	t.Cleanup(func() { os.Stdout = stdout })
	var err error
	if os.Stdout, err = os.Open(os.DevNull); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"piped", map[string]string{"TTY_FORCE": "", "CLICOLOR_FORCE": "", "NO_COLOR": ""}, "✓ X link"},
		{"NO_COLOR", map[string]string{"TTY_FORCE": "1", "NO_COLOR": "1", "TERM": "xterm-256color", "COLORTERM": "truecolor"}, "✓ X link"},
		// no-color.org: any value that is not empty, not only a true one.
		{"NO_COLOR=yes", map[string]string{"TTY_FORCE": "1", "NO_COLOR": "yes", "TERM": "xterm-256color", "COLORTERM": "truecolor"}, "✓ X link"},
		{"CLICOLOR=0", map[string]string{"TTY_FORCE": "1", "NO_COLOR": "", "CLICOLOR": "0", "CLICOLOR_FORCE": "", "TERM": "xterm-256color", "COLORTERM": "truecolor"}, "✓ X link"},
		{"true colour", map[string]string{"TTY_FORCE": "1", "NO_COLOR": "", "CLICOLOR": "", "TERM": "xterm-256color", "COLORTERM": "truecolor"},
			"\x1b[38;5;42m✓\x1b[m \x1b[91mX\x1b[m \x1b[4;38;5;69mlink\x1b[m"},
		{"16 colours", map[string]string{"TTY_FORCE": "1", "NO_COLOR": "", "CLICOLOR": "", "COLORTERM": "", "WT_SESSION": "", "TMUX": "", "TERM": "xterm"},
			"\x1b[92m✓\x1b[m \x1b[91mX\x1b[m \x1b[4;94mlink\x1b[m"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			profile = detect
			t.Cleanup(func() { profile = detect })

			if got := CheckMark.String() + " " + XMark.String() + " " + TextLink.Render("link"); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}
