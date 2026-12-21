package github

import (
	"strings"
	"testing"
	"time"
)

const fixture = `{"data":{"review":{"issueCount":35,"nodes":[{"number":12,"title":"Fix login","url":"https://github.com/o/r/pull/12","updatedAt":"2026-12-18T10:00:00Z","isDraft":false,"repository":{"nameWithOwner":"O/R"}},{"number":9,"title":"Older review","url":"https://github.com/o/r/pull/9","updatedAt":"2026-12-10T10:00:00Z","isDraft":false,"repository":{"nameWithOwner":"O/R"}}]},"assigned":{"issueCount":1,"nodes":[{"number":7,"title":"Crash on start","url":"https://github.com/o/r/issues/7","updatedAt":"2026-12-17T09:00:00Z","repository":{"nameWithOwner":"o/r"}}]},"authored":{"issueCount":2,"nodes":[{"number":15,"title":"Add badge","url":"https://github.com/o/r/pull/15","updatedAt":"2026-12-19T09:00:00Z","isDraft":true,"reviewDecision":"REVIEW_REQUIRED","mergeable":"MERGEABLE","mergeStateStatus":"UNKNOWN","repository":{"nameWithOwner":"o/r"},"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"FAILURE"}}}]}},{"number":16,"title":"Green one","url":"https://github.com/o/r/pull/16","updatedAt":"2026-12-20T09:00:00Z","isDraft":false,"reviewDecision":"APPROVED","mergeable":"MERGEABLE","mergeStateStatus":"CLEAN","repository":{"nameWithOwner":"o/other"},"commits":{"nodes":[{"commit":{"statusCheckRollup":{"state":"SUCCESS"}}}]}}]}}}`

func TestParseSnapshot(t *testing.T) {
	snap, err := ParseSnapshot([]byte(fixture))
	if err != nil {
		t.Fatalf("ParseSnapshot: %v", err)
	}
	if len(snap.ReviewRequested) != 2 || len(snap.Assigned) != 1 || len(snap.Authored) != 2 {
		t.Fatalf("counts = %d/%d/%d", len(snap.ReviewRequested), len(snap.Assigned), len(snap.Authored))
	}
	// sorted newest first, repo lowercased
	if snap.ReviewRequested[0].Number != 12 || snap.ReviewRequested[0].Repo != "o/r" {
		t.Errorf("review[0] = %+v", snap.ReviewRequested[0])
	}
	// newest authored first: #16 (green), then #15 (draft, failing)
	if snap.Authored[0].Number != 16 || snap.Authored[0].CI != "SUCCESS" {
		t.Errorf("authored[0] = %+v", snap.Authored[0])
	}
	if !snap.Authored[1].IsDraft || snap.Authored[1].ReviewDecision != "REVIEW_REQUIRED" || snap.Authored[1].CI != "FAILURE" {
		t.Errorf("authored[1] = %+v", snap.Authored[1])
	}
	if !snap.ReviewRequested[0].UpdatedAt.Equal(time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("updatedAt = %v", snap.ReviewRequested[0].UpdatedAt)
	}
	if snap.FetchedAt.IsZero() {
		t.Error("FetchedAt zero")
	}
	if snap.ReviewTotal != 35 || snap.AssignedTotal != 1 || snap.AuthoredTotal != 2 {
		t.Errorf("totals = %d/%d/%d", snap.ReviewTotal, snap.AssignedTotal, snap.AuthoredTotal)
	}
	if snap.Authored[0].Mergeable != "MERGEABLE" || snap.Authored[0].MergeStateStatus != "CLEAN" || !snap.Authored[0].ReadyToMerge() {
		t.Errorf("authored[0] not ready: %+v", snap.Authored[0])
	}
	if snap.Authored[1].ReadyToMerge() {
		t.Errorf("draft failing PR should not be ready: %+v", snap.Authored[1])
	}
}

func TestReadyToMerge(t *testing.T) {
	base := WorkItem{CI: "SUCCESS", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"}
	if !base.ReadyToMerge() {
		t.Error("base should be ready")
	}
	if !(WorkItem{Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"}).ReadyToMerge() {
		t.Error("no checks (CI empty) should still be ready")
	}
	notReady := []WorkItem{
		{IsDraft: true, CI: "SUCCESS", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		{CI: "SUCCESS", Mergeable: "CONFLICTING", MergeStateStatus: "CLEAN"},
		{CI: "SUCCESS", Mergeable: "", MergeStateStatus: "CLEAN"},
		{CI: "SUCCESS", Mergeable: "MERGEABLE", MergeStateStatus: "BEHIND"},
		{CI: "SUCCESS", Mergeable: "MERGEABLE", MergeStateStatus: "BLOCKED"},
		{CI: "SUCCESS", Mergeable: "MERGEABLE", MergeStateStatus: ""},
		{ReviewDecision: "CHANGES_REQUESTED", CI: "SUCCESS", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		{ReviewDecision: "REVIEW_REQUIRED", CI: "SUCCESS", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		{CI: "FAILURE", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		{CI: "ERROR", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		{CI: "PENDING", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
		{CI: "EXPECTED", Mergeable: "MERGEABLE", MergeStateStatus: "CLEAN"},
	}
	for i, w := range notReady {
		if w.ReadyToMerge() {
			t.Errorf("case %d should not be ready: %+v", i, w)
		}
	}
}

func TestFilterAuthored(t *testing.T) {
	snap, err := ParseSnapshot([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	items := snap.Authored
	if len(FilterAuthored(items, FilterAll)) != 2 || len(FilterAuthored(items, "")) != 2 || len(FilterAuthored(items, "bogus")) != 2 {
		t.Error("all/empty/unknown should return everything")
	}
	if got := FilterAuthored(items, FilterReady); len(got) != 1 || got[0].Number != 16 {
		t.Errorf("ready = %+v", got)
	}
	if got := FilterAuthored(items, FilterFailing); len(got) != 1 || got[0].Number != 15 {
		t.Errorf("failing = %+v", got)
	}
	if got := FilterAuthored(items, FilterDraft); len(got) != 1 || got[0].Number != 15 {
		t.Errorf("draft = %+v", got)
	}
	if got := FilterAuthored(items, FilterReview); len(got) != 1 || got[0].Number != 15 {
		t.Errorf("review = %+v", got)
	}
}

func TestParseSnapshotSkipsUnionEmpties(t *testing.T) {
	raw := `{"data":{"review":{"nodes":[{},{"number":3,"title":"T","url":"u","repository":{"nameWithOwner":"a/b"}}]},"assigned":{"nodes":[]},"authored":{"nodes":[]}}}`
	snap, err := ParseSnapshot([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.ReviewRequested) != 1 || snap.ReviewRequested[0].Number != 3 {
		t.Fatalf("got %+v", snap.ReviewRequested)
	}
}

func TestParseSnapshotErrors(t *testing.T) {
	if _, err := ParseSnapshot([]byte(`{"errors":[{"message":"Bad credentials"}]}`)); err == nil || !strings.Contains(err.Error(), "Bad credentials") {
		t.Errorf("want graphql error, got %v", err)
	}
	if _, err := ParseSnapshot([]byte(`{}`)); err == nil {
		t.Error("want missing data error")
	}
	if _, err := ParseSnapshot([]byte(`not json`)); err == nil {
		t.Error("want json error")
	}
}

func TestBadges(t *testing.T) {
	snap, _ := ParseSnapshot([]byte(fixture))
	b := Badges(snap)
	if b["o/r"].ReviewRequests != 2 || b["o/r"].OpenPRs != 1 || b["o/r"].FailingCI != 1 {
		t.Errorf("o/r badge = %+v", b["o/r"])
	}
	if b["o/other"].OpenPRs != 1 || b["o/other"].FailingCI != 0 {
		t.Errorf("o/other badge = %+v", b["o/other"])
	}
	if len(Badges(nil)) != 0 {
		t.Error("nil snapshot should give empty map")
	}
}

func TestRepoKeyFromRemote(t *testing.T) {
	cases := map[string]string{
		"git@github.com:Owner/Repo.git":          "owner/repo",
		"git@github.com:Owner/Repo":              "owner/repo",
		"https://github.com/Owner/Repo.git":      "owner/repo",
		"https://github.com/Owner/Repo":          "owner/repo",
		"https://user@github.com/Owner/Repo.git": "owner/repo",
		"ssh://git@github.com/Owner/Repo.git":    "owner/repo",
		"ssh://git@github.com:22/Owner/Repo.git": "owner/repo",
		"git@github.com:Owner/Repo.git/":         "owner/repo",
		"git@evilgithub.com:Owner/Repo.git":      "",
		"git@gitlab.com:Owner/Repo.git":          "",
		"https://gitlab.com/Owner/Repo.git":      "",
		"":                                       "",
		"/local/path":                            "",
	}
	for in, want := range cases {
		if got := RepoKeyFromRemote(in); got != want {
			t.Errorf("RepoKeyFromRemote(%q) = %q, want %q", in, got, want)
		}
	}
}
