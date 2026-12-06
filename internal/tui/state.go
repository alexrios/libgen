package tui

import (
	"context"
	"fmt"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/failsafe-go/failsafe-go/bulkhead"

	"github.com/alexrios/libgen/internal/libgen"
)

// FocusArea identifies which pane currently receives keyboard navigation.
type FocusArea int

const (
	FocusResults FocusArea = iota
	FocusSearch
	FocusDetail
	FocusDownloads
)

// ModalKind identifies the currently active centered overlay modal.
type ModalKind int

const (
	ModalNone ModalKind = iota
	ModalHelp
	ModalMirrors
	ModalFilters
)

// DetailTab identifies which sub-tab is active inside the Detail pane.
type DetailTab int

const (
	DetailOverview DetailTab = iota
	DetailMirrors
	DetailBibTeX
)

// ToastLevel controls the accent color and badge for transient toast notifications.
type ToastLevel int

const (
	ToastInfo ToastLevel = iota
	ToastSuccess
	ToastWarning
	ToastError
)

// Toast represents a single transient floating notification.
type Toast struct {
	ID      int
	Title   string
	Message string
	Level   ToastLevel
}

// DownloadStatus tracks the lifecycle of an async file download.
type DownloadStatus int

const (
	DownloadQueued DownloadStatus = iota
	DownloadResolving
	DownloadRunning
	DownloadRetrying
	DownloadFallback
	DownloadDone
	DownloadFailed
	DownloadCanceled
)

// DownloadItem tracks live progress, retries, IPFS fallback, and completion state.
type DownloadItem struct {
	ID          int
	MD5         string
	Title       string
	FileName    string
	Path        string
	Status      DownloadStatus
	StatusText  string // live OnStatus message (retry/IPFS fallback)
	Downloaded  int64
	Total       int64
	SpeedBps    float64
	StartedAt   time.Time
	FinishedAt  time.Time
	MD5Verified bool
	Error       string

	cancel context.CancelFunc
	events chan tea.Msg
}

// IsActive reports whether the download is still in flight.
func (d *DownloadItem) IsActive() bool {
	if d == nil {
		return false
	}
	switch d.Status {
	case DownloadQueued, DownloadResolving, DownloadRunning, DownloadRetrying, DownloadFallback:
		return true
	default:
		return false
	}
}

// Progress returns completion fraction in [0, 1], or -1 when total size is unknown.
func (d *DownloadItem) Progress() float64 {
	if d == nil || d.Total <= 0 {
		return -1
	}
	p := float64(d.Downloaded) / float64(d.Total)
	if p < 0 {
		return 0
	}
	if p > 1 {
		return 1
	}
	return p
}

// ETA estimates remaining download duration, or 0 if indeterminate.
func (d *DownloadItem) ETA() time.Duration {
	if d == nil || d.Total <= 0 || d.Downloaded >= d.Total || d.SpeedBps <= 0 {
		return 0
	}
	secs := float64(d.Total-d.Downloaded) / d.SpeedBps
	return (time.Duration(secs * float64(time.Second))).Round(time.Second)
}

// MirrorEntry holds the live probe state for a single LibGen+ mirror.
type MirrorEntry struct {
	URL      string
	Checking bool
	Checked  bool
	Status   libgen.MirrorStatus
}

// FilterOption maps a LibGen+ query code to a human-readable label.
type FilterOption struct {
	Code  string
	Label string
}

// TopicOptions lists the LibGen+ topic filter choices in display order.
var TopicOptions = []FilterOption{
	{Code: "l", Label: "Books"},
	{Code: "f", Label: "Fiction"},
	{Code: "c", Label: "Comics"},
	{Code: "a", Label: "Articles"},
	{Code: "m", Label: "Mags"},
	{Code: "r", Label: "Rus"},
	{Code: "s", Label: "Std"},
}

// ColumnOptions lists the LibGen+ search column choices in display order.
var ColumnOptions = []FilterOption{
	{Code: "t", Label: "Title"},
	{Code: "a", Label: "Author"},
	{Code: "s", Label: "Series"},
	{Code: "y", Label: "Year"},
	{Code: "p", Label: "Publisher"},
	{Code: "i", Label: "ISBN"},
}

// SortOptions lists the supported server-side sort fields (empty = default relevance).
var SortOptions = []FilterOption{
	{Code: "", Label: "default"},
	{Code: "year", Label: "year"},
	{Code: "title", Label: "title"},
	{Code: "author", Label: "author"},
	{Code: "size", Label: "size"},
	{Code: "ext", Label: "ext"},
	{Code: "time", Label: "time"},
	{Code: "id", Label: "id"},
	{Code: "publisher", Label: "publisher"},
	{Code: "series", Label: "series"},
}

// PerPageOptions lists the valid results-per-page values supported by LibGen+.
var PerPageOptions = []int{25, 50, 100}

// QuickExtCycle defines the quick-cycle extension filter sequence bound to `e`.
var QuickExtCycle = []string{"", "pdf", "epub", "djvu"}

// FilterFormState holds the interactive state for the Filter modal.
type FilterFormState struct {
	Section    int // 0=Topics, 1=Columns, 2=Ext, 3=Lang, 4=Sort, 5=Order, 6=PerPage, 7=GoogleMode
	ItemCursor int
	Topics     map[string]bool
	Columns    map[string]bool
	ExtInput   textinput.Model
	LangInput  textinput.Model
	SortIdx    int
	OrderDesc  bool
	PerPage    int
	GoogleMode bool
}

// SampleQuery defines a quick-start public-domain query shown on the Welcome screen.
type SampleQuery struct {
	Key   string
	Query string
	Hint  string
}

// DefaultSampleQueries lists public-domain works safe for quick exploration.
var DefaultSampleQueries = []SampleQuery{
	{Key: "1", Query: "moby dick", Hint: "Herman Melville (public domain)"},
	{Key: "2", Query: "pride and prejudice", Hint: "Jane Austen (public domain)"},
	{Key: "3", Query: "meditations marcus aurelius", Hint: "Stoic classic (public domain)"},
	{Key: "4", Query: "sicp", Hint: "Structure & Interpretation of Computer Programs"},
}

// Config configures the Bubble Tea TUI session and optional testability hooks.
type Config struct {
	Client         *libgen.Client // if nil, created via libgen.NewClient(Mirror, Timeout)
	Mirror         string
	Timeout        time.Duration
	OutputDir      string
	NoColor        bool
	InitialQuery   string
	InitialTopics  []string
	InitialColumns []string
	InitialExt     []string
	InitialLang    string
	InitialSort    string
	InitialOrder   string
	InitialPerPage int
	GoogleMode     bool

	// Testability hooks (optional; sensible defaults used when nil):
	Mirrors         []string // defaults to libgen.KnownMirrors
	CheckMirrorFunc func(ctx context.Context, mirrorURL string, timeout time.Duration) libgen.MirrorStatus
	CopyFunc        func(text string) error
	ProgramOpts     []tea.ProgramOption
}

// Model is the root Bubble Tea model shared between the core engine and view layer.
type Model struct {
	// Layout & UI
	Width       int
	Height      int
	Theme       Theme
	Keys        KeyMap
	Focus       FocusArea
	Modal       ModalKind
	Spinner     spinner.Model
	SearchInput textinput.Model

	// Query & Results
	Query         string
	SearchOpts    libgen.SearchOptions
	ExtFilter     []string
	LangFilter    string
	Result        *libgen.SearchResult
	VisibleBooks  []libgen.Book
	Cursor        int
	ListOffset    int
	Searching     bool
	SearchErr     string
	SampleQueries []SampleQuery

	// Detail Pane
	DetailTab    DetailTab
	DetailScroll int
	InfoCache    map[string]*libgen.BookInfo
	InfoLoading  map[string]bool
	InfoErrors   map[string]string

	// Downloads
	Downloads          []*DownloadItem
	DownloadDrawerOpen bool
	DownloadCursor     int
	OutputDir          string

	// Mirrors & Filters
	ActiveMirror        string
	ActiveMirrorLatency time.Duration
	ActiveMirrorErr     string
	Mirrors             []MirrorEntry
	MirrorCursor        int
	FilterForm          FilterFormState

	// Feedback
	Toast       *Toast
	ConfirmQuit bool

	// Unexported engine state owned by tui-core
	ctx               context.Context
	client            *libgen.Client
	timeout           time.Duration
	checkMirrorFn     func(ctx context.Context, mirrorURL string, timeout time.Duration) libgen.MirrorStatus
	copyFn            func(text string) error
	searchSeq         int
	searchCancel      context.CancelFunc
	infoDebounceSeq   int
	nextDownloadID    int
	nextToastID       int
	quickExtIdx       int
	mirrorProbeSeq    int
	mirrorProbeCancel context.CancelFunc
	downloadBulkhead  bulkhead.Bulkhead[*libgen.DownloadResult]
	infoCacheOrder    []string
}

// SelectedBook returns the currently highlighted book in VisibleBooks, if any.
func (m Model) SelectedBook() (libgen.Book, bool) {
	if len(m.VisibleBooks) == 0 || m.Cursor < 0 || m.Cursor >= len(m.VisibleBooks) {
		return libgen.Book{}, false
	}
	return m.VisibleBooks[m.Cursor], true
}

// SelectedInfo returns cached BookInfo, loading state, and error message for the selected book.
func (m Model) SelectedInfo() (*libgen.BookInfo, bool, string) {
	book, ok := m.SelectedBook()
	if !ok || book.MD5 == "" {
		return nil, false, ""
	}
	info := m.InfoCache[book.MD5]
	loading := m.InfoLoading[book.MD5]
	errMsg := m.InfoErrors[book.MD5]
	return info, loading, errMsg
}

// HasActiveFilters reports whether any non-default server or client filter is active.
func (m Model) HasActiveFilters() bool {
	if len(m.ExtFilter) > 0 || m.LangFilter != "" {
		return true
	}
	if len(m.SearchOpts.Topics) > 0 && len(m.SearchOpts.Topics) < len(TopicOptions) {
		return true
	}
	if len(m.SearchOpts.Columns) > 0 && len(m.SearchOpts.Columns) < len(ColumnOptions) {
		return true
	}
	if m.SearchOpts.SortBy != "" || m.SearchOpts.GoogleMode {
		return true
	}
	if m.SearchOpts.PerPage != 0 && m.SearchOpts.PerPage != 25 {
		return true
	}
	return false
}

// ActiveDownloadCount returns the number of downloads currently in progress.
func (m Model) ActiveDownloadCount() int {
	n := 0
	for _, d := range m.Downloads {
		if d.IsActive() {
			n++
		}
	}
	return n
}

// CompletedDownloadCount returns the number of finished downloads.
func (m Model) CompletedDownloadCount() int {
	n := 0
	for _, d := range m.Downloads {
		if d.Status == DownloadDone {
			n++
		}
	}
	return n
}

// FailedDownloadCount returns the number of failed downloads.
func (m Model) FailedDownloadCount() int {
	n := 0
	for _, d := range m.Downloads {
		if d.Status == DownloadFailed {
			n++
		}
	}
	return n
}

// IsWide reports whether the terminal supports the wide 2-pane table layout (>= 130 cols).
func (m Model) IsWide() bool {
	return m.Width >= 130
}

// IsSplit reports whether the terminal supports the side-by-side split layout (>= 100 cols).
func (m Model) IsSplit() bool {
	return m.Width >= 100
}

// DrawerHeight returns the exact vertical height (in terminal lines) allocated to the
// download manager drawer so layout and scroll calculations always match.
func (m Model) DrawerHeight() int {
	if !m.DownloadDrawerOpen || len(m.Downloads) == 0 {
		return 0
	}
	if m.Height < 16 {
		return 0
	}
	h := len(m.Downloads) + 2
	if h > 5 {
		h = 5
	}
	if m.Height < 20 && h > 3 {
		h = 3
	}
	return h
}

// BodyHeight returns the exact vertical height allocated to the main results/detail body.
func (m Model) BodyHeight() int {
	h := m.Height - 4 - m.DrawerHeight()
	if h < 3 {
		return 3
	}
	return h
}

// ListViewportHeight returns the number of visible book rows inside the results pane.
func (m Model) ListViewportHeight() int {
	// Body height minus top/bottom borders (2) and column header row (1).
	rows := m.BodyHeight() - 3
	if rows < 1 {
		return 1
	}
	return rows
}

// FormatBytes formats a byte count into a concise human-readable IEC string.
func (m Model) FormatBytes(b int64) string {
	return FormatBytes(b)
}

// FormatBytes formats a byte count into a concise human-readable IEC string.
func FormatBytes(b int64) string {
	if b < 0 {
		return "?"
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
