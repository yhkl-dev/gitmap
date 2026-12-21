# gitmap

> 基于终端的 Vim 键位多仓库管理器 — 扫描本地仓库，一目了然查看状态，快速操作。

[English](README.md)

<img src="https://img.shields.io/badge/go-1.23%2B-00ADD8?logo=go" alt="Go 1.23+">

---

## 快速开始

### Homebrew (macOS)

```bash
brew install yhkl-dev/tap/gitmap
```

### Go 安装

```bash
go install github.com/yhkl-dev/gitmap/cmd/gitmap@latest
```

### Shell 集成与启动

```bash
# 添加到 ~/.bashrc / ~/.zshrc
source <(gitmap --shell-init)

# 启动
gmap
```

`gmap` 命令：启动 gitmap。在仓库上按 `o` 在 iTerm 打开并记住路径，按 `q` 退出后 — shell 自动 `cd` 到该目录。

---

## 键位

### 列表视图

| 键位 | 操作 |
|---|---|
| `j` / `k` / `↓` / `↑` | 移动光标 |
| `5j` / `10k` | 移动 N 行 (数字前缀) |
| `ctrl+d` / `ctrl+u` | 半页上下 |
| `ctrl+f` / `ctrl+b` | 整页上下 |
| `gg` | 跳到顶部 |
| `G` / `5G` | 跳到底部 / 第 N 行 |
| `v` | 可视模式 — 多选仓库 |
| `f` / `p` | 拉取 (可视模式：批量) |
| `F` / `P` | 拉取全部仓库 |
| `⏎` | 进入详情 |
| `/` | 模糊搜索 (仓库名 / 分支) |
| `n` / `N` | 下一个 / 上一个匹配 (仅活跃筛选) |
| `s` | 切换排序：默认 → 名称 → 脏优先 → 按文件夹 |
| `space` | 折叠 / 展开文件夹（按文件夹排序时；在段头上按 `⏎` 也可） |
| `o` / `O` | 在 iTerm2 新标签打开 (macOS) |
| `c` | 在仓库中启动 Claude Code |
| `d` | 切换 diff 预览 (--stat) |
| `r` | 刷新仓库列表 |
| `h` | 贡献热力图 |
| `w` | My Work — 待我评审、指派给我的 issue、我的 PR |
| `q` | 退出 |

### 详情视图

| 键位 | 操作 |
|---|---|
| `j` / `k` | 滚动内容 |
| `ctrl+d` / `ctrl+u` | 半页滚动 |
| `ctrl+f` / `ctrl+b` | 整页滚动 |
| `gg` / `G` | 滚到顶部 / 底部 |
| `a` | 应用最近 stash |
| `A` | 弹出最近 stash |
| `D` | 删除最近 stash |
| `B` | 分支切换 (模糊搜索) |
| `b` | 浏览器打开 PR |
| `d` | 切换 diff (完整补丁) |
| `o` / `O` | 在 iTerm2 新标签打开 |
| `r` | 刷新详情 |
| `esc` / `q` | 返回列表 |

---

## 状态指示

| 指示 | 含义 |
|---|---|
| `●` (黄色) | 工作区有改动 |
| `○` (绿色) | 工作区干净 |
| `⚡` (红色) | 合并 / 变基冲突 |
| `↑N` | 领先远程 N 个提交 |
| `↓N` | 落后远程 N 个提交 |
| `≡N` | N 个储藏 |
| `?N` | N 个未跟踪文件 |
| `[dirty]` | 未提交的修改 |
| `[conflict]` | 冲突状态 |

---

## 热力图

在列表或详情页按 `h` 查看贡献热力图，展示所有仓库过去一年的提交量和代码行变更。配置 `author` 可按邮箱过滤提交。数据按天缓存 — 同一天内再次进入即时显示。按 `r` 强制刷新。

---

## My Work 与 GitHub 徽章

gitmap 通过 `gh` CLI（执行一次 `gh auth login` 即可）发一条 GraphQL 查询，获取待你评审的 PR、指派给你的 issue 和你的 open PR。

- 列表徽章：`⚑N` = 待你评审的 PR 数，`✗N` = 你名下 CI 失败的 PR 数。按 `origin` 的 GitHub 远程地址匹配本地仓库。
- 按 `w` 进入 My Work：

| 键位 | 操作 |
|---|---|
| `j` / `k` | 移动光标 |
| `ctrl+d` / `ctrl+u` | 半页上下 |
| `g` / `G` | 第一项 / 最后一项 |
| `f` | 循环切换我的 PR 过滤：all → ready → failing → draft → review |
| `⏎` | 浏览器打开 |
| `r` | 刷新 |
| `esc` / `q` | 返回列表 |

我的 PR 满足「非 draft、可干净合并、没有待处理或被拒的评审要求、没有失败或等待中的检查」时标 `[ready]`。GitHub 返回结果多于首页抓取数（每段 30 条）时，段标题显示 `N of M`。数据在启动、按 `r`、fetch/pull 后刷新。`gh` 未安装或未登录时 gitmap 其余功能照常，My Work 显示错误，按 `r` 重试。

---

## 配置

创建 `~/.config/gitmap/config.yaml`：

```yaml
scan_paths:
  - ~/projects
  - ~/work
  - /mnt/data/repos

auto_fetch: true   # 启动时自动 fetch

author:                     # 只统计这些作者的提交
  - alice@example.com
  - bob@example.com

exclude_repos:     # glob 模式跳过特定仓库
  - node_modules
  - vendor-*
  - test-?

folder_aliases:            # folder 排序组头的短名称
  ~/Documents/github.com: github
  ~/work: work

folder_order:              # 自定义 folder 排序组顺序
  - ~/work
  - github
  - ~/projects
```

`exclude_repos` 支持 glob 通配符（`*`、`?`、`[abc]`），匹配仓库目录名。

`folder_aliases` 把目录前缀映射为显示别名（最长前缀优先；支持 `~` 展开；别名下的子目录显示为 `github/sub/`）。folder 组头和模糊搜索都会使用别名。

`folder_order` 按列表顺序优先显示匹配的目录及其子目录；条目可以是路径（支持 `~`）或 `folder_aliases` 别名。未列出的目录按字母排在其后；组内仓库仍按名称排序。

未配置时默认扫描 `~/projects`。

---

## 开发

### 环境

- **Go 1.23+** — [下载](https://go.dev/dl/)
- 支持真彩色的终端（iTerm2、Kitty、WezTerm、Windows Terminal 等）

### 克隆构建

```bash
git clone git@github.com:yhkl-dev/gitmap.git
cd gitmap

make build   # → ./gitmap
make run     # 构建并运行
```

### Makefile

```bash
make build          # 构建二进制文件
make run            # 构建并运行
make test           # 运行所有测试
make test-race      # 带竞态检测运行测试
make cover          # 覆盖率报告 → coverage.html
make lint           # 静态分析 (go vet)
make fmt            # 格式化代码
make tidy           # 整理模块依赖
make clean          # 删除构建产物
make install        # 安装到 $GOPATH/bin
make dev            # 构建、测试、运行 (一键)
make release        # 使用 goreleaser 创建发布
make release-snapshot  # 测试发布（不实际发布）
make help           # 显示所有目标
```

### 项目结构

```
gitmap/
├── cmd/gitmap/           # 入口 — Bubble Tea TUI
│   ├── main.go           #   模型、类型、组装、辅助函数
│   ├── commands.go       #   所有 tea.Cmd 异步函数
│   ├── list.go           #   列表页：键位、视图、模糊搜索
│   ├── detail.go         #   详情页：键位、可滚动视图
│   ├── mywork.go         #   My Work 页：键位、视图
│   └── list_test.go      #   测试
├── internal/
│   ├── config/           # YAML 配置解析
│   │   ├── config.go
│   │   └── config_test.go
│   ├── git/              # Git 操作 (go-git + CLI)
│   │   ├── status.go     #   状态、diff、stash、分支、远程
│   │   ├── cache.go      #   状态缓存（stat 指纹 + TTL）
│   │   ├── status_test.go
│   │   └── cache_test.go
│   ├── scanner/          # 递归 .git 发现
│   │   ├── scanner.go
│   │   └── scanner_test.go
│   └── github/           # 通过 gh CLI (GraphQL) 获取 GitHub 工作项
│       ├── work.go
│       └── work_test.go
├── .github/workflows/    # CI: 标签推送触发 goreleaser
├── .goreleaser.yml       # 多平台发布配置
├── Makefile
├── go.mod
└── README.md
```

### 技术栈

| 层 | 库 |
|---|---|
| TUI 框架 | [Bubble Tea](https://github.com/charmbracelet/bubbletea) |
| 样式 | [Lip Gloss](https://github.com/charmbracelet/lipgloss) |
| Git 解析 | [go-git](https://github.com/go-git/go-git) v5 (纯 Go) |
| Git CLI | `git` 命令 (fetch, pull, stash, diff, checkout) |
| 配置 | `gopkg.in/yaml.v3` |

---

## License

MIT
