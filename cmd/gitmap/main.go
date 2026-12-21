package main

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/term"

	"github.com/yhkl-dev/gitmap/internal/config"
	gitpkg "github.com/yhkl-dev/gitmap/internal/git"
	githubpkg "github.com/yhkl-dev/gitmap/internal/github"
)

var (
	green  = lipgloss.Color("2")
	yellow = lipgloss.Color("3")
	grey   = lipgloss.Color("8")

	muted            = lipgloss.NewStyle().Foreground(grey)
	cursorStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Bold(true)
	dirtyTag         = lipgloss.NewStyle().Foreground(yellow).Render("[dirty]")
	cleanDot         = lipgloss.NewStyle().Foreground(green).Render("○")
	dirtyDot         = lipgloss.NewStyle().Foreground(yellow).Render("●")
	bold             = lipgloss.NewStyle().Bold(true)
	aheadStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Render
	behindStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("5")).Render
	stashStyle       = lipgloss.NewStyle().Foreground(lipgloss.Color("3")).Render
	untrackStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Render
	reviewBadgeStyle = lipgloss.NewStyle().Foreground(yellow).Render
	ciFailBadgeStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Render
)

const (
	pageList = iota
	pageDetail
	pageHeatmap
	pageMyWork
)

const (
	sortDefault = iota
	sortByName
	sortByDirty
	sortByFolder
)

const sortModeCount = 4

var sortNames = map[int]string{
	sortDefault:  "default",
	sortByName:   "name",
	sortByDirty:  "dirty first",
	sortByFolder: "folder",
}

type model struct {
	page int

	allRepos     []gitpkg.RepoStatus
	cursor       int
	scrollOffset int
	filter       string
	filtering    bool
	sortMode     int

	collapsedFolders map[string]bool
	folderAliases    map[string]string
	folderOrder      []string

	detailRepo        *gitpkg.RepoStatus
	detailDiff        string
	detailLog         string
	detailBranches    string
	detailStashes     string
	detailScroll      int
	detailStashResult string
	prsOutput         string
	prsLoading        bool
	showDiff          bool

	branchSelect bool
	branchFilter string

	loading       bool
	fetching      bool
	fetchProgress string
	pulling       bool
	pullProgress  string
	scanPaths     []string
	excludeRepos  []string
	authors       []string
	autoFetch     bool
	initDone      bool
	errorCount    int // -1 = scan failed, >=0 = per-repo errors

	prefixCount int
	lastKey     string

	visualMode  bool
	visualStart int

	heatmapCommits    map[string]int
	heatmapLines      map[string]int
	heatmapLoading    bool
	heatmapTotal      int
	heatmapLinesTotal int
	heatmapRepos      int
	heatmapLoadedAt   time.Time

	heatmapIdleTimeout time.Duration
	lastActivity       time.Time

	workSnapshot *githubpkg.Snapshot
	workLoading  bool
	workErr      string
	workCursor   int
	workFilter   int
	workSeq      int

	githubBadges map[string]githubpkg.RepoBadge

	width    int
	height   int
	quitting bool

	printPath string // set by 'o': printed to stdout after the TUI exits (shell integration)
}

// ── message types ────────────────────────────────────────────────

type prsLoadedMsg string

type reposLoadedMsg struct {
	repos  []gitpkg.RepoStatus
	errors int // -1 = scan failed, >=0 = per-repo error count
}

type fetchDoneMsg struct{ single bool }
type pullDoneMsg struct{ single bool }
type idleTickMsg struct{}

type workLoadedMsg struct {
	seq  int
	snap *githubpkg.Snapshot
	err  error
}

func idleTickCmd() tea.Cmd {
	return tea.Tick(1*time.Second, func(t time.Time) tea.Msg {
		return idleTickMsg{}
	})
}

// ── bubble tea ──────────────────────────────────────────────────

func (m model) Init() tea.Cmd {
	return tea.Batch(loadReposCmd(m.scanPaths, m.excludeRepos), loadMyWorkCmd(m.workSeq), idleTickCmd())
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case reposLoadedMsg:
		m.allRepos = msg.repos
		m.errorCount = msg.errors
		m.loading = false
		m.cursor = clamp(m.cursor, 0, max(0, len(m.listRows())-1))
		if m.autoFetch && !m.initDone {
			m.initDone = true
			m.fetching = true
			m.fetchProgress = "auto-fetching..."
			return m, batchFetchCmd(m.allRepos)
		}

	case prsLoadedMsg:
		m.prsLoading = false
		m.prsOutput = string(msg)

	case workLoadedMsg:
		if msg.seq != m.workSeq {
			return m, nil
		}
		m.workLoading = false
		if msg.err != nil {
			// Keep the last known snapshot and badges on failure; the My
			// Work view shows the error and its "updated HH:MM" timestamp
			// discloses staleness. Stale data beats a blank screen.
			m.workErr = msg.err.Error()
		} else {
			m.workErr = ""
			m.workSnapshot = msg.snap
			m.githubBadges = githubpkg.Badges(msg.snap)
			// A refresh can shrink the list; pull the cursor back in range.
			m.workCursor = clamp(m.workCursor, 0, max(0, len(m.workItems())-1))
		}

	case fetchDoneMsg:
		m.fetching = false
		if msg.single {
			m.fetchProgress = "fetched"
		} else {
			m.fetchProgress = "fetched all"
		}
		m.loading = true
		m.workLoading = true
		m.workSeq++
		return m, tea.Batch(loadReposCmd(m.scanPaths, m.excludeRepos), loadMyWorkCmd(m.workSeq))

	case pullDoneMsg:
		m.pulling = false
		if msg.single {
			m.pullProgress = "pulled"
		} else {
			m.pullProgress = "pulled all"
		}
		m.loading = true
		m.workLoading = true
		m.workSeq++
		return m, tea.Batch(loadReposCmd(m.scanPaths, m.excludeRepos), loadMyWorkCmd(m.workSeq))

	case heatmapLoadedMsg:
		m.heatmapCommits = msg.commits
		m.heatmapLines = msg.lines
		m.heatmapTotal = msg.total
		m.heatmapLinesTotal = msg.linesTotal
		m.heatmapRepos = msg.repos
		m.heatmapLoading = false
		m.heatmapLoadedAt = time.Now()

	case idleTickMsg:
		if m.heatmapIdleTimeout > 0 && m.page == pageList && time.Since(m.lastActivity) > m.heatmapIdleTimeout {
			m.page = pageHeatmap
			if !m.heatmapFresh() {
				m.heatmapLoading = true
				m.heatmapCommits = nil
				m.heatmapLines = nil
				return m, tea.Batch(loadHeatmapCmd(m.allRepos, m.authors), idleTickCmd())
			}
		}
		return m, idleTickCmd()

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.lastActivity = time.Now()

	if msg.String() == "ctrl+c" {
		m.quitting = true
		return m, tea.Quit
	}

	if m.page == pageDetail {
		return m.handleDetailKey(msg)
	}
	if m.page == pageHeatmap {
		return m.handleHeatmapKey(msg)
	}
	if m.page == pageMyWork {
		return m.handleMyWorkKey(msg)
	}
	return m.handleListKey(msg)
}

func (m model) View() string {
	if m.quitting {
		return ""
	}
	if m.page == pageDetail {
		return m.detailView()
	}
	if m.page == pageHeatmap {
		return m.heatmapView()
	}
	if m.page == pageMyWork {
		return m.myWorkView()
	}
	return m.listView()
}

// ── helpers ─────────────────────────────────────────────────────

func clamp(v, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (m model) visualRange() (int, int) {
	if m.cursor <= m.visualStart {
		return m.cursor, m.visualStart
	}
	return m.visualStart, m.cursor
}

func loadConfig() *config.Config {
	cfg := config.Default()
	cfgPath := os.ExpandEnv("$HOME/.config/gitmap/config.yaml")
	if _, err := os.Stat(cfgPath); err == nil {
		if c, err := config.Load(cfgPath); err == nil {
			return c
		}
	}
	return cfg
}

func openInTerm(path, cmd string) error {
	escaped := strings.ReplaceAll(path, "'", "'\\''")
	script := fmt.Sprintf(
		`tell application "iTerm2"
			activate
			try
				tell current window
					create tab with default profile
				end tell
			on error
				create window with default profile
			end try
			tell current session of current tab of current window
				write text "cd '%s' && %s"
			end tell
		end tell`, escaped, cmd)
	return exec.Command("osascript", "-e", script).Run()
}

func openInITerm(path string) {
	if err := openInTerm(path, "clear"); err != nil {
		fmt.Fprintf(os.Stderr, "gitmap: failed to open iTerm: %v\n", err)
	}
}

func openClaude(path string) {
	if err := openInTerm(path, "claude --dangerously-skip-permissions"); err != nil {
		fmt.Fprintf(os.Stderr, "gitmap: failed to open Claude: %v\n", err)
	}
}

func openURL(url string) {
	openers := []string{"xdg-open", "open"}
	if runtime.GOOS == "darwin" {
		openers = []string{"open", "xdg-open"}
	}
	for _, opener := range openers {
		path, err := exec.LookPath(opener)
		if err != nil {
			continue
		}
		cmd := exec.Command(path, url)
		if err := cmd.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "gitmap: failed to open URL: %v\n", err)
			continue
		}
		go func() { _ = cmd.Wait() }()
		return
	}
	fmt.Fprintln(os.Stderr, "gitmap: no browser opener found (tried xdg-open, open)")
}

// tuiOutput returns the writer Bubble Tea should render to. When stdout is
// redirected (for example `target=$(gitmap)` in the gmap shell function), the
// TUI goes to the controlling terminal so stdout carries only the selected path.
func tuiOutput() (*os.File, func()) {
	if term.IsTerminal(os.Stdout.Fd()) {
		return os.Stdout, func() {}
	}
	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {
		return os.Stdout, func() {}
	}
	return tty, func() { _ = tty.Close() }
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func heatmapIdleDuration(seconds *int) time.Duration {
	if seconds == nil {
		return 60 * time.Second
	}
	return time.Duration(*seconds) * time.Second
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--shell-init" {
		printShellInit()
		return
	}

	cfg := loadConfig()

	out, closeOut := tuiOutput()
	defer closeOut()
	p := tea.NewProgram(
		model{loading: true, workLoading: true, scanPaths: cfg.ScanPaths, excludeRepos: cfg.ExcludeRepos, authors: cfg.Author, autoFetch: cfg.AutoFetch, heatmapIdleTimeout: heatmapIdleDuration(cfg.HeatmapIdleSeconds), lastActivity: time.Now(), folderAliases: cfg.FolderAliases, folderOrder: cfg.FolderOrder},
		tea.WithAltScreen(),
		tea.WithOutput(out),
	)
	if final, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	} else if fm, ok := final.(model); ok && fm.printPath != "" {
		// 'o' pressed: emit the path after bubbletea has left the alternate screen
		fmt.Println(fm.printPath)
	}
}

func printShellInit() {
	fmt.Print(`# gitmap shell integration
gmap() {
    local target
    target=$(gitmap 2>/dev/null)
    if [ -n "$target" ] && [ -d "$target" ]; then
        cd "$target" || return
        echo "→ $target"
    fi
}
`)
}
