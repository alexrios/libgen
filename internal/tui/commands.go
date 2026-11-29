package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	"github.com/aymanbagabas/go-osc52/v2"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/failsafe-go/failsafe-go"
	"github.com/failsafe-go/failsafe-go/bulkhead"
	"golang.org/x/term"

	"github.com/alexrios/libgen/internal/libgen"
)

// Async Bubble Tea messages produced by commands.go.

type searchResultMsg struct {
	seq    int
	result *libgen.SearchResult
	err    error
}

type infoDebounceMsg struct {
	seq int
	md5 string
}

type infoResultMsg struct {
	md5  string
	info *libgen.BookInfo
	err  error
}

type downloadProgressMsg struct {
	id         int
	downloaded int64
	total      int64
	speedBps   float64
}

type downloadStatusMsg struct {
	id     int
	status DownloadStatus
	text   string
}

type downloadDoneMsg struct {
	id     int
	result *libgen.DownloadResult
	err    error
}

type mirrorCheckMsg struct {
	seq    int
	index  int
	status libgen.MirrorStatus
}

type toastExpireMsg struct {
	id int
}

type copyResultMsg struct {
	kind      string
	md5       string
	info      *libgen.BookInfo
	value     string
	savedPath string
	err       error
}

func defaultClipboardWrite(text string) error {
	// 1. Native Wayland clipboard via wl-copy when running under Wayland.
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if wlCopy, err := exec.LookPath("wl-copy"); err == nil {
			cmd := exec.Command(wlCopy)
			cmd.Stdin = strings.NewReader(text)
			if err := cmd.Run(); err == nil {
				return nil
			}
		}
	}
	// 2. Standard system clipboard (X11 xclip/xsel, macOS pbcopy, Windows).
	if err := clipboard.WriteAll(text); err == nil {
		return nil
	} else {
		// 3. OSC-52 escape sequence fallback for terminals/SSH/tmux/Wayland without wl-copy.
		if term.IsTerminal(int(os.Stderr.Fd())) {
			if _, oscErr := osc52.New(text).WriteTo(os.Stderr); oscErr == nil {
				return nil
			}
		}
		return err
	}
}

func searchCmd(ctx context.Context, client *libgen.Client, opts libgen.SearchOptions, seq int) tea.Cmd {
	return func() tea.Msg {
		res, err := client.Search(ctx, opts)
		return searchResultMsg{
			seq:    seq,
			result: res,
			err:    err,
		}
	}
}

func debounceInfoCmd(seq int, md5 string, delay time.Duration) tea.Cmd {
	return tea.Tick(delay, func(time.Time) tea.Msg {
		return infoDebounceMsg{seq: seq, md5: md5}
	})
}

func fetchInfoCmd(ctx context.Context, client *libgen.Client, md5 string) tea.Cmd {
	return func() tea.Msg {
		info, err := client.GetInfo(ctx, md5)
		return infoResultMsg{
			md5:  md5,
			info: info,
			err:  err,
		}
	}
}

func waitDownloadEventCmd(events <-chan tea.Msg) tea.Cmd {
	if events == nil {
		return nil
	}
	return func() tea.Msg {
		msg, ok := <-events
		if !ok {
			return nil
		}
		return msg
	}
}

// startDownload launches client.Download in a background goroutine (throttled via bh)
// and streams progress, retry/IPFS status, and completion events onto the returned channel.
func startDownload(
	ctx context.Context,
	client *libgen.Client,
	bh bulkhead.Bulkhead[*libgen.DownloadResult],
	id int,
	md5 string,
	outputDir string,
	forceIPFS bool,
	waitPrev <-chan tea.Msg,
) (context.CancelFunc, chan tea.Msg) {
	dlCtx, cancel := context.WithCancel(ctx)
	events := make(chan tea.Msg, 64)

	go func() {
		defer close(events)

		// If replacing an active transfer of the same MD5, wait for the previous goroutine
		// to exit and release its .part file lock before opening the .part file.
		if waitPrev != nil {
			for range waitPrev {
			}
		}

		sendNonBlocking := func(msg tea.Msg) {
			select {
			case events <- msg:
			default:
			}
		}

		sendReliable := func(msg tea.Msg) {
			select {
			case events <- msg:
			default:
				select {
				case <-events:
				default:
				}
				select {
				case events <- msg:
				default:
				}
			}
		}

		sendNonBlocking(downloadStatusMsg{
			id:     id,
			status: DownloadQueued,
			text:   "Queued (waiting for download slot)...",
		})

		runDownload := func() (*libgen.DownloadResult, error) {
			initStatus := DownloadResolving
			initText := "Resolving download link..."
			if forceIPFS {
				initStatus = DownloadFallback
				initText = "Switching to IPFS gateways..."
			}
			sendReliable(downloadStatusMsg{
				id:     id,
				status: initStatus,
				text:   initText,
			})

			var lastEmit time.Time
			var lastBytes int64
			var ewmaSpeed float64
			hasSample := false

			return client.Download(dlCtx, md5, libgen.DownloadOptions{
				OutputDir:    outputDir,
				VerifyMD5:    true,
				Overwrite:    false,
				Retries:      3,
				FallbackIPFS: true,
				ForceIPFS:    forceIPFS,
				OnStatus: func(msg string) {
					lower := strings.ToLower(msg)
					status := DownloadRunning
					switch {
					case strings.Contains(lower, "ipfs") || strings.Contains(lower, "fallback"):
						status = DownloadFallback
					case strings.Contains(lower, "retry") || strings.Contains(lower, "resum"):
						status = DownloadRetrying
					}
					sendReliable(downloadStatusMsg{
						id:     id,
						status: status,
						text:   msg,
					})
				},
				Progress: func(downloaded, total int64) {
					now := time.Now()
					if !hasSample {
						hasSample = true
						lastEmit = now
						lastBytes = downloaded
						sendNonBlocking(downloadProgressMsg{
							id:         id,
							downloaded: downloaded,
							total:      total,
							speedBps:   0,
						})
						return
					}
					dt := now.Sub(lastEmit)
					if dt < 200*time.Millisecond && (total <= 0 || downloaded < total) {
						return
					}
					delta := downloaded - lastBytes
					if delta >= 0 && dt > 0 {
						inst := float64(delta) / dt.Seconds()
						if ewmaSpeed == 0 {
							ewmaSpeed = inst
						} else {
							ewmaSpeed = 0.25*inst + 0.75*ewmaSpeed
						}
					}
					lastEmit = now
					lastBytes = downloaded
					sendNonBlocking(downloadProgressMsg{
						id:         id,
						downloaded: downloaded,
						total:      total,
						speedBps:   ewmaSpeed,
					})
				},
			})
		}

		var (
			res *libgen.DownloadResult
			err error
		)
		if bh != nil {
			res, err = failsafe.With(bh).WithContext(dlCtx).Get(runDownload)
		} else {
			res, err = runDownload()
		}

		sendReliable(downloadDoneMsg{
			id:     id,
			result: res,
			err:    err,
		})
	}()

	return cancel, events
}

func checkMirrorCmd(
	ctx context.Context,
	fn func(ctx context.Context, mirrorURL string, timeout time.Duration) libgen.MirrorStatus,
	seq, index int,
	mirrorURL string,
	timeout time.Duration,
) tea.Cmd {
	return func() tea.Msg {
		probeTimeout := timeout
		if probeTimeout <= 0 || probeTimeout > 10*time.Second {
			probeTimeout = 10 * time.Second
		}
		st := fn(ctx, mirrorURL, probeTimeout)
		return mirrorCheckMsg{
			seq:    seq,
			index:  index,
			status: st,
		}
	}
}

func toastExpireCmd(id int, d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg {
		return toastExpireMsg{id: id}
	})
}

func copyBibTeXCmd(
	ctx context.Context,
	client *libgen.Client,
	md5 string,
	cached *libgen.BookInfo,
	outputDir string,
	copyFn func(string) error,
) tea.Cmd {
	return func() tea.Msg {
		info := cached
		if info == nil {
			var err error
			info, err = client.GetInfo(ctx, md5)
			if err != nil {
				return copyResultMsg{kind: "BibTeX", md5: md5, err: err}
			}
		}
		bib := strings.TrimSpace(info.BibTeX)
		if bib == "" {
			return copyResultMsg{
				kind: "BibTeX",
				md5:  md5,
				info: info,
				err:  fmt.Errorf("no BibTeX entry available for this book"),
			}
		}
		if copyFn != nil {
			if err := copyFn(bib); err == nil {
				return copyResultMsg{
					kind:  "BibTeX",
					md5:   md5,
					info:  info,
					value: bib,
				}
			}
		}
		// Fallback: save <md5>.bib to OutputDir if clipboard is unavailable.
		dir := outputDir
		if dir == "" {
			dir = "."
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return copyResultMsg{kind: "BibTeX", md5: md5, info: info, err: fmt.Errorf("clipboard unavailable and could not create output dir: %w", err)}
		}
		dest := filepath.Join(dir, md5+".bib")
		if err := os.WriteFile(dest, []byte(bib+"\n"), 0o644); err != nil {
			return copyResultMsg{kind: "BibTeX", md5: md5, info: info, err: fmt.Errorf("clipboard unavailable and failed writing %s: %w", dest, err)}
		}
		return copyResultMsg{
			kind:      "BibTeX",
			md5:       md5,
			info:      info,
			value:     bib,
			savedPath: dest,
		}
	}
}

func copyDownloadURLCmd(
	ctx context.Context,
	client *libgen.Client,
	md5 string,
	cached *libgen.BookInfo,
	copyFn func(string) error,
) tea.Cmd {
	return func() tea.Msg {
		// Always resolve a fresh download key from /ads.php so copied links are not expired;
		// fall back to cached.DownloadURL only if live resolution fails.
		dlURL, err := client.ResolveDownloadURL(ctx, md5)
		if err != nil {
			if cached != nil && cached.DownloadURL != "" {
				dlURL = cached.DownloadURL
			} else {
				return copyResultMsg{kind: "Download URL", md5: md5, err: err}
			}
		}
		if copyFn != nil {
			if err := copyFn(dlURL); err != nil {
				return copyResultMsg{
					kind:  "Download URL",
					md5:   md5,
					value: dlURL,
					err:   err,
				}
			}
		}
		return copyResultMsg{
			kind:  "Download URL",
			md5:   md5,
			value: dlURL,
		}
	}
}
