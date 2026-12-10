// Package ui holds the CLI's colours. It looks at stdout once: piped
// output, NO_COLOR and TERM=dumb get plain text, and a 16-colour terminal
// gets the nearest colours.
package ui

import (
	"os"
	"sync"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
)

// profile is stdout's colour profile, detected on first use. A variable so
// tests can detect it again.
var profile = sync.OnceValue(detect)

// detect reads NO_COLOR and CLICOLOR as lipgloss v1 did, before colorprofile,
// which only takes a true value ("1", "true") for NO_COLOR and ignores
// CLICOLOR=0: any NO_COLOR that is not empty turns colours off
// (no-color.org), and so does CLICOLOR=0 unless CLICOLOR_FORCE is on.
func detect() colorprofile.Profile {
	force := os.Getenv("CLICOLOR_FORCE")
	if os.Getenv("NO_COLOR") != "" || (os.Getenv("CLICOLOR") == "0" && (force == "" || force == "0")) {
		return colorprofile.ASCII
	}
	return colorprofile.Detect(os.Stdout, os.Environ())
}

// Style is a text colour, bold and underline. Its String renders the text
// SetString gave it, for the marks.
type Style struct {
	Fg        ansi.Color
	Bold      bool
	Underline bool
	text      string
}

// Render returns s in the style, or unchanged when stdout shows no colours.
func (st Style) Render(s string) string {
	p := profile()
	if p <= colorprofile.ASCII {
		return s
	}
	enableEscapeSequences()
	var sgr ansi.Style
	if st.Bold {
		sgr = sgr.Bold()
	}
	if st.Underline {
		sgr = sgr.Underline(true)
	}
	if st.Fg != nil {
		sgr = sgr.ForegroundColor(p.Convert(st.Fg))
	}
	return sgr.Styled(s)
}

func (st Style) SetString(s string) Style {
	st.text = s
	return st
}

func (st Style) String() string { return st.Render(st.text) }

var (
	CheckMark = Style{Fg: ansi.IndexedColor(42)}.SetString("✓")
	XMark     = Style{Fg: ansi.BrightRed}.SetString("X")
	WarnMark  = Style{Fg: ansi.BrightYellow}.SetString("⚠")
	// UnknownMark is for a state that couldn't be checked, which is not a failure.
	UnknownMark = Style{Fg: ansi.White}.SetString("?")

	TextGreen    = Style{Fg: ansi.IndexedColor(42)}
	TextBlue     = Style{Fg: ansi.BrightBlue}
	TextYellow   = Style{Fg: ansi.BrightYellow}
	TextDanger   = Style{Fg: ansi.BrightBlack}
	TextTertiary = Style{Fg: ansi.BrightWhite}
	TextAccent   = Style{Fg: ansi.IndexedColor(69)}
	TextLink     = Style{Fg: ansi.IndexedColor(69), Underline: true}
)
