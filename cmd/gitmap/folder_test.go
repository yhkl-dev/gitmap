package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	gitpkg "github.com/yhkl-dev/gitmap/internal/git"
)

func folderReposForTest() []gitpkg.RepoStatus {
	return []gitpkg.RepoStatus{
		{Name: "zeta", Path: "/root/proj/zeta"},
		{Name: "mid", Path: "/root/work/mid"},
		{Name: "alpha", Path: "/root/proj/alpha"},
	}
}

func TestFolderSortGroupsAndCollapses(t *testing.T) {
	m := model{allRepos: folderReposForTest(), sortMode: sortByFolder}
	rows := m.listRows()
	if len(rows) != 5 {
		t.Fatalf("rows len = %d, want 5", len(rows))
	}
	if !rows[0].header || rows[0].folder != "/root/proj" || rows[0].count != 2 {
		t.Fatalf("rows[0] = %+v, want /root/proj header with 2 repos", rows[0])
	}
	if rows[1].header || rows[1].repo.Name != "alpha" || rows[2].repo.Name != "zeta" {
		t.Fatalf("proj group order = %q, %q; want alpha, zeta", rows[1].repo.Name, rows[2].repo.Name)
	}
	if !rows[3].header || rows[3].folder != "/root/work" || rows[4].repo.Name != "mid" {
		t.Fatalf("work group = %+v, %+v", rows[3], rows[4])
	}

	// Space on the header collapses it and keeps cursor on the header.
	nm, cmd := m.handleListKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	got := nm.(model)
	if cmd != nil {
		t.Fatal("space on header returned a cmd")
	}
	rows = got.listRows()
	if len(rows) != 3 {
		t.Fatalf("collapsed rows len = %d, want 3", len(rows))
	}
	if !rows[0].collapsed || rows[0].count != 2 || got.cursor != 0 {
		t.Fatalf("collapsed header = %+v cursor=%d", rows[0], got.cursor)
	}

	// Space again expands.
	nm, _ = got.handleListKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	got = nm.(model)
	if len(got.listRows()) != 5 {
		t.Fatalf("expanded rows len = %d, want 5", len(got.listRows()))
	}
}

func TestFolderCollapseFromRepoMovesCursorToHeader(t *testing.T) {
	m := model{allRepos: folderReposForTest(), cursor: 2, sortMode: sortByFolder}
	// Row 2 is zeta in /root/proj; collapsing lands cursor on that header.
	nm, _ := m.handleListKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{' '}})
	got := nm.(model)
	if got.cursor != 0 {
		t.Fatalf("cursor = %d, want 0 (header)", got.cursor)
	}
	rows := got.listRows()
	if len(rows) != 3 || !rows[0].collapsed {
		t.Fatalf("rows after collapse = %+v", rows)
	}
}

func TestFolderEnterOnHeaderToggles(t *testing.T) {
	m := model{allRepos: folderReposForTest(), sortMode: sortByFolder}
	nm, cmd := m.handleListKey(tea.KeyMsg{Type: tea.KeyEnter})
	got := nm.(model)
	if cmd != nil {
		t.Fatal("enter on header returned a cmd")
	}
	if rows := got.listRows(); len(rows) != 3 || !rows[0].collapsed {
		t.Fatalf("rows after enter = %+v", rows)
	}
}

func TestFolderFilterHidesEmptyGroups(t *testing.T) {
	m := model{allRepos: folderReposForTest(), sortMode: sortByFolder, filter: "alpha"}
	rows := m.listRows()
	if len(rows) != 2 {
		t.Fatalf("filtered rows len = %d, want 2", len(rows))
	}
	if !rows[0].header || rows[0].count != 1 || rows[1].repo.Name != "alpha" {
		t.Fatalf("filtered rows = %+v", rows)
	}
}

func TestFolderVisualRangeSelectsReposOnly(t *testing.T) {
	m := model{allRepos: folderReposForTest(), sortMode: sortByFolder}
	rows := m.listRows()
	selected := reposInRowRange(rows, 0, len(rows)-1)
	if len(selected) != 3 {
		t.Fatalf("selected %d repos, want 3", len(selected))
	}
}

func TestFolderAliasLabel(t *testing.T) {
	aliases := map[string]string{
		"/root":      "root",
		"/root/proj": "proj",
	}
	cases := map[string]string{
		"/root/proj":     "proj/",
		"/root/proj/sub": "proj/sub/",
		"/root/work":     "root/work/",
		"/other":         "/other/",
	}
	for in, want := range cases {
		if got := folderLabel(in, aliases); got != want {
			t.Errorf("folderLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFolderFilterMatchesAlias(t *testing.T) {
	m := model{
		allRepos:      folderReposForTest(),
		sortMode:      sortByFolder,
		folderAliases: map[string]string{"/root/work": "work"},
		filter:        "work",
	}
	rows := m.listRows()
	if len(rows) != 2 || !rows[0].header || rows[0].count != 1 || rows[1].repo.Name != "mid" {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestFolderOrderGroups(t *testing.T) {
	m := model{
		allRepos: []gitpkg.RepoStatus{
			{Name: "a", Path: "/root/alpha/a"},
			{Name: "b", Path: "/root/proj/b"},
			{Name: "d", Path: "/root/proj/sub/d"},
			{Name: "c", Path: "/root/work/c"},
		},
		sortMode:      sortByFolder,
		folderAliases: map[string]string{"/root/work": "work"},
		folderOrder:   []string{"work", "/root/proj"},
	}
	rows := m.listRows()
	var headers []string
	for _, row := range rows {
		if row.header {
			headers = append(headers, row.folder)
		}
	}
	want := []string{"/root/work", "/root/proj", "/root/proj/sub", "/root/alpha"}
	if len(headers) != len(want) {
		t.Fatalf("headers = %v, want %v", headers, want)
	}
	for i := range want {
		if headers[i] != want[i] {
			t.Fatalf("headers = %v, want %v", headers, want)
		}
	}
}
