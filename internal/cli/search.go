package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/alexrios/libgen/internal/libgen"
)

func (a *App) runSearch(ctx context.Context, cfg GlobalConfig, args []string, forceInteractive bool) error {
	fs := flag.NewFlagSet("search", flag.ContinueOnError)
	fs.SetOutput(a.ErrOut)
	registerGlobalFlags(fs, &cfg)

	var (
		interactive = forceInteractive
		topicsRaw   string
		columnsRaw  string
		extRaw      string
		langFilter  string
		sortBy      string
		orderMode   string
		filesUns    string
		page        int
		limit       int
		googleMode  bool
		outputDir   string
		asJSON      bool
	)

	fs.BoolVar(&interactive, "i", interactive, "Interactive mode (browse, inspect, download)")
	fs.BoolVar(&interactive, "interactive", interactive, "Interactive mode (browse, inspect, download)")
	fs.StringVar(&topicsRaw, "topics", "", "Topics: l/books, f/fiction, c/comics, a/articles, m/magazines, r/rus, s/standards")
	fs.StringVar(&columnsRaw, "columns", "", "Search columns: t/title, a/author, s/series, y/year, p/publisher, i/isbn")
	fs.StringVar(&extRaw, "ext", "", "Filter results by extension (comma-separated, e.g. pdf,epub)")
	fs.StringVar(&langFilter, "lang", "", "Filter results by language (substring match, e.g. english)")
	fs.StringVar(&sortBy, "sort", "", "Sort by: id, time, title, series, author, publisher, year, size, ext")
	fs.StringVar(&orderMode, "order", "desc", "Sort order: asc or desc")
	fs.StringVar(&filesUns, "filesuns", "all", "Files filter: all, sort, unsort")
	fs.IntVar(&page, "page", 1, "Results page number")
	fs.IntVar(&limit, "limit", 25, "Results per page: 25, 50, or 100")
	fs.BoolVar(&googleMode, "google-mode", false, "Enable LibGen Google mode")
	fs.StringVar(&outputDir, "o", ".", "Output directory for interactive downloads")
	fs.StringVar(&outputDir, "output", ".", "Output directory for interactive downloads")
	fs.BoolVar(&asJSON, "json", false, "Output results as JSON")

	fs.Usage = func() {
		fmt.Fprintf(a.ErrOut, `Usage: libgen search [flags] <query>

Search LibGen+ files from the terminal.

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

	query := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if query == "" {
		if !interactive {
			return fmt.Errorf("missing search query (usage: libgen search <query>)")
		}
		fmt.Fprint(a.Out, "Search query: ")
		scanner := bufio.NewScanner(a.In)
		if !scanner.Scan() {
			return nil
		}
		query = strings.TrimSpace(scanner.Text())
		if query == "" {
			return nil
		}
	}

	topics, err := parseTopics(topicsRaw)
	if err != nil {
		return err
	}
	columns, err := parseColumns(columnsRaw)
	if err != nil {
		return err
	}
	extSet := parseCSVSet(extRaw)

	client := libgen.NewClient(cfg.Mirror, cfg.Timeout)
	opts := libgen.SearchOptions{
		Query:      query,
		Columns:    columns,
		Topics:     topics,
		Page:       page,
		PerPage:    limit,
		SortBy:     sortBy,
		OrderMode:  orderMode,
		FilesUns:   filesUns,
		GoogleMode: googleMode,
	}

	st := newStyler(a.Out, cfg.NoColor)

	if interactive && !asJSON {
		return a.interactiveLoop(ctx, client, opts, extSet, langFilter, outputDir, st)
	}

	res, err := client.Search(ctx, opts)
	if err != nil {
		return err
	}
	books := filterBooks(res.Books, extSet, langFilter)

	if asJSON {
		outRes := *res
		outRes.Books = books
		enc := json.NewEncoder(a.Out)
		enc.SetIndent("", "  ")
		return enc.Encode(outRes)
	}

	renderSearchResults(a.Out, res, books, st)
	if len(books) > 0 {
		fmt.Fprintf(a.Out, "\n%s\n", st.dim("Tip: run `libgen download <md5>` to download, or add `-i` for interactive browsing."))
	}
	return nil
}

func (a *App) interactiveLoop(
	ctx context.Context,
	client *libgen.Client,
	opts libgen.SearchOptions,
	extSet map[string]bool,
	langFilter string,
	outputDir string,
	st styler,
) error {
	scanner := bufio.NewScanner(a.In)

	for {
		fmt.Fprintf(a.ErrOut, "%s\n", st.dim(fmt.Sprintf("Searching %q (page %d) on %s...", opts.Query, opts.Page, client.BaseURL)))
		res, err := client.Search(ctx, opts)
		if err != nil {
			return err
		}
		books := filterBooks(res.Books, extSet, langFilter)
		renderSearchResults(a.Out, res, books, st)

		for {
			fmt.Fprintf(a.Out, "\n%s ", st.bold("[# to download | i # info | u # url | n/p page | /query | q quit] >"))
			if !scanner.Scan() {
				return nil
			}
			line := strings.TrimSpace(scanner.Text())
			if line == "" {
				continue
			}

			lower := strings.ToLower(line)
			switch {
			case lower == "q" || lower == "quit" || lower == "exit":
				return nil
			case lower == "n" || lower == "next":
				if res.TotalPages > 0 && opts.Page >= res.TotalPages {
					fmt.Fprintln(a.Out, st.yellow("Already on the last page."))
					continue
				}
				opts.Page++
				goto nextFetch
			case lower == "p" || lower == "prev":
				if opts.Page <= 1 {
					fmt.Fprintln(a.Out, st.yellow("Already on the first page."))
					continue
				}
				opts.Page--
				goto nextFetch
			case strings.HasPrefix(line, "/"):
				newQ := strings.TrimSpace(strings.TrimPrefix(line, "/"))
				if newQ == "" {
					fmt.Fprintln(a.Out, st.yellow("Usage: /<new search query>"))
					continue
				}
				opts.Query = newQ
				opts.Page = 1
				goto nextFetch
			case strings.HasPrefix(lower, "page "):
				p, err := strconv.Atoi(strings.TrimSpace(line[5:]))
				if err != nil || p < 1 {
					fmt.Fprintln(a.Out, st.yellow("Invalid page number."))
					continue
				}
				opts.Page = p
				goto nextFetch
			case strings.HasPrefix(lower, "i ") || strings.HasPrefix(lower, "info "):
				fields := strings.Fields(line)
				if len(fields) < 2 {
					fmt.Fprintln(a.Out, st.yellow("Usage: i <number>"))
					continue
				}
				book, ok := pickBook(fields[1], books)
				if !ok {
					fmt.Fprintf(a.Out, "%s\n", st.yellow(fmt.Sprintf("Pick a number between 1 and %d.", len(books))))
					continue
				}
				fmt.Fprintf(a.ErrOut, "%s\n", st.dim("Fetching details..."))
				info, err := client.GetInfo(ctx, book.MD5)
				if err != nil {
					fmt.Fprintf(a.ErrOut, "error: %v\n", err)
					continue
				}
				renderBookInfo(a.Out, info, st)
			case strings.HasPrefix(lower, "u ") || strings.HasPrefix(lower, "url "):
				fields := strings.Fields(line)
				if len(fields) < 2 {
					fmt.Fprintln(a.Out, st.yellow("Usage: u <number>"))
					continue
				}
				book, ok := pickBook(fields[1], books)
				if !ok {
					fmt.Fprintf(a.Out, "%s\n", st.yellow(fmt.Sprintf("Pick a number between 1 and %d.", len(books))))
					continue
				}
				dlURL, err := client.ResolveDownloadURL(ctx, book.MD5)
				if err != nil {
					fmt.Fprintf(a.ErrOut, "error: %v\n", err)
					continue
				}
				fmt.Fprintln(a.Out, dlURL)
			default:
				numToken := line
				if strings.HasPrefix(lower, "d ") {
					numToken = strings.TrimSpace(line[2:])
				} else if strings.HasPrefix(lower, "dl ") {
					numToken = strings.TrimSpace(line[3:])
				}
				book, ok := pickBook(numToken, books)
				if !ok {
					fmt.Fprintf(a.Out, "%s\n", st.yellow("Unknown command. Enter a row number to download, `i #`, `u #`, `n`, `p`, `/query`, or `q`."))
					continue
				}
				if book.MD5 == "" {
					fmt.Fprintln(a.ErrOut, "error: selected entry has no MD5 hash")
					continue
				}
				if err := a.downloadOne(ctx, client, book.MD5, outputDir, true, true, false, 3, true, false, st); err != nil {
					fmt.Fprintf(a.ErrOut, "error: %v\n", err)
				}
			}
		}
	nextFetch:
	}
}

func pickBook(token string, books []libgen.Book) (libgen.Book, bool) {
	idx, err := strconv.Atoi(strings.TrimSpace(token))
	if err != nil || idx < 1 || idx > len(books) {
		return libgen.Book{}, false
	}
	return books[idx-1], true
}

func filterBooks(books []libgen.Book, extSet map[string]bool, langFilter string) []libgen.Book {
	if len(extSet) == 0 && langFilter == "" {
		return books
	}
	langLower := strings.ToLower(strings.TrimSpace(langFilter))
	var out []libgen.Book
	for _, b := range books {
		if len(extSet) > 0 && !extSet[strings.ToLower(b.Extension)] {
			continue
		}
		if langLower != "" && !strings.Contains(strings.ToLower(b.Language), langLower) {
			continue
		}
		out = append(out, b)
	}
	return out
}

func parseCSVSet(raw string) map[string]bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	out := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p != "" {
			out[p] = true
		}
	}
	return out
}

func parseTopics(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p == "" {
			continue
		}
		var code string
		switch p {
		case "l", "libgen", "book", "books", "nonfiction":
			code = "l"
		case "c", "comic", "comics":
			code = "c"
		case "f", "fiction":
			code = "f"
		case "a", "article", "articles", "scimag", "science":
			code = "a"
		case "m", "mag", "magazine", "magazines":
			code = "m"
		case "r", "rus", "fiction-rus", "russian":
			code = "r"
		case "s", "std", "standard", "standards":
			code = "s"
		default:
			return nil, fmt.Errorf("unknown topic %q (valid: l/books, f/fiction, c/comics, a/articles, m/magazines, r/rus, s/standards)", part)
		}
		if !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out, nil
}

func parseColumns(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p == "" {
			continue
		}
		var code string
		switch p {
		case "t", "title":
			code = "t"
		case "a", "author", "authors":
			code = "a"
		case "s", "series":
			code = "s"
		case "y", "year":
			code = "y"
		case "p", "publisher":
			code = "p"
		case "i", "isbn":
			code = "i"
		default:
			return nil, fmt.Errorf("unknown column %q (valid: t/title, a/author, s/series, y/year, p/publisher, i/isbn)", part)
		}
		if !seen[code] {
			seen[code] = true
			out = append(out, code)
		}
	}
	return out, nil
}
