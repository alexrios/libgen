package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"github.com/alexrios/libgen/internal/libgen"
)

func (a *App) runDownload(ctx context.Context, cfg GlobalConfig, args []string) error {
	fs := flag.NewFlagSet("download", flag.ContinueOnError)
	fs.SetOutput(a.ErrOut)
	registerGlobalFlags(fs, &cfg)

	var (
		outputPath   string
		verifyMD5    bool
		overwrite    bool
		printURL     bool
		retries      int
		fallbackIPFS bool
		forceIPFS    bool
	)

	fs.StringVar(&outputPath, "o", ".", "Output directory or file path")
	fs.StringVar(&outputPath, "output", ".", "Output directory or file path")
	fs.BoolVar(&verifyMD5, "verify", true, "Verify downloaded file MD5 checksum")
	fs.BoolVar(&overwrite, "f", false, "Overwrite existing file")
	fs.BoolVar(&overwrite, "force", false, "Overwrite existing file")
	fs.BoolVar(&printURL, "print-url", false, "Resolve and print direct download URL without downloading")
	fs.IntVar(&retries, "retries", 3, "Retry attempts on transient HTTP 5xx/429 errors")
	fs.BoolVar(&fallbackIPFS, "fallback", true, "Try IPFS fallback mirrors from /file.php if CDN fails")
	fs.BoolVar(&forceIPFS, "ipfs", false, "Skip primary CDN and download directly via IPFS gateways")

	fs.Usage = func() {
		fmt.Fprintf(a.ErrOut, `Usage: libgen download [flags] <md5-or-url> [md5-or-url...]

Resolve and download files directly from LibGen+ without a browser.

Flags:
`)
		fs.PrintDefaults()
	}

	if err := fs.Parse(reorderFlags(fs, args)); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	targets := fs.Args()
	if len(targets) == 0 {
		return fmt.Errorf("missing MD5 hash or URL (usage: libgen download <md5>)")
	}

	client := libgen.NewClient(cfg.Mirror, cfg.Timeout)
	st := newStyler(a.Out, cfg.NoColor)

	if printURL {
		for _, target := range targets {
			dlURL, err := client.ResolveDownloadURL(ctx, target)
			if err != nil {
				return err
			}
			fmt.Fprintln(a.Out, dlURL)
		}
		return nil
	}

	isDirOnly := len(targets) > 1
	for _, target := range targets {
		if err := a.downloadOne(ctx, client, target, outputPath, isDirOnly, verifyMD5, overwrite, retries, fallbackIPFS, forceIPFS, st); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) downloadOne(
	ctx context.Context,
	client *libgen.Client,
	md5OrURL string,
	outputPath string,
	outputIsDir bool,
	verifyMD5 bool,
	overwrite bool,
	retries int,
	fallbackIPFS bool,
	forceIPFS bool,
	st styler,
) error {
	md5Hash, err := libgen.NormalizeMD5(md5OrURL)
	if err != nil {
		return err
	}

	fmt.Fprintf(a.ErrOut, "%s\n", st.dim(fmt.Sprintf("Resolving %s via %s...", md5Hash, client.BaseURL)))

	lastDraw := time.Time{}
	var lastBytes int64
	var ewmaSpeed float64
	hasSample := false
	showProgress := isTTY(a.ErrOut)

	dlOpts := libgen.DownloadOptions{
		VerifyMD5:    verifyMD5,
		Overwrite:    overwrite,
		Retries:      retries,
		FallbackIPFS: fallbackIPFS,
		ForceIPFS:    forceIPFS,
		OnStatus: func(msg string) {
			if showProgress && !lastDraw.IsZero() {
				fmt.Fprintln(a.ErrOut)
				lastDraw = time.Time{}
			}
			fmt.Fprintf(a.ErrOut, "%s\n", st.yellow(msg))
		},
		Progress: func(downloaded, total int64) {
			if !showProgress {
				return
			}
			now := time.Now()
			if !hasSample {
				hasSample = true
				lastDraw = now
				lastBytes = downloaded
				drawProgress(a.ErrOut, downloaded, total, 0)
				return
			}
			dt := now.Sub(lastDraw)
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
			lastDraw = now
			lastBytes = downloaded
			drawProgress(a.ErrOut, downloaded, total, ewmaSpeed)
		},
	}
	if outputIsDir {
		dlOpts.OutputDir = outputPath
	} else {
		dlOpts.OutputPath = outputPath
	}

	res, err := client.Download(ctx, md5Hash, dlOpts)
	if showProgress && !lastDraw.IsZero() {
		fmt.Fprintln(a.ErrOut)
	}
	if err != nil {
		if errors.Is(err, libgen.ErrFileExists) {
			return fmt.Errorf("%w (use --force to overwrite)", err)
		}
		return fmt.Errorf("%w (run `libgen info %s` to inspect alternative mirrors)", err, md5Hash)
	}

	status := st.green("saved")
	if res.MD5Verified {
		status = st.green("saved (MD5 verified)")
	}
	fmt.Fprintf(a.Out, "%s %s (%s)\n", status, st.bold(res.Path), formatBytes(res.BytesWritten))
	return nil
}

func drawProgress(w interface{ Write([]byte) (int, error) }, downloaded, total int64, speed float64) {
	if total > 0 {
		pct := float64(downloaded) * 100 / float64(total)
		if pct > 100 {
			pct = 100
		}
		barWidth := 24
		filled := int(pct / 100 * float64(barWidth))
		if filled > barWidth {
			filled = barWidth
		}
		bar := strings.Repeat("=", filled) + strings.Repeat(" ", barWidth-filled)
		eta := ""
		if speed > 0 && downloaded < total {
			rem := time.Duration(float64(total-downloaded)/speed) * time.Second
			eta = fmt.Sprintf(" ETA %s", rem.Round(time.Second))
		}
		fmt.Fprintf(w, "\r[%s] %5.1f%%  %s / %s  %s/s%s   ",
			bar, pct, formatBytes(downloaded), formatBytes(total), formatBytes(int64(speed)), eta)
		return
	}
	fmt.Fprintf(w, "\rDownloaded %s  (%s/s)   ", formatBytes(downloaded), formatBytes(int64(speed)))
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(b)/float64(div), "KMGTPE"[exp])
}
