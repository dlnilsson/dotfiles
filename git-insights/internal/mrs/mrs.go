// Package mrs lists open merge requests, optionally filtered to one team, in
// fzf, a noctalia dmenu, or as TSV.
package mrs

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/dlnilsson/dotfiles/git-insights/internal/forge"
	"github.com/dlnilsson/dotfiles/git-insights/internal/report"
	"github.com/dlnilsson/dotfiles/git-insights/internal/teams"
)

// Options configures Run.
type Options struct {
	Team  string // empty: all authors, or pick one in fzf/dmenu
	Dmenu bool   // use a noctalia dmenu picker
}

// Run lists open merge requests. With Dmenu it uses a noctalia picker, on a
// terminal with fzf an fzf picker, else it prints TSV rows to out.
func Run(out io.Writer, opts Options) error {
	team := opts.Team
	useFzf := false
	if opts.Dmenu {
		if _, err := exec.LookPath("noctalia"); err != nil {
			return errors.New("missing required command: noctalia")
		}
	} else if report.IsTerminal(os.Stdin) && report.IsTerminal(out) {
		_, err := exec.LookPath("fzf")
		useFzf = err == nil
	}

	path, err := teams.File()
	if err != nil {
		return err
	}
	all, err := teams.Load(path)
	if err != nil {
		return err
	}

	if team == "" && (useFzf || opts.Dmenu) {
		names := all.Names()
		if len(names) == 0 {
			return fmt.Errorf("no teams configured in: %s", path)
		}
		if opts.Dmenu {
			team, err = pick("noctalia", []string{"dmenu", "-p", "Team"}, names)
		} else {
			team, err = pick("fzf", []string{
				"--header=TEAM (Enter: select, Esc: cancel)",
				"--prompt=team> ",
			}, names)
		}
		if err != nil || team == "" {
			return err
		}
	}

	if _, ok := all[team]; team != "" && !ok {
		return fmt.Errorf("unknown team: %s\navailable teams: %s", team, strings.Join(all.Names(), ", "))
	}

	rows, err := rowsFor(all, team)
	if err != nil {
		return err
	}

	if (useFzf || opts.Dmenu) && len(rows) == 0 {
		fmt.Fprintln(out, "No open merge requests found for team: "+team)
		return nil
	}

	switch {
	case opts.Dmenu:
		return dmenu(team, rows)
	case useFzf:
		return fzf(team, rows)
	default:
		fmt.Fprintln(out, "AUTHOR\tREVIEWER\tMR TITLE\tURL")
		printRows(out, rows)
		return nil
	}
}

// ListRows prints padded TSV rows for team (all when empty), without a
// header, for fzf to reload.
func ListRows(out io.Writer, team string) error {
	path, err := teams.File()
	if err != nil {
		return err
	}
	all, err := teams.Load(path)
	if err != nil {
		return err
	}
	rows, err := rowsFor(all, team)
	if err != nil {
		return err
	}
	printRows(out, padRows(rows))
	return nil
}

// Describe prints the description of the merge request at url.
func Describe(out io.Writer, url string) error {
	f, err := forge.Detect()
	if err != nil {
		return err
	}
	desc, err := f.Description(url)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, desc)
	return nil
}

// Markers in row titles and reviewers that fzf filters match on.
const (
	approvedMark = "✅"
	draftMark    = "📝"
	noReviewer   = "∅"
)

// filterTerms maps a filter name to the fzf query term that hides its rows.
var filterTerms = map[string]string{
	"approved":   "!" + approvedMark,
	"draft":      "!" + draftMark,
	"unassigned": "!" + noReviewer,
}

// ToggleFilter prints query with the term for filter added, or removed when
// already present, for fzf transform-query.
func ToggleFilter(out io.Writer, query, filter string) error {
	q, err := toggleFilter(query, filter)
	if err != nil {
		return err
	}
	fmt.Fprintln(out, q)
	return nil
}

func toggleFilter(query, filter string) (string, error) {
	term, ok := filterTerms[filter]
	if !ok {
		return "", fmt.Errorf("unknown filter: %s", filter)
	}
	terms := strings.Fields(query)
	if slices.Contains(terms, term) {
		terms = slices.DeleteFunc(terms, func(t string) bool { return t == term })
	} else {
		terms = slices.Insert(terms, 0, term)
	}
	if len(terms) == 0 {
		return "", nil
	}
	// Trailing space so typing starts a new term.
	return strings.Join(terms, " ") + " ", nil
}

// row is one line in the merge request list.
type row struct {
	Author   string
	Reviewer string // comma-separated, noReviewer when none
	Title    string // with draft/approved markers
	URL      string
}

func (r row) tsv() string {
	return r.Author + "\t" + r.Reviewer + "\t" + r.Title + "\t" + r.URL
}

// padRows pads the author and reviewer columns to their widest value, so
// fzf shows aligned columns.
func padRows(rows []row) []row {
	var authorW, reviewerW int
	for _, r := range rows {
		authorW = max(authorW, ansi.StringWidth(r.Author))
		reviewerW = max(reviewerW, ansi.StringWidth(r.Reviewer))
	}
	padded := make([]row, len(rows))
	for i, r := range rows {
		r.Author += strings.Repeat(" ", authorW-ansi.StringWidth(r.Author))
		r.Reviewer += strings.Repeat(" ", reviewerW-ansi.StringWidth(r.Reviewer))
		padded[i] = r
	}
	return padded
}

func printRows(out io.Writer, rows []row) {
	for _, r := range rows {
		fmt.Fprintln(out, r.tsv())
	}
}

func rowsFor(all teams.Teams, team string) ([]row, error) {
	f, err := forge.Detect()
	if err != nil {
		return nil, err
	}
	mrs, err := f.OpenMergeRequests()
	if err != nil {
		return nil, err
	}
	return buildRows(mrs, all, team), nil
}

// buildRows keeps merge requests authored by team members (all when team is
// empty) and sorts them by author, then title.
func buildRows(mrs []forge.MergeRequest, all teams.Teams, team string) []row {
	members := all[team]
	kept := make([]forge.MergeRequest, 0, len(mrs))
	for _, mr := range mrs {
		if team == "" || slices.ContainsFunc(members, func(m teams.Member) bool { return m.Matches(mr.Author) }) {
			kept = append(kept, mr)
		}
	}

	sortName := func(p forge.Person) string {
		if p.Name != "" {
			return strings.ToLower(p.Name)
		}
		return strings.ToLower(p.Username)
	}
	slices.SortStableFunc(kept, func(a, b forge.MergeRequest) int {
		if c := strings.Compare(sortName(a.Author), sortName(b.Author)); c != 0 {
			return c
		}
		return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
	})

	rows := make([]row, 0, len(kept))
	for _, mr := range kept {
		author := cmp.Or(mr.Author.Name, mr.Author.Username, "Unknown")
		reviewers := make([]string, 0, len(mr.Reviewers))
		for _, a := range mr.Reviewers {
			reviewers = append(reviewers, cmp.Or(a.Name, a.Username))
		}
		reviewer := cmp.Or(strings.Join(reviewers, ", "), noReviewer)
		title := mr.Title
		if mr.Approved {
			title = approvedMark + " " + title
		}
		if mr.Draft {
			title = draftMark + " " + title
		}
		rows = append(rows, row{Author: author, Reviewer: reviewer, Title: title, URL: mr.URL})
	}
	return rows
}

func dmenu(team string, rows []row) error {
	labels := make([]string, len(rows))
	for i, r := range rows {
		labels[i] = fmt.Sprintf("%d. %s  %s  %s", i+1, r.Author, r.Reviewer, r.Title)
	}
	selected, err := pick("noctalia", []string{"dmenu", "-p", team + ": Open MR"}, labels)
	if err != nil || selected == "" {
		return err
	}
	i := slices.Index(labels, selected)
	if i < 0 {
		return fmt.Errorf("unknown merge request selection: %s", selected)
	}
	return OpenURL(rows[i].URL)
}

func fzf(team string, rows []row) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	lines := make([]string, len(rows))
	for i, r := range padRows(rows) {
		lines[i] = r.tsv()
	}
	_, err = pick("fzf", []string{
		"--delimiter=\t",
		"--with-nth=1,2,3",
		"--track",
		"--id-nth=4",
		"--header=AUTHOR  REVIEWER  MR TITLE (Enter: open, Alt-A/D/U: hide approved/draft/unassigned, Ctrl-C: exit)",
		`--preview="$GIT_INSIGHTS_BIN" mrs describe {4} | glow -s dark -w "$FZF_PREVIEW_COLUMNS" -`,
		"--preview-window=right,50%,wrap",
		`--bind=enter:execute-silent("$GIT_INSIGHTS_BIN" mrs open-url {4}),esc:ignore,ctrl-g:ignore,ctrl-c:abort`,
		`--bind=alt-a:transform-query("$GIT_INSIGHTS_BIN" mrs toggle-filter approved {q})`,
		`--bind=alt-d:transform-query("$GIT_INSIGHTS_BIN" mrs toggle-filter draft {q})`,
		`--bind=alt-u:transform-query("$GIT_INSIGHTS_BIN" mrs toggle-filter unassigned {q})`,
		`--bind=every(60):reload-sync("$GIT_INSIGHTS_BIN" mrs list-rows "$GIT_INSIGHTS_TEAM")`,
		"--prompt=" + team + "> ",
	}, lines, "GIT_INSIGHTS_BIN="+self, "GIT_INSIGHTS_TEAM="+team)
	return err
}

// pick runs a picker with lines on stdin and returns the selected line.
// Returns "" without error when the user cancels (exit code 1 or 130).
func pick(name string, args []string, lines []string, env ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Stdin = strings.NewReader(strings.Join(lines, "\n") + "\n")
	cmd.Stderr = os.Stderr
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.Output()
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		if code := exitErr.ExitCode(); code == 1 || code == 130 {
			return "", nil
		}
	}
	if err != nil {
		return "", fmt.Errorf("%s failed: %w", name, err)
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// OpenURL opens url in the default browser.
func OpenURL(url string) error {
	var openers []string
	switch runtime.GOOS {
	case "darwin":
		openers = []string{"open"}
	case "linux":
		openers = []string{"xdg-open", "gio"}
	}
	for _, opener := range openers {
		if _, err := exec.LookPath(opener); err != nil {
			continue
		}
		args := []string{url}
		if opener == "gio" {
			args = []string{"open", url}
		}
		return exec.Command(opener, args...).Run()
	}
	return fmt.Errorf("could not find a URL opener for this platform\n%s", url)
}
