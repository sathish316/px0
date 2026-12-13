<picture>
  <source media="(prefers-color-scheme: dark)" srcset="https://px0.ai/logo/px0-logo-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="https://px0.ai/logo/px0-logo-light.png">
  <img alt="px0" src="https://px0.ai/logo/px0-logo-dark.png" width="120">
</picture>

---

px0 is an IDE built for reviewing AI-generated code, optimized for speed. It turns your browser into a zero-latency console with native Git and GitHub integrations, instant search across massive codebases, and seamless handoff to local AI coding harnesses.

As AI agents author more code directly from the terminal, engineering productivity is no longer constrained by how fast you type - it is constrained by how fast you can review, navigate, and verify changes. px0 replaces heavy, multi-gigabyte editing suites with an instant, distraction-free environment built specifically for this review loop.

- < 1 ms cold start
- ~20–30 MB server daemon RAM (~100–180 MB total with browser tab, vs. VS Code's ~1,440 MB)
- Single static Go binary with zero runtime dependencies (no Electron, no Node, no CGO)
- ~280 languages tokenized natively via Chroma

See full performance benchmarks and comparisons at [px0.ai/benchmarks](https://px0.ai/benchmarks).

## Features

- GitHub PR reviews & Git panel: Review pull requests directly (`px0 <pr-url>`), inspect scoped merge-base diffs, draft inline review comments, expand recent commits to browse what each one changed, and stage, commit, or push from the browser.
- PRGrok: browse your project's GitHub or Bitbucket pull requests and have a coding harness explain one hunk by hunk, with diagrams and a spoken walkthrough (Kokoro, in the browser). Explanations are saved, so revisiting a file is instant.
- CommitGrok: the same for your local git history, with a branch picker and the merge graph; explanations are saved per commit.
- CodeGrok: explain the open file inline in the editor, element by element, with diagrams and a spoken walkthrough; notes are saved per file content.
- CodeWiki: one click opens an agent thread with the CodeWiki prompt ready; choose a harness and model and it writes a linked Markdown wiki of the project into `.codewiki/`.
- Unpushed commit review: Read the commits your branch is ahead of its tracking branch by, one file diff at a time, before you push them.
- AI coding harness integration: Dispatch edits directly to Claude Code, Gemini CLI, Cursor Agent, Antigravity, OpenCode, Codex, Aider, or Goose with live reloading.
- Fast navigation: Fuzzy file search, symbol outline, and workspace regex search in milliseconds.
- Remote-first: Run on any remote server, VM, or container and browse locally without SSH key setups or remote daemons.
- Virtual rendering: Opens 400,000-line files smoothly by mounting only visible rows; frees memory back to the OS after 15 seconds of inactivity.
- Rich code viewer: 14 built-in themes, rendered Markdown with Mermaid diagrams, CSV/TSV table view, image inspector, and optional zero-config LSP for Go-to-Definition and hover.

## Installation

Quick install (macOS, Linux, BSD):

```bash
curl -fsSL https://px0.ai/install.sh | sh
```

Build from source (requires Go 1.25+ and Node.js or Bun):

```bash
git clone --recurse-submodules https://github.com/sathish316/px0.git
cd px0
make build      # fetches the framework/ submodule first if it is missing
install -d ~/.local/bin && install px0 ~/.local/bin/
```

To update an existing installation:

```bash
px0 --update
```

## Usage

```bash
# Inspect current directory
px0

# Inspect a specific directory or file
px0 ~/workspace/project
px0 main.go:42

# Review a GitHub pull request
px0 https://github.com/owner/repo/pull/123

# Remote or headless server mode
px0 -host 0.0.0.0 -port 7777 ~/workspace

# Behind a reverse proxy under a subpath
px0 -base-path /rev-123/ -host 0.0.0.0 -port 7777 ~/workspace
```

When px0 binds to `0.0.0.0`, it prints a `network` URL for every unique
non-loopback IPv4 address on the machine, using the port selected by the
listener:

```text
  url:        http://0.0.0.0:7777
  network:    http://10.0.0.15:7777
  network:    http://192.168.1.42:7777
```

Open the address that is reachable from your local machine. The list can
include LAN, VPN, and container-network addresses, depending on the remote
host's interfaces.

Access securely over Tailscale, WireGuard, reverse proxy, or Cloudflare Tunnel
with zero remote setup overhead and strict read-only sandboxing
(path traversal protection & DNS rebinding checks).

## Development

```bash
git clone --recurse-submodules https://github.com/sathish316/px0.git
cd px0

# Run tests
make test
make test-framework   # the agent delegation framework's own tests

# Live frontend development (serves web/ assets directly from disk)
go run . -dev .

# Build binary
make build
```

### Agent delegation framework

Everything px0 hands to a coding harness (inline and batch edits, threads,
Commit with AI, PRGrok, CommitGrok) runs on
[agent_delegation_framework](framework/agent_delegation_framework/go/README.md),
a Go module in [AgentApps framework v2](https://github.com/sathish316/agentapps_framework_v2).
It is the `framework/` git submodule, which follows v2's `develop-duet` branch,
and `go.mod` points at it with a `replace`. px0 stays one static binary with no
Node runtime.

- `harness`: detects and runs the harness CLIs (was `internal/harness`).
- `delegate`: background jobs with line-range claims, cancel and timeouts.
- `session`: one process per thread turn, resuming the harness's own session.
- `stream`: stream-json parsing for claude, agy and gemini.
- `changes`: which files a job touched, from `git status`.

After pulling, run `git submodule update --init` (or `make framework`) if
`framework/` is empty. To move to the framework's latest develop-duet:
`git submodule update --remote framework`. CI needs a `FRAMEWORK_V2_TOKEN`
secret with read access to the framework repo while it is private.

### Try it on dummy data

Run every agent feature offline, with no account, network or real model:

```bash
make dummy         # px0 on a dummy workspace at http://127.0.0.1:7788
make dummy-check   # the same, plus a smoke test of every agent feature
```

`scripts/dummy.sh` builds a small Go repo with two commits and a
`github.com/dummy-org/greeter` origin under `.dummy/`, puts the framework's
dummy harness first on `PATH` as `claude` (answering from
[dummy-data/harness-script.json](dummy-data/harness-script.json)), and a fake
`gh` that serves PR #7 from [dummy-data/gh](dummy-data/gh). Your own px0 settings
are untouched: `HOME`, config and cache all live in `.dummy/`. The check
(`dummy-data/check.py`) drives an inline edit, a two-turn thread that resumes
its session, Commit with AI, PRGrok (list, load, explain, visual, narrate) and
CommitGrok explain, and fails on the first thing that does not work.

### Launchpad

px0 registers itself with the shared
[Launchpad](framework/bundled_apps/launchpad/README.md) from framework v2.
`scripts/px0-launchpad.sh [workspace]` starts px0 in the background on
`PX0_PORT` (default 7777) and registers [launchpad.yml](launchpad.yml) with its
port and pid; Launchpad's Start button runs the same script and Stop ends px0.
`make dummy` registers its run as a separate "px0 (dummy)" card. Registering
needs Node; without it px0 still starts and prints a note. When Launchpad is
not running, registration saves the card and Launchpad shows it on its next start.

## Benchmarks

```bash
# Clone the benchmark corpus (~3 GB: Linux, Kubernetes, TypeScript, etc.)
./benchmark.sh --clone

# Run benchmarks across the corpus
./benchmark.sh

# Compare px0 directly against VS Code on the current workspace
./benchmark.sh --vscode .

# Profile memory lifecycle (index, search, idle memory release)
./benchmark.sh --memory bench-repos/linux
```

> **Architecture & Memory Accounting**: px0 separates the lightweight native Go daemon from the browser-rendered UI. The Go server consumes ~20–30 MB resident RAM (RSS). The active browser tab allocates ~80–150 MB for DOM nodes, V8 JS runtime, and GPU compositing. Combined, the total local memory footprint is ~100–180 MB (~85–90% lighter than Electron IDEs like VS Code at ~1,440 MB, which bundle dedicated Chromium and Node runtimes). In remote or container environments (`px0 -host 0.0.0.0`), the remote host pays strictly the ~20–30 MB server cost. See [BENCHMARKS.md](BENCHMARKS.md) for full methodology and breakdowns.

## Documentation

- [Docs](https://px0.ai/docs)
- [Benchmarks](https://px0.ai/#bench)
- [Blog](https://px0.ai/blog)
- [Changelog](https://px0.ai/changelog)
- [Partners](https://px0.ai/design-partners)

## Design Partners

When AI coding agents generate large diffs across repositories every day, code authoring is no longer the bottleneck. Verification and review are.

We are looking for engineering teams (10+ engineers or teams running active agent workflows) as design partners. Partners receive direct Slack Connect access to the core team, rapid turnaround on custom harness integrations, and direct input on the roadmap.

Learn more on the [Design Partners page](https://px0.ai/design-partners).

## License

[MIT License](LICENSE) © Arpit Bhayani
