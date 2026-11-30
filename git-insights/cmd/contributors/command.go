// Package contributors defines the git-insights rank-contributors command.
package contributors

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/x/term"
	"github.com/dlnilsson/dotfiles/git-insights/internal/contributors"
	"github.com/spf13/cobra"
)

var (
	emailSuffix = regexp.MustCompile(`\.(\w+)(>|$)`)
	htmlEscape  = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
)

// New creates the contributor ranking command.
func New() *cobra.Command {
	var verbose, obfuscate, html bool
	cmd := &cobra.Command{
		Use:     "rank-contributors",
		Aliases: []string{"contributors"},
		Short:   "Rank contributors by lines added and deleted",
		Long:    "Rank author names and email addresses by lines added plus lines deleted across the repository history reachable from HEAD.",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ranks, err := rank(cmd.Context(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			for _, rank := range ranks {
				line := rank.Author
				if obfuscate {
					line = emailSuffix.ReplaceAllString(strings.ReplaceAll(line, "@", " at the "), " dot ${1}s${2}")
				}
				if html {
					line = htmlEscape.Replace(line)
				}
				if verbose {
					line = fmt.Sprintf("%s: +%d -%d", line, rank.Insertions, rank.Deletions)
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), line); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show inserted (+) and deleted (-) line counts")
	cmd.Flags().BoolVarP(&obfuscate, "obfuscate", "o", false, "obfuscate email addresses")
	cmd.Flags().BoolVarP(&html, "html", "h", false, "escape author identities for HTML")
	cmd.Flags().Bool("help", false, "show help for rank-contributors")
	return cmd
}

func rank(ctx context.Context, stderr io.Writer) ([]contributors.Contribution, error) {
	tty, ok := stderr.(*os.File)
	if !ok || !term.IsTerminal(tty.Fd()) {
		return contributors.Rank(ctx, nil)
	}

	width, _, err := term.GetSize(tty.Fd())
	if err != nil {
		width = 80
	}
	bar := progress.New(progress.WithDefaultGradient())
	defer fmt.Fprint(stderr, "\r\033[K")
	return contributors.Rank(ctx, func(p contributors.Progress) {
		label := p.String()
		bar.Width = min(40, width-len(label)-2)
		fmt.Fprint(stderr, "\r\033[K", label)
		if p.Total > 0 && bar.Width > 5 {
			fmt.Fprint(stderr, " ", bar.ViewAs(p.Fraction()))
		}
	})
}
