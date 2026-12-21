package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	githubpkg "github.com/yhkl-dev/gitmap/internal/github"
)

func TestMyWorkFooterFitsWidth(t *testing.T) {
	snap := &githubpkg.Snapshot{
		FetchedAt: time.Now(),
		Authored: []githubpkg.WorkItem{{
			Repo:             "o/r",
			Number:           1,
			Title:            "Fix login",
			URL:              "https://github.com/o/r/pull/1",
			Mergeable:        "MERGEABLE",
			MergeStateStatus: "CLEAN",
			CI:               "SUCCESS",
		}},
	}
	for _, width := range []int{60, 80, 100} {
		for filter := 0; filter < len(workFilterModes); filter++ {
			m := model{width: width, height: 20, workSnapshot: snap, workFilter: filter}
			for _, line := range strings.Split(m.myWorkView(), "\n") {
				if got := lipgloss.Width(line); got > width {
					t.Fatalf("width=%d filter=%d: line width %d > %d: %q", width, filter, got, width, line)
				}
			}
		}
	}
}

func TestMyWorkRefreshIgnoresInFlight(t *testing.T) {
	m := model{workLoading: true, workSeq: 2}
	nm, cmd := m.handleMyWorkKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	got := nm.(model)
	if cmd != nil || got.workSeq != 2 {
		t.Fatalf("refresh while loading: cmd=%v seq=%d, want nil cmd and seq 2", cmd, got.workSeq)
	}

	m2 := model{workSeq: 2}
	nm2, cmd2 := m2.handleMyWorkKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	got2 := nm2.(model)
	if cmd2 == nil || got2.workSeq != 3 || !got2.workLoading {
		t.Fatalf("idle refresh: cmd=%v loading=%v seq=%d, want a load cmd, loading=true, seq=3", cmd2, got2.workLoading, got2.workSeq)
	}
}
