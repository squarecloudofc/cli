package auth

import (
	"bufio"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/squarecloudofc/cli/internal/config"
	"github.com/squarecloudofc/cli/internal/deviceauth"
)

func newTestDeviceModel(t *testing.T) *deviceModel {
	t.Helper()
	f := &fakeCLI{cfg: config.New(filepath.Join(t.TempDir(), config.ConfigFileName))}
	return newDeviceModel(f, &deviceauth.Grant{UserCode: "ABCD2345", VerificationURI: "https://squarecloud.app/device"})
}

func TestDeviceView(t *testing.T) {
	m := newTestDeviceModel(t)
	waiting := "Waiting for approval · expires in 0:00 · Ctrl+C to cancel"

	m.Update(warnMsg("slow down"))
	view := m.View().Content
	for _, want := range []string{
		// As lipgloss drew it: the code centred under the instructions, the
		// odd column of the gap on the left.
		"╭──────────────────────────────────────────────────────────╮\n",
		"│    Open this page in your browser and enter the code:    │\n",
		"│                     A B C D - 2 3 4 5                    │\n",
		"│              https://squarecloud.app/device              │\n",
		"╰──────────────────────────────────────────────────────────╯\n! slow down\n⢄ " + waiting + "\n",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("view lacks %q:\n%s", want, view)
		}
	}

	m.Update(tickMsg(time.Now()))
	if !strings.Contains(m.View().Content, "⢂ "+waiting) {
		t.Fatalf("the spinner did not turn:\n%s", m.View().Content)
	}

	if _, cmd := m.Update(doneMsg{result: &deviceauth.Result{}}); !quits(cmd) || !m.finished || m.result == nil {
		t.Fatalf("done: quit = %v, finished = %v, result = %v", quits(cmd), m.finished, m.result)
	}
	if view := m.View().Content; strings.Contains(view, "Waiting") || !strings.Contains(view, "A B C D - 2 3 4 5") {
		t.Fatalf("final view should keep the code and drop the countdown:\n%s", view)
	}
}

func TestDeviceCancel(t *testing.T) {
	for _, key := range []tea.KeyPressMsg{{Code: 'c', Mod: tea.ModCtrl}, {Code: tea.KeyEscape}} {
		m := newTestDeviceModel(t)
		if _, cmd := m.Update(key); !quits(cmd) || !m.canceled {
			t.Fatalf("%s: quit = %v, canceled = %v", key, quits(cmd), m.canceled)
		}
	}
}

// The account-switch question comes right after the device screen and reads
// the same stdin: the screen must stop reading when it quits, or a reader
// left behind swallows the answer.
func TestDeviceScreenReleasesStdin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("on Windows only console input can be canceled, not a pipe")
	}
	in, typed, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer typed.Close()

	program := tea.NewProgram(newTestDeviceModel(t), tea.WithInput(in), tea.WithOutput(&strings.Builder{}))
	go program.Send(doneMsg{result: &deviceauth.Result{}})
	if _, err := program.Run(); err != nil {
		t.Fatal(err)
	}

	if _, err := typed.WriteString("y\n"); err != nil {
		t.Fatal(err)
	}
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(in).ReadString('\n')
		answer <- line
	}()
	select {
	case line := <-answer:
		if line != "y\n" {
			t.Fatalf("read %q, want the answer y", line)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the answer never arrived: the device screen's reader took it")
	}
}

func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}
