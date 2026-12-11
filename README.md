# chrome-tab-cleaner

[![CI](https://github.com/smford/chrome-tab-cleaner/actions/workflows/ci.yml/badge.svg)](https://github.com/smford/chrome-tab-cleaner/actions/workflows/ci.yml)
[![SAST](https://github.com/smford/chrome-tab-cleaner/actions/workflows/sast.yml/badge.svg)](https://github.com/smford/chrome-tab-cleaner/actions/workflows/sast.yml)
[![DAST](https://github.com/smford/chrome-tab-cleaner/actions/workflows/dast.yml/badge.svg)](https://github.com/smford/chrome-tab-cleaner/actions/workflows/dast.yml)
[![Release](https://img.shields.io/github/v/release/smford/chrome-tab-cleaner?color=blue&logo=github)](https://github.com/smford/chrome-tab-cleaner/releases/latest)
[![Homebrew](https://img.shields.io/badge/homebrew-smford%2Ftap-orange.svg?logo=homebrew)](https://github.com/smford/homebrew-tap)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

> **Tame Chrome Tab Sprawl:** A high-performance terminal user interface (TUI) for macOS to quickly inspect all open Google Chrome tabs across windows and profiles, spot tabs consuming excessive Memory or CPU, live-search and filter, and instantly bring tabs to the front or close them.

> [!IMPORTANT]
> **Interactive TUI: macOS Only.** The regular interface relies on native macOS Apple Events (AppleScript) and Accessibility APIs (`AXRaise`, System Events) to enumerate tabs, read Chrome's Task Manager, raise windows, and close tabs without requiring external browser extensions. The interactive interface is not compatible with Linux or Windows. The experimental [read-only CDP snapshot](#read-only-cdp-snapshot-experimental) does not use these APIs.

Visit the [GitHub Pages Site](https://smford.github.io/chrome-tab-cleaner/) for live interactive documentation and installation guides.

---

## The Problem It Solves

Modern web workflows inevitably lead to **tab sprawl**: dozens (or hundreds) of tabs scattered across multiple windows, eating gigabytes of system RAM, draining laptop batteries, and making it nearly impossible to find what you were working on.

While Chrome includes a built-in Task Manager, it is buried behind menus and disconnected from everyday navigation. Finding which specific tab is running a heavy script or where a duplicate URL is hiding takes excessive effort.

**`chrome-tab-cleaner` gives you a focused, keyboard-driven command center right in your terminal:**
- **Pinpoint Resource Hogs**: Automatically correlates tab titles and URLs with live Chrome Task Manager memory footprints (MB/GB), CPU percentages, and native macOS Energy Impact scores.
- **Search & Find in Milliseconds**: Type `/` to live fuzzy-filter across hundreds of tab titles and URLs simultaneously.
- **Effortless Tab Navigation & Focus**: Highlight any tab and press `Enter` to switch directly to it and bring its parent window to the front.
- **Reclaim Memory Instantly**: Hit `x` to terminate resource-heavy or duplicate tabs directly without hunting down windows.
- **Lightning Fast**: Discovers and indexes 400+ tabs across profiles in ~0.8s using batch Apple Events.

---

## Visual Showcase

### 1. Memory Sort & Resource Overview
Inspect all open tabs across profiles, sorted by memory footprint (`m`):

![Memory Sort Overview](docs/images/01-tui-overview-memory.svg)

### 2. Live Search & Title / URL Filtering (`/`)
Instant interactive filtering across tab titles and destination URLs as you type:

![Live Search and Filtering](docs/images/02-search-filter.svg)

### 3. Spot CPU Spikes & Battery-Draining Tabs (`c`)
Sort tabs by processor utilization (`c`) to immediately isolate background runaway scripts or WebGL loads:

![CPU Sort and Alerts](docs/images/03-cpu-sort-alert.svg)

### 4. Switch Focus (`Enter`) & Reclaim Memory (`x`)
Switch to the target tab and raise its window in macOS, or close tabs directly from the terminal:

![Instant Close Action](docs/images/04-close-action.svg)

---

## Installation

### Homebrew (Recommended)

```bash
brew install smford/tap/chrome-tab-cleaner
```

### Pre-built Binaries (macOS / OS X)

Download pre-compiled hermetic binaries for macOS (Apple Silicon & Intel) from the [GitHub Releases](https://github.com/smford/chrome-tab-cleaner/releases/latest) page.

```bash
# macOS Apple Silicon (M1/M2/M3/M4)
curl -sSL "https://github.com/smford/chrome-tab-cleaner/releases/download/v0.1.0/chrome-tab-cleaner_0.1.0_darwin_arm64.tar.gz" | tar -xz
sudo mv chrome-tab-cleaner /usr/local/bin/

# macOS Intel
curl -sSL "https://github.com/smford/chrome-tab-cleaner/releases/download/v0.1.0/chrome-tab-cleaner_0.1.0_darwin_amd64.tar.gz" | tar -xz
sudo mv chrome-tab-cleaner /usr/local/bin/
```

### Go Toolchain

```bash
go install github.com/smford/chrome-tab-cleaner/cmd/chrome-tab-cleaner@latest
```

---

## Keyboard Shortcuts

| Key | Action | Description |
|:---:|:---|:---|
| `↑` / `↓` or `k` / `j` | **Navigate** | Move cursor up and down through the tab list |
| `Enter` | **Focus Tab** | Switch to the tab and raise its parent window via native macOS APIs |
| `m` | **Sort Memory** | Sort all tabs in descending order of memory footprint (MB/GB) |
| `c` | **Sort CPU** | Sort all tabs in descending order of live CPU percentage |
| `e` | **Sort Energy** | Sort all tabs in descending order of macOS Energy Impact score |
| `t` | **Sort Title** | Sort tabs alphabetically by web page title |
| `/` | **Search / Filter** | Live fuzzy filter by title or URL (press `Enter` or `Esc` to return to table) |
| `x` | **Close Tab** | Terminate the highlighted tab directly and reclaim memory |
| `r` | **Refresh** | Re-scan Chrome windows and pull fresh Task Manager metrics |
| `q` | **Quit** | Exit `chrome-tab-cleaner` |

---

## Read-only CDP snapshot (experimental)

When you own or administer a running Chrome browser, you can collect page-level CDP
metrics without opening the native Task Manager. Supply its **browser-level** WebSocket
endpoint in the private environment variable `CHROME_TAB_CDP_URL`; the value is not
accepted as a positional argument. Local `ws://` loopback endpoints and remote
authenticated `wss://` endpoints are supported; certificate verification is unchanged.

```bash
chrome-tab-cleaner --cdp-snapshot
```

This mode returns JSON with page titles and redacted URLs, used JS heap bytes, DOM
node counts, layout counts and task duration in seconds. It temporarily attaches
to each page to read those metrics and then detaches and closes its own connection.
It does not navigate, focus or close tabs, create pages, or terminate Chrome.
These CDP metrics are not OS-level memory, CPU percentages, energy scores or
exact renderer PIDs; values may reflect shared renderer activity. Missing metrics
are null, and an incomplete snapshot sets `complete: false` with exit status 1.
The snapshot is bounded to 30 seconds.

Keep the endpoint private, and treat the report as private browsing data
even though URL user information, queries and fragments are omitted. This mode
does not invoke AppleScript; the regular interactive TUI still has the macOS requirements below.
See the [CDP snapshot guide](https://smford.github.io/chrome-tab-cleaner/#cdp-snapshot)
for a separate-browser example.

---

## System Requirements & OS Compatibility

- **Operating System**: **macOS / OS X only** (macOS 12 Monterey, 13 Ventura, 14 Sonoma, 15 Sequoia+; Apple Silicon & Intel architectures). *Linux and Windows are not supported.*
- **Browser**: **Google Chrome** (running with at least one window open).
- **Permissions**: Ensure your terminal emulator (Terminal.app, iTerm2, Alacritty, Ghostty, Kitty) has Accessibility permissions under:
  **System Settings > Privacy & Security > Accessibility**
  This allows the tool to query Chrome's Task Manager table and raise windows (`AXRaise`).

---

## Building & Developing Locally

```bash
# Compile binary
make build

# Launch application
./bin/chrome-tab-cleaner

# Run tests and linter
make test
make lint

# Run pre-commit hooks
make pre-commit
```
