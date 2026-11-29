package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"

	"github.com/alexrios/libgen/internal/libgen"
)

func (a *App) runInfo(ctx context.Context, cfg GlobalConfig, args []string) error {
	fs := flag.NewFlagSet("info", flag.ContinueOnError)
	fs.SetOutput(a.ErrOut)
	registerGlobalFlags(fs, &cfg)

	var (
		asJSON     bool
		bibtexOnly bool
	)
	fs.BoolVar(&asJSON, "json", false, "Output metadata as JSON")
	fs.BoolVar(&bibtexOnly, "bibtex", false, "Print only BibTeX citation")

	fs.Usage = func() {
		fmt.Fprintf(a.ErrOut, `Usage: libgen info [flags] <md5-or-url>

Inspect full metadata, hashes, mirrors, and BibTeX for a file.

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

	if fs.NArg() == 0 {
		return fmt.Errorf("missing MD5 hash or URL (usage: libgen info <md5>)")
	}

	client := libgen.NewClient(cfg.Mirror, cfg.Timeout)
	info, err := client.GetInfo(ctx, fs.Arg(0))
	if err != nil {
		return err
	}

	if bibtexOnly {
		if info.BibTeX == "" {
			return fmt.Errorf("no BibTeX entry found for %s", info.MD5)
		}
		fmt.Fprintln(a.Out, info.BibTeX)
		return nil
	}

	if asJSON {
		enc := json.NewEncoder(a.Out)
		enc.SetIndent("", "  ")
		return enc.Encode(info)
	}

	st := newStyler(a.Out, cfg.NoColor)
	renderBookInfo(a.Out, info, st)
	return nil
}
