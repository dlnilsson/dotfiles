// Package author defines the git-insights author command.
package author

import (
	"os/exec"
	"strconv"
	"strings"

	"github.com/dlnilsson/dotfiles/git-insights/cmd/countarg"
	"github.com/spf13/cobra"
)

const defaultCount = 50

// New creates the author command.
func New() *cobra.Command {
	return &cobra.Command{
		Use:   "author <name> [count]",
		Short: "Show the most recent commits by an author",
		Long: `Show the last count commits (default 50) reachable from HEAD whose author
matches name, as a graph in the git lg format. Name is matched like
git log --author: a regular expression against "Name <email>".`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			count, err := countarg.Parse(args[1:], defaultCount)
			if err != nil {
				return err
			}
			// A pager.log setting (such as delta --tui) expects the default
			// log format, so page with the default pager instead, as git lg does.
			pager, err := exec.CommandContext(cmd.Context(), "git", "var", "GIT_PAGER").Output()
			if err != nil {
				return err
			}
			git := exec.CommandContext(cmd.Context(), "git",
				"-c", "pager.log="+strings.TrimSpace(string(pager)),
				"log", "--graph",
				"--pretty=format:%Cred%h%Creset -%C(yellow)%d%Creset %s %Cgreen(%cr)%Creset %an",
				"--abbrev-commit", "--date=relative",
				"-n", strconv.Itoa(count), "--author="+args[0])
			git.Stdout = cmd.OutOrStdout()
			git.Stderr = cmd.ErrOrStderr()
			return git.Run()
		},
	}
}
