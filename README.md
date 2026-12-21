# gitmap

> Terminal-based multi-repo manager with vim keybindings — scan local repos, check status at a glance, and act fast.

[中文版](README.zh-CN.md)

<img src="https://img.shields.io/badge/go-1.23%2B-00ADD8?logo=go" alt="Go 1.23+">

---

## Quick Start

### Homebrew (macOS)

```bash
brew install yhkl-dev/tap/gitmap
```

### Go Install

```bash
go install github.com/yhkl-dev/gitmap/cmd/gitmap@latest
```

### Shell Integration & Launch

```bash
# Add to ~/.bashrc / ~/.zshrc
source <(gitmap --shell-init)

# Launch
gmap
```

`gmap` command: launches gitmap. Press `o` on a repo to open it in iTerm and remember its path; quit with `q` — your shell will `cd` there automatically.

---

## Keys

### List View

| Key | Action |
|---|---|
| `j` / `k` / `↓` / `↑` | Move cursor |
| `5j` / `10k` | Move N lines (number prefix) |
| `ctrl+d` / `ctrl+u` | Half-page down/up |
| `ctrl+f` / `ctrl+b` | Full-page down/up |
| `gg` | Jump to top |
| `G` / `5G` | Jump to bottom / line N |
| `v` | Visual mode — select repos |
| `f` / `p` | Fetch / Pull (visual: batch selected) |
| `F` / `P` | Fetch / Pull all repos |
| `⏎` | Detail view |
| `/` | Fuzzy search (repo name / branch) |
| `n` / `N` | Next / Previous match (active filter only) |
| `s` | Cycle sort: default → name → dirty first → folder |
| `space` | Collapse / expand folder (folder sort; `⏎` on folder header) |
| `o` / `O` | Open in iTerm2 tab (macOS) |
| `c` | Open Claude Code in repo |
| `d` | Toggle diff preview (--stat) |
| `r` | Refresh repo list |
| `h` | Contribution heatmap |
| `w` | My Work — review requests, assigned issues, my PRs |
| `q` | Quit |

### Detail View

| Key | Action |
|---|---|
| `j` / `k` | Scroll content |
| `ctrl+d` / `ctrl+u` | Half-page scroll |
| `ctrl+f` / `ctrl+b` | Full-page scroll |
| `gg` / `G` | Scroll to top / bottom |
| `a` | Stash apply |
| `A` | Stash pop |
| `D` | Stash drop |
| `B` | Branch checkout (fuzzy search) |
| `b` | Open PR in browser |
| `d` | Toggle diff (full patch) |
| `o` / `O` | Open in iTerm2 tab |
| `r` | Refresh detail |
| `esc` / `q` | Back to list |

---

## Status Indicators

| Indicator | Meaning |
|---|---|
| `●` (yellow) | Working tree dirty |
| `○` (green) | Working tree clean |
| `⚡` (red) | Merge / rebase / cherry-pick conflict |
| `↑N` | N commits ahead of upstream |
| `↓N` | N commits behind upstream |
| `≡N` | N stashes |
| `?N` | N untracked files |
| `[dirty]` | Uncommitted changes |
| `[conflict]` | Conflict state |

---

## Heatmap

Press `h` from list or detail view to see a contribution heatmap showing commits and lines changed across all repos over the past year. Set `author` in config to filter by email. Data is cached for the day — subsequent visits are instant. Press `r` to force a refresh.

---

## My Work & GitHub Badges

gitmap uses the `gh` CLI (run `gh auth login` once) to make a single GraphQL call that fetches your review requests, assigned issues, and open PRs.

- List view badges: `⚑N` = open PRs requesting your review, `✗N` = your open PRs with failing CI. Matched to local repos by their `origin` GitHub remote.
- Press `w` to open My Work:

| Key | Action |
|---|---|
| `j` / `k` | Move cursor |
| `ctrl+d` / `ctrl+u` | Half-page down/up |
| `g` / `G` | First / last item |
| `f` | Cycle my-PR filter: all → ready → failing → draft → review |
| `⏎` | Open item in browser |
| `r` | Refresh |
| `esc` / `q` | Back to list |

My PRs show `[ready]` when the PR is non-draft, cleanly mergeable, has no pending or rejected review requirement, and no failing or pending checks. Section headers read `N of M` when GitHub reports more results than the first page fetched (30 per section). Data refreshes at startup, on `r`, and after fetch/pull. If `gh` is missing or not authenticated, the rest of gitmap keeps working — My Work shows the error and `r` retries.

---

## Config

Create `~/.config/gitmap/config.yaml`:

```yaml
scan_paths:
  - ~/projects
  - ~/work
  - /mnt/data/repos

auto_fetch: true   # auto fetch all repos on startup

author:                     # filter heatmap to these authors
  - alice@example.com
  - bob@example.com

exclude_repos:     # glob patterns to skip specific repos
  - node_modules
  - vendor-*
  - test-?

folder_aliases:            # short display names for folder sort headers
  ~/Documents/github.com: github
  ~/work: work

folder_order:              # optional custom order for folder sort headers
  - ~/work
  - github
  - ~/projects

heatmap_idle_seconds: 60  # idle seconds before auto-switching to heatmap (default: 60, set 0 to disable)
```

`exclude_repos` supports glob wildcards (`*`, `?`, `[abc]`). Patterns match against repo directory names.

`folder_aliases` maps directory prefixes to display names (longest prefix wins; `~` is expanded; `github/sub` renders as `github/sub/` in folder sort). Folder headers and fuzzy search both use the alias.

`folder_order` puts matching folders and their subfolders first, in list order; entries may be paths (`~` expanded) or `folder_aliases` names. Unlisted folders sort alphabetically after them; repos inside each folder stay sorted by name.

If no config file exists, `~/projects` is scanned by default.

---

## Development

### Prerequisites

- **Go 1.23+** — [download](https://go.dev/dl/)
- Terminal with true color support (iTerm2, Kitty, WezTerm, Windows Terminal, etc.)

### Clone & Build

```bash
git clone git@github.com:yhkl-dev/gitmap.git
cd gitmap

make build   # → ./gitmap
make run     # Build + run
```

### Makefile

```bash
make build          # Build the binary
make run            # Build and run
make test           # Run all tests
make test-race      # Run tests with race detector
make cover          # Coverage report → coverage.html
make lint           # Static analysis (go vet)
make fmt            # Format code
make tidy           # Tidy module deps
make clean          # Remove build artifacts
make install        # Install to $GOPATH/bin
make dev            # Build, test, run (all-in-one)
make release        # Create release with goreleaser
make release-snapshot  # Test release without publishing
make help           # Show all targets
```

### Project Structure

```
gitmap/
├── cmd/gitmap/           # Entry point — Bubble Tea TUI
│   ├── main.go           #   Model, types, wiring, helpers
│   ├── commands.go       #   All tea.Cmd async functions
│   ├── list.go           #   List page: keys, view, fuzzy search
│   ├── detail.go         #   Detail page: keys, scrollable view
│   ├── mywork.go         #   My Work page: keys, view
│   └── list_test.go      #   Tests
├── internal/
│   ├── config/           # YAML config parsing
│   │   ├── config.go
│   │   └── config_test.go
│   ├── git/              # Git operations (go-git + CLI)
│   │   ├── status.go     #   Status, diff, stash, branch, remote
│   │   ├── cache.go      #   Status cache (stat fingerprint + TTL)
│   │   ├── status_test.go
│   │   └── cache_test.go
│   ├── scanner/          # Recursive .git discovery
│   │   ├── scanner.go
│   │   └── scanner_test.go
│   └── github/           # GitHub work items via gh CLI (GraphQL)
│       ├── work.go
│       └── work_test.go
├── .github/workflows/    # CI: goreleaser on tag push
├── .goreleaser.yml       # Multi-platform release config
├── Makefile
├── go.mod
└── README.md
```

### Tech Stack

| Layer | Library |
|---|---|
| TUI framework | [Bubble Tea](https://github.com/charmbracelet/bubbletea) |
| Styling | [Lip Gloss](https://github.com/charmbracelet/lipgloss) |
| Git parsing | [go-git](https://github.com/go-git/go-git) v5 (pure Go) |
| Git CLI | `git` binary (fetch, pull, stash, diff, checkout) |
| Config | `gopkg.in/yaml.v3` |

---

## License

MIT
