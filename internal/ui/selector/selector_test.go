package selector

import (
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// TestMain sets NO_COLOR: the views are compared as plain text, and the
// tests may run in a terminal.
func TestMain(m *testing.M) {
	os.Setenv("NO_COLOR", "1")
	os.Exit(m.Run())
}

var (
	up    = tea.KeyPressMsg{Code: tea.KeyUp}
	down  = tea.KeyPressMsg{Code: tea.KeyDown}
	j     = tea.KeyPressMsg{Code: 'j', Text: "j"}
	k     = tea.KeyPressMsg{Code: 'k', Text: "k"}
	enter = tea.KeyPressMsg{Code: tea.KeyEnter}
	esc   = tea.KeyPressMsg{Code: tea.KeyEscape}
	ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
)

func newModel(n int) *model {
	m := &model{title: "Select an application"}
	for i := range n {
		m.items = append(m.items, Item{ID: fmt.Sprint("id", i), Label: fmt.Sprint("app", i), Desc: fmt.Sprintf("(id%d - example-cluster)", i)})
	}
	return m
}

func send(m *model, msgs ...tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	for _, msg := range msgs {
		_, cmd = m.Update(msg)
	}
	return cmd
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestNavigateAndSelect(t *testing.T) {
	m := newModel(3)
	for _, step := range []struct {
		key  tea.KeyPressMsg
		want int
	}{{up, 0}, {down, 1}, {down, 2}, {down, 2}, {k, 1}, {j, 2}} {
		if send(m, step.key); m.cursor != step.want {
			t.Fatalf("%s: cursor = %d, want %d", step.key, m.cursor, step.want)
		}
	}
	if v := m.View().Content; !strings.Contains(v, "⏵  app2 (id2 - example-cluster)") || !strings.Contains(v, "     app0 (id0") || !strings.HasPrefix(v, "\n Select an application\n") {
		t.Fatalf("view = %q", v)
	}

	if cmd := send(m, enter); !quits(cmd) {
		t.Fatal("enter did not quit")
	}
	if m.selected == nil || m.selected.ID != "id2" {
		t.Fatalf("selected = %+v, want id2", m.selected)
	}
	if v := m.View().Content; v != "" {
		t.Fatalf("view after selecting = %q, want it cleared", v)
	}
}

func TestCancel(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{esc, ctrlC} {
		m := newModel(2)
		if cmd := send(m, down, key); !quits(cmd) || m.selected != nil {
			t.Fatalf("%s: quit = %v, selected = %+v; want a quit with nothing selected", key, quits(cmd), m.selected)
		}
	}
}

// A list taller than the terminal shows the rows that fit and scrolls with
// the cursor.
func TestScroll(t *testing.T) {
	m := newModel(10)
	send(m, tea.WindowSizeMsg{Width: 80, Height: 6}) // title + 3 rows
	visible := func() (rows []string) {
		for _, line := range strings.Split(m.View().Content, "\n")[2:] {
			if line != "" {
				rows = append(rows, strings.Fields(strings.TrimPrefix(line, "  ⏵"))[0])
			}
		}
		return rows
	}

	if got := strings.Join(visible(), " "); got != "app0 app1 app2" {
		t.Fatalf("rows = %s", got)
	}
	send(m, down, down, down, down) // cursor on app4
	if got := strings.Join(visible(), " "); got != "app2 app3 app4" {
		t.Fatalf("rows after moving down = %s", got)
	}
	send(m, up, up, up) // cursor on app1
	if got := strings.Join(visible(), " "); got != "app1 app2 app3" {
		t.Fatalf("rows after moving up = %s", got)
	}
	send(m, down, down, down, down, down, down, down, down) // cursor on app9
	send(m, tea.WindowSizeMsg{Width: 80, Height: 8})        // 5 rows: the last five
	if got := strings.Join(visible(), " "); got != "app5 app6 app7 app8 app9" {
		t.Fatalf("rows after the terminal grew = %s", got)
	}
}

// The keys come through a real program: escape sequences parsed from the
// input stream reach the model as key presses.
func TestProgramReadsKeys(t *testing.T) {
	m := newModel(3)
	in, keys := io.Pipe()
	defer keys.Close()
	go keys.Write([]byte("\x1b[Bj\r")) //nolint:errcheck // down arrow, j, enter

	if _, err := tea.NewProgram(m, tea.WithInput(in), tea.WithOutput(io.Discard)).Run(); err != nil {
		t.Fatal(err)
	}
	if m.selected == nil || m.selected.ID != "id2" {
		t.Fatalf("selected = %+v, want id2", m.selected)
	}
}
