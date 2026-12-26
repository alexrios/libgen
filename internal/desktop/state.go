package desktop

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/failsafe-go/failsafe-go/bulkhead"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/alexrios/libgen/internal/libgen"
)

const (
	// MaxInfoCacheEntries caps the FIFO BookInfo cache size.
	MaxInfoCacheEntries = 100
	// MaxConcurrentDownloads caps simultaneous active downloads via failsafe-go bulkhead.
	MaxConcurrentDownloads = 2
	// InfoDebounceDelay throttles lazy BookInfo fetches when stepping through rows.
	InfoDebounceDelay = 150 * time.Millisecond
)

// NavSection identifies the active top-level desktop view.
type NavSection int

const (
	NavExplore NavSection = iota
	NavDownloads
	NavMirrors
)

// AppearanceMode controls whether the window follows the OS theme or forces light/dark.
type AppearanceMode int

const (
	AppearanceSystem AppearanceMode = iota
	AppearanceLight
	AppearanceDark
)

// DetailTab identifies which sub-tab is active inside the Book Inspector.
type DetailTab int

const (
	DetailOverview DetailTab = iota
	DetailMirrors
	DetailBibTeX
)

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

// Label returns a friendly desktop status label.
func (st DownloadStatus) Label() string {
	switch st {
	case DownloadQueued:
		return "Queued"
	case DownloadResolving:
		return "Resolving"
	case DownloadRunning:
		return "Downloading"
	case DownloadRetrying:
		return "Retrying"
	case DownloadFallback:
		return "IPFS Fallback"
	case DownloadDone:
		return "Completed"
	case DownloadFailed:
		return "Failed"
	case DownloadCanceled:
		return "Canceled"
	default:
		return "Unknown"
	}
}

// DownloadItem is an immutable snapshot of a download tracked in reactive state.
type DownloadItem struct {
	ID          int
	Rev         int
	MD5         string
	Title       string
	Author      string
	Extension   string
	FileName    string
	Path        string
	Status      DownloadStatus
	StatusText  string
	Downloaded  int64
	Total       int64
	SpeedBps    float64
	StartedAt   time.Time
	FinishedAt  time.Time
	MD5Verified bool
	Error       string
}

// IsActive reports whether the download is still in flight.
func (d DownloadItem) IsActive() bool {
	switch d.Status {
	case DownloadQueued, DownloadResolving, DownloadRunning, DownloadRetrying, DownloadFallback:
		return true
	default:
		return false
	}
}

// Progress returns completion fraction in [0, 1], or -1 when total size is unknown.
func (d DownloadItem) Progress() float64 {
	if d.Total <= 0 {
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
func (d DownloadItem) ETA() time.Duration {
	if d.Total <= 0 || d.Downloaded >= d.Total || d.SpeedBps <= 0 {
		return 0
	}
	secs := float64(d.Total-d.Downloaded) / d.SpeedBps
	return (time.Duration(secs * float64(time.Second))).Round(time.Second)
}

// MirrorEntry holds live probe state for a single LibGen+ mirror.
type MirrorEntry struct {
	URL      string
	Checking bool
	Checked  bool
	Status   libgen.MirrorStatus
}

// InfoCache is a FIFO-bounded cache mapping lowercase MD5 hashes to *libgen.BookInfo.
type InfoCache struct {
	max   int
	items map[string]*libgen.BookInfo
	order []string
}

// NewInfoCache constructs a FIFO cache capped at max entries.
func NewInfoCache(max int) *InfoCache {
	if max <= 0 {
		max = MaxInfoCacheEntries
	}
	return &InfoCache{
		max:   max,
		items: make(map[string]*libgen.BookInfo),
	}
}

// Get retrieves a cached BookInfo by MD5.
func (c *InfoCache) Get(md5 string) (*libgen.BookInfo, bool) {
	if c == nil || md5 == "" {
		return nil, false
	}
	v, ok := c.items[strings.ToLower(md5)]
	return v, ok
}

// Set inserts or updates a BookInfo, evicting the oldest inserted entry when full.
func (c *InfoCache) Set(md5 string, info *libgen.BookInfo) {
	if c == nil || md5 == "" || info == nil {
		return
	}
	key := strings.ToLower(md5)
	if _, exists := c.items[key]; exists {
		c.items[key] = info
		return
	}
	for len(c.order) >= c.max && c.max > 0 {
		evict := c.order[0]
		c.order = c.order[1:]
		delete(c.items, evict)
	}
	c.items[key] = info
	c.order = append(c.order, key)
}

// Len returns the current cached entry count.
func (c *InfoCache) Len() int {
	if c == nil {
		return 0
	}
	return len(c.items)
}

// FilterFormState holds reactive values edited inside the Advanced Filters dialog.
type FilterFormState struct {
	Topics     *core.Signal[map[string]bool]
	Columns    *core.Signal[map[string]bool]
	ExtInput   *core.Signal[string]
	LangInput  *core.Signal[string]
	SortBy     *core.Signal[string]
	OrderDesc  *core.Signal[bool]
	PerPage    *core.Signal[int]
	GoogleMode *core.Signal[bool]
}

// Store owns the reactive state and async coordination for the native desktop app.
// All signal mutations occur on the NSGo graph goroutine via cx.Post.
type Store struct {
	cx      *core.Scope
	Toaster *ui.Toaster

	// Navigation & theme
	Section    *core.Signal[NavSection]
	Appearance *core.Signal[AppearanceMode]

	// Dialogs
	FiltersDialogOpen *core.Signal[bool]
	CommandOpen       *core.Signal[bool]
	ConfirmQuitOpen   *core.Signal[bool]

	// Search & results
	QueryInput   *core.Signal[string]
	ActiveQuery  *core.Signal[string]
	SearchOpts   *core.Signal[libgen.SearchOptions]
	ExtFilter    *core.Signal[[]string]
	LangFilter   *core.Signal[string]
	Result       *core.Signal[*libgen.SearchResult]
	VisibleBooks *core.Signal[[]libgen.Book]
	SelectedIdx  *core.Signal[int]
	Searching    *core.Signal[bool]
	SearchErr    *core.Signal[string]

	// Inspector
	DetailTab *core.Signal[DetailTab]
	InfoRev   *core.Signal[int]

	// Downloads
	Downloads *core.Signal[[]DownloadItem]
	OutputDir *core.Signal[string]

	// Mirrors
	ActiveMirror    *core.Signal[string]
	ActiveMirrorLat *core.Signal[time.Duration]
	ActiveMirrorErr *core.Signal[string]
	Mirrors         *core.Signal[[]MirrorEntry]

	// Filter modal draft
	FilterForm FilterFormState

	// Derived memos
	ActiveDLCount     *core.Memo[int]
	DoneDLCount       *core.Memo[int]
	FailedDLCount     *core.Memo[int]
	ActiveFilterCount *core.Memo[int]

	// Config / refs
	SampleQueries  []SampleQuery
	SearchInputRef *core.Ref
	ResultsScroll  *core.Ref

	// Internal engine state (graph-goroutine owned except ctx)
	ctx               context.Context
	cancel            context.CancelFunc
	post              func(func())
	after             func(time.Duration, func()) func() bool
	client            *libgen.Client
	timeout           time.Duration
	checkMirrorFn     func(ctx context.Context, mirrorURL string, timeout time.Duration) libgen.MirrorStatus
	copyFn            func(text string) error
	openURLFn         func(url string)
	openFileFn        func(path string)
	revealFileFn      func(path string)
	pickDirFn         func(current string, done func(dir string))
	downloadBulkhead  bulkhead.Bulkhead[*libgen.DownloadResult]
	infoCache         *InfoCache
	infoLoading       map[string]bool
	infoErrors        map[string]string
	searchSeq         int
	searchCancel      context.CancelFunc
	infoDebounceStop  func() bool
	mirrorProbeSeq    int
	mirrorProbeCancel context.CancelFunc
	nextDownloadID    int
	nextDownloadRev   int
	downloadCancels   map[int]context.CancelFunc
	downloadDoneCh    map[int]chan struct{}
	LastToastTitle    string
	LastToastType     ui.ToastType
}

// NewStore initializes a Store bound to cx and registers cleanup on scope disposal.
func NewStore(cx *core.Scope, cfg Config) *Store {
	ctx, cancel := context.WithCancel(context.Background())

	mirror := cfg.effectiveMirror()
	timeout := cfg.effectiveTimeout()
	client := cfg.Client
	if client == nil {
		client = libgen.NewClient(mirror, timeout)
	}
	checkFn := cfg.CheckMirrorFunc
	if checkFn == nil {
		checkFn = libgen.CheckMirror
	}
	samples := cfg.SampleQueries
	if len(samples) == 0 {
		samples = DefaultSampleQueries
	}

	rawMirrors := cfg.effectiveMirrors()
	mirrorEntries := make([]MirrorEntry, len(rawMirrors))
	for i, u := range rawMirrors {
		mirrorEntries[i] = MirrorEntry{URL: strings.TrimRight(u, "/")}
	}

	initOpts := libgen.SearchOptions{
		Query:      strings.TrimSpace(cfg.InitialQuery),
		Columns:    slices.Clone(cfg.InitialColumns),
		Topics:     slices.Clone(cfg.InitialTopics),
		Page:       1,
		PerPage:    cfg.effectivePerPage(),
		SortBy:     strings.TrimSpace(cfg.InitialSort),
		OrderMode:  cfg.effectiveOrder(),
		GoogleMode: cfg.GoogleMode,
	}

	s := &Store{
		cx:      cx,
		Toaster: ui.NewToaster(cx),

		Section:           core.NewSignal(cx, NavExplore),
		Appearance:        core.NewSignal(cx, AppearanceSystem),
		FiltersDialogOpen: core.NewSignal(cx, false),
		CommandOpen:       core.NewSignal(cx, false),
		ConfirmQuitOpen:   core.NewSignal(cx, false),

		QueryInput:   core.NewSignal(cx, strings.TrimSpace(cfg.InitialQuery)),
		ActiveQuery:  core.NewSignal(cx, strings.TrimSpace(cfg.InitialQuery)),
		SearchOpts:   core.NewSignalFunc(cx, initOpts, equalSearchOpts),
		ExtFilter:    core.NewSignalFunc(cx, slices.Clone(cfg.InitialExt), slices.Equal[[]string]),
		LangFilter:   core.NewSignal(cx, strings.TrimSpace(cfg.InitialLang)),
		Result:       core.NewSignal[*libgen.SearchResult](cx, nil),
		VisibleBooks: core.NewSignalFunc(cx, []libgen.Book(nil), equalBooks),
		SelectedIdx:  core.NewSignal(cx, 0),
		Searching:    core.NewSignal(cx, false),
		SearchErr:    core.NewSignal(cx, ""),

		DetailTab: core.NewSignal(cx, DetailOverview),
		InfoRev:   core.NewSignal(cx, 0),

		Downloads: core.NewSignalFunc(cx, []DownloadItem(nil), equalDownloads),
		OutputDir: core.NewSignal(cx, cfg.effectiveOutputDir()),

		ActiveMirror:    core.NewSignal(cx, mirror),
		ActiveMirrorLat: core.NewSignal(cx, time.Duration(0)),
		ActiveMirrorErr: core.NewSignal(cx, ""),
		Mirrors:         core.NewSignalFunc(cx, mirrorEntries, equalMirrors),

		FilterForm: FilterFormState{
			Topics:     core.NewSignalFunc(cx, make(map[string]bool), maps.Equal[map[string]bool]),
			Columns:    core.NewSignalFunc(cx, make(map[string]bool), maps.Equal[map[string]bool]),
			ExtInput:   core.NewSignal(cx, ""),
			LangInput:  core.NewSignal(cx, ""),
			SortBy:     core.NewSignal(cx, ""),
			OrderDesc:  core.NewSignal(cx, true),
			PerPage:    core.NewSignal(cx, 25),
			GoogleMode: core.NewSignal(cx, false),
		},

		SampleQueries:  samples,
		SearchInputRef: &core.Ref{},
		ResultsScroll:  &core.Ref{},

		ctx:              ctx,
		cancel:           cancel,
		post:             cx.Post,
		after:            cx.AfterFunc,
		client:           client,
		timeout:          timeout,
		checkMirrorFn:    checkFn,
		copyFn:           cfg.CopyFunc,
		openURLFn:        cfg.OpenURLFunc,
		openFileFn:       cfg.OpenFileFunc,
		revealFileFn:     cfg.RevealFileFunc,
		pickDirFn:        cfg.PickDirFunc,
		downloadBulkhead: bulkhead.NewBuilder[*libgen.DownloadResult](MaxConcurrentDownloads).WithMaxWaitTime(24 * time.Hour).Build(),
		infoCache:        NewInfoCache(MaxInfoCacheEntries),
		infoLoading:      make(map[string]bool),
		infoErrors:       make(map[string]string),
		downloadCancels:  make(map[int]context.CancelFunc),
		downloadDoneCh:   make(map[int]chan struct{}),
	}

	s.ActiveDLCount = core.NewMemo(cx, func() int {
		n := 0
		for _, d := range s.Downloads.Get() {
			if d.IsActive() {
				n++
			}
		}
		return n
	})
	s.DoneDLCount = core.NewMemo(cx, func() int {
		n := 0
		for _, d := range s.Downloads.Get() {
			if d.Status == DownloadDone {
				n++
			}
		}
		return n
	})
	s.FailedDLCount = core.NewMemo(cx, func() int {
		n := 0
		for _, d := range s.Downloads.Get() {
			if d.Status == DownloadFailed {
				n++
			}
		}
		return n
	})
	s.ActiveFilterCount = core.NewMemo(cx, func() int {
		n := 0
		if len(s.ExtFilter.Get()) > 0 {
			n++
		}
		if s.LangFilter.Get() != "" {
			n++
		}
		opts := s.SearchOpts.Get()
		if len(opts.Topics) > 0 && len(opts.Topics) < len(TopicOptions) {
			n++
		}
		if len(opts.Columns) > 0 && len(opts.Columns) < len(ColumnOptions) {
			n++
		}
		if opts.GoogleMode {
			n++
		}
		if opts.PerPage != 0 && opts.PerPage != 25 {
			n++
		}
		return n
	})

	cx.Cleanup(s.CancelAll)
	return s
}

func equalSearchOpts(a, b libgen.SearchOptions) bool {
	return a.Query == b.Query &&
		a.Page == b.Page &&
		a.PerPage == b.PerPage &&
		a.SortBy == b.SortBy &&
		a.OrderMode == b.OrderMode &&
		a.FilesUns == b.FilesUns &&
		a.GoogleMode == b.GoogleMode &&
		slices.Equal(a.Columns, b.Columns) &&
		slices.Equal(a.Topics, b.Topics)
}

func equalBooks(a, b []libgen.Book) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].MD5 != b[i].MD5 || a[i].Title != b[i].Title || a[i].FileID != b[i].FileID || a[i].Extension != b[i].Extension {
			return false
		}
	}
	return true
}

func equalDownloads(a, b []DownloadItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Rev != b[i].Rev {
			return false
		}
	}
	return true
}

func equalMirrors(a, b []MirrorEntry) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].URL != b[i].URL || a[i].Checking != b[i].Checking || a[i].Checked != b[i].Checked || a[i].Status != b[i].Status {
			return false
		}
	}
	return true
}

// SelectedBook returns the currently selected book in VisibleBooks, if any.
func (s *Store) SelectedBook() (libgen.Book, bool) {
	books := s.VisibleBooks.Get()
	idx := s.SelectedIdx.Get()
	if len(books) == 0 || idx < 0 || idx >= len(books) {
		return libgen.Book{}, false
	}
	return books[idx], true
}

// SelectedInfo returns cached BookInfo, loading state, and error text for the selected book.
func (s *Store) SelectedInfo() (*libgen.BookInfo, bool, string) {
	_ = s.InfoRev.Get()
	book, ok := s.SelectedBook()
	if !ok || book.MD5 == "" {
		return nil, false, ""
	}
	key := strings.ToLower(book.MD5)
	info, _ := s.infoCache.Get(key)
	return info, s.infoLoading[key], s.infoErrors[key]
}

// ApplyFilter recomputes VisibleBooks from Result + ExtFilter + LangFilter and clamps SelectedIdx.
func (s *Store) ApplyFilter() {
	res := s.Result.Get()
	var books []libgen.Book
	if res != nil {
		books = FilterBooks(res.Books, s.ExtFilter.Get(), s.LangFilter.Get())
	}
	s.VisibleBooks.Set(books)
	if len(books) == 0 {
		s.SelectedIdx.Set(0)
	} else if s.SelectedIdx.Get() >= len(books) {
		s.SelectedIdx.Set(len(books) - 1)
	} else if s.SelectedIdx.Get() < 0 {
		s.SelectedIdx.Set(0)
	}
}

// Notify shows a native desktop toast via ui.Toaster.
func (s *Store) Notify(kind ui.ToastType, title, description string) {
	s.LastToastType = kind
	s.LastToastTitle = title
	if s.Toaster != nil {
		dur := 3500 * time.Millisecond
		if kind == ui.ToastWarning || kind == ui.ToastError {
			dur = 5500 * time.Millisecond
		}
		s.Toaster.Show(ui.ToastContent{
			Type:        kind,
			Title:       title,
			Description: description,
			Duration:    dur,
		})
	}
}

// CancelAll safely cancels all in-flight operations and debounce timers.
func (s *Store) CancelAll() {
	if s.infoDebounceStop != nil {
		s.infoDebounceStop()
		s.infoDebounceStop = nil
	}
	if s.searchCancel != nil {
		s.searchCancel()
		s.searchCancel = nil
	}
	if s.mirrorProbeCancel != nil {
		s.mirrorProbeCancel()
		s.mirrorProbeCancel = nil
	}
	for id, fn := range s.downloadCancels {
		if fn != nil {
			fn()
		}
		delete(s.downloadCancels, id)
	}
	if s.cancel != nil {
		s.cancel()
	}
}

// RequestQuit prompts for confirmation when downloads are active, otherwise quits immediately.
func (s *Store) RequestQuit() {
	if s.ActiveDLCount.Get() > 0 {
		s.ConfirmQuitOpen.Set(true)
		return
	}
	s.ForceQuit()
}

// ForceQuit cancels active work and quits the desktop window.
func (s *Store) ForceQuit() {
	s.ConfirmQuitOpen.Set(false)
	s.CancelAll()
	if s.cx != nil && !s.cx.Disposed() {
		s.cx.Quit()
	}
}
