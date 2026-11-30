// Package findmr lists the merge requests that contain a commit.
package findmr

import (
	"fmt"
	"io"

	"github.com/dlnilsson/dotfiles/git-insights/internal/forge"
)

// Run prints one "ref<TAB>title<TAB>url" line to out for every merge request
// that contains commit sha.
func Run(out io.Writer, sha string) error {
	f, err := forge.Detect()
	if err != nil {
		return err
	}
	mrs, err := f.CommitMergeRequests(sha)
	if err != nil {
		return err
	}
	for _, mr := range mrs {
		fmt.Fprintf(out, "%s\t%s\t%s\n", mr.Ref, mr.Title, mr.URL)
	}
	return nil
}
