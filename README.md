# libgen

A Go command-line client and terminal user interface (TUI) for searching, inspecting metadata and citations for, and downloading files from [LibGen+](https://libgen.li) mirrors.

> [!NOTE]
> LibGen+ (`libgen.li` and its sibling domains) is a web catalog indexed over HTML pages rather than a versioned API. See [Known Limitations and Operational Notes](#known-limitations-and-operational-notes) and [Legal and Trust Notice](#legal-and-trust-notice) before relying on it in scripts or workflows.

## Prerequisites and Installation

- **Go toolchain**: Go `1.27.4` or later (per `go.mod`).
- **Linux clipboard (optional, TUI only)**: `xclip` or `xsel` on X11/XWayland for copying BibTeX (`b`) or download URLs (`u`). On headless or native Wayland setups without X11 clipboard tools, `b` saves `<md5>.bib` to the output directory and `u` displays the URL in a warning toast.

Install directly from the module path into your Go bin directory (`$GOBIN`, or `$GOPATH/bin` when `$GOBIN` is unset):

```bash
go install github.com/alexrios/libgen/cmd/libgen@latest
```

Ensure that directory is on your `$PATH` (for example, `export PATH="$(go env GOPATH)/bin:$PATH"`), or clone and build locally:

```bash
git clone https://github.com/alexrios/libgen.git
cd libgen
go build -o libgen ./cmd/libgen
```

If you build locally without installing onto `$PATH`, invoke the binary as `./libgen` instead of `libgen`.

## Commands Overview

`libgen` supports three search workflows plus direct download, metadata inspection, and mirror checks. Run `libgen --help` or `libgen <command> --help` for the authoritative runtime flag reference.

| Command | Aliases | Purpose |
| --- | --- | --- |
| `libgen tui [flags] [query]` | `ui` | Full-screen multi-pane terminal UI with async download queue, detail tabs, filter modal, and mirror health checker. |
| `libgen search [flags] <query>` | `s`, or bare `libgen <query>` | Non-interactive tabular or JSON search output for scripts and quick terminal lookups. Add `-i` to open the line-oriented browser. |
| `libgen browse [flags] [query]` | `b` | Line-oriented interactive prompt (`search -i`) for low-overhead terminals, SSH sessions, or piping workflows. |
| `libgen download [flags] <md5-or-url>...` | `dl`, `get` | Download one or more files by 32-character hex MD5 hash (or LibGen URL containing one), or print resolved URLs. |
| `libgen info [flags] <md5-or-url>` | `show` | Inspect bibliographic metadata, file hashes, mirror links, and BibTeX (bibliography citation format) for a file. |
| `libgen mirrors [flags]` | `mirror` | List built-in LibGen+ mirrors and optionally probe live availability and latency. |
| `libgen version` | `-v`, `--version` | Print the CLI version (`0.1.0`). |
| `libgen help` | `-h`, `--help` | Print root usage help. |

### Choosing a Mode: `tui` vs. `browse` vs. `search`

- Use **`tui`** when you want an interactive dashboard with split Results/Detail panes, background downloads, live filter/sort toggling, and mouse support.
- Use **`browse`** (equivalent to `search -i`) when you want a lightweight line-oriented prompt without full-screen alternate-buffer rendering.
- Use **`search`** (or bare `libgen <query>`) for one-shot terminal tables or machine-readable `--json` output.

## Global Flags and Environment Variables

Global flags are accepted both before and after the subcommand name (for example, `libgen --mirror https://libgen.bz search "moby dick"` or `libgen search "moby dick" --mirror https://libgen.bz`).

| Flag | Env Var | Default | Description |
| --- | --- | --- | --- |
| `--mirror URL` | `LIBGEN_MIRROR` | `https://libgen.li` | Base URL of the LibGen+ mirror. `https://` is prepended if no scheme is given. Flag takes precedence over `LIBGEN_MIRROR`. |
| `--timeout DUR` | — | `30s` | HTTP timeout in Go duration syntax (e.g., `15s`, `1m`) for HTML search/info requests and response headers. Does not cap streaming download body duration. |
| `--no-color` | `NO_COLOR` | `false` | Disable ANSI color output. Colors are also suppressed automatically when stdout is not a TTY (interactive terminal), or whenever `NO_COLOR` is non-empty. |

Standard Go proxy environment variables (`HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY`) are respected automatically.

**Exit codes**: `0` on success, `1` on error, `130` when interrupted via `SIGINT` or `SIGTERM`.

## Usage

### Full-Screen TUI (`tui` / `ui`)

Launch with no query to open the Welcome screen (with quick-start sample queries bound to `1`–`4`), or pass an initial query and search flags (both `tui` and its alias `ui` accept the same arguments):

```bash
# Launch TUI with Welcome quick-start screen
libgen tui

# Launch directly into a filtered search (note trailing '/' on output directory)
libgen tui "moby dick" --ext epub,pdf --topics books,fiction -o ~/Books/
libgen ui "pride and prejudice" --limit 50
```

Supported startup flags: `-o`/`--output`, `--topics`, `--columns`, `--ext`, `--lang`, `--sort`, `--order`, `--limit`, `--google-mode`, plus global flags (`--mirror`, `--timeout`, `--no-color`). Unlike `search`, `tui` rejects invalid `--order` or `--limit` values with an error instead of falling back to defaults.

Press `?` inside the TUI at any time for the built-in Help overlay (the authoritative runtime shortcut reference). Core keybindings:

| Keys | Scope | Action |
| --- | --- | --- |
| `1`, `2`, `3`, `4` | Welcome screen | Run sample public-domain/open queries (`moby dick`, `pride and prejudice`, `meditations marcus aurelius`, `sicp`). |
| `/` | Global | Focus search bar (`Enter` searches, `Esc` cancels and restores previous query, `Tab` exits without reverting text, `Ctrl+U` clears). |
| `j`, `k`, `↑`, `↓` | Results, Detail, Downloads | Move selection or scroll Detail pane. |
| `g`, `G`, `Home`, `End` | Results, Detail | Jump to top or bottom. |
| `PgUp`, `PgDn`, `Ctrl+U`, `Ctrl+D` | Results, Detail | Scroll up or down (half-page in Results, 8 lines in Detail). |
| `n`, `p`, `→`, `←`, `]`, `[` | Results | Next or previous results page. |
| `Enter`, `i` | Results / Detail | Focus Detail pane from Results; when Detail is focused, `i` cycles sub-tabs (`1`/`2`/`3` or `[`/`]` switch Overview, Mirrors & Hashes, and BibTeX). |
| `Tab`, `Shift+Tab` | Global | Cycle pane focus between Results, Detail, and open Downloads drawer. |
| `d` | Results, Detail | Start asynchronous download of the selected file (live progress, retry/IPFS fallback, MD5 check; never overwrites existing files). |
| `D` | Global | Toggle Downloads drawer (shows a toast if no downloads have been started). |
| `x` | Downloads drawer | Cancel an active download, or dismiss a finished, failed, or canceled entry. |
| `r` | Context-sensitive | Refresh search (Results), force-refresh metadata (Detail), retry failed or canceled download (Downloads drawer), or re-probe mirrors (Mirrors modal). |
| `b` | Results, Detail | Copy BibTeX citation to clipboard, or save `<md5>.bib` in the output directory if clipboard access fails. |
| `u` | Results, Detail | Copy direct download URL to clipboard, or display the URL in a warning toast if clipboard access fails. |
| `f` | Global | Open Filters modal (`Tab`/`Shift+Tab`/`j`/`k`/`↑`/`↓` sections, `h`/`l`/`←`/`→` values, `Space` toggle, `Enter` apply, `Ctrl+R` reset, `Esc`/`f`/`q` close). |
| `s`, `S` | Results | Cycle server-side sort field (`s`) or toggle `asc`/`desc` order (`S`). |
| `e`, `c` | Results | Quick-cycle client-side extension filter (`all -> pdf -> epub -> djvu`, where DjVu is a scanned-document format) (`e`), or clear all filters (`c`). |
| `m` | Global | Open Mirror Switcher and latency check modal (`j`/`k`/`↑`/`↓` select, `Enter` switch, `r` re-probe, `Esc`/`m`/`q` close). |
| `?` | Global | Toggle Help overlay. |
| `Esc` | Global | Step back: close modal -> exit search bar -> return to Results -> clear client-side `ext`/`lang` filters -> cancel in-flight search. |
| `q` | Global | Quit (prompts once for confirmation if downloads are active). |
| `Ctrl+C` | Global | Force-quit immediately without prompting, canceling all active downloads, searches, and mirror probes. |

**Mouse support**: Scroll wheel navigates Results, Detail, and Downloads panes. Left-click focuses the Search bar (row 1), opens the Filters modal (row 2 filter strip), selects Results or Downloads rows, and switches Detail sub-tabs.

### Non-Interactive Search (`search` / `s`)

```bash
# Shorthand omits "search"
libgen "moby dick"

# Filter by topic, format, language, and sort order
libgen search "meditations marcus aurelius" --topics books,fiction --ext pdf,epub --lang english --sort year --order desc --limit 50

# Machine-readable JSON output (overrides -i if both are passed)
libgen search "sicp" --json
```

Primary search flags (run `libgen search --help` for full descriptions):

| Flag | Default | Valid Values / Notes |
| --- | --- | --- |
| `--topics` | all | Server-side CSV: `l`/`books`/`libgen`/`nonfiction`, `f`/`fiction`, `c`/`comics`, `a`/`articles`/`scimag`/`science`, `m`/`magazines`, `r`/`rus`/`russian`, `s`/`standards`. |
| `--columns` | all | Server-side CSV: `t`/`title`, `a`/`author`, `s`/`series`, `y`/`year`, `p`/`publisher`, `i`/`isbn`. |
| `--sort` | relevance | Server-side field: `id`/`f_id`, `time`/`added`/`time_added`, `title`, `series`, `author`, `publisher`, `year`, `size`/`filesize`, `ext`/`extension`. |
| `--order` | `desc` | Server-side sort direction: `asc` or `desc`. |
| `--limit` | `25` | Results per page: `25`, `50`, or `100`. |
| `--page` | `1` | Results page number (`search`/`browse` only). |
| `--filesuns` | `all` | Server-side collection filter (`search`/`browse` only): `all`, `sort` (cataloged/sorted files), or `unsort` (unsorted uploads). |
| `--google-mode` | `false` | Enables LibGen+ `gmode=on` query syntax (phrase/boolean matching handled upstream by LibGen+). |
| `--ext` | — | **Client-side** CSV exact match (case-insensitive) on file extension (e.g., `pdf,epub`). |
| `--lang` | — | **Client-side** case-insensitive substring match on language (e.g., `english`). |
| `-i`, `--interactive` | `false` | Launch line-oriented interactive mode (same as `libgen browse`). |
| `-o`, `--output` | `.` | Output directory for interactive downloads (see [Output Paths and Overwrite Rules](#output-paths-and-overwrite-rules)). |
| `--json` | `false` | Emit JSON output (`search` only; takes precedence over `-i`). |

> [!IMPORTANT]
> **Server-side vs. client-side filtering**: `--ext` and `--lang` filter only the **currently fetched page** on the client. A filtered page can return 0 visible rows even when matches exist on later pages (try `--limit 100` or paginate). In `--json` mode, `total_results` and `total_pages` reflect server-side totals while `books` contains only the client-filtered subset for that page.

### Interactive Line Browser (`browse` / `b`)

```bash
libgen browse "moby dick" --topics books,fiction -o ~/Books/

# Omit query to be prompted on stdin ("Search query: ")
libgen browse
```

Commands at the `browse` prompt:

| Prompt Command | Action |
| --- | --- |
| `<number>`, `d <number>`, `dl <number>` | Download row `<number>` using the shared download pipeline (refuses to overwrite existing files). |
| `i <number>`, `info <number>` | Inspect full metadata, hashes, mirrors, and BibTeX for row `<number>`. |
| `u <number>`, `url <number>` | Resolve and print the direct download URL for row `<number>`. |
| `n`, `next`, `p`, `prev`, `page <number>` | Paginate search results. |
| `/<query>` | Start a new search from page 1. |
| `q`, `quit`, `exit` | Exit interactive mode. |

### Direct Download (`download` / `dl` / `get`)

Files on LibGen+ are uniquely identified by a 32-character hexadecimal MD5 hash (shown in `libgen search` output, `search --json`, and the TUI Detail pane). `libgen download` accepts one or more MD5 hashes or LibGen URLs containing an MD5 hash:

```bash
# Download into ~/Books/ (trailing '/' ensures directory resolution)
libgen download c96bf7c2c6de44daf2eda872339e3e6d -o ~/Books/

# Download multiple files or pass a LibGen URL
libgen download c96bf7c2c6de44daf2eda872339e3e6d "https://libgen.li/ads.php?md5=0123456789abcdef0123456789abcdef" -o ~/Books/

# Resolve and print the temporary download URL without downloading
libgen download --print-url c96bf7c2c6de44daf2eda872339e3e6d
```

Download flags (run `libgen download --help` for full details):

| Flag | Default | Description |
| --- | --- | --- |
| `-o`, `--output` | `.` | Target directory or explicit file path (see below). |
| `--verify` | `true` | Verify the downloaded stream's MD5 digest against the requested MD5 before finalizing. |
| `-f`, `--force` | `false` | Overwrite an existing destination file (available on `download` only). |
| `--print-url` | `false` | Resolve and print the direct download URL(s) without downloading. |
| `--retries` | `3` | Retry attempts on transient HTTP `429`/`500`/`502`/`503`/`504` or database-overloaded errors. |
| `--fallback` | `true` | Fall back to IPFS (InterPlanetary File System) HTTP gateways from `/file.php` if the primary CDN returns an HTTP error. |

#### Shared Download Pipeline

All download paths (`download`, `browse`, and `tui`) share the same core pipeline in `internal/libgen`:

1. **Key resolution**: Fetches `/ads.php?md5=<md5>` (LibGen+'s interstitial download page) to extract a temporary keyed `/get.php?md5=...&key=...` link, falling back to `/get.php?md5=<md5>` if no keyed link is present.
2. **Resumable streaming and stall recovery**: Streams to a deterministic `<dest>.<md5[:8]>.part` file (respecting process `umask`). If the CDN drops a long stream mid-transfer or stalls for 45 seconds without data, the client resumes from the last written byte via HTTP `Range` (`206 Partial Content`) — including across separate CLI/TUI runs when a `.part` file remains on disk — and refreshes expired `/ads.php` keys without losing downloaded bytes.
3. **Retries and backoff**: On non-progressing transient HTTP `429`/`500`/`502`/`503`/`504`, stream/network errors, or mirror database overload (`max_user_connections`), retries up to 3 times (configurable via `--retries` on `download`) with exponential backoff (`2s` base, up to `30s`, 25% jitter), honoring `Retry-After` headers up to `30s`.
4. **IPFS HTTP fallback**: If primary retries are exhausted and fallback is enabled, queries `/file.php` for `/ipfs/<CID>` links (skipping `http://localhost:8080/`) and appends public gateways `https://ipfs.io/ipfs/<cid>` and `https://dweb.link/ipfs/<cid>`.
5. **Atomic finalization and MD5 check**: Shortens libgen's `[Series] Title_ Subtitle{Author}(Year, Publisher){id} libgen.li.pdf` filenames to `Title - Author (Year).pdf`, unescapes HTML entities, replaces FAT32/Windows-illegal characters, truncates long UTF-8 filenames on rune boundaries, verifies the MD5 digest (deleting `.part` on mismatch when `--verify=true`), and finalizes atomically via POSIX hard link + unlink when `--force=false` (preventing concurrent overwrite races).

#### Output Paths and Overwrite Rules

- **Directory vs. file path**: `tui`, `browse`, and multi-target `download` always treat `-o` / `--output` as a directory (`OutputDir`), creating it if it does not yet exist. Single-target `libgen download <md5> -o <path>` treats `<path>` as a directory if it exists as a directory or ends with `/`, and as an explicit output file path otherwise.
- **Overwrite protection**: Existing files cause an error by default. Only `libgen download` accepts `-f`/`--force`; `tui` and `browse` always refuse to overwrite existing files.
- **File permissions**: Downloaded files are created with mode `0666` masked by the process `umask`.

### File Details and BibTeX (`info` / `show`)

Accepts a 32-character MD5 hash or a LibGen URL containing one:

```bash
libgen info c96bf7c2c6de44daf2eda872339e3e6d
libgen info c96bf7c2c6de44daf2eda872339e3e6d --bibtex
libgen info c96bf7c2c6de44daf2eda872339e3e6d --json
```

If both `--bibtex` and `--json` are passed, `--bibtex` takes precedence (and returns an error if the item has no BibTeX entry).

### Mirrors (`mirrors` / `mirror`)

Built-in LibGen+ mirrors (`KnownMirrors`): `https://libgen.li` (default), `https://libgen.la`, `https://libgen.bz`, `https://libgen.gl`, and `https://libgen.vg`.

```bash
# List built-in mirrors (active mirror marked with *)
libgen mirrors

# Probe availability and latency concurrently (per-mirror timeout capped at 10s)
libgen mirrors --check

# JSON output (supported with or without --check)
libgen mirrors --check --json

# Override mirror via environment variable or global flag
LIBGEN_MIRROR=https://libgen.la libgen "moby dick"
libgen --mirror https://libgen.bz search "moby dick"
```

## Architecture

This repository ships a standalone CLI binary; all packages live under `internal/` and are not intended as an importable Go library.

```text
cmd/libgen  --->  internal/cli  --->  internal/libgen
                       \             /
                        +--> internal/tui --+
```

| Package | Responsibility |
| --- | --- |
| `cmd/libgen` | Minimal entrypoint (`os.Exit(cli.Run(os.Args[1:]))`). |
| `internal/cli` | Standard-library `flag` routing, flag reordering, `App{In,Out,ErrOut}` I/O wiring, ANSI table/progress rendering, and `browse` REPL. |
| `internal/libgen` | HTTP client, `failsafe-go` resilience policies, HTML/DOM scraping for `/index.php`, `/ads.php`, and `/file.php`, mirror probing, and atomic downloader. |
| `internal/tui` | Bubble Tea MVC terminal UI split between the async update engine (`model.go`, `commands.go`, `state.go`, `keys.go`) and pure view renderers (`view.go`, `components_*.go`), with dependency injection via `tui.Config`. |

### Resilience Stack (`failsafe-go`)

`internal/libgen` and `internal/tui` separate traffic into four policies:

1. **HTML/metadata (`Client.HTTPClient`)**: Uses `failsafehttp.NewRoundTripper` composing a transport `RetryPolicy` (max 2 retries, `500ms`–`10s` exponential backoff, 25% jitter) over a `CircuitBreaker` (opens for `30s` at 5/10 5xx or transport failures), wrapped by an outer `htmlRetryPolicy` for HTTP `200` database-overload pages (`ErrDatabaseOverloaded`). When using a built-in domain in `KnownMirrors`, failures automatically fail over across the remaining mirrors using per-mirror circuit breakers.
2. **File downloads (`Client.DownloadClient`)**: Uses a raw `http.Transport` with tuned TCP keepalive (`30s`), `ResponseHeaderTimeout`, and a `45s` per-read idle stall watchdog. Operation-level `failsafe-go` composes `Fallback(IPFS)` around `RetryPolicy` (default 3 retries, `2s`–`30s` backoff + `Retry-After`) around single-attempt key resolution and HTTP `Range` resumption.
3. **TUI download concurrency (`bulkhead`)**: Caps active simultaneous TUI downloads at 2 slots via `failsafe-go/bulkhead`, queuing additional downloads cleanly in the Downloads drawer to avoid self-inflicted `503`/`429` throttling.
4. **Mirror health probes (`CheckMirror`)**: Uses a dedicated non-retrying `http.Client` capped at `10s` so latency measurements (`latency_ms` in integer milliseconds) are unskewed.

## Development and Testing

All unit and integration tests run completely offline using `net/http/httptest` fixture servers and headless Bubble Tea models (`tui.Config` injection hooks); no live LibGen+ requests are made during tests.

```bash
go vet ./... && go test -race ./...
```

## Known Limitations and Operational Notes

- **HTML scraping fragility**: `libgen` scrapes `/index.php` (including `#tablelibgen` and inline `Paginator(...)` JS), `/ads.php`, and `/file.php`. If upstream markup changes so no LibGen+ search markers remain, `Search` returns `ErrUnexpectedLayout` rather than silently reporting 0 results.
- **Mirror and CDN instability**: LibGen+ mirrors frequently return transient `max_user_connections` database errors, nginx placeholder pages, or `503` responses from storage shards. Requests use a browser `User-Agent` and shared cookie jar because mirrors otherwise serve an nginx placeholder page.
- **IPFS fallback privacy**: When primary download retries fail and `--fallback=true`, the file's IPFS CID from `/file.php` is requested from third-party public gateways (`ipfs.io`, `dweb.link`). Pass `--fallback=false` to `libgen download` to disable it.
- **Ephemeral download URLs**: Direct URLs returned by `--print-url` or TUI `u` carry short-lived keys and may fail in external tools (`curl`, `wget`) without a matching `Referer` header, session cookie, or browser `User-Agent`. Inside the TUI, `u` resolves a fresh key on demand (falling back to cached metadata only if resolution fails).
- **Clipboard backends**: TUI clipboard actions (`b`, `u`) try native Wayland `wl-copy` first when `WAYLAND_DISPLAY` is set, then system clipboard (`xclip`/`xsel`/`pbcopy` via `atotto/clipboard`), then terminal OSC-52 (`go-osc52/v2`), with `<md5>.bib` file fallback for BibTeX.

## Legal and Trust Notice

- **Copyright responsibility**: LibGen+ indexes both public-domain/open-access works and copyrighted material. Users are solely responsible for verifying the copyright status of any file they access or download and for complying with all applicable laws in their jurisdiction.
- **Integrity vs. security**: MD5 verification checks only for accidental transfer corruption or truncation against the hash advertised by the mirror. MD5 is cryptographically broken and does not prove file provenance, authenticity, or freedom from malicious content on third-party mirrors or public IPFS gateways.
