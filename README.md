# libgen

CLI and terminal UI (TUI) for searching, inspecting, and downloading files from LibGen+ mirrors.

## Install & Build

Requires Go `1.27.4+` (`go.mod`).

```bash
go install github.com/alexrios/libgen/cmd/libgen@latest
# or build locally:
go build -o libgen ./cmd/libgen
```

## Usage

Run `libgen --help` or `libgen <command> --help` for commands and flags. Inside `libgen tui`, press `?` for keybindings.

## Development

```bash
go vet ./... && go test -race ./...
```

## Notice

Users are responsible for complying with applicable copyright laws. MD5 verification detects transfer corruption only and does not establish provenance or authenticity.
