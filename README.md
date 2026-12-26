# libgen

CLI, terminal UI (TUI), and native desktop GUI for searching, inspecting, and downloading files from LibGen+ mirrors.

## Desktop GUI (`libgen-gui`)

Built with [NSGo](https://nsgo.dev) (native GTK 4 on Linux via `purego`, zero CGO required). Features live search with quick format/language filters, a resizable Book Inspector (`Overview`, `Mirrors`, `BibTeX`), a dedicated download manager (progress, speed/ETA, MD5 verification, retry, IPFS fallback, open/reveal file), a live mirror health dashboard, command palette (`Ctrl+K`), native folder picker/clipboard, and automatic light/dark theming.

| Dark Mode — Explore & Inspector | Light Mode — Explore & BibTeX |
| :---: | :---: |
| ![Explore view in dark mode](docs/screenshots/explore-dark.png) | ![Explore view in light mode](docs/screenshots/explore-light.png) |

| Downloads Manager | Mirror Health Dashboard |
| :---: | :---: |
| ![Downloads manager view](docs/screenshots/downloads.png) | ![Mirrors health dashboard view](docs/screenshots/mirrors.png) |

## Install & Build

Requires Go `1.27.5+` (`go.mod`). On Linux, `libgen-gui` loads the GTK 4 runtime library (`libgtk-4-1`) dynamically with no `-dev` headers or CGO needed.

```bash
# CLI & TUI
go install github.com/alexrios/libgen/cmd/libgen@latest
go build -o libgen ./cmd/libgen

# Native Desktop GUI
go install github.com/alexrios/libgen/cmd/libgen-gui@latest
CGO_ENABLED=0 go build -o libgen-gui ./cmd/libgen-gui
```

## Usage

- **CLI**: `libgen --help` or `libgen <command> --help` for commands and flags.
- **TUI**: `libgen tui` (press `?` inside for keybindings).
- **Desktop GUI**: `./libgen-gui [flags] [query]` (same search/filter/mirror flags as `libgen tui`; press `Ctrl+K` for the command palette, `Ctrl+F` to search, `Ctrl+D` to download the selected book).

## Development

```bash
gofmt -l . && go vet ./... && go test -race ./...
```

Reproduce the desktop screenshots (Linux with GTK 4 runtime):

```bash
NSGO_TEST_TARGET=linux go test -tags 'nsgotest,capture_screenshots' -run TestCaptureDesktopScreenshots ./internal/desktop
```

## Notice

Users are responsible for complying with applicable copyright laws. MD5 verification detects transfer corruption only and does not establish provenance or authenticity.
