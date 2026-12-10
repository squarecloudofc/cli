// Package selector provides a minimal interactive arrow-key picker used to
// choose an application or database when no ID argument is given.
package selector

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/squarecloudofc/cli/internal/ui"
)

// ErrCanceled is returned when the user aborts the selection (esc/ctrl+c).
var ErrCanceled = errors.New("selection canceled")

var (
	titleStyle    = ui.Style{Bold: true}
	selectedStyle = ui.Style{Fg: ansi.IndexedColor(33)}
)

type Item struct {
	ID    string
	Label string
	// Desc is rendered dimmed next to the label, e.g. "(id - cluster)".
	Desc string
}

type model struct {
	title string
	items []Item

	cursor int
	offset int // first item on screen, when they don't all fit
	height int // terminal rows, 0 until known

	selected *Item
	done     bool
}

// Run renders the picker and blocks until the user selects an item or
// cancels.
func Run(title string, items []Item) (Item, error) {
	m := &model{title: title, items: items}

	if _, err := tea.NewProgram(m).Run(); err != nil {
		return Item{}, err
	}

	if m.selected == nil {
		return Item{}, ErrCanceled
	}

	return *m.selected, nil
}

func (m *model) Init() tea.Cmd {
	return nil
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.height = msg.Height
	case tea.KeyPressMsg:
		switch msg.String() {
		case "up", "k":
			m.cursor = max(m.cursor-1, 0)
		case "down", "j":
			m.cursor = min(m.cursor+1, len(m.items)-1)
		case "enter":
			m.selected = &m.items[m.cursor]
			m.done = true
			return m, tea.Quit
		case "ctrl+c", "esc":
			m.done = true
			return m, tea.Quit
		}
	}

	// Scroll just enough to keep the cursor on screen, and no further than
	// the last screenful (the terminal may have grown).
	rows := m.rows()
	m.offset = min(m.offset, m.cursor, max(len(m.items)-rows, 0))
	m.offset = max(m.offset, m.cursor-rows+1)
	return m, nil
}

// rows is how many items fit under the title: the screen minus the blank
// line and the title above the list and the empty line below it.
func (m *model) rows() int {
	if m.height == 0 {
		return len(m.items)
	}
	return max(m.height-3, 1)
}

func (m *model) View() tea.View {
	if m.done {
		return tea.NewView("")
	}

	var b strings.Builder
	fmt.Fprintf(&b, "\n %s\n", titleStyle.Render(m.title))

	for i := m.offset; i < min(m.offset+m.rows(), len(m.items)); i++ {
		item := m.items[i]
		label := "   " + item.Label
		if i == m.cursor {
			label = selectedStyle.Render("⏵  " + item.Label)
		}
		fmt.Fprintf(&b, "  %s %s\n", label, ui.TextTertiary.Render(item.Desc))
	}

	return tea.NewView(b.String())
}
