package auth

import (
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/squarecloudofc/cli/internal/cli"
	"github.com/squarecloudofc/cli/internal/deviceauth"
	"github.com/squarecloudofc/cli/internal/ui"
)

var (
	codeStyle = ui.Style{Fg: ansi.IndexedColor(42), Bold: true}
	// spinnerFrames is bubbles' "Jump" spinner, at 10 frames a second.
	spinnerFrames = []string{"⢄", "⢂", "⢁", "⡁", "⡈", "⡐", "⡠"}
)

type (
	warnMsg string
	doneMsg struct {
		result *deviceauth.Result
		err    error
	}
	tickMsg time.Time
)

// deviceModel shows the user code and a countdown while Wait polls in the
// background; doneMsg ends it, Ctrl+C cancels it.
type deviceModel struct {
	squareCli cli.SquareCLI
	grant     *deviceauth.Grant
	frame     int
	now       time.Time
	warnings  []string

	finished bool
	canceled bool
	result   *deviceauth.Result
	err      error
}

func newDeviceModel(squareCli cli.SquareCLI, grant *deviceauth.Grant) *deviceModel {
	return &deviceModel{squareCli: squareCli, grant: grant, now: time.Now()}
}

// tick turns the spinner and the countdown.
func tick() tea.Cmd {
	return tea.Tick(time.Second/10, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m *deviceModel) Init() tea.Cmd {
	return tick()
}

func (m *deviceModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" || msg.String() == "esc" {
			m.canceled, m.finished = true, true
			return m, tea.Quit
		}
	case tickMsg:
		m.frame = (m.frame + 1) % len(spinnerFrames)
		m.now = time.Time(msg)
		return m, tick()
	case warnMsg:
		m.warnings = append(m.warnings, string(msg))
	case doneMsg:
		m.result, m.err, m.finished = msg.result, msg.err, true
		return m, tea.Quit
	}
	return m, nil
}

func (m *deviceModel) View() tea.View {
	var b strings.Builder
	b.WriteString(box(
		m.squareCli.I18n().T("commands.auth.login.device.instructions"),
		"",
		codeStyle.Render(spacedCode(m.grant.UserCode)),
		"",
		ui.TextLink.Render(m.grant.VerificationURI),
	) + "\n")
	for _, w := range m.warnings {
		b.WriteString(ui.TextYellow.Render("! "+w) + "\n")
	}
	if !m.finished {
		remaining := max(m.grant.ExpiresAt().Sub(m.now), 0).Round(time.Second)
		fmt.Fprintf(&b, "%s %s\n", ui.TextAccent.Render(spinnerFrames[m.frame]), m.squareCli.I18n().T("commands.auth.login.device.waiting", map[string]any{
			"Remaining": fmt.Sprintf("%d:%02d", int(remaining.Minutes()), int(remaining.Seconds())%60),
		}))
	}
	return tea.NewView(b.String())
}

// box centres lines in a rounded border, one row and four columns in from
// it; the extra column of an odd gap goes left.
func box(lines ...string) string {
	width := 0
	for _, l := range lines {
		width = max(width, ansi.StringWidth(l))
	}
	bar := strings.Repeat("─", width+8)
	side := ui.TextAccent.Render("│")

	var b strings.Builder
	b.WriteString(ui.TextAccent.Render("╭"+bar+"╮") + "\n")
	for _, l := range append(append([]string{""}, lines...), "") {
		gap := width - ansi.StringWidth(l)
		fmt.Fprintf(&b, "%s%*s%s%*s%s\n", side, 4+gap-gap/2, "", l, 4+gap/2, "", side)
	}
	b.WriteString(ui.TextAccent.Render("╰" + bar + "╯"))
	return b.String()
}

// spacedCode renders "ABCD2345" as "A B C D - 2 3 4 5" so it reads (and
// types) easily.
func spacedCode(code string) string {
	if len(code) == 8 {
		code = code[:4] + "-" + code[4:]
	}
	return strings.Join(strings.Split(code, ""), " ")
}
