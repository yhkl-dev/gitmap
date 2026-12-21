package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	gitpkg "github.com/yhkl-dev/gitmap/internal/git"
)

func TestFuzzyMatch(t *testing.T) {
	tests := []struct {
		query  string
		target string
		want   bool
	}{
		{"", "anything", true},
		{"a", "abc", true},
		{"abc", "aXbYcZ", true},
		{"gmp", "gitmap", true},
		{"GMP", "GitMap", true},
		{"xyz", "abc", false},
		{"你好", "你好世界", true},
		{"好世", "你好世界", true},
		{"世好", "你好世界", false}, // wrong order
		{"abc", "a", false},         // query longer than target
		{"aa", "aba", true},         // repeated char, each matches once
		{"aab", "abacab", true},
	}

	for _, tt := range tests {
		got := fuzzyMatch(tt.query, tt.target)
		if got != tt.want {
			t.Errorf("fuzzyMatch(%q, %q) = %v, want %v", tt.query, tt.target, got, tt.want)
		}
	}
}

func TestVisualRange(t *testing.T) {
	tests := []struct {
		name        string
		cursor      int
		visualStart int
		wantStart   int
		wantEnd     int
	}{
		{"cursor before start", 2, 5, 2, 5},
		{"start before cursor", 5, 2, 2, 5},
		{"same position", 3, 3, 3, 3},
		{"top selection", 0, 10, 0, 10},
		{"bottom selection", 10, 0, 0, 10},
	}

	for _, tt := range tests {
		m := model{cursor: tt.cursor, visualStart: tt.visualStart, visualMode: true}
		start, end := m.visualRange()
		if start != tt.wantStart || end != tt.wantEnd {
			t.Errorf("%s: visualRange() = (%d, %d), want (%d, %d)",
				tt.name, start, end, tt.wantStart, tt.wantEnd)
		}
	}
}
func keyMsg(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func reposForTest() []gitpkg.RepoStatus {
	return []gitpkg.RepoStatus{
		{Name: "a", Path: "/repos/a"},
		{Name: "b", Path: "/repos/b"},
		{Name: "c", Path: "/repos/c"},
	}
}

// 'o' opens an iTerm tab like 'O' without quitting; path is remembered for gmap.
func TestOOpensITermWithoutQuitting(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	m := model{allRepos: reposForTest(), cursor: 1}
	nm, cmd := m.handleListKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	got := nm.(model)
	if got.printPath != "/repos/b" {
		t.Fatalf("printPath = %q, want /repos/b", got.printPath)
	}
	if got.quitting || cmd != nil {
		t.Fatalf("quitting=%v cmd=%v, want quitting=false and no cmd", got.quitting, cmd)
	}
}

// 5gg jumps to line 5 (cursor index 4); plain gg jumps to top.
func TestPrefixGotoLine(t *testing.T) {
	m := model{allRepos: reposForTest(), cursor: 2}
	cur := tea.Model(m)
	for _, k := range []string{"5", "g", "g"} {
		var cmd tea.Cmd
		cur, cmd = cur.Update(keyMsg(k))
		_ = cmd
	}
	// target beyond the list falls back to the top (existing behaviour)
	if got := cur.(model).cursor; got != 0 {
		t.Fatalf("5gg on 3 repos: cursor = %d, want 0", got)
	}

	m2 := model{allRepos: make([]gitpkg.RepoStatus, 10), cursor: 6}
	cur2 := tea.Model(m2)
	for _, k := range []string{"5", "g", "g"} {
		cur2, _ = cur2.Update(keyMsg(k))
	}
	if got := cur2.(model).cursor; got != 4 {
		t.Fatalf("5gg: cursor = %d, want 4", got)
	}

	cur3 := tea.Model(model{allRepos: make([]gitpkg.RepoStatus, 10), cursor: 6})
	for _, k := range []string{"g", "g"} {
		cur3, _ = cur3.Update(keyMsg(k))
	}
	if got := cur3.(model).cursor; got != 0 {
		t.Fatalf("gg: cursor = %d, want 0", got)
	}
}
