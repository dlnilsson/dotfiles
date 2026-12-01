package insights

import (
	"context"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dlnilsson/dotfiles/git-insights/internal/contributors"
)

// analysisID identifies which analysis completed.
type analysisID int

const (
	analysisBugClusters analysisID = iota
	analysisActivity
	analysisFirefighting
	analysisAuthors
	analysisChurn
	analysisFrequency
	analysisAuthorLines
	numAnalyses
)

// The Authors tab can display either of two analyses.
const numTabs = analysisFrequency + 1

// resultMsg carries the result of a completed git analysis.
type resultMsg struct {
	id  analysisID
	err error

	bugClusters  []BugCluster
	activity     []ActivityMonth
	firefighting []FirefightEntry
	authors      []Author
	authorDiffs  []contributors.Contribution
	churn        []ChurnFile
	frequency    []FrequencyFile
}

type model struct {
	ctx        context.Context
	onProgress func(contributors.Progress)
	scan       contributors.Progress
	bar        progress.Model

	activeTab   int
	authorLines bool
	tabNames    [numTabs]string
	scope       string // subdirectory scope (empty = repo root)
	spinner     spinner.Model

	results [numAnalyses]*resultMsg
	loading [numAnalyses]bool

	scrollOffset int
	visibleRows  int

	width  int
	height int

	searching bool
	filter    string

	cursor  int
	freqDir string // directory shown in the Frequency tab (empty = repo root)
}

func newModel(ctx context.Context, onProgress func(contributors.Progress)) model {
	s := spinner.New()
	s.Spinner = spinner.Dot
	s.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("62"))
	return model{
		ctx:        ctx,
		onProgress: onProgress,
		bar:        progress.New(progress.WithDefaultGradient()),
		tabNames: [numTabs]string{
			"Bugs",
			"Activity",
			"Firefighting",
			"Authors",
			"Churn",
			"Frequency",
		},
		loading: [numAnalyses]bool{true, true, true, true, true, true},
		scope:   repoScope(),
		spinner: s,
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		fetchBugClusters,
		fetchActivity,
		fetchFirefighting,
		fetchAuthors,
		fetchChurn,
		fetchFrequency,
	)
}

func fetchBugClusters() tea.Msg {
	clusters, err := parseBugClusters()
	return resultMsg{id: analysisBugClusters, err: err, bugClusters: clusters}
}

func fetchActivity() tea.Msg {
	months, err := parseActivity()
	return resultMsg{id: analysisActivity, err: err, activity: months}
}

func fetchFirefighting() tea.Msg {
	entries, err := parseFirefighting()
	return resultMsg{id: analysisFirefighting, err: err, firefighting: entries}
}

func fetchAuthors() tea.Msg {
	authors, err := parseAuthors()
	return resultMsg{id: analysisAuthors, err: err, authors: authors}
}

func (m model) fetchAuthorLines() tea.Msg {
	var paths []string
	if m.scope != "" {
		paths = []string{"."}
	}
	ranks, err := contributors.Rank(m.ctx, m.onProgress, paths...)
	return resultMsg{id: analysisAuthorLines, authorDiffs: ranks, err: err}
}

func (m model) activeAnalysis() analysisID {
	if m.activeTab == int(analysisAuthors) && m.authorLines {
		return analysisAuthorLines
	}
	return analysisID(m.activeTab)
}

func fetchChurn() tea.Msg {
	files, err := parseChurn()
	return resultMsg{id: analysisChurn, err: err, churn: files}
}

func fetchFrequency() tea.Msg {
	files, err := parseFrequency()
	return resultMsg{id: analysisFrequency, err: err, frequency: files}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.bar.Width = max(1, min(80, msg.Width-4))
		m.width = msg.Width
		m.height = msg.Height
		// Reserve space for header, tab bar, blank line, and footer
		m.visibleRows = max(1, msg.Height-5)
		return m, nil

	case tea.KeyMsg:
		if m.searching {
			switch msg.String() {
			case "esc":
				m.searching = false
				m.filter = ""
				m.scrollOffset = 0
			case "enter":
				m.searching = false
			case "backspace":
				if len(m.filter) > 0 {
					m.filter = m.filter[:len(m.filter)-1]
					m.scrollOffset = 0
				}
			case "ctrl+c":
				return m, tea.Quit
			default:
				if len(msg.Runes) > 0 {
					m.filter += string(msg.Runes)
					m.scrollOffset = 0
				}
			}
			return m, nil
		}

		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "enter":
			if m.activeTab == int(analysisFirefighting) {
				if sha := m.selectedFirefightSHA(); sha != "" {
					return m, tea.ExecProcess(exec.Command("git", "show", "-p", sha), nil)
				}
			}
			if m.activeTab == int(analysisFrequency) {
				files := m.filteredFrequency()
				if m.cursor < len(files) && files[m.cursor].Dir {
					m.freqDir = path.Join(m.freqDir, files[m.cursor].File)
					m.filter, m.scrollOffset, m.cursor = "", 0, 0
				}
			}
		case "backspace":
			if m.activeTab == int(analysisFrequency) && m.freqDir != "" {
				m.freqDir = path.Dir(m.freqDir)
				if m.freqDir == "." {
					m.freqDir = ""
				}
				m.filter, m.scrollOffset, m.cursor = "", 0, 0
			}
		case "s":
			if m.activeTab == int(analysisAuthors) {
				m.authorLines = !m.authorLines
				m.scrollOffset = 0
				if m.authorLines && m.results[analysisAuthorLines] == nil && !m.loading[analysisAuthorLines] {
					spinning := slices.Contains(m.loading[:], true)
					m.loading[analysisAuthorLines] = true
					if spinning {
						return m, m.fetchAuthorLines
					}
					return m, tea.Batch(m.spinner.Tick, m.fetchAuthorLines)
				}
			}
		case "/":
			m.searching = true
			m.filter = ""
			m.scrollOffset = 0
		case "left", "h":
			if m.activeTab > 0 {
				m.activeTab--
				m.scrollOffset = 0
				m.cursor = 0
			}
		case "right", "l":
			if m.activeTab < int(numTabs)-1 {
				m.activeTab++
				m.scrollOffset = 0
				m.cursor = 0
			}
		case "tab":
			m.activeTab = (m.activeTab + 1) % int(numTabs)
			m.scrollOffset = 0
			m.cursor = 0
		case "shift+tab":
			m.activeTab = (m.activeTab - 1 + int(numTabs)) % int(numTabs)
			m.scrollOffset = 0
			m.cursor = 0
		case "1", "2", "3", "4", "5", "6":
			m.activeTab = int(msg.Runes[0]-'0') - 1
			m.scrollOffset = 0
			m.cursor = 0
		case "j", "down":
			if m.hasCursor() {
				m.cursor = min(m.cursor+1, m.cursorCount()-1)
				// Auto-scroll to keep cursor visible
				if m.cursor >= m.scrollOffset+m.visibleRows {
					m.scrollOffset = m.cursor - m.visibleRows + 1
				}
			} else if ms := m.maxScroll(); m.scrollOffset < ms {
				m.scrollOffset++
			}
		case "k", "up":
			if m.hasCursor() {
				m.cursor = max(0, m.cursor-1)
				if m.cursor < m.scrollOffset {
					m.scrollOffset = m.cursor
				}
			} else if m.scrollOffset > 0 {
				m.scrollOffset--
			}
		case "g", "home":
			m.scrollOffset = 0
			m.cursor = 0
		case "G", "end":
			m.scrollOffset = m.maxScroll()
			if m.hasCursor() {
				m.cursor = m.cursorCount() - 1
			}
		}
		return m, nil

	case contributors.Progress:
		m.scan = msg
		cmd := m.bar.SetPercent(msg.Fraction())
		return m, cmd

	case progress.FrameMsg:
		if !m.loading[analysisAuthorLines] {
			return m, nil
		}
		bar, cmd := m.bar.Update(msg)
		m.bar = bar.(progress.Model)
		return m, cmd

	case resultMsg:
		m.results[msg.id] = &msg
		m.loading[msg.id] = false
		return m, nil

	case spinner.TickMsg:
		// Only keep spinning if something is still loading
		anyLoading := false
		for _, l := range m.loading {
			if l {
				anyLoading = true
				break
			}
		}
		if anyLoading {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
		return m, nil
	}

	return m, nil
}

func (m model) View() string {
	var out strings.Builder

	// Header
	out.WriteString(renderHeader(m.scope))
	out.WriteByte('\n')

	// Tab bar
	out.WriteString(renderTabBar(m.tabNames[:], m.activeTab, m.width))
	out.WriteByte('\n')

	if m.activeTab == int(analysisAuthors) {
		metric := "Commits"
		if m.authorLines {
			metric = "Lines (+insertions, -deletions)"
		}
		out.WriteString("  " + metric + helpStyle.Render("  (s to switch)") + "\n")
	} else if m.activeTab == int(analysisFrequency) && m.freqDir != "" {
		out.WriteString("  " + m.freqDir + "/" + helpStyle.Render("  (backspace to go up)") + "\n")
	} else {
		out.WriteByte('\n')
	}

	// Content area
	if m.activeAnalysis() == analysisAuthorLines && m.loading[analysisAuthorLines] {
		out.WriteString("  " + m.spinner.View() + " " + m.scan.String())
		if m.scan.Total > 0 {
			out.WriteString("\n  " + m.bar.View())
		}
	} else if m.loading[m.activeAnalysis()] {
		out.WriteString("  " + m.spinner.View() + " Loading...")
	} else if r := m.results[m.activeAnalysis()]; r != nil {
		if r.err != nil {
			out.WriteString(renderError(r.err))
		} else {
			content := m.renderAnalysis(r)
			out.WriteString(m.applyScroll(content))
		}
	}

	// Search bar or footer
	out.WriteByte('\n')
	if m.searching {
		out.WriteString(searchStyle.Render("  /"+m.filter) + searchCursorStyle.Render("_"))
	} else if m.filter != "" {
		out.WriteString(searchStyle.Render("  filter: "+m.filter) + helpStyle.Render("  (/ to edit, esc to clear)"))
	} else {
		out.WriteString(renderFooter(m.activeTab))
	}

	return out.String()
}

// renderAnalysis dispatches to the correct renderer based on analysis ID,
// applying the current filter if set.
func (m model) renderAnalysis(r *resultMsg) string {
	switch r.id {
	case analysisBugClusters:
		return renderBugClusters(filterBy(r.bugClusters, m.filter, func(e BugCluster) string { return e.File }), m.width)
	case analysisActivity:
		return renderActivity(filterBy(r.activity, m.filter, func(e ActivityMonth) string { return e.Month }), m.width)
	case analysisFirefighting:
		return renderFirefighting(filterBy(r.firefighting, m.filter, func(e FirefightEntry) string { return e.Hash + " " + e.Subject }), m.cursor, m.width)
	case analysisAuthorLines:
		return renderAuthorDiffs(filterBy(r.authorDiffs, m.filter, func(c contributors.Contribution) string { return c.Author }), m.width)
	case analysisAuthors:
		return renderAuthors(filterBy(r.authors, m.filter, func(e Author) string { return e.Name }), m.width)
	case analysisChurn:
		return renderChurn(filterBy(r.churn, m.filter, func(e ChurnFile) string { return e.File }), m.width)
	case analysisFrequency:
		return renderFrequency(m.filteredFrequency(), m.cursor, m.width)
	default:
		return ""
	}
}

// filterBy returns items whose label matches the query regex (case-insensitive).
// Falls back to substring match if the regex is invalid.
// Returns the original slice when query is empty.
func filterBy[T any](items []T, query string, label func(T) string) []T {
	if query == "" {
		return items
	}
	re, err := regexp.Compile("(?i)" + query)
	result := make([]T, 0, len(items))
	for _, item := range items {
		text := label(item)
		if err != nil {
			// Invalid regex, fall back to substring
			if strings.Contains(strings.ToLower(text), query) {
				result = append(result, item)
			}
		} else if re.MatchString(text) {
			result = append(result, item)
		}
	}
	return result
}

// applyScroll returns the visible window of content lines.
func (m model) applyScroll(content string) string {
	lines := strings.Split(content, "\n")
	if len(lines) <= m.visibleRows {
		return content
	}

	var (
		start = min(m.scrollOffset, max(0, len(lines)-m.visibleRows))
		end   = min(start+m.visibleRows, len(lines))
	)
	return strings.Join(lines[start:end], "\n")
}

// maxScroll returns the maximum scroll offset for the active tab's content.
func (m model) maxScroll() int {
	r := m.results[m.activeAnalysis()]
	if r == nil || r.err != nil {
		return 0
	}

	content := m.renderAnalysis(r)
	lines := strings.Split(content, "\n")
	return max(0, len(lines)-m.visibleRows)
}

// filteredFirefighting returns the current filtered firefighting entries.
func (m model) filteredFirefighting() []FirefightEntry {
	r := m.results[analysisFirefighting]
	if r == nil || r.err != nil {
		return nil
	}
	return filterBy(r.firefighting, m.filter, func(e FirefightEntry) string { return e.Hash + " " + e.Subject })
}

// filteredFrequency returns the filtered frequency entries for the current directory.
func (m model) filteredFrequency() []FrequencyFile {
	r := m.results[analysisFrequency]
	if r == nil || r.err != nil {
		return nil
	}
	return filterBy(frequencyIn(r.frequency, m.freqDir), m.filter, func(e FrequencyFile) string { return e.File })
}

// hasCursor reports whether the active tab has a selectable cursor.
func (m model) hasCursor() bool {
	return m.activeTab == int(analysisFirefighting) || m.activeTab == int(analysisFrequency)
}

// cursorCount returns the number of selectable entries in the active tab.
func (m model) cursorCount() int {
	if m.activeTab == int(analysisFrequency) {
		return max(1, len(m.filteredFrequency()))
	}
	return max(1, len(m.filteredFirefighting()))
}

// selectedFirefightSHA returns the SHA of the currently highlighted entry.
func (m model) selectedFirefightSHA() string {
	entries := m.filteredFirefighting()
	if m.cursor >= 0 && m.cursor < len(entries) {
		return entries[m.cursor].Hash
	}
	return ""
}
