package main

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	gitpkg "github.com/yhkl-dev/gitmap/internal/git"
	githubpkg "github.com/yhkl-dev/gitmap/internal/github"
)

func fuzzyMatch(query, target string) bool {
	if query == "" {
		return true
	}
	qr := []rune(strings.ToLower(query))
	tr := []rune(strings.ToLower(target))
	j := 0
	for _, r := range tr {
		if j < len(qr) && r == qr[j] {
			j++
		}
	}
	return j == len(qr)
}

func (m model) handleListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	ks := msg.String()

	// ── filter (search) mode ───────────────────────────────────
	if m.filtering {
		switch ks {
		case "esc":
			m.filter = ""
			m.filtering = false
			m.cursor = 0
			m.scrollOffset = 0
			m.prefixCount = 0
			m.lastKey = ""

		case "enter":
			m.filtering = false
			m.prefixCount = 0
			m.lastKey = ""

		case "backspace":
			if len(m.filter) > 0 {
				m.filter = m.filter[:len(m.filter)-1]
			} else {
				m.filtering = false
			}
			m.cursor = 0
			m.scrollOffset = 0

		default:
			if len(msg.Runes) == 1 {
				m.filter += string(msg.Runes[0])
				m.cursor = 0
				m.scrollOffset = 0
			}
		}
		return m, nil
	}

	// ── normal mode ────────────────────────────────────────────

	// number prefix accumulation (0–9)
	if len(msg.Runes) == 1 && msg.Runes[0] >= '0' && msg.Runes[0] <= '9' {
		m.prefixCount = m.prefixCount*10 + int(msg.Runes[0]-'0')
		m.lastKey = ""
		return m, nil
	}

	// gg — double-tap g to go to top
	if ks == "g" {
		if m.lastKey == "g" {
			rows := m.listRows()
			target := m.prefixCount
			m.prefixCount = 0
			m.lastKey = ""
			if target > 0 && target <= len(rows) {
				m.cursor = target - 1
			} else {
				m.cursor = 0
			}
			m.scrollOffset = 0
		} else {
			m.lastKey = "g"
		}
		return m, nil
	}

	rows := m.listRows()
	m.cursor = clamp(m.cursor, 0, len(rows)-1)
	prefix := m.prefixCount
	m.prefixCount = 0
	m.lastKey = ""

	switch ks {

	// ── movement ──────────────────────────────────────────────

	case "j", "down":
		n := prefix
		if n == 0 {
			n = 1
		}
		m.cursor = clamp(m.cursor+n, 0, len(rows)-1)

	case "k", "up":
		n := prefix
		if n == 0 {
			n = 1
		}
		m.cursor = clamp(m.cursor-n, 0, len(rows)-1)

	case "ctrl+u":
		half := m.visibleRows() / 2
		if half < 1 {
			half = 1
		}
		m.cursor = clamp(m.cursor-half, 0, len(rows)-1)

	case "ctrl+d":
		half := m.visibleRows() / 2
		if half < 1 {
			half = 1
		}
		m.cursor = clamp(m.cursor+half, 0, len(rows)-1)

	case "ctrl+b":
		page := m.visibleRows()
		m.cursor = clamp(m.cursor-page, 0, len(rows)-1)

	case "ctrl+f":
		page := m.visibleRows()
		m.cursor = clamp(m.cursor+page, 0, len(rows)-1)

	case "G":
		if prefix > 0 && prefix <= len(rows) {
			m.cursor = prefix - 1
		} else {
			m.cursor = clamp(len(rows)-1, 0, len(rows)-1)
		}

	case "n":
		if m.filter == "" {
			break // no-op without active search
		}
		n := prefix
		if n == 0 {
			n = 1
		}
		m.cursor = clamp(m.cursor+n, 0, len(rows)-1)

	case "N":
		if m.filter == "" {
			break // no-op without active search
		}
		n := prefix
		if n == 0 {
			n = 1
		}
		m.cursor = clamp(m.cursor-n, 0, len(rows)-1)

	// ── actions ───────────────────────────────────────────────

	case "v":
		if m.visualMode {
			m.visualMode = false
		} else {
			m.visualMode = true
			m.visualStart = m.cursor
		}

	case "esc":
		if m.visualMode {
			m.visualMode = false
		}

	case "q":
		m.visualMode = false
		m.quitting = true
		return m, tea.Quit

	case "s":
		m.visualMode = false
		m.sortMode = (m.sortMode + 1) % sortModeCount
		m.cursor = 0
		m.scrollOffset = 0

	case " ":
		if m.sortMode == sortByFolder {
			if row, ok := rowAt(rows, m.cursor); ok && row.folder != "" {
				m = m.toggleFolder(row)
			}
		}

	case "enter":
		m.visualMode = false
		if row, ok := rowAt(rows, m.cursor); ok {
			if row.header {
				return m.toggleFolder(row), nil
			}
			r := row.repo
			m.page = pageDetail
			m.detailRepo = &r
			m.detailScroll = 0
			m.detailDiff = gitpkg.Diff(r.Path)
			m.detailLog = gitpkg.RecentCommits(r.Path, 10)
			m.detailBranches = gitpkg.BranchList(r.Path)
			m.detailStashes = gitpkg.StashList(r.Path)
			m.prsOutput = ""
			m.prsLoading = true
			m.showDiff = true
			return m, loadPRsCmd(r.Path)
		}

	case "o", "O":
		m.visualMode = false
		if r, ok := repoAtRow(rows, m.cursor); ok {
			m.printPath = r.Path
			openInITerm(r.Path)
		}

	case "c":
		m.visualMode = false
		if r, ok := repoAtRow(rows, m.cursor); ok {
			openClaude(r.Path)
		}

	case "f":
		if m.visualMode {
			start, end := m.visualRange()
			selected := reposInRowRange(rows, start, end)
			if !m.fetching && len(selected) > 0 {
				m.visualMode = false
				m.fetching = true
				m.fetchProgress = fmt.Sprintf("fetching %d repos...", len(selected))
				return m, batchFetchCmd(selected)
			}
		} else if r, ok := repoAtRow(rows, m.cursor); ok && !m.fetching {
			m.fetching = true
			m.fetchProgress = "fetching..."
			return m, singleFetchCmd(r.Path)
		}

	case "F":
		if !m.fetching {
			m.fetching = true
			m.fetchProgress = "fetching all..."
			return m, batchFetchCmd(m.allRepos)
		}

	case "p":
		if m.visualMode {
			start, end := m.visualRange()
			selected := reposInRowRange(rows, start, end)
			if !m.pulling && len(selected) > 0 {
				m.visualMode = false
				m.pulling = true
				m.pullProgress = fmt.Sprintf("pulling %d repos...", len(selected))
				return m, batchPullCmd(selected)
			}
		} else if r, ok := repoAtRow(rows, m.cursor); ok && !m.pulling {
			m.pulling = true
			m.pullProgress = "pulling..."
			return m, singlePullCmd(r.Path)
		}

	case "P":
		if !m.pulling {
			m.pulling = true
			m.pullProgress = "pulling all..."
			return m, batchPullCmd(m.allRepos)
		}

	case "d":
		m.visualMode = false
		m.showDiff = !m.showDiff
		if r, ok := repoAtRow(rows, m.cursor); ok && m.showDiff {
			m.detailDiff = gitpkg.Diff(r.Path)
		} else {
			m.detailDiff = ""
		}

	case "r":
		m.visualMode = false
		if !m.loading {
			m.loading = true
			m.workLoading = true
			m.cursor = 0
			m.scrollOffset = 0
			m.detailDiff = ""
			gitpkg.InvalidateAll() // manual refresh must not be served from cache
			m.workSeq++
			return m, tea.Batch(loadReposCmd(m.scanPaths, m.excludeRepos), loadMyWorkCmd(m.workSeq))
		}

	case "h":
		m.visualMode = false
		m.page = pageHeatmap
		if !m.heatmapFresh() {
			m.heatmapLoading = true
			m.heatmapCommits = nil
			m.heatmapLines = nil
			return m, loadHeatmapCmd(m.allRepos, m.authors)
		}
		return m, nil

	case "/":
		m.visualMode = false
		m.filtering = true
		m.filter = ""
		m.cursor = 0
		m.scrollOffset = 0

	case "w":
		m.visualMode = false
		m.page = pageMyWork
		if m.workSnapshot == nil && !m.workLoading {
			m.workLoading = true
			m.workErr = ""
			m.workSeq++
			return m, loadMyWorkCmd(m.workSeq)
		}
	}
	return m, nil
}

func (m model) filteredRepos() []gitpkg.RepoStatus {
	var repos []gitpkg.RepoStatus
	if m.filter == "" {
		repos = make([]gitpkg.RepoStatus, len(m.allRepos))
		copy(repos, m.allRepos)
	} else {
		for _, r := range m.allRepos {
			if fuzzyMatch(m.filter, r.Name) || fuzzyMatch(m.filter, r.Branch) ||
				fuzzyMatch(m.filter, folderLabel(filepath.Dir(r.Path), m.folderAliases)) {
				repos = append(repos, r)
			}
		}
	}

	switch m.sortMode {
	case sortByName:
		sort.Slice(repos, func(i, j int) bool {
			return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
		})
	case sortByDirty:
		sort.Slice(repos, func(i, j int) bool {
			if repos[i].Dirty != repos[j].Dirty {
				return repos[i].Dirty
			}
			return strings.ToLower(repos[i].Name) < strings.ToLower(repos[j].Name)
		})
	case sortByFolder:
		sort.SliceStable(repos, func(i, j int) bool {
			di, dj := filepath.Dir(repos[i].Path), filepath.Dir(repos[j].Path)
			ri, rj := m.folderOrderRank(di), m.folderOrderRank(dj)
			if ri != rj {
				return ri < rj
			}
			ldi, ldj := strings.ToLower(di), strings.ToLower(dj)
			if ldi != ldj {
				return ldi < ldj
			}
			if di != dj {
				return di < dj
			}
			ni, nj := strings.ToLower(repos[i].Name), strings.ToLower(repos[j].Name)
			if ni != nj {
				return ni < nj
			}
			return repos[i].Path < repos[j].Path
		})
	}
	return repos
}

func (m model) visibleRows() int {
	overhead := 5 // header + slogan + sep + blank before list + blank before footer
	if m.filtering {
		overhead++ // search prompt footer
	} else {
		overhead += 2 // footer + actionBar
	}
	if m.showDiff && m.detailDiff != "" {
		// diffBlock = "\n" + sep + "\n" + "── diff ──" + "\n" + detailDiff + "\n"
		overhead += strings.Count(m.detailDiff, "\n") + 4
	}
	v := m.height - overhead
	if v < 1 {
		v = 1
	}
	return v
}

func (m model) listView() string {
	if m.loading {
		header := bold.Render("gitmap") + muted.Render("  loading...")
		return header + "\n\n" + muted.Render(`"UN JOUR JE SERAI DE RETOUR PRÈS DE TOI"`) + "\n\n" +
			muted.Render("scanning repositories in parallel...") + "\n"
	}

	repos := m.filteredRepos()
	rows := m.listRows()

	// clamp cursor for view — mutations are discarded (value receiver)
	m.cursor = clamp(m.cursor, 0, len(rows)-1)

	dirtyCount := 0
	stashTotal := 0
	untrackedTotal := 0
	for _, r := range repos {
		if r.Dirty {
			dirtyCount++
		}
		stashTotal += r.StashCount
		untrackedTotal += r.Untracked
	}
	header := bold.Render("gitmap") +
		muted.Render(fmt.Sprintf("  %d repos", len(repos)))
	if dirtyCount > 0 {
		header += muted.Render(fmt.Sprintf("  %d dirty", dirtyCount))
	}
	if stashTotal > 0 {
		header += muted.Render(fmt.Sprintf("  %d stashes", stashTotal))
	}
	if untrackedTotal > 0 {
		header += untrackStyle(fmt.Sprintf("  %d untracked", untrackedTotal))
	}
	if m.errorCount < 0 {
		header += untrackStyle("  scan failed")
	} else if m.errorCount > 0 {
		header += untrackStyle(fmt.Sprintf("  %d errors", m.errorCount))
	}
	header += muted.Render(fmt.Sprintf("  sort: %s", sortNames[m.sortMode]))
	if m.fetching {
		header += muted.Render("  " + m.fetchProgress)
	} else if m.fetchProgress != "" {
		header += muted.Render("  " + m.fetchProgress)
	}
	if m.pulling {
		header += muted.Render("  " + m.pullProgress)
	} else if m.pullProgress != "" {
		header += muted.Render("  " + m.pullProgress)
	}

	slogan := muted.Render(`"UN JOUR JE SERAI DE RETOUR PRÈS DE TOI"`)
	sep := muted.Render(strings.Repeat("─", max(40, m.width-2)))

	var diffBlock string
	if m.showDiff && m.detailDiff != "" {
		diffBlock = "\n" + sep + "\n" + muted.Render("── diff ──") + "\n" + m.detailDiff + "\n"
	}

	footerSep := ""
	footerText := "j/k ↓↑  ctrl+d/u ½pg  ctrl+f/b pg  gg/G ↥↧  n/N next  5j prefix  h heatmap"
	if m.sortMode == sortByFolder {
		footerText += "  space fold"
	}
	footer := muted.Render(footerText)
	actionBar := muted.Render("/ search  ⏎ detail  s sort  w my-work  h heatmap  o iterm  c claude  f fetch  p pull  d diff  r refresh  v select  q quit")

	if m.filtering {
		searchPrompt := lipgloss.NewStyle().Foreground(yellow).Render("/" + m.filter + "_")
		footer = searchPrompt + muted.Render("  (esc cancel  enter confirm)")
		actionBar = ""
	} else if m.filter != "" {
		footerSep = muted.Render("  filter: " + m.filter)
	}

	visible := m.visibleRows()

	m.scrollOffset = clamp(m.scrollOffset, 0, max(0, len(rows)-visible))
	if m.cursor < m.scrollOffset {
		m.scrollOffset = m.cursor
	}
	if m.cursor >= m.scrollOffset+visible {
		m.scrollOffset = m.cursor - visible + 1
	}

	// Calculate scrollbar thumb position
	sbTrackH := 0
	sbThumbPos := 0
	if len(rows) > visible {
		sbTrackH = visible - 2
		if sbTrackH < 1 {
			sbTrackH = 1
		}
		sbThumbPos = m.scrollOffset * sbTrackH / max(1, len(rows)-visible)
	}

	nameW := 0
	for _, r := range repos {
		if len(r.Name) > nameW {
			nameW = len(r.Name)
		}
	}
	nameW = max(nameW, 4)

	var listContent strings.Builder
	if m.scrollOffset > 0 {
		listContent.WriteString(muted.Render(fmt.Sprintf("  ↑ %d more above", m.scrollOffset)) + "\n")
	}

	end := m.scrollOffset + visible
	if end > len(rows) {
		end = len(rows)
	}
	for i := m.scrollOffset; i < end; i++ {
		row := rows[i]
		var line string
		if row.header {
			line = folderHeaderLine(row, i == m.cursor, m.width, m.folderAliases)
		} else {
			r := row.repo
			dot := cleanDot
			if r.Dirty {
				dot = dirtyDot
			}

			paddedName := r.Name
			if len(paddedName) < nameW {
				paddedName += strings.Repeat(" ", nameW-len(paddedName))
			}

			branch := r.Branch
			if branch == "" {
				branch = "(no commits)"
			}

			var tags []string
			if r.Ahead > 0 {
				tags = append(tags, aheadStyle(fmt.Sprintf("↑%d", r.Ahead)))
			}
			if r.Behind > 0 {
				tags = append(tags, behindStyle(fmt.Sprintf("↓%d", r.Behind)))
			}
			if r.StashCount > 0 {
				tags = append(tags, stashStyle(fmt.Sprintf("≡%d", r.StashCount)))
			}
			if r.Untracked > 0 {
				tags = append(tags, untrackStyle(fmt.Sprintf("?%d", r.Untracked)))
			}
			if r.Dirty {
				tags = append(tags, dirtyTag)
			}
			if m.githubBadges != nil && r.RemoteURL != "" {
				if b, ok := m.githubBadges[githubpkg.RepoKeyFromRemote(r.RemoteURL)]; ok {
					if b.ReviewRequests > 0 {
						tags = append(tags, reviewBadgeStyle(fmt.Sprintf("⚑%d", b.ReviewRequests)))
					}
					if b.FailingCI > 0 {
						tags = append(tags, ciFailBadgeStyle(fmt.Sprintf("✗%d", b.FailingCI)))
					}
				}
			}
			tagStr := ""
			if len(tags) > 0 {
				tagStr = "  " + strings.Join(tags, " ")
			}

			timeStr := ""
			if r.LastCommit != "" {
				timeStr = muted.Render("  " + r.LastCommit)
			}

			ptr := " "
			if i == m.cursor {
				ptr = "▶"
			}
			if m.sortMode == sortByFolder {
				line = fmt.Sprintf("%s %s  %s  %s%s%s", ptr, dot, paddedName, branch, timeStr, tagStr)
			} else {
				line = fmt.Sprintf("%s %s  %s  %s  %s%s%s", ptr, dot, paddedName, muted.Render(r.Dir), branch, timeStr, tagStr)
			}
		}
		// scrollbar char
		sbChar := " │"
		if len(rows) > visible && sbTrackH > 0 {
			relPos := (i - m.scrollOffset) * sbTrackH / visible
			if relPos == sbThumbPos {
				sbChar = " █"
			}
		}
		if i == m.cursor {
			line = cursorStyle.Render(line) + muted.Render(sbChar)
		} else if m.visualMode {
			vs, ve := m.visualRange()
			if i >= vs && i <= ve {
				line = lipgloss.NewStyle().
					Background(lipgloss.Color("236")).
					Render(line) + muted.Render(sbChar)
			} else {
				line = line + muted.Render(sbChar)
			}
		} else {
			line = line + muted.Render(sbChar)
		}
		listContent.WriteString(line + "\n")
	}

	if end < len(rows) {
		listContent.WriteString(muted.Render(fmt.Sprintf("  ↓ %d more below", len(rows)-end)) + "\n")
	}

	result := header + "\n" + slogan + "\n" + sep + "\n" + listContent.String() + diffBlock + "\n"
	if m.filtering {
		result += footer + "\n"
	} else {
		result += footer + "  " + footerSep + "\n" + actionBar + "\n"
	}
	return result
}
