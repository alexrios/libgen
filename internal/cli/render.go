package cli

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/alexrios/libgen/internal/libgen"
	"golang.org/x/term"
)

type styler struct {
	enabled bool
}

func newStyler(w io.Writer, noColor bool) styler {
	if noColor {
		return styler{enabled: false}
	}
	return styler{enabled: isTTY(w)}
}

func isTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

func termWidth(w io.Writer) int {
	f, ok := w.(*os.File)
	if ok {
		if width, _, err := term.GetSize(int(f.Fd())); err == nil && width > 40 {
			return width
		}
	}
	return 110
}

func (s styler) wrap(code, text string) string {
	if !s.enabled {
		return text
	}
	return "\033[" + code + "m" + text + "\033[0m"
}

func (s styler) bold(t string) string   { return s.wrap("1", t) }
func (s styler) dim(t string) string    { return s.wrap("2", t) }
func (s styler) cyan(t string) string   { return s.wrap("36", t) }
func (s styler) green(t string) string  { return s.wrap("32", t) }
func (s styler) yellow(t string) string { return s.wrap("33", t) }
func (s styler) red(t string) string    { return s.wrap("31", t) }

func renderSearchResults(w io.Writer, res *libgen.SearchResult, books []libgen.Book, st styler) {
	header := fmt.Sprintf("Query: %q  |  Page %d/%d  |  Showing %d of %d files",
		res.Query, res.Page, max(res.TotalPages, 1), len(books), res.TotalResults)
	fmt.Fprintln(w, st.bold(header))

	if len(books) == 0 {
		fmt.Fprintln(w, st.yellow("No matching files found."))
		return
	}

	width := termWidth(w)
	// Fixed columns: #(3) + Year(4) + Ext(5) + Size(8) + Lang(8) + MD5(32) + gaps(14) = 74
	// Split remaining budget between Title and Author.
	showMD5 := width >= 115
	fixed := 3 + 4 + 5 + 8 + 8 + 12
	if showMD5 {
		fixed += 32 + 2
	}
	flex := width - fixed
	if flex < 34 {
		flex = 34
	}
	titleW := (flex * 65) / 100
	authorW := flex - titleW
	if titleW < 22 {
		titleW = 22
	}
	if authorW < 12 {
		authorW = 12
	}

	sep := strings.Repeat("─", min(width, fixed+titleW+authorW))
	fmt.Fprintln(w, st.dim(sep))
	if showMD5 {
		fmt.Fprintf(w, "%s  %s  %s  %s  %s  %s  %s  %s\n",
			st.bold(padRight("#", 3)),
			st.bold(padRight("TITLE", titleW)),
			st.bold(padRight("AUTHOR", authorW)),
			st.bold(padRight("YEAR", 4)),
			st.bold(padRight("EXT", 5)),
			st.bold(padRight("SIZE", 8)),
			st.bold(padRight("LANG", 8)),
			st.bold("MD5"),
		)
	} else {
		fmt.Fprintf(w, "%s  %s  %s  %s  %s  %s  %s\n",
			st.bold(padRight("#", 3)),
			st.bold(padRight("TITLE", titleW)),
			st.bold(padRight("AUTHOR", authorW)),
			st.bold(padRight("YEAR", 4)),
			st.bold(padRight("EXT", 5)),
			st.bold(padRight("SIZE", 8)),
			st.bold("LANG"),
		)
	}
	fmt.Fprintln(w, st.dim(sep))

	for i, b := range books {
		num := fmt.Sprintf("%d", i+1)
		title := b.Title
		if b.Series != "" && !strings.Contains(strings.ToLower(title), strings.ToLower(b.Series)) {
			title = fmt.Sprintf("[%s] %s", b.Series, title)
		}
		author := fallbackDash(b.Author)
		year := fallbackDash(b.Year)
		ext := fallbackDash(b.Extension)
		size := fallbackDash(b.Size)
		lang := fallbackDash(b.Language)

		if showMD5 {
			fmt.Fprintf(w, "%s  %s  %s  %s  %s  %s  %s  %s\n",
				st.cyan(padRight(num, 3)),
				padRight(truncate(title, titleW), titleW),
				padRight(truncate(author, authorW), authorW),
				padRight(truncate(year, 4), 4),
				st.green(padRight(truncate(ext, 5), 5)),
				padRight(truncate(size, 8), 8),
				padRight(truncate(lang, 8), 8),
				st.dim(b.MD5),
			)
		} else {
			fmt.Fprintf(w, "%s  %s  %s  %s  %s  %s  %s\n",
				st.cyan(padRight(num, 3)),
				padRight(truncate(title, titleW), titleW),
				padRight(truncate(author, authorW), authorW),
				padRight(truncate(year, 4), 4),
				st.green(padRight(truncate(ext, 5), 5)),
				padRight(truncate(size, 8), 8),
				truncate(lang, 8),
			)
			if b.MD5 != "" {
				fmt.Fprintf(w, "     %s\n", st.dim("md5: "+b.MD5))
			}
		}
	}
}

func renderBookInfo(w io.Writer, info *libgen.BookInfo, st styler) {
	printField := func(label, val string) {
		if strings.TrimSpace(val) == "" {
			return
		}
		fmt.Fprintf(w, "%s %s\n", st.bold(padRight(label+":", 14)), val)
	}

	fmt.Fprintln(w, st.cyan("=== File Metadata ==="))
	printField("Title", info.Title)
	printField("Series", info.Series)
	printField("Author(s)", info.Author)
	printField("Publisher", info.Publisher)
	printField("Year", info.Year)
	printField("ISBN", info.ISBN)
	printField("File Name", info.FileName)
	printField("File Size", info.FileSize)
	printField("Extension", info.Extension)
	printField("Topic", info.Topic)
	printField("OCR", info.OCR)
	printField("File ID", info.FileID)
	printField("MD5", info.MD5)
	printField("Cover", info.CoverURL)
	printField("Direct URL", info.DownloadURL)

	if len(info.Hashes) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, st.cyan("=== Hashes ==="))
		keys := make([]string, 0, len(info.Hashes))
		for k := range info.Hashes {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			printField(k, info.Hashes[k])
		}
	}

	if len(info.Mirrors) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, st.cyan("=== Mirrors ==="))
		for _, m := range info.Mirrors {
			fmt.Fprintf(w, "  %-16s %s\n", m.Name, st.dim(m.URL))
		}
	}

	if info.BibTeX != "" {
		fmt.Fprintln(w)
		fmt.Fprintln(w, st.cyan("=== BibTeX ==="))
		fmt.Fprintln(w, info.BibTeX)
	}
}

func fallbackDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func truncate(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	if maxRunes <= 1 {
		return "…"
	}
	runes := []rune(s)
	return string(runes[:maxRunes-1]) + "…"
}

func padRight(s string, width int) string {
	n := utf8.RuneCountInString(s)
	if n >= width {
		return s
	}
	return s + strings.Repeat(" ", width-n)
}
