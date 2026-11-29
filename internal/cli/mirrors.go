package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"sync"
	"time"

	"github.com/alexrios/libgen/internal/libgen"
)

func (a *App) runMirrors(ctx context.Context, cfg GlobalConfig, args []string) error {
	fs := flag.NewFlagSet("mirrors", flag.ContinueOnError)
	fs.SetOutput(a.ErrOut)
	registerGlobalFlags(fs, &cfg)

	var (
		check  bool
		asJSON bool
	)
	fs.BoolVar(&check, "check", false, "Probe each mirror for availability and latency")
	fs.BoolVar(&asJSON, "json", false, "Output as JSON")

	fs.Usage = func() {
		fmt.Fprintf(a.ErrOut, `Usage: libgen mirrors [flags]

List known LibGen+ domains and optionally check their availability.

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

	st := newStyler(a.Out, cfg.NoColor)

	if !check {
		if asJSON {
			enc := json.NewEncoder(a.Out)
			enc.SetIndent("", "  ")
			return enc.Encode(libgen.KnownMirrors)
		}
		fmt.Fprintln(a.Out, st.bold("Known LibGen+ mirrors:"))
		for _, m := range libgen.KnownMirrors {
			marker := " "
			if m == cfg.Mirror {
				marker = st.green("*")
			}
			fmt.Fprintf(a.Out, "  %s %s\n", marker, m)
		}
		fmt.Fprintf(a.Out, "\n%s\n", st.dim("Tip: run `libgen mirrors --check` to test latency, or set LIBGEN_MIRROR=<url>."))
		return nil
	}

	probeTimeout := cfg.Timeout
	if probeTimeout > 10*time.Second {
		probeTimeout = 10 * time.Second
	}

	results := make([]libgen.MirrorStatus, len(libgen.KnownMirrors))
	var wg sync.WaitGroup
	for i, m := range libgen.KnownMirrors {
		wg.Add(1)
		go func(idx int, mirrorURL string) {
			defer wg.Done()
			results[idx] = libgen.CheckMirror(ctx, mirrorURL, probeTimeout)
		}(i, m)
	}
	wg.Wait()

	if asJSON {
		enc := json.NewEncoder(a.Out)
		enc.SetIndent("", "  ")
		return enc.Encode(results)
	}

	fmt.Fprintln(a.Out, st.bold("LibGen+ mirror status:"))
	for _, r := range results {
		if r.OK {
			fmt.Fprintf(a.Out, "  %s  %-22s  %dms\n", st.green("OK  "), r.URL, r.Latency.Milliseconds())
		} else {
			fmt.Fprintf(a.Out, "  %s  %-22s  %s\n", st.red("FAIL"), r.URL, st.dim(r.Error))
		}
	}
	return nil
}
