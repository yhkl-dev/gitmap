package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// WorkItem represents a single GitHub work item (PR or issue).
type WorkItem struct {
	Repo           string // "owner/name"
	Number         int
	Title          string
	URL            string
	UpdatedAt      time.Time
	IsDraft        bool
	ReviewDecision string // "" | "APPROVED" | "CHANGES_REQUESTED" | "REVIEW_REQUIRED"
	CI             string // "" | "SUCCESS" | "FAILURE" | "ERROR" | "PENDING" | "EXPECTED"
}

// Snapshot holds all fetched work items grouped by category.
type Snapshot struct {
	ReviewRequested []WorkItem // PRs waiting on my review
	Assigned        []WorkItem // open issues assigned to me
	Authored        []WorkItem // my open PRs
	FetchedAt       time.Time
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
        number title url updatedAt isDraft reviewDecision repository { nameWithOwner }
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
	Number         int            `json:"number"`
	Title          string         `json:"title"`
	URL            string         `json:"url"`
	UpdatedAt      string         `json:"updatedAt"`
	IsDraft        bool           `json:"isDraft"`
	ReviewDecision *string        `json:"reviewDecision"`
	Repository     *gqlRepo       `json:"repository"`
	Commits        *gqlCommitConn `json:"commits"`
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
		FetchedAt: time.Now(),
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
