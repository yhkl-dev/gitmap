package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// WorkItem represents a single GitHub work item (PR or issue).
type WorkItem struct {
	Repo             string // "owner/name"
	Number           int
	Title            string
	URL              string
	UpdatedAt        time.Time
	IsDraft          bool
	ReviewDecision   string // "" | "APPROVED" | "CHANGES_REQUESTED" | "REVIEW_REQUIRED"
	CI               string // "" | "SUCCESS" | "FAILURE" | "ERROR" | "PENDING" | "EXPECTED"
	Mergeable        string // "" | "MERGEABLE" | "CONFLICTING" | "UNKNOWN"
	MergeStateStatus string // e.g. "" | "CLEAN" | "BEHIND" | "BLOCKED" | "DIRTY" | "UNSTABLE" | "HAS_HOOKS" | "UNKNOWN"
}

// ReadyToMerge reports whether the PR is non-draft, conflict-free, cleanly mergeable,
// has no outstanding/rejected review requirement, and no failing or pending checks.
func (w WorkItem) ReadyToMerge() bool {
	return !w.IsDraft &&
		w.Mergeable == "MERGEABLE" &&
		w.MergeStateStatus == "CLEAN" &&
		w.ReviewDecision != "CHANGES_REQUESTED" &&
		w.ReviewDecision != "REVIEW_REQUIRED" &&
		w.CI != "FAILURE" &&
		w.CI != "ERROR" &&
		w.CI != "PENDING" &&
		w.CI != "EXPECTED"
}

// Snapshot holds all fetched work items grouped by category.
type Snapshot struct {
	ReviewRequested []WorkItem // PRs waiting on my review
	Assigned        []WorkItem // open issues assigned to me
	Authored        []WorkItem // my open PRs
	FetchedAt       time.Time
	ReviewTotal     int // issueCount reported by search (may exceed len(ReviewRequested))
	AssignedTotal   int
	AuthoredTotal   int
}

// AuthoredFilter modes for FilterAuthored.
const (
	FilterAll     = "all"
	FilterReady   = "ready"
	FilterFailing = "failing"
	FilterDraft   = "draft"
	FilterReview  = "review"
)

// FilterAuthored returns items matching mode. Unknown or empty mode returns items unchanged.
// ready: ReadyToMerge(); failing: CI == "FAILURE" || CI == "ERROR";
// draft: IsDraft; review: ReviewDecision == "REVIEW_REQUIRED".
func FilterAuthored(items []WorkItem, mode string) []WorkItem {
	switch mode {
	case "", FilterAll:
		return items
	case FilterReady:
		out := make([]WorkItem, 0, len(items))
		for _, item := range items {
			if item.ReadyToMerge() {
				out = append(out, item)
			}
		}
		return out
	case FilterFailing:
		out := make([]WorkItem, 0, len(items))
		for _, item := range items {
			if item.CI == "FAILURE" || item.CI == "ERROR" {
				out = append(out, item)
			}
		}
		return out
	case FilterDraft:
		out := make([]WorkItem, 0, len(items))
		for _, item := range items {
			if item.IsDraft {
				out = append(out, item)
			}
		}
		return out
	case FilterReview:
		out := make([]WorkItem, 0, len(items))
		for _, item := range items {
			if item.ReviewDecision == "REVIEW_REQUIRED" {
				out = append(out, item)
			}
		}
		return out
	default:
		return items
	}
}

// RepoBadge aggregates per-repo counts derived from a Snapshot.
type RepoBadge struct {
	ReviewRequests int // open PRs requesting my review in this repo
	FailingCI      int // my open PRs in this repo whose latest commit status rollup is FAILURE or ERROR
	OpenPRs        int // my open PRs in this repo
}

const workQuery = `query {
  review: search(query: "review-requested:@me is:pr is:open", type: ISSUE, first: 30) {
    issueCount
    nodes {
      ... on PullRequest { number title url updatedAt isDraft repository { nameWithOwner } }
    }
  }
  assigned: search(query: "assignee:@me is:issue is:open", type: ISSUE, first: 30) {
    issueCount
    nodes {
      ... on Issue { number title url updatedAt repository { nameWithOwner } }
    }
  }
  authored: search(query: "author:@me is:pr is:open", type: ISSUE, first: 30) {
    issueCount
    nodes {
      ... on PullRequest {
        number title url updatedAt isDraft reviewDecision mergeable mergeStateStatus repository { nameWithOwner }
        commits(last: 1) { nodes { commit { statusCheckRollup { state } } } }
      }
    }
  }
}`

// ---------- JSON intermediate types for gh api graphql response ----------

type gqlResponse struct {
	Data   *gqlData   `json:"data"`
	Errors []gqlError `json:"errors"`
}

type gqlError struct {
	Message string `json:"message"`
}

type gqlData struct {
	Review   gqlSearchResult `json:"review"`
	Assigned gqlSearchResult `json:"assigned"`
	Authored gqlSearchResult `json:"authored"`
}

type gqlSearchResult struct {
	IssueCount int       `json:"issueCount"`
	Nodes      []gqlNode `json:"nodes"`
}

type gqlNode struct {
	Number           int            `json:"number"`
	Title            string         `json:"title"`
	URL              string         `json:"url"`
	UpdatedAt        string         `json:"updatedAt"`
	IsDraft          bool           `json:"isDraft"`
	ReviewDecision   *string        `json:"reviewDecision"`
	Mergeable        *string        `json:"mergeable"`
	MergeStateStatus *string        `json:"mergeStateStatus"`
	Repository       *gqlRepo       `json:"repository"`
	Commits          *gqlCommitConn `json:"commits"`
}

type gqlRepo struct {
	NameWithOwner string `json:"nameWithOwner"`
}

type gqlCommitConn struct {
	Nodes []gqlCommitEdge `json:"nodes"`
}

type gqlCommitEdge struct {
	Commit gqlCommit `json:"commit"`
}

type gqlCommit struct {
	StatusCheckRollup *gqlStatusRollup `json:"statusCheckRollup"`
}

type gqlStatusRollup struct {
	State string `json:"state"`
}

// ParseSnapshot unmarshals the JSON output of `gh api graphql` and returns a Snapshot.
func ParseSnapshot(data []byte) (*Snapshot, error) {
	var resp gqlResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parse graphql response: %w", err)
	}

	if len(resp.Errors) > 0 {
		return nil, fmt.Errorf("graphql errors: %s", resp.Errors[0].Message)
	}
	if resp.Data == nil {
		return nil, errors.New("graphql response missing data")
	}

	snap := &Snapshot{
		FetchedAt:     time.Now(),
		ReviewTotal:   resp.Data.Review.IssueCount,
		AssignedTotal: resp.Data.Assigned.IssueCount,
		AuthoredTotal: resp.Data.Authored.IssueCount,
	}

	for _, n := range resp.Data.Review.Nodes {
		if n.Number == 0 || n.URL == "" {
			continue
		}
		item := WorkItem{
			Repo:      repoName(n.Repository),
			Number:    n.Number,
			Title:     n.Title,
			URL:       n.URL,
			UpdatedAt: parseTime(n.UpdatedAt),
			IsDraft:   n.IsDraft,
		}
		snap.ReviewRequested = append(snap.ReviewRequested, item)
	}

	for _, n := range resp.Data.Assigned.Nodes {
		if n.Number == 0 || n.URL == "" {
			continue
		}
		item := WorkItem{
			Repo:      repoName(n.Repository),
			Number:    n.Number,
			Title:     n.Title,
			URL:       n.URL,
			UpdatedAt: parseTime(n.UpdatedAt),
		}
		snap.Assigned = append(snap.Assigned, item)
	}

	for _, n := range resp.Data.Authored.Nodes {
		if n.Number == 0 || n.URL == "" {
			continue
		}
		item := WorkItem{
			Repo:      repoName(n.Repository),
			Number:    n.Number,
			Title:     n.Title,
			URL:       n.URL,
			UpdatedAt: parseTime(n.UpdatedAt),
			IsDraft:   n.IsDraft,
		}
		if n.ReviewDecision != nil {
			item.ReviewDecision = *n.ReviewDecision
		}
		if n.Mergeable != nil {
			item.Mergeable = *n.Mergeable
		}
		if n.MergeStateStatus != nil {
			item.MergeStateStatus = *n.MergeStateStatus
		}
		if n.Commits != nil && len(n.Commits.Nodes) > 0 {
			c := n.Commits.Nodes[0].Commit
			if c.StatusCheckRollup != nil {
				item.CI = c.StatusCheckRollup.State
			}
		}
		snap.Authored = append(snap.Authored, item)
	}

	sortByUpdatedDesc(snap.ReviewRequested)
	sortByUpdatedDesc(snap.Assigned)
	sortByUpdatedDesc(snap.Authored)

	return snap, nil
}

// FetchSnapshot runs `gh api graphql` with the work query and returns a parsed Snapshot.
func FetchSnapshot() (*Snapshot, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "gh", "api", "graphql", "-f", "query="+workQuery)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 200 {
			msg = msg[:200]
		}
		return nil, fmt.Errorf("gh api graphql: %w: %s", err, msg)
	}

	return ParseSnapshot(out)
}

// RepoKeyFromRemote converts a git remote URL to lowercase "owner/name" for github.com.
// Returns "" for non-github hosts or unparseable input.
func RepoKeyFromRemote(remoteURL string) string {
	remoteURL = strings.TrimSpace(remoteURL)
	if remoteURL == "" {
		return ""
	}

	var path string

	// SCP-like syntax: git@github.com:Owner/Repo.git
	if !strings.Contains(remoteURL, "://") && strings.Contains(remoteURL, ":") {
		parts := strings.SplitN(remoteURL, ":", 2)
		host := parts[0]
		if host != "github.com" && !strings.HasSuffix(host, "@github.com") {
			return ""
		}
		path = parts[1]
	} else {
		u, err := url.Parse(remoteURL)
		if err != nil {
			return ""
		}
		host := u.Hostname()
		if host != "github.com" {
			return ""
		}
		path = strings.TrimPrefix(u.Path, "/")
	}

	// Trim trailing slash and .git suffix
	path = strings.TrimSuffix(path, "/")
	path = strings.TrimSuffix(path, ".git")

	parts := strings.SplitN(path, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}

	return strings.ToLower(parts[0]) + "/" + strings.ToLower(parts[1])
}

// Badges computes per-repo badges from a Snapshot. Nil-safe on s.
func Badges(s *Snapshot) map[string]RepoBadge {
	result := make(map[string]RepoBadge)
	if s == nil {
		return result
	}

	for _, item := range s.ReviewRequested {
		if item.Repo == "" {
			continue
		}
		b := result[item.Repo]
		b.ReviewRequests++
		result[item.Repo] = b
	}

	for _, item := range s.Authored {
		if item.Repo == "" {
			continue
		}
		b := result[item.Repo]
		b.OpenPRs++
		if item.CI == "FAILURE" || item.CI == "ERROR" {
			b.FailingCI++
		}
		result[item.Repo] = b
	}

	return result
}

// ---------- helpers ----------

func repoName(r *gqlRepo) string {
	if r == nil {
		return ""
	}
	return strings.ToLower(r.NameWithOwner)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func sortByUpdatedDesc(items []WorkItem) {
	sort.Slice(items, func(i, j int) bool {
		return items[i].UpdatedAt.After(items[j].UpdatedAt)
	})
}
