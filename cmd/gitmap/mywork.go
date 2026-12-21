package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	githubpkg "github.com/yhkl-dev/gitmap/internal/github"
)

var (
	workOKStyle   = lipgloss.NewStyle().Foreground(green)
	workWarnStyle = lipgloss.NewStyle().Foreground(yellow)
	workFailStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
)

type workSection struct {
	title string
	kind  int // 0 review requested, 1 assigned issues, 2 authored PRs
	items []githubpkg.WorkItem
}

var (
	workFilterModes = []string{
		githubpkg.FilterAll,
		githubpkg.FilterReady,
		githubpkg.FilterFailing,
		githubpkg.FilterDraft,
		githubpkg.FilterReview,
	}
	workFilterNames = []string{"all", "ready", "failing", "draft", "review"}
)

func (m model) workFilterMode() string {
	if m.workFilter < 0 || m.workFilter >= len(workFilterModes) {
		return githubpkg.FilterAll
	}
	return workFilterModes[m.workFilter]
}

func workFilterName(mode string) string {
	for i, m := range workFilterModes {
		if m == mode {
			return workFilterNames[i]
		}
	}
	return mode
}

// workCountLabel renders "(N)" or "(N of Total)" when the API reported more
// results than the first page we fetched.
func workCountLabel(shown, total int) string {
	if total > shown {
		return fmt.Sprintf("%d of %d", shown, total)
	}
	return fmt.Sprintf("%d", shown)
}

func (m model) workSections() []workSection {
	snap := m.workSnapshot
	if snap == nil {
		return nil
	}
	var out []workSection
	if len(snap.ReviewRequested) > 0 {
		out = append(out, workSection{
			fmt.Sprintf("Review requested (%s)", workCountLabel(len(snap.ReviewRequested), snap.ReviewTotal)),
			0, snap.ReviewRequested,
		})
	}
	if len(snap.Assigned) > 0 {
		out = append(out, workSection{
			fmt.Sprintf("Assigned issues (%s)", workCountLabel(len(snap.Assigned), snap.AssignedTotal)),
			1, snap.Assigned,
		})
	}
	mode := m.workFilterMode()
	authored := githubpkg.FilterAuthored(snap.Authored, mode)
	if len(authored) > 0 || (mode != githubpkg.FilterAll && len(snap.Authored) > 0) {
		title := fmt.Sprintf("My PRs (%s)", workCountLabel(len(snap.Authored), snap.AuthoredTotal))
		if mode != githubpkg.FilterAll {
			title = fmt.Sprintf("My PRs (%d of %d, filter: %s)", len(authored), len(snap.Authored), workFilterName(mode))
		}
		out = append(out, workSection{title, 2, authored})
	}
	return out
}

func (m model) workItems() []githubpkg.WorkItem {
	var items []githubpkg.WorkItem
	for _, sec := range m.workSections() {
		items = append(items, sec.items...)
	}
	return items
}

func (m model) workVisibleLines() int {
	if m.height <= 0 {
		return 10
	}
	v := m.height - 4 // header + separator + footer + slack
	if v < 3 {
		v = 3
	}
	return v
}

func (m model) handleMyWorkKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	total := len(m.workItems())
	last := max(0, total-1)
	switch msg.String() {
	case "j", "down":
		m.workCursor = clamp(m.workCursor+1, 0, last)
	case "k", "up":
		m.workCursor = clamp(m.workCursor-1, 0, last)
	case "ctrl+d":
		m.workCursor = clamp(m.workCursor+max(1, m.workVisibleLines()/2), 0, last)
	case "ctrl+u":
		m.workCursor = clamp(m.workCursor-max(1, m.workVisibleLines()/2), 0, last)
	case "g":
		m.workCursor = 0
	case "G":
		m.workCursor = last
	case "enter":
		items := m.workItems()
		if m.workCursor >= 0 && m.workCursor < len(items) && items[m.workCursor].URL != "" {
			openURL(items[m.workCursor].URL)
		}
	case "r":
		if m.workLoading {
			return m, nil
		}
		m.workLoading = true
		m.workErr = ""
		m.workSeq++
		return m, loadMyWorkCmd(m.workSeq)
	case "f":
		m.workFilter = (m.workFilter + 1) % len(workFilterModes)
		m.workCursor = 0
	case "esc", "q":
		m.page = pageList
		return m, nil
	}
	return m, nil
}

func truncateRunes(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	return string(r[:maxW-1]) + "…"
}

func myWorkRow(it githubpkg.WorkItem, kind, width int) string {
	head := fmt.Sprintf("%s#%d  ", it.Repo, it.Number)
	type marker struct {
		text  string
		style lipgloss.Style
	}
	var ms []marker
	if kind == 2 {
		if it.ReadyToMerge() {
			ms = append(ms, marker{"[ready]", workOKStyle})
		}
		if it.IsDraft {
			ms = append(ms, marker{"[draft]", muted})
		}
		switch it.ReviewDecision {
		case "APPROVED":
			ms = append(ms, marker{"[approved]", workOKStyle})
		case "CHANGES_REQUESTED":
			ms = append(ms, marker{"[changes]", workWarnStyle})
		case "REVIEW_REQUIRED":
			ms = append(ms, marker{"[review]", muted})
		}
		switch it.CI {
		case "SUCCESS":
			ms = append(ms, marker{"[ci ok]", workOKStyle})
		case "FAILURE", "ERROR":
			ms = append(ms, marker{"[ci " + strings.ToLower(it.CI) + "]", workFailStyle})
		case "PENDING", "EXPECTED":
			ms = append(ms, marker{"[ci " + strings.ToLower(it.CI) + "]", muted})
		}
	}
	markerW := 0
	for _, mk := range ms {
		markerW += len(mk.text) + 1
	}
	avail := width - 2 - len([]rune(head)) - markerW
	if avail < 8 {
		avail = 8
	}
	var b strings.Builder
	b.WriteString(head)
	b.WriteString(truncateRunes(it.Title, avail))
	for _, mk := range ms {
		b.WriteString(" ")
		b.WriteString(mk.style.Render(mk.text))
	}
	return b.String()
}

func (m model) myWorkView() string {
	w := m.width
	if w < 20 {
		w = 20
	}
	sep := muted.Render(strings.Repeat("─", max(40, w-2)))

	var b strings.Builder
	b.WriteString(bold.Render("gitmap") + muted.Render("  my work"))
	b.WriteByte('\n')
	b.WriteString(sep)
	b.WriteByte('\n')

	hintText := "j/k move  enter open  f filter  r refresh  esc back"
	if m.workFilterMode() != githubpkg.FilterAll {
		hintText = "j/k move  enter open  f filter: " + workFilterName(m.workFilterMode()) + "  r refresh  esc back"
	}
	hint := muted.Render(hintText)

	if m.workLoading && m.workSnapshot == nil {
		b.WriteString("\n" + muted.Render("loading my work...") + "\n")
		b.WriteString(hint + "\n")
		return b.String()
	}
	if m.workErr != "" && m.workSnapshot == nil {
		b.WriteString("\n" + workWarnStyle.Render(m.workErr) + "\n")
		b.WriteString(muted.Render("r retry  esc back") + "\n")
		return b.String()
	}

	sections := m.workSections()
	if len(sections) == 0 {
		b.WriteString("\n" + muted.Render("no open work") + "\n")
		b.WriteString(hint + "\n")
		return b.String()
	}

	type row struct {
		text    string
		itemIdx int // -1 for section headers
	}
	var rows []row
	idx := 0
	for _, sec := range sections {
		rows = append(rows, row{text: bold.Render(sec.title), itemIdx: -1})
		for _, it := range sec.items {
			prefix := "  "
			if idx == m.workCursor {
				prefix = cursorStyle.Render("▶ ")
			}
			rows = append(rows, row{text: prefix + myWorkRow(it, sec.kind, w), itemIdx: idx})
			idx++
		}
	}

	win := m.workVisibleLines()
	offset := 0
	if len(rows) > win {
		cursorLine := 0
		for i, r := range rows {
			if r.itemIdx == m.workCursor {
				cursorLine = i
				break
			}
		}
		offset = clamp(cursorLine-win/2, 0, len(rows)-win)
	}
	end := offset + win
	if end > len(rows) {
		end = len(rows)
	}
	for _, r := range rows[offset:end] {
		b.WriteString(r.text)
		b.WriteByte('\n')
	}

	if m.workErr != "" {
		b.WriteString(workWarnStyle.Render(truncateRunes(m.workErr, w-4)) + "\n")
	} else {
		right := ""
		if m.workSnapshot != nil && !m.workSnapshot.FetchedAt.IsZero() {
			right = muted.Render("updated " + m.workSnapshot.FetchedAt.Format("15:04"))
		}
		rightW := lipgloss.Width(right)
		avail := w - rightW - 1
		if avail < 1 {
			right = ""
			rightW = 0
			avail = w
		}
		if lipgloss.Width(hint) > avail {
			hint = muted.Render(truncateRunes(hintText, avail))
		}
		pad := max(0, w-lipgloss.Width(hint)-rightW)
		b.WriteString(hint + strings.Repeat(" ", pad) + right + "\n")
	}
	return b.String()
}
