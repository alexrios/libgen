package desktop

import (
	"context"
	"strings"
	"time"

	"github.com/alexrios/libgen/internal/libgen"
)

// FilterOption maps a LibGen+ query code to a display label.
type FilterOption struct {
	Code  string
	Label string
}

// TopicOptions lists LibGen+ topic filters in display order.
var TopicOptions = []FilterOption{
	{Code: "l", Label: "Books"},
	{Code: "f", Label: "Fiction"},
	{Code: "c", Label: "Comics"},
	{Code: "a", Label: "Articles"},
	{Code: "m", Label: "Magazines"},
	{Code: "r", Label: "Russian"},
	{Code: "s", Label: "Standards"},
}

// ColumnOptions lists LibGen+ search columns in display order.
var ColumnOptions = []FilterOption{
	{Code: "t", Label: "Title"},
	{Code: "a", Label: "Author"},
	{Code: "s", Label: "Series"},
	{Code: "y", Label: "Year"},
	{Code: "p", Label: "Publisher"},
	{Code: "i", Label: "ISBN"},
}

// SortOptions lists server-side sort fields (empty = default relevance).
var SortOptions = []FilterOption{
	{Code: "", Label: "Relevance"},
	{Code: "year", Label: "Year"},
	{Code: "title", Label: "Title"},
	{Code: "author", Label: "Author"},
	{Code: "size", Label: "Size"},
	{Code: "ext", Label: "Format"},
	{Code: "time", Label: "Date Added"},
	{Code: "id", Label: "ID"},
	{Code: "publisher", Label: "Publisher"},
	{Code: "series", Label: "Series"},
}

// PerPageOptions lists valid results-per-page values.
var PerPageOptions = []int{25, 50, 100}

// QuickFormatOptions lists sidebar quick-filter format chips.
var QuickFormatOptions = []FilterOption{
	{Code: "", Label: "All"},
	{Code: "pdf", Label: "PDF"},
	{Code: "epub", Label: "EPUB"},
	{Code: "djvu", Label: "DJVU"},
	{Code: "mobi", Label: "MOBI"},
	{Code: "azw3", Label: "AZW3"},
}

// SampleQuery defines a starter public-domain search card.
type SampleQuery struct {
	Title string
	Query string
	Hint  string
}

// DefaultSampleQueries lists public-domain works shown on the welcome screen.
var DefaultSampleQueries = []SampleQuery{
	{Title: "Moby-Dick", Query: "moby dick", Hint: "Herman Melville · Classic Fiction"},
	{Title: "Pride and Prejudice", Query: "pride and prejudice", Hint: "Jane Austen · Classic Fiction"},
	{Title: "Meditations", Query: "meditations marcus aurelius", Hint: "Marcus Aurelius · Philosophy"},
	{Title: "SICP", Query: "sicp", Hint: "Structure & Interpretation of Computer Programs"},
}

// Config configures the native desktop GUI session and injectable hooks for testing.
type Config struct {
	Client         *libgen.Client // if nil, created via libgen.NewClient(Mirror, Timeout)
	Mirror         string
	Timeout        time.Duration
	OutputDir      string
	InitialQuery   string
	InitialTopics  []string
	InitialColumns []string
	InitialExt     []string
	InitialLang    string
	InitialSort    string
	InitialOrder   string
	InitialPerPage int
	GoogleMode     bool

	// Optional overrides and testability hooks:
	Mirrors         []string // defaults to libgen.KnownMirrors
	SampleQueries   []SampleQuery
	CheckMirrorFunc func(ctx context.Context, mirrorURL string, timeout time.Duration) libgen.MirrorStatus
	CopyFunc        func(text string) error
	OpenURLFunc     func(url string)
	OpenFileFunc    func(path string)
	RevealFileFunc  func(path string)
	PickDirFunc     func(current string, done func(dir string))
}

func (cfg Config) effectiveMirror() string {
	if m := strings.TrimSpace(cfg.Mirror); m != "" {
		return strings.TrimRight(m, "/")
	}
	if cfg.Client != nil && strings.TrimSpace(cfg.Client.BaseURL) != "" {
		return strings.TrimRight(cfg.Client.BaseURL, "/")
	}
	return libgen.DefaultMirror
}

func (cfg Config) effectiveTimeout() time.Duration {
	if cfg.Timeout > 0 {
		return cfg.Timeout
	}
	return 30 * time.Second
}

func (cfg Config) effectiveOutputDir() string {
	if d := strings.TrimSpace(cfg.OutputDir); d != "" {
		return d
	}
	return "."
}

func (cfg Config) effectiveMirrors() []string {
	if len(cfg.Mirrors) > 0 {
		out := make([]string, len(cfg.Mirrors))
		copy(out, cfg.Mirrors)
		return out
	}
	out := make([]string, len(libgen.KnownMirrors))
	copy(out, libgen.KnownMirrors)
	return out
}

func (cfg Config) effectivePerPage() int {
	if cfg.InitialPerPage == 25 || cfg.InitialPerPage == 50 || cfg.InitialPerPage == 100 {
		return cfg.InitialPerPage
	}
	return 25
}

func (cfg Config) effectiveOrder() string {
	if strings.EqualFold(strings.TrimSpace(cfg.InitialOrder), "asc") {
		return "asc"
	}
	return "desc"
}
