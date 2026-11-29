package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/alexrios/libgen/internal/libgen"
)

const Version = "0.1.0"

// GlobalConfig holds options shared across subcommands.
type GlobalConfig struct {
	Mirror  string
	Timeout time.Duration
	NoColor bool
}

// App wires IO streams and configuration for testability.
type App struct {
	In     io.Reader
	Out    io.Writer
	ErrOut io.Writer
}

// Run executes the CLI with the given arguments (excluding argv[0]).
func Run(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app := &App{
		In:     os.Stdin,
		Out:    os.Stdout,
		ErrOut: os.Stderr,
	}
	if err := app.Execute(ctx, args); err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(app.ErrOut, "\ncanceled")
			return 130
		}
		fmt.Fprintf(app.ErrOut, "error: %v\n", err)
		return 1
	}
	return 0
}

func defaultGlobalConfig() GlobalConfig {
	mirror := os.Getenv("LIBGEN_MIRROR")
	if mirror == "" {
		mirror = libgen.DefaultMirror
	}
	return GlobalConfig{
		Mirror:  mirror,
		Timeout: 30 * time.Second,
		NoColor: os.Getenv("NO_COLOR") != "",
	}
}

func (a *App) Execute(ctx context.Context, args []string) error {
	cfg := defaultGlobalConfig()

	// Parse leading global flags before the subcommand.
	var rest []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			a.printRootHelp()
			return nil
		case arg == "-v" || arg == "--version":
			fmt.Fprintf(a.Out, "libgen %s\n", Version)
			return nil
		case arg == "--no-color":
			cfg.NoColor = true
		case arg == "--mirror" && i+1 < len(args):
			i++
			cfg.Mirror = args[i]
		case strings.HasPrefix(arg, "--mirror="):
			cfg.Mirror = strings.TrimPrefix(arg, "--mirror=")
		case arg == "--timeout" && i+1 < len(args):
			i++
			d, err := time.ParseDuration(args[i])
			if err != nil {
				return fmt.Errorf("invalid --timeout %q: %w", args[i], err)
			}
			cfg.Timeout = d
		case strings.HasPrefix(arg, "--timeout="):
			raw := strings.TrimPrefix(arg, "--timeout=")
			d, err := time.ParseDuration(raw)
			if err != nil {
				return fmt.Errorf("invalid --timeout %q: %w", raw, err)
			}
			cfg.Timeout = d
		default:
			rest = args[i:]
			i = len(args) // break
		}
	}

	if len(rest) == 0 {
		a.printRootHelp()
		return nil
	}

	cmd := rest[0]
	subArgs := rest[1:]

	switch cmd {
	case "tui", "ui":
		return a.runTUI(ctx, cfg, subArgs)
	case "search", "s":
		return a.runSearch(ctx, cfg, subArgs, false)
	case "browse", "b":
		return a.runSearch(ctx, cfg, subArgs, true)
	case "download", "dl", "get":
		return a.runDownload(ctx, cfg, subArgs)
	case "info", "show":
		return a.runInfo(ctx, cfg, subArgs)
	case "mirrors", "mirror":
		return a.runMirrors(ctx, cfg, subArgs)
	case "help":
		a.printRootHelp()
		return nil
	case "version":
		fmt.Fprintf(a.Out, "libgen %s\n", Version)
		return nil
	default:
		// Convenience: treat unknown first token as a direct search query
		// (e.g., `libgen "the go programming language" --ext pdf`).
		return a.runSearch(ctx, cfg, rest, false)
	}
}

func (a *App) printRootHelp() {
	fmt.Fprintf(a.Out, `libgen - CLI client for LibGen+ (https://libgen.li)

Usage:
  libgen [global flags] <command> [command flags] [args]
  libgen <query> [search flags]          Shortcut for "libgen search <query>"

Commands:
  tui, ui       Launch the full-screen interactive Limoni-style TUI
  search, s     Search files and display results (use -i for interactive mode)
  browse, b     Interactive search, paginate, inspect, and download
  download, dl  Download one or more files by MD5 hash (or URL)
  info, show    Show detailed metadata, hashes, mirrors, and BibTeX for an MD5
  mirrors       List and optionally health-check known LibGen+ mirrors
  version       Print CLI version

Global Flags:
  --mirror URL      LibGen+ mirror base URL (env: LIBGEN_MIRROR, default: %s)
  --timeout DUR     HTTP timeout for search/info requests (default: 30s)
  --no-color        Disable ANSI colors (also respects NO_COLOR env var)
  -v, --version     Show version
  -h, --help        Show help

Examples:
  libgen tui "moby dick" --ext epub,pdf
  libgen "moby dick" --ext epub,pdf
  libgen browse "the go programming language"
  libgen search "distributed systems" --topics books --sort year --order desc -i
  libgen download c96bf7c2c6de44daf2eda872339e3e6d -o ~/Books
  libgen info c96bf7c2c6de44daf2eda872339e3e6d --bibtex
  libgen mirrors --check
`, libgen.DefaultMirror)
}

func registerGlobalFlags(fs *flag.FlagSet, cfg *GlobalConfig) {
	fs.StringVar(&cfg.Mirror, "mirror", cfg.Mirror, "LibGen+ mirror URL")
	fs.DurationVar(&cfg.Timeout, "timeout", cfg.Timeout, "HTTP timeout")
	fs.BoolVar(&cfg.NoColor, "no-color", cfg.NoColor, "Disable ANSI colors")
}

// reorderFlags moves flags before positional arguments so `cmd "query" --flag val` works with flag.FlagSet.
func reorderFlags(fs *flag.FlagSet, args []string) []string {
	boolFlags := make(map[string]bool)
	knownFlags := make(map[string]bool)
	fs.VisitAll(func(f *flag.Flag) {
		knownFlags[f.Name] = true
		if bf, ok := f.Value.(interface{ IsBoolFlag() bool }); ok && bf.IsBoolFlag() {
			boolFlags[f.Name] = true
		}
	})

	var flags, positionals []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && len(arg) > 1 {
			flags = append(flags, arg)
			if strings.Contains(arg, "=") {
				continue
			}
			name := strings.TrimLeft(arg, "-")
			if knownFlags[name] && !boolFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			positionals = append(positionals, arg)
		}
	}
	return append(flags, positionals...)
}
