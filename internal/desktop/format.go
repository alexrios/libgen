package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/alexrios/libgen/internal/libgen"
)

// FormatBytes formats a byte count into a concise IEC string.
func FormatBytes(b int64) string {
	if b < 0 {
		return "—"
	}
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

// FormatETA formats a remaining download duration compactly.
func FormatETA(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	d = d.Round(time.Second)
	if d < time.Second {
		return "<1s"
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

// SanitizeSingleLine collapses newlines, tabs, and repeated whitespace.
func SanitizeSingleLine(s string) string {
	if s == "" {
		return ""
	}
	return strings.Join(strings.Fields(s), " ")
}

// ShortHash returns up to n characters of a hash string.
func ShortHash(h string, n int) string {
	h = strings.TrimSpace(h)
	if n <= 0 || len(h) <= n {
		return h
	}
	return h[:n]
}

// FilterBooks applies client-side extension and language substring filters.
func FilterBooks(books []libgen.Book, exts []string, lang string) []libgen.Book {
	if len(books) == 0 {
		return nil
	}
	var extSet map[string]bool
	if len(exts) > 0 {
		extSet = make(map[string]bool, len(exts))
		for _, e := range exts {
			clean := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(e), "."))
			if clean != "" {
				extSet[clean] = true
			}
		}
	}
	langNorm := strings.ToLower(strings.TrimSpace(lang))
	if len(extSet) == 0 && langNorm == "" {
		out := make([]libgen.Book, len(books))
		copy(out, books)
		return out
	}

	out := make([]libgen.Book, 0, len(books))
	for _, b := range books {
		if len(extSet) > 0 {
			bExt := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(b.Extension), "."))
			if !extSet[bExt] {
				continue
			}
		}
		if langNorm != "" && !strings.Contains(strings.ToLower(b.Language), langNorm) {
			continue
		}
		out = append(out, b)
	}
	return out
}

// SynthesizeBibTeX generates a local BibTeX entry from search-row metadata.
func SynthesizeBibTeX(book libgen.Book) string {
	key := "libgen"
	if len(book.MD5) >= 8 {
		key = "book_" + strings.ToLower(book.MD5[:8])
	}
	var b strings.Builder
	b.WriteString("@book{" + key + ",\n")
	if v := SanitizeSingleLine(book.Title); v != "" {
		b.WriteString("  title     = {" + v + "},\n")
	}
	if v := SanitizeSingleLine(book.Author); v != "" {
		b.WriteString("  author    = {" + v + "},\n")
	}
	if v := SanitizeSingleLine(book.Publisher); v != "" {
		b.WriteString("  publisher = {" + v + "},\n")
	}
	if v := SanitizeSingleLine(book.Year); v != "" {
		b.WriteString("  year      = {" + v + "},\n")
	}
	if v := SanitizeSingleLine(book.Series); v != "" {
		b.WriteString("  series    = {" + v + "},\n")
	}
	if v := SanitizeSingleLine(book.ISBN); v != "" {
		b.WriteString("  isbn      = {" + v + "},\n")
	}
	b.WriteString("}")
	return b.String()
}

// SaveBibTeXFallback writes a BibTeX entry to <outputDir>/<md5>.bib.
func SaveBibTeXFallback(outputDir, md5, bib string) (string, error) {
	dir := strings.TrimSpace(outputDir)
	if dir == "" {
		dir = "."
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create output dir: %w", err)
	}
	name := strings.TrimSpace(md5)
	if name == "" {
		name = "citation"
	}
	dest := filepath.Join(dir, name+".bib")
	if err := os.WriteFile(dest, []byte(strings.TrimSpace(bib)+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("write %s: %w", dest, err)
	}
	return dest, nil
}

// ParseTopics parses a comma-separated list of topic aliases into LibGen+ codes.
func ParseTopics(raw string) ([]string, error) {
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

// ParseColumns parses a comma-separated list of column aliases into LibGen+ codes.
func ParseColumns(raw string) ([]string, error) {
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

// ParseExtCSV splits a comma-separated extension list into normalized lowercase tokens.
func ParseExtCSV(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	seen := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		p := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(part), "."))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// SortedMapKeys returns map keys in ascending order.
func SortedMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// MirrorDisplayHost returns a concise host label for a mirror URL.
func MirrorDisplayHost(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimRight(s, "/")
	return s
}

// CompactPath shortens long absolute directory paths for sidebar cards.
func CompactPath(p string) string {
	if p == "" || p == "." {
		return "Current folder (.)"
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home) {
		rel := strings.TrimPrefix(p, home)
		if rel == "" {
			return "~"
		}
		return "~" + rel
	}
	return p
}

// BookSubtitle builds a clean desktop subtitle line ("Author · Year · Publisher").
func BookSubtitle(b libgen.Book) string {
	var parts []string
	if v := SanitizeSingleLine(b.Author); v != "" {
		parts = append(parts, v)
	}
	if v := SanitizeSingleLine(b.Year); v != "" {
		parts = append(parts, v)
	}
	if v := SanitizeSingleLine(b.Publisher); v != "" {
		parts = append(parts, v)
	}
	if len(parts) == 0 {
		return "Unknown author"
	}
	return strings.Join(parts, " · ")
}
