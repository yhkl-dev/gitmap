package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	gitpkg "github.com/yhkl-dev/gitmap/internal/git"
)

// listRow is one rendered line in the list view: a repo or a folder header.
type listRow struct {
	header    bool
	folder    string // full parent directory; grouping key
	headerIdx int    // row index of the owning folder header
	collapsed bool
	count     int
	repo      gitpkg.RepoStatus
}

// listRows returns display rows for the current sort/filter state. Folder sort
// wraps grouped repos under collapsible headers; other modes are flat repo rows.
func (m model) listRows() []listRow {
	repos := m.filteredRepos()
	if m.sortMode != sortByFolder {
		rows := make([]listRow, len(repos))
		for i, r := range repos {
			rows[i] = listRow{repo: r}
		}
		return rows
	}

	var rows []listRow
	for i := 0; i < len(repos); {
		dir := filepath.Dir(repos[i].Path)
		j := i
		for j < len(repos) && filepath.Dir(repos[j].Path) == dir {
			j++
		}
		headerIdx := len(rows)
		collapsed := m.collapsedFolders[dir]
		rows = append(rows, listRow{
			header:    true,
			folder:    dir,
			headerIdx: headerIdx,
			collapsed: collapsed,
			count:     j - i,
		})
		if !collapsed {
			for k := i; k < j; k++ {
				rows = append(rows, listRow{
					folder:    dir,
					headerIdx: headerIdx,
					repo:      repos[k],
				})
			}
		}
		i = j
	}
	return rows
}

func rowAt(rows []listRow, idx int) (listRow, bool) {
	if idx < 0 || idx >= len(rows) {
		return listRow{}, false
	}
	return rows[idx], true
}

func repoAtRow(rows []listRow, idx int) (gitpkg.RepoStatus, bool) {
	row, ok := rowAt(rows, idx)
	if !ok || row.header {
		return gitpkg.RepoStatus{}, false
	}
	return row.repo, true
}

func reposInRowRange(rows []listRow, start, end int) []gitpkg.RepoStatus {
	if len(rows) == 0 {
		return nil
	}
	start = clamp(start, 0, len(rows)-1)
	end = clamp(end, 0, len(rows)-1)
	if start > end {
		start, end = end, start
	}
	var out []gitpkg.RepoStatus
	for i := start; i <= end; i++ {
		if !rows[i].header {
			out = append(out, rows[i].repo)
		}
	}
	return out
}

// toggleFolder flips collapse state for the row's folder. Collapsing moves the
// cursor to the folder header because the repo rows disappear.
func (m model) toggleFolder(row listRow) model {
	if row.folder == "" {
		return m
	}
	wasCollapsed := m.collapsedFolders[row.folder]
	next := make(map[string]bool, len(m.collapsedFolders)+1)
	for k, v := range m.collapsedFolders {
		if v {
			next[k] = true
		}
	}
	if wasCollapsed {
		delete(next, row.folder)
	} else {
		next[row.folder] = true
		m.cursor = row.headerIdx
	}
	m.collapsedFolders = next
	m.visualMode = false
	return m
}

func applyFolderAlias(dir string, aliases map[string]string) string {
	if len(aliases) == 0 {
		return dir
	}
	clean := filepath.Clean(dir)
	best := ""
	bestAlias := ""
	sep := string(filepath.Separator)
	for p, alias := range aliases {
		if clean != p && !strings.HasPrefix(clean, p+sep) {
			continue
		}
		if len(p) > len(best) {
			best = p
			bestAlias = alias
		}
	}
	if best == "" {
		return dir
	}
	rel := strings.TrimPrefix(clean, best)
	rel = strings.TrimPrefix(rel, sep)
	if rel == "" {
		return bestAlias
	}
	return filepath.Join(bestAlias, rel)
}

func folderLabel(dir string, aliases map[string]string) string {
	dir = applyFolderAlias(dir, aliases)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if dir == home {
			dir = "~"
		} else if strings.HasPrefix(dir, home+string(filepath.Separator)) {
			dir = "~" + strings.TrimPrefix(dir, home)
		}
	}
	if dir != "/" && !strings.HasSuffix(dir, string(filepath.Separator)) {
		dir += string(filepath.Separator)
	}
	return dir
}

// folderOrderRank returns the configured order position for dir. Earlier
// folder_order entries win; path entries and alias names match the directory
// and its subdirectories. Unlisted folders rank after configured entries.
func (m model) folderOrderRank(dir string) int {
	if len(m.folderOrder) == 0 {
		return 0
	}
	clean := filepath.Clean(dir)
	sep := string(filepath.Separator)
	label := strings.TrimSuffix(folderLabel(clean, m.folderAliases), sep)
	for i, entry := range m.folderOrder {
		entry = strings.TrimSuffix(entry, sep)
		if entry == "" {
			continue
		}
		if strings.HasPrefix(entry, "~") || filepath.IsAbs(entry) {
			if clean == entry || strings.HasPrefix(clean, entry+sep) {
				return i
			}
			continue
		}
		if label == entry || strings.HasPrefix(label, entry+sep) {
			return i
		}
	}
	return len(m.folderOrder)
}

func folderHeaderLine(row listRow, selected bool, width int, aliases map[string]string) string {
	ptr := " "
	if selected {
		ptr = "▶"
	}
	fold := "▾"
	if row.collapsed {
		fold = "▸"
	}
	label := folderLabel(row.folder, aliases)
	count := fmt.Sprintf("(%d)", row.count)
	if width > 0 {
		avail := width - 8 - len([]rune(count))
		if avail < 4 {
			avail = 4
		}
		label = truncateRunes(label, avail)
	}
	return fmt.Sprintf("%s %s %s  %s", ptr, fold, bold.Render(label), muted.Render(count))
}
