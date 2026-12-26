package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexrios/libgen/internal/libgen"
)

func TestFormatHelpers(t *testing.T) {
	if got := FormatBytes(-1); got != "—" {
		t.Fatalf("FormatBytes(-1) = %q, want —", got)
	}
	if got := FormatBytes(2048); got != "2.0 KiB" {
		t.Fatalf("FormatBytes(2048) = %q, want 2.0 KiB", got)
	}
	if got := FormatETA(2*time.Minute + 9*time.Second); got != "2m09s" {
		t.Fatalf("FormatETA = %q, want 2m09s", got)
	}
	if got := MirrorDisplayHost("https://libgen.li/"); got != "libgen.li" {
		t.Fatalf("MirrorDisplayHost = %q, want libgen.li", got)
	}
	sub := BookSubtitle(libgen.Book{Author: "Melville", Year: "1851", Publisher: "Harper"})
	if sub != "Melville · 1851 · Harper" {
		t.Fatalf("BookSubtitle = %q", sub)
	}
}

func TestFilterBooksAndParsers(t *testing.T) {
	books := []libgen.Book{
		{Title: "A", Extension: "pdf", Language: "English"},
		{Title: "B", Extension: "EPUB", Language: "Portuguese"},
		{Title: "C", Extension: "djvu", Language: "English / Russian"},
	}
	if got := FilterBooks(books, []string{"pdf", ".epub"}, ""); len(got) != 2 {
		t.Fatalf("ext filter len = %d, want 2", len(got))
	}
	if got := FilterBooks(books, nil, "portuguese"); len(got) != 1 || got[0].Title != "B" {
		t.Fatalf("lang filter got %+v", got)
	}

	topics, err := ParseTopics("books,fiction,l")
	if err != nil || len(topics) != 2 {
		t.Fatalf("ParseTopics = (%v, %v)", topics, err)
	}
	if _, err := ParseTopics("invalid"); err == nil {
		t.Fatal("expected error for invalid topic")
	}
	cols, err := ParseColumns("title,author,t")
	if err != nil || len(cols) != 2 {
		t.Fatalf("ParseColumns = (%v, %v)", cols, err)
	}
	if _, err := ParseColumns("invalid"); err == nil {
		t.Fatal("expected error for invalid column")
	}
	if exts := ParseExtCSV(" PDF, .epub, pdf "); len(exts) != 2 {
		t.Fatalf("ParseExtCSV = %v", exts)
	}
}

func TestInfoCacheFIFOCap100(t *testing.T) {
	cache := NewInfoCache(MaxInfoCacheEntries)
	for i := 0; i < MaxInfoCacheEntries+10; i++ {
		key := fmt.Sprintf("%032x", i)
		cache.Set(key, &libgen.BookInfo{MD5: key, Title: fmt.Sprintf("Book %d", i)})
	}
	if cache.Len() != MaxInfoCacheEntries {
		t.Fatalf("cache len = %d, want %d", cache.Len(), MaxInfoCacheEntries)
	}
	for i := 0; i < 10; i++ {
		if _, ok := cache.Get(fmt.Sprintf("%032x", i)); ok {
			t.Fatalf("expected entry %d evicted", i)
		}
	}
	keep := fmt.Sprintf("%032x", 10)
	if _, ok := cache.Get(keep); !ok {
		t.Fatalf("expected entry 10 kept")
	}
}

func TestBibTeXSynthesisAndSave(t *testing.T) {
	book := libgen.Book{MD5: "0123456789abcdef0123456789abcdef", Title: "SICP", Author: "Abelson & Sussman"}
	bib := SynthesizeBibTeX(book)
	if !strings.Contains(bib, "@book{book_01234567,") {
		t.Fatalf("unexpected bib: %q", bib)
	}
	dir := t.TempDir()
	dest, err := SaveBibTeXFallback(dir, book.MD5, bib)
	if err != nil {
		t.Fatalf("SaveBibTeXFallback: %v", err)
	}
	data, err := os.ReadFile(filepath.Clean(dest))
	if err != nil || !strings.Contains(string(data), "SICP") {
		t.Fatalf("saved bib unexpected: err=%v data=%q", err, string(data))
	}
}
