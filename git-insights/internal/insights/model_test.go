package insights

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestEnterOnFirefightingDoesNotQuit(t *testing.T) {
	m := model{activeTab: int(analysisFirefighting)}
	m.results[analysisFirefighting] = &resultMsg{
		id:           analysisFirefighting,
		firefighting: []FirefightEntry{{Hash: "abc1234", Subject: "hotfix: thing"}},
	}

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected a command to show the commit")
	}
	if _, ok := cmd().(tea.QuitMsg); ok {
		t.Fatal("enter must not quit the TUI")
	}
}

func TestFrequencyEnterAndBackspaceTraverseDirectories(t *testing.T) {
	m := model{activeTab: int(analysisFrequency)}
	m.results[analysisFrequency] = &resultMsg{
		id:        analysisFrequency,
		frequency: parseFrequencyOutput("a src\nb src\nc src/pkg\nd src/pkg/x.go\ne README.md\n"),
	}

	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.freqDir != "src" {
		t.Fatalf("expected freqDir src, got %q", m.freqDir)
	}

	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.freqDir != "src/pkg" {
		t.Fatalf("expected freqDir src/pkg, got %q", m.freqDir)
	}

	// x.go is a file: enter does nothing.
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if m.freqDir != "src/pkg" {
		t.Fatalf("enter on file changed dir to %q", m.freqDir)
	}

	for _, want := range []string{"src", "", ""} {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyBackspace})
		m = next.(model)
		if m.freqDir != want {
			t.Fatalf("expected freqDir %q after backspace, got %q", want, m.freqDir)
		}
	}
}
