// Package findmr defines the git-insights find-mr Cobra command.
package findmr

import (
	"fmt"
	"regexp"

	appfindmr "github.com/dlnilsson/dotfiles/git-insights/internal/findmr"
	"github.com/spf13/cobra"
)

var shaPattern = regexp.MustCompile(`^[[:xdigit:]]{7,40}$`)

// New creates the find-mr command.
func New() *cobra.Command {
	return &cobra.Command{
		Use:     "find-mr <commit-sha>",
		Aliases: []string{"find-pr"},
		Short:   "List merge requests that contain a commit",
		Long: `List the merge requests (GitLab) or pull requests (GitHub) that contain
commit-sha, one "ref<TAB>title<TAB>url" line each.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if err := cobra.ExactArgs(1)(cmd, args); err != nil {
				return err
			}
			if !shaPattern.MatchString(args[0]) {
				return fmt.Errorf("invalid commit sha %q: want 7 to 40 hex digits", args[0])
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return appfindmr.Run(cmd.OutOrStdout(), args[0])
		},
	}
}
