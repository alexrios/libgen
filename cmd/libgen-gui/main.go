package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alexrios/libgen/internal/desktop"
	"github.com/alexrios/libgen/internal/libgen"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	defaultMirror := os.Getenv("LIBGEN_MIRROR")
	if defaultMirror == "" {
		defaultMirror = libgen.DefaultMirror
	}

	var (
		mirror     string
		timeout    time.Duration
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

	fs := flag.NewFlagSet("libgen-gui", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&mirror, "mirror", defaultMirror, "LibGen+ mirror base URL (env: LIBGEN_MIRROR)")
	fs.DurationVar(&timeout, "timeout", 30*time.Second, "HTTP timeout for search/info requests")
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
		fmt.Fprintf(os.Stderr, "Usage: libgen-gui [flags] [query]\n\nLaunch the native desktop GUI for LibGen+.\n\nFlags:\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}

	topics, err := desktop.ParseTopics(topicsRaw)
	if err != nil {
		return err
	}
	columns, err := desktop.ParseColumns(columnsRaw)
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

	query := strings.TrimSpace(strings.Join(fs.Args(), " "))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return desktop.Run(ctx, desktop.Config{
		Mirror:         mirror,
		Timeout:        timeout,
		OutputDir:      outputDir,
		InitialQuery:   query,
		InitialTopics:  topics,
		InitialColumns: columns,
		InitialExt:     desktop.ParseExtCSV(extRaw),
		InitialLang:    langFilter,
		InitialSort:    sortBy,
		InitialOrder:   orderLower,
		InitialPerPage: limit,
		GoogleMode:     googleMode,
	})
}
