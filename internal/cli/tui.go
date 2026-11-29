package cli

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alexrios/libgen/internal/libgen"
	"github.com/alexrios/libgen/internal/tui"
)

func (a *App) runTUI(ctx context.Context, cfg GlobalConfig, args []string) error {
	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	fs.SetOutput(a.ErrOut)
	registerGlobalFlags(fs, &cfg)

	var (
		outputDir  string
		topicsRaw  string
		columnsRaw string
		extRaw     string
		langFilter string
		sortBy     string
		orderMode  string
		limit      int
		googleMode bool
	)

	fs.StringVar(&outputDir, "o", ".", "Output directory for downloads")
	fs.StringVar(&outputDir, "output", ".", "Output directory for downloads")
	fs.StringVar(&topicsRaw, "topics", "", "Topics: l/books, f/fiction, c/comics, a/articles, m/magazines, r/rus, s/standards")
	fs.StringVar(&columnsRaw, "columns", "", "Search columns: t/title, a/author, s/series, y/year, p/publisher, i/isbn")
	fs.StringVar(&extRaw, "ext", "", "Filter results by extension (comma-separated, e.g. pdf,epub)")
	fs.StringVar(&langFilter, "lang", "", "Filter results by language (substring match, e.g. english)")
	fs.StringVar(&sortBy, "sort", "", "Sort by: id, time, title, series, author, publisher, year, size, ext")
	fs.StringVar(&orderMode, "order", "desc", "Sort order: asc or desc")
	fs.IntVar(&limit, "limit", 25, "Results per page: 25, 50, or 100")
	fs.BoolVar(&googleMode, "google-mode", false, "Enable LibGen Google mode")

	fs.Usage = func() {
		fmt.Fprintf(a.ErrOut, `Usage: libgen tui [flags] [query]

Launch the full-screen interactive Limoni-style TUI for searching, inspecting,
and downloading files from LibGen+.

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

	topics, err := parseTopics(topicsRaw)
	if err != nil {
		return err
	}
	columns, err := parseColumns(columnsRaw)
	if err != nil {
		return err
	}
	if strings.TrimSpace(sortBy) != "" {
		if _, err := libgen.NormalizeSort(sortBy); err != nil {
			return err
		}
	}
	orderLower := strings.ToLower(strings.TrimSpace(orderMode))
	if orderLower != "asc" && orderLower != "desc" {
		return fmt.Errorf("invalid --order %q (valid: asc, desc)", orderMode)
	}
	if limit != 25 && limit != 50 && limit != 100 {
		return fmt.Errorf("invalid --limit %d (valid: 25, 50, 100)", limit)
	}

	var exts []string
	if extRaw != "" {
		for _, part := range strings.Split(extRaw, ",") {
			if p := strings.ToLower(strings.TrimSpace(part)); p != "" {
				exts = append(exts, p)
			}
		}
	}

	query := strings.TrimSpace(strings.Join(fs.Args(), " "))

	var progOpts []tea.ProgramOption
	if a.In != nil && a.In != os.Stdin {
		progOpts = append(progOpts, tea.WithInput(a.In))
	}
	if a.Out != nil && a.Out != os.Stdout {
		progOpts = append(progOpts, tea.WithOutput(a.Out))
	}

	return tui.Run(ctx, tui.Config{
		Mirror:         cfg.Mirror,
		Timeout:        cfg.Timeout,
		OutputDir:      outputDir,
		NoColor:        cfg.NoColor,
		InitialQuery:   query,
		InitialTopics:  topics,
		InitialColumns: columns,
		InitialExt:     exts,
		InitialLang:    langFilter,
		InitialSort:    sortBy,
		InitialOrder:   orderLower,
		InitialPerPage: limit,
		GoogleMode:     googleMode,
		ProgramOpts:    progOpts,
	})
}
