// Package insights is the interactive git history TUI.
package insights

import (
	"context"
	"errors"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/dlnilsson/dotfiles/git-insights/internal/contributors"
)

// Run shows the TUI for the repository in the current directory. Selecting a
// firefighting commit runs git show for that commit, then returns to the TUI.
func Run() error {
	if !isGitRepo() {
		return errors.New("not a git repository")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var program *tea.Program
	m := newModel(ctx, func(p contributors.Progress) { program.Send(p) })
	program = tea.NewProgram(m, tea.WithAltScreen())
	_, err := program.Run()
	return err
}
