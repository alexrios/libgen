package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/failsafe-go/failsafe-go/bulkhead"

	"github.com/alexrios/libgen/internal/libgen"
)

const (
	infoDebounceDelay      = 150 * time.Millisecond
	maxConcurrentDownloads = 2
	maxInfoCacheEntries    = 100
)

func (m *Model) putInfoCache(md5 string, info *libgen.BookInfo) {
	if md5 == "" || info == nil {
		return
	}
	if m.InfoCache == nil {
		m.InfoCache = make(map[string]*libgen.BookInfo)
	}
	if _, exists := m.InfoCache[md5]; !exists {
		if len(m.infoCacheOrder) >= maxInfoCacheEntries {
			oldest := m.infoCacheOrder[0]
			m.infoCacheOrder = m.infoCacheOrder[1:]
			delete(m.InfoCache, oldest)
		}
		m.infoCacheOrder = append(m.infoCacheOrder, md5)
	}
	m.InfoCache[md5] = info
}

// NewModel constructs a configured Model ready to run in Bubble Tea or headless tests.
func NewModel(cfg Config) Model {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	outputDir := strings.TrimSpace(cfg.OutputDir)
	if outputDir == "" {
		outputDir = "."
	}

	client := cfg.Client
	mirror := strings.TrimRight(strings.TrimSpace(cfg.Mirror), "/")
	if mirror == "" && client != nil && client.BaseURL != "" {
		mirror = strings.TrimRight(client.BaseURL, "/")
	}
	if mirror == "" {
		mirror = libgen.DefaultMirror
	}
	if client == nil {
		client = libgen.NewClient(mirror, timeout)
		mirror = client.BaseURL
	}

	mirrorURLs := cfg.Mirrors
	if len(mirrorURLs) == 0 {
		mirrorURLs = libgen.KnownMirrors
	}
	mirrors := make([]MirrorEntry, 0, len(mirrorURLs)+1)
	seenMirror := false
	for _, u := range mirrorURLs {
		clean := strings.TrimRight(strings.TrimSpace(u), "/")
		if clean == "" {
			continue
		}
		if clean == mirror {
			seenMirror = true
		}
		mirrors = append(mirrors, MirrorEntry{URL: clean})
	}
	if !seenMirror {
		mirrors = append([]MirrorEntry{{URL: mirror}}, mirrors...)
	}

	checkFn := cfg.CheckMirrorFunc
	if checkFn == nil {
		checkFn = libgen.CheckMirror
	}
	copyFn := cfg.CopyFunc
	if copyFn == nil {
		copyFn = defaultClipboardWrite
	}

	theme := NewTheme(cfg.NoColor)

	sp := spinner.New(spinner.WithSpinner(spinner.Dot))
	if cfg.NoColor {
		sp.Style = lipgloss.NewStyle()
	} else {
		sp.Style = lipgloss.NewStyle().Foreground(theme.Palette.Accent)
	}

	si := textinput.New()
	si.Placeholder = "Search books, authors, ISBN... (press /)"
	si.Prompt = ""
	si.CharLimit = 256
	si.Width = 60
	if cfg.NoColor {
		applyNoColorInput(&si)
	} else {
		si.TextStyle = lipgloss.NewStyle().Foreground(theme.Palette.Text).Background(theme.Palette.BarBg)
		si.PlaceholderStyle = lipgloss.NewStyle().Foreground(theme.Palette.Muted).Background(theme.Palette.BarBg)
		si.Cursor.Style = lipgloss.NewStyle().Foreground(theme.Palette.Accent)
	}
	initialQuery := strings.TrimSpace(cfg.InitialQuery)
	si.SetValue(initialQuery)
	si.Blur()

	perPage := cfg.InitialPerPage
	if perPage != 25 && perPage != 50 && perPage != 100 {
		perPage = 25
	}
	orderMode := strings.ToLower(strings.TrimSpace(cfg.InitialOrder))
	if orderMode != "asc" && orderMode != "desc" {
		orderMode = "desc"
	}

	extFilter := normalizeExtSlice(cfg.InitialExt)
	langFilter := strings.TrimSpace(cfg.InitialLang)

	searchOpts := libgen.SearchOptions{
		Query:      initialQuery,
		Topics:     append([]string(nil), cfg.InitialTopics...),
		Columns:    append([]string(nil), cfg.InitialColumns...),
		Page:       1,
		PerPage:    perPage,
		SortBy:     strings.TrimSpace(cfg.InitialSort),
		OrderMode:  orderMode,
		GoogleMode: cfg.GoogleMode,
	}

	samples := make([]SampleQuery, len(DefaultSampleQueries))
	copy(samples, DefaultSampleQueries)

	m := Model{
		Width:            120,
		Height:           36,
		Theme:            theme,
		Keys:             DefaultKeyMap(),
		Focus:            FocusResults,
		Modal:            ModalNone,
		Spinner:          sp,
		SearchInput:      si,
		Query:            initialQuery,
		SearchOpts:       searchOpts,
		ExtFilter:        extFilter,
		LangFilter:       langFilter,
		SampleQueries:    samples,
		InfoCache:        make(map[string]*libgen.BookInfo),
		InfoLoading:      make(map[string]bool),
		InfoErrors:       make(map[string]string),
		OutputDir:        outputDir,
		ActiveMirror:     mirror,
		Mirrors:          mirrors,
		ctx:              context.Background(),
		client:           client,
		timeout:          timeout,
		checkMirrorFn:    checkFn,
		copyFn:           copyFn,
		downloadBulkhead: bulkhead.NewBuilder[*libgen.DownloadResult](maxConcurrentDownloads).WithMaxWaitTime(24 * time.Hour).Build(),
	}
	m.FilterForm = newFilterFormState(m.SearchOpts, m.ExtFilter, m.LangFilter, theme)
	if initialQuery != "" {
		m.Searching = true
		m.searchSeq = 1
	}
	return m
}

// Run launches the interactive Bubble Tea TUI and blocks until exit or context cancellation.
func Run(ctx context.Context, cfg Config) error {
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	m := NewModel(cfg)
	m.ctx = runCtx

	opts := []tea.ProgramOption{
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
		tea.WithContext(runCtx),
	}
	opts = append(opts, cfg.ProgramOpts...)

	p := tea.NewProgram(m, opts...)
	finalModel, err := p.Run()
	if fm, ok := finalModel.(Model); ok {
		fm.cancelAll()
	}
	if err != nil && errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// Init kicks off the spinner and, if an initial query was provided, the first search.
func (m Model) Init() tea.Cmd {
	cmds := []tea.Cmd{m.Spinner.Tick}
	if m.Query != "" && m.Searching {
		cmds = append(cmds, searchCmd(m.baseCtx(), m.client, m.SearchOpts, m.searchSeq))
	}
	return tea.Batch(cmds...)
}

// View delegates all rendering cleanly to renderApp in internal/tui/view.go.
func (m Model) View() string {
	return renderApp(m)
}

// Update handles all Bubble Tea messages: keyboard, mouse, resize, and async completions.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		inputW := m.Width - 32
		if inputW < 12 {
			inputW = 12
		}
		m.SearchInput.Width = inputW
		m.ensureCursorVisible()
		m.clampDetailScroll()
		return m, nil

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.Spinner, cmd = m.Spinner.Update(msg)
		return m, cmd

	case searchResultMsg:
		if msg.seq != m.searchSeq {
			return m, nil
		}
		m.Searching = false
		m.searchCancel = nil
		if msg.err != nil {
			if errors.Is(msg.err, context.Canceled) {
				return m, nil
			}
			m.SearchErr = msg.err.Error()
			return m, m.showToast(ToastError, "Search failed", msg.err.Error())
		}
		m.SearchErr = ""
		m.Result = msg.result
		m.applyFilters()
		m.Cursor = 0
		m.ListOffset = 0
		m.DetailScroll = 0
		return m, m.scheduleSelectedInfo()

	case infoDebounceMsg:
		if msg.seq != m.infoDebounceSeq {
			return m, nil
		}
		book, ok := m.SelectedBook()
		if !ok || book.MD5 == "" || book.MD5 != msg.md5 {
			return m, nil
		}
		if m.InfoCache[msg.md5] != nil || m.InfoLoading[msg.md5] {
			return m, nil
		}
		m.InfoLoading[msg.md5] = true
		delete(m.InfoErrors, msg.md5)
		return m, fetchInfoCmd(m.baseCtx(), m.client, msg.md5)

	case infoResultMsg:
		delete(m.InfoLoading, msg.md5)
		if msg.err != nil {
			if !errors.Is(msg.err, context.Canceled) {
				m.InfoErrors[msg.md5] = msg.err.Error()
			}
			return m, nil
		}
		delete(m.InfoErrors, msg.md5)
		if msg.info != nil {
			m.putInfoCache(msg.md5, msg.info)
		}
		return m, nil

	case downloadProgressMsg:
		item := m.findDownload(msg.id)
		if item == nil {
			return m, nil
		}
		item.Downloaded = msg.downloaded
		item.Total = msg.total
		item.SpeedBps = msg.speedBps
		if item.Status == DownloadQueued || item.Status == DownloadResolving || item.Status == DownloadRetrying {
			item.Status = DownloadRunning
			item.StatusText = ""
		}
		return m, waitDownloadEventCmd(item.events)

	case downloadStatusMsg:
		item := m.findDownload(msg.id)
		if item == nil {
			return m, nil
		}
		item.Status = msg.status
		item.StatusText = msg.text
		return m, waitDownloadEventCmd(item.events)

	case downloadDoneMsg:
		item := m.findDownload(msg.id)
		if item == nil {
			return m, nil
		}
		item.FinishedAt = time.Now()
		item.cancel = nil
		item.events = nil
		if msg.err != nil {
			if errors.Is(msg.err, context.Canceled) {
				item.Status = DownloadCanceled
				item.Error = "canceled"
				item.StatusText = ""
				return m, m.showToast(ToastInfo, "Download canceled", item.Title)
			}
			item.Status = DownloadFailed
			item.Error = msg.err.Error()
			item.StatusText = ""
			return m, m.showToast(ToastError, "Download failed", msg.err.Error())
		}
		item.Status = DownloadDone
		item.StatusText = ""
		item.Error = ""
		if msg.result != nil {
			item.Path = msg.result.Path
			item.FileName = msg.result.FileName
			item.Downloaded = msg.result.BytesWritten
			if msg.result.TotalBytes > 0 {
				item.Total = msg.result.TotalBytes
			} else {
				item.Total = msg.result.BytesWritten
			}
			item.MD5Verified = msg.result.MD5Verified
		}
		desc := item.FileName
		if desc == "" {
			desc = item.Title
		}
		if item.MD5Verified {
			desc += " (MD5 verified)"
		}
		return m, m.showToast(ToastSuccess, "Saved", desc)

	case mirrorCheckMsg:
		if msg.seq != m.mirrorProbeSeq {
			return m, nil
		}
		if msg.index >= 0 && msg.index < len(m.Mirrors) {
			m.Mirrors[msg.index].Checking = false
			m.Mirrors[msg.index].Checked = true
			m.Mirrors[msg.index].Status = msg.status
			if m.Mirrors[msg.index].URL == m.ActiveMirror {
				if msg.status.OK {
					m.ActiveMirrorLatency = msg.status.Latency
					m.ActiveMirrorErr = ""
				} else {
					m.ActiveMirrorLatency = 0
					m.ActiveMirrorErr = msg.status.Error
				}
			}
		}
		return m, nil

	case toastExpireMsg:
		if m.Toast != nil && m.Toast.ID == msg.id {
			m.Toast = nil
		}
		return m, nil

	case copyResultMsg:
		if msg.info != nil && msg.md5 != "" {
			m.putInfoCache(msg.md5, msg.info)
			delete(m.InfoLoading, msg.md5)
			delete(m.InfoErrors, msg.md5)
		}
		if msg.err != nil {
			if msg.value != "" {
				return m, m.showToast(ToastWarning, msg.kind, msg.value)
			}
			return m, m.showToast(ToastError, msg.kind+" failed", msg.err.Error())
		}
		if msg.savedPath != "" {
			return m, m.showToast(ToastSuccess, "BibTeX saved", msg.savedPath)
		}
		return m, m.showToast(ToastSuccess, msg.kind+" copied", truncateText(msg.value, 38))

	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Ctrl+C always force-quits immediately.
	if key.Matches(msg, m.Keys.ForceQuit) {
		m.cancelAll()
		return m, tea.Quit
	}

	// Reset quit confirmation if user presses any key other than q.
	if !key.Matches(msg, m.Keys.Quit) {
		m.ConfirmQuit = false
	}

	// 1. Active modal captures all input.
	if m.Modal != ModalNone {
		return m.handleModalKey(msg)
	}

	// 2. Search input captures typing while focused.
	if m.Focus == FocusSearch {
		return m.handleSearchKey(msg)
	}

	// 3. Global non-input shortcuts.
	switch {
	case key.Matches(msg, m.Keys.Quit):
		if active := m.ActiveDownloadCount(); active > 0 && !m.ConfirmQuit {
			m.ConfirmQuit = true
			return m, m.showToast(
				ToastWarning,
				"Active downloads",
				fmt.Sprintf("%d download(s) active — press q again to quit", active),
			)
		}
		m.cancelAll()
		return m, tea.Quit

	case key.Matches(msg, m.Keys.Help):
		m.Modal = ModalHelp
		return m, nil

	case key.Matches(msg, m.Keys.Search):
		m.Focus = FocusSearch
		m.SearchInput.Focus()
		m.SearchInput.CursorEnd()
		return m, textinput.Blink

	case key.Matches(msg, m.Keys.Mirrors):
		return m.openMirrorsModal()

	case key.Matches(msg, m.Keys.Filters):
		m.FilterForm = newFilterFormState(m.SearchOpts, m.ExtFilter, m.LangFilter, m.Theme)
		m.Modal = ModalFilters
		return m, nil

	case key.Matches(msg, m.Keys.Downloads):
		if len(m.Downloads) == 0 && !m.DownloadDrawerOpen {
			return m, m.showToast(ToastInfo, "Downloads", "No downloads yet — press d on a book")
		}
		m.DownloadDrawerOpen = !m.DownloadDrawerOpen
		if !m.DownloadDrawerOpen && m.Focus == FocusDownloads {
			m.Focus = FocusResults
		}
		m.ensureCursorVisible()
		return m, nil

	case key.Matches(msg, m.Keys.FocusNext):
		return m.cycleFocus(1)

	case key.Matches(msg, m.Keys.FocusPrev):
		return m.cycleFocus(-1)

	case key.Matches(msg, m.Keys.Back):
		return m.handleEscHierarchy()
	}

	// 4. Focus-specific shortcuts.
	switch m.Focus {
	case FocusResults:
		return m.handleResultsKey(msg)
	case FocusDetail:
		return m.handleDetailKey(msg)
	case FocusDownloads:
		return m.handleDownloadsKey(msg)
	}
	return m, nil
}

func (m Model) handleSearchKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.SearchInput.SetValue(m.Query)
		m.SearchInput.Blur()
		m.Focus = FocusResults
		return m, nil
	case "tab":
		m.SearchInput.Blur()
		m.Focus = FocusResults
		return m, nil
	case "ctrl+u":
		m.SearchInput.SetValue("")
		return m, nil
	case "enter":
		q := strings.TrimSpace(m.SearchInput.Value())
		m.SearchInput.Blur()
		m.Focus = FocusResults
		if q == "" {
			return m, m.showToast(ToastWarning, "Search", "Enter a query to search")
		}
		return m.startSearch(q, 1)
	}

	var cmd tea.Cmd
	m.SearchInput, cmd = m.SearchInput.Update(msg)
	return m, cmd
}

func (m Model) handleEscHierarchy() (tea.Model, tea.Cmd) {
	if m.Focus == FocusDetail || m.Focus == FocusDownloads {
		m.Focus = FocusResults
		return m, nil
	}
	if len(m.ExtFilter) > 0 || m.LangFilter != "" {
		m.ExtFilter = nil
		m.LangFilter = ""
		m.quickExtIdx = 0
		m.applyFilters()
		m.Cursor = 0
		m.ListOffset = 0
		return m, tea.Batch(
			m.showToast(ToastInfo, "Filters", "Cleared ext/lang filters"),
			m.scheduleSelectedInfo(),
		)
	}
	if m.Searching {
		if m.searchCancel != nil {
			m.searchCancel()
			m.searchCancel = nil
		}
		m.searchSeq++
		m.Searching = false
		return m, m.showToast(ToastInfo, "Search", "Search canceled")
	}
	return m, nil
}

func (m Model) cycleFocus(delta int) (tea.Model, tea.Cmd) {
	panes := []FocusArea{FocusResults, FocusDetail}
	if m.DownloadDrawerOpen && len(m.Downloads) > 0 {
		panes = append(panes, FocusDownloads)
	}
	cur := 0
	for i, p := range panes {
		if p == m.Focus {
			cur = i
			break
		}
	}
	next := (cur + delta + len(panes)) % len(panes)
	m.Focus = panes[next]
	if m.Focus == FocusDetail {
		return m, m.fetchSelectedInfoNow()
	}
	return m, nil
}

func (m Model) handleResultsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Quick-start sample public-domain queries on the Welcome screen.
	if m.Query == "" && !m.Searching && len(m.VisibleBooks) == 0 {
		s := msg.String()
		for _, sq := range m.SampleQueries {
			if s == sq.Key {
				m.SearchInput.SetValue(sq.Query)
				return m.startSearch(sq.Query, 1)
			}
		}
	}

	switch {
	case key.Matches(msg, m.Keys.Down):
		if len(m.VisibleBooks) > 0 && m.Cursor < len(m.VisibleBooks)-1 {
			m.Cursor++
			m.DetailScroll = 0
			m.ensureCursorVisible()
			return m, m.scheduleSelectedInfo()
		}
		return m, nil

	case key.Matches(msg, m.Keys.Up):
		if m.Cursor > 0 {
			m.Cursor--
			m.DetailScroll = 0
			m.ensureCursorVisible()
			return m, m.scheduleSelectedInfo()
		}
		return m, nil

	case key.Matches(msg, m.Keys.Top):
		if len(m.VisibleBooks) > 0 && m.Cursor != 0 {
			m.Cursor = 0
			m.DetailScroll = 0
			m.ensureCursorVisible()
			return m, m.scheduleSelectedInfo()
		}
		return m, nil

	case key.Matches(msg, m.Keys.Bottom):
		if n := len(m.VisibleBooks); n > 0 && m.Cursor != n-1 {
			m.Cursor = n - 1
			m.DetailScroll = 0
			m.ensureCursorVisible()
			return m, m.scheduleSelectedInfo()
		}
		return m, nil

	case key.Matches(msg, m.Keys.PageDown):
		if n := len(m.VisibleBooks); n > 0 {
			step := m.ListViewportHeight() / 2
			if step < 1 {
				step = 1
			}
			m.Cursor += step
			if m.Cursor >= n {
				m.Cursor = n - 1
			}
			m.DetailScroll = 0
			m.ensureCursorVisible()
			return m, m.scheduleSelectedInfo()
		}
		return m, nil

	case key.Matches(msg, m.Keys.PageUp):
		if len(m.VisibleBooks) > 0 {
			step := m.ListViewportHeight() / 2
			if step < 1 {
				step = 1
			}
			m.Cursor -= step
			if m.Cursor < 0 {
				m.Cursor = 0
			}
			m.DetailScroll = 0
			m.ensureCursorVisible()
			return m, m.scheduleSelectedInfo()
		}
		return m, nil

	case key.Matches(msg, m.Keys.Select):
		if _, ok := m.SelectedBook(); !ok {
			return m, nil
		}
		m.Focus = FocusDetail
		return m, m.fetchSelectedInfoNow()

	case key.Matches(msg, m.Keys.Download):
		return m.startSelectedDownload()

	case key.Matches(msg, m.Keys.BibTeX):
		return m.copySelectedBibTeX()

	case key.Matches(msg, m.Keys.CopyURL):
		return m.copySelectedURL()

	case key.Matches(msg, m.Keys.NextPage):
		if m.Query == "" || m.Result == nil {
			return m, nil
		}
		if m.Result.TotalPages > 0 && m.SearchOpts.Page >= m.Result.TotalPages {
			return m, m.showToast(ToastInfo, "Pagination", "Already on the last page")
		}
		return m.startSearch(m.Query, m.SearchOpts.Page+1)

	case key.Matches(msg, m.Keys.PrevPage):
		if m.Query == "" || m.Result == nil {
			return m, nil
		}
		if m.SearchOpts.Page <= 1 {
			return m, m.showToast(ToastInfo, "Pagination", "Already on the first page")
		}
		return m.startSearch(m.Query, m.SearchOpts.Page-1)

	case key.Matches(msg, m.Keys.Sort):
		idx := sortIndexFor(m.SearchOpts.SortBy)
		idx = (idx + 1) % len(SortOptions)
		m.SearchOpts.SortBy = SortOptions[idx].Code
		label := SortOptions[idx].Label
		if m.Query != "" {
			newM, cmd := m.startSearch(m.Query, 1)
			nm := newM.(Model)
			toastCmd := nm.showToast(ToastInfo, "Sort", "Sorted by "+label+" ("+nm.SearchOpts.OrderMode+")")
			return nm, tea.Batch(cmd, toastCmd)
		}
		return m, m.showToast(ToastInfo, "Sort", "Sort set to "+label)

	case key.Matches(msg, m.Keys.SortOrder):
		if m.SearchOpts.OrderMode == "asc" {
			m.SearchOpts.OrderMode = "desc"
		} else {
			m.SearchOpts.OrderMode = "asc"
		}
		if m.Query != "" && m.SearchOpts.SortBy != "" {
			newM, cmd := m.startSearch(m.Query, 1)
			nm := newM.(Model)
			toastCmd := nm.showToast(ToastInfo, "Order", "Sort order: "+nm.SearchOpts.OrderMode)
			return nm, tea.Batch(cmd, toastCmd)
		}
		return m, m.showToast(ToastInfo, "Order", "Sort order: "+m.SearchOpts.OrderMode)

	case key.Matches(msg, m.Keys.QuickExt):
		m.quickExtIdx = (m.quickExtIdx + 1) % len(QuickExtCycle)
		ext := QuickExtCycle[m.quickExtIdx]
		if ext == "" {
			m.ExtFilter = nil
		} else {
			m.ExtFilter = []string{ext}
		}
		m.applyFilters()
		m.Cursor = 0
		m.ListOffset = 0
		label := "all formats"
		if ext != "" {
			label = strings.ToUpper(ext) + " only"
		}
		return m, tea.Batch(
			m.showToast(ToastInfo, "Extension filter", label),
			m.scheduleSelectedInfo(),
		)

	case key.Matches(msg, m.Keys.ClearFilters):
		serverChanged := len(m.SearchOpts.Topics) > 0 ||
			len(m.SearchOpts.Columns) > 0 ||
			m.SearchOpts.SortBy != "" ||
			m.SearchOpts.GoogleMode ||
			(m.SearchOpts.PerPage != 0 && m.SearchOpts.PerPage != 25)
		m.ExtFilter = nil
		m.LangFilter = ""
		m.quickExtIdx = 0
		m.SearchOpts.Topics = nil
		m.SearchOpts.Columns = nil
		m.SearchOpts.SortBy = ""
		m.SearchOpts.OrderMode = "desc"
		m.SearchOpts.PerPage = 25
		m.SearchOpts.GoogleMode = false
		if serverChanged && m.Query != "" {
			newM, cmd := m.startSearch(m.Query, 1)
			nm := newM.(Model)
			toastCmd := nm.showToast(ToastInfo, "Filters", "Cleared all filters")
			return nm, tea.Batch(cmd, toastCmd)
		}
		m.applyFilters()
		m.Cursor = 0
		m.ListOffset = 0
		return m, tea.Batch(
			m.showToast(ToastInfo, "Filters", "Cleared all filters"),
			m.scheduleSelectedInfo(),
		)

	case key.Matches(msg, m.Keys.Retry):
		if m.Query != "" {
			return m.startSearch(m.Query, m.SearchOpts.Page)
		}
		return m, nil
	}

	return m, nil
}

func (m Model) handleDetailKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "1":
		m.DetailTab = DetailOverview
		m.DetailScroll = 0
		return m, nil
	case "2":
		m.DetailTab = DetailMirrors
		m.DetailScroll = 0
		return m, nil
	case "3":
		m.DetailTab = DetailBibTeX
		m.DetailScroll = 0
		return m, nil
	case "i":
		m.DetailTab = (m.DetailTab + 1) % 3
		m.DetailScroll = 0
		return m, nil
	}

	switch {
	case key.Matches(msg, m.Keys.TabPrev):
		m.DetailTab = (m.DetailTab + 2) % 3
		m.DetailScroll = 0
		return m, nil

	case key.Matches(msg, m.Keys.TabNext):
		m.DetailTab = (m.DetailTab + 1) % 3
		m.DetailScroll = 0
		return m, nil

	case key.Matches(msg, m.Keys.Down):
		m.DetailScroll++
		m.clampDetailScroll()
		return m, nil

	case key.Matches(msg, m.Keys.Up):
		if m.DetailScroll > 0 {
			m.DetailScroll--
		}
		return m, nil

	case key.Matches(msg, m.Keys.Top):
		m.DetailScroll = 0
		return m, nil

	case key.Matches(msg, m.Keys.Bottom):
		m.DetailScroll = detailMaxScroll(m)
		return m, nil

	case key.Matches(msg, m.Keys.PageDown):
		m.DetailScroll += 8
		m.clampDetailScroll()
		return m, nil

	case key.Matches(msg, m.Keys.PageUp):
		m.DetailScroll -= 8
		if m.DetailScroll < 0 {
			m.DetailScroll = 0
		}
		return m, nil

	case key.Matches(msg, m.Keys.Download):
		return m.startSelectedDownload()

	case key.Matches(msg, m.Keys.BibTeX):
		return m.copySelectedBibTeX()

	case key.Matches(msg, m.Keys.CopyURL):
		return m.copySelectedURL()

	case key.Matches(msg, m.Keys.Retry):
		book, ok := m.SelectedBook()
		if !ok || book.MD5 == "" {
			return m, nil
		}
		delete(m.InfoCache, book.MD5)
		delete(m.InfoErrors, book.MD5)
		m.InfoLoading[book.MD5] = true
		return m, fetchInfoCmd(m.baseCtx(), m.client, book.MD5)
	}

	return m, nil
}

func (m Model) handleDownloadsKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case key.Matches(msg, m.Keys.Down):
		if m.DownloadCursor < len(m.Downloads)-1 {
			m.DownloadCursor++
		}
		return m, nil

	case key.Matches(msg, m.Keys.Up):
		if m.DownloadCursor > 0 {
			m.DownloadCursor--
		}
		return m, nil

	case key.Matches(msg, m.Keys.CancelDownload):
		if m.DownloadCursor < 0 || m.DownloadCursor >= len(m.Downloads) {
			return m, nil
		}
		item := m.Downloads[m.DownloadCursor]
		if item.IsActive() {
			if item.cancel != nil {
				item.cancel()
			}
			item.Status = DownloadCanceled
			item.Error = "canceled"
			return m, m.showToast(ToastInfo, "Download", "Canceling "+truncateText(item.Title, 28))
		}
		// Dismiss finished/failed/canceled entry.
		m.Downloads = append(m.Downloads[:m.DownloadCursor], m.Downloads[m.DownloadCursor+1:]...)
		if m.DownloadCursor >= len(m.Downloads) && m.DownloadCursor > 0 {
			m.DownloadCursor--
		}
		if len(m.Downloads) == 0 {
			m.DownloadDrawerOpen = false
			m.Focus = FocusResults
		}
		m.ensureCursorVisible()
		return m, nil

	case key.Matches(msg, m.Keys.Retry):
		if m.DownloadCursor < 0 || m.DownloadCursor >= len(m.Downloads) {
			return m, nil
		}
		item := m.Downloads[m.DownloadCursor]
		if item.Status != DownloadFailed && item.Status != DownloadCanceled {
			return m, nil
		}
		return m.retryDownloadItem(item)

	case key.Matches(msg, m.Keys.SwitchIPFS):
		if m.DownloadCursor < 0 || m.DownloadCursor >= len(m.Downloads) {
			return m, nil
		}
		item := m.Downloads[m.DownloadCursor]
		if item.Status == DownloadDone {
			return m, nil
		}
		return m.switchDownloadToIPFS(item)
	}
	return m, nil
}

func (m Model) handleModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.Modal {
	case ModalHelp:
		switch msg.String() {
		case "esc", "?", "q", "enter":
			m.Modal = ModalNone
		}
		return m, nil

	case ModalMirrors:
		return m.handleMirrorsModalKey(msg)

	case ModalFilters:
		return m.handleFiltersModalKey(msg)
	}
	return m, nil
}

func (m Model) openMirrorsModal() (tea.Model, tea.Cmd) {
	m.Modal = ModalMirrors
	for i, entry := range m.Mirrors {
		if entry.URL == m.ActiveMirror {
			m.MirrorCursor = i
			break
		}
	}
	return m.probeAllMirrors()
}

func (m Model) probeAllMirrors() (tea.Model, tea.Cmd) {
	if m.mirrorProbeCancel != nil {
		m.mirrorProbeCancel()
	}
	probeCtx, cancel := context.WithCancel(m.baseCtx())
	m.mirrorProbeCancel = cancel
	m.mirrorProbeSeq++
	seq := m.mirrorProbeSeq

	cmds := make([]tea.Cmd, 0, len(m.Mirrors))
	for i := range m.Mirrors {
		m.Mirrors[i].Checking = true
		cmds = append(cmds, checkMirrorCmd(probeCtx, m.checkMirrorFn, seq, i, m.Mirrors[i].URL, m.timeout))
	}
	return m, tea.Batch(cmds...)
}

func (m Model) handleMirrorsModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "m", "q":
		m.Modal = ModalNone
		return m, nil
	case "up", "k":
		if m.MirrorCursor > 0 {
			m.MirrorCursor--
		}
		return m, nil
	case "down", "j":
		if m.MirrorCursor < len(m.Mirrors)-1 {
			m.MirrorCursor++
		}
		return m, nil
	case "r":
		return m.probeAllMirrors()
	case "enter":
		if m.MirrorCursor < 0 || m.MirrorCursor >= len(m.Mirrors) {
			m.Modal = ModalNone
			return m, nil
		}
		chosen := m.Mirrors[m.MirrorCursor]
		m.Modal = ModalNone
		changed := chosen.URL != m.ActiveMirror
		m.ActiveMirror = chosen.URL
		if chosen.Checked && chosen.Status.OK {
			m.ActiveMirrorLatency = chosen.Status.Latency
			m.ActiveMirrorErr = ""
		} else if chosen.Checked {
			m.ActiveMirrorLatency = 0
			m.ActiveMirrorErr = chosen.Status.Error
		} else {
			m.ActiveMirrorLatency = 0
			m.ActiveMirrorErr = ""
		}
		if changed {
			m.client = libgen.NewClient(chosen.URL, m.timeout)
			m.InfoCache = make(map[string]*libgen.BookInfo)
			m.infoCacheOrder = nil
			m.InfoLoading = make(map[string]bool)
			m.InfoErrors = make(map[string]string)
		}
		if m.Query != "" {
			newM, cmd := m.startSearch(m.Query, 1)
			nm := newM.(Model)
			toastCmd := nm.showToast(ToastSuccess, "Mirror switched", chosen.URL)
			return nm, tea.Batch(cmd, toastCmd)
		}
		return m, m.showToast(ToastSuccess, "Mirror selected", chosen.URL)
	}
	return m, nil
}

func (m Model) handleFiltersModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	const numSections = 8

	// Text input sections (2 = Ext, 3 = Lang)
	if m.FilterForm.Section == 2 || m.FilterForm.Section == 3 {
		switch msg.String() {
		case "esc":
			m.FilterForm.ExtInput.Blur()
			m.FilterForm.LangInput.Blur()
			m.Modal = ModalNone
			return m, nil
		case "enter":
			return m.applyFilterForm()
		case "ctrl+r":
			m.FilterForm = newFilterFormState(libgen.SearchOptions{PerPage: 25, OrderMode: "desc"}, nil, "", m.Theme)
			return m, nil
		case "tab", "down":
			m.setFilterSection((m.FilterForm.Section + 1) % numSections)
			return m, nil
		case "shift+tab", "up":
			m.setFilterSection((m.FilterForm.Section + numSections - 1) % numSections)
			return m, nil
		}
		var cmd tea.Cmd
		if m.FilterForm.Section == 2 {
			m.FilterForm.ExtInput, cmd = m.FilterForm.ExtInput.Update(msg)
		} else {
			m.FilterForm.LangInput, cmd = m.FilterForm.LangInput.Update(msg)
		}
		return m, cmd
	}

	switch msg.String() {
	case "esc", "f", "q":
		m.Modal = ModalNone
		return m, nil
	case "enter":
		return m.applyFilterForm()
	case "ctrl+r":
		m.FilterForm = newFilterFormState(libgen.SearchOptions{PerPage: 25, OrderMode: "desc"}, nil, "", m.Theme)
		return m, nil
	case "tab", "down", "j":
		m.setFilterSection((m.FilterForm.Section + 1) % numSections)
		return m, nil
	case "shift+tab", "up", "k":
		m.setFilterSection((m.FilterForm.Section + numSections - 1) % numSections)
		return m, nil
	case "left", "h":
		switch m.FilterForm.Section {
		case 0:
			if m.FilterForm.ItemCursor > 0 {
				m.FilterForm.ItemCursor--
			}
		case 1:
			if m.FilterForm.ItemCursor > 0 {
				m.FilterForm.ItemCursor--
			}
		case 4:
			m.FilterForm.SortIdx = (m.FilterForm.SortIdx + len(SortOptions) - 1) % len(SortOptions)
		case 5:
			m.FilterForm.OrderDesc = !m.FilterForm.OrderDesc
		case 6:
			m.FilterForm.PerPage = cyclePerPage(m.FilterForm.PerPage, -1)
		case 7:
			m.FilterForm.GoogleMode = !m.FilterForm.GoogleMode
		}
		return m, nil
	case "right", "l":
		switch m.FilterForm.Section {
		case 0:
			if m.FilterForm.ItemCursor < len(TopicOptions)-1 {
				m.FilterForm.ItemCursor++
			}
		case 1:
			if m.FilterForm.ItemCursor < len(ColumnOptions)-1 {
				m.FilterForm.ItemCursor++
			}
		case 4:
			m.FilterForm.SortIdx = (m.FilterForm.SortIdx + 1) % len(SortOptions)
		case 5:
			m.FilterForm.OrderDesc = !m.FilterForm.OrderDesc
		case 6:
			m.FilterForm.PerPage = cyclePerPage(m.FilterForm.PerPage, 1)
		case 7:
			m.FilterForm.GoogleMode = !m.FilterForm.GoogleMode
		}
		return m, nil
	case " ":
		switch m.FilterForm.Section {
		case 0:
			if m.FilterForm.ItemCursor >= 0 && m.FilterForm.ItemCursor < len(TopicOptions) {
				code := TopicOptions[m.FilterForm.ItemCursor].Code
				m.FilterForm.Topics[code] = !m.FilterForm.Topics[code]
			}
		case 1:
			if m.FilterForm.ItemCursor >= 0 && m.FilterForm.ItemCursor < len(ColumnOptions) {
				code := ColumnOptions[m.FilterForm.ItemCursor].Code
				m.FilterForm.Columns[code] = !m.FilterForm.Columns[code]
			}
		case 4:
			m.FilterForm.SortIdx = (m.FilterForm.SortIdx + 1) % len(SortOptions)
		case 5:
			m.FilterForm.OrderDesc = !m.FilterForm.OrderDesc
		case 6:
			m.FilterForm.PerPage = cyclePerPage(m.FilterForm.PerPage, 1)
		case 7:
			m.FilterForm.GoogleMode = !m.FilterForm.GoogleMode
		}
		return m, nil
	}

	return m, nil
}

func (m *Model) setFilterSection(sec int) {
	m.FilterForm.Section = sec
	m.FilterForm.ItemCursor = 0
	m.FilterForm.ExtInput.Blur()
	m.FilterForm.LangInput.Blur()
	if sec == 2 {
		m.FilterForm.ExtInput.Focus()
	} else if sec == 3 {
		m.FilterForm.LangInput.Focus()
	}
}

func (m Model) applyFilterForm() (tea.Model, tea.Cmd) {
	m.FilterForm.ExtInput.Blur()
	m.FilterForm.LangInput.Blur()
	m.Modal = ModalNone

	// Collect selected topics (nil when all selected or none selected -> default all).
	var topics []string
	for _, opt := range TopicOptions {
		if m.FilterForm.Topics[opt.Code] {
			topics = append(topics, opt.Code)
		}
	}
	if len(topics) == len(TopicOptions) || len(topics) == 0 {
		topics = nil
	}

	var cols []string
	for _, opt := range ColumnOptions {
		if m.FilterForm.Columns[opt.Code] {
			cols = append(cols, opt.Code)
		}
	}
	if len(cols) == len(ColumnOptions) || len(cols) == 0 {
		cols = nil
	}

	extFilter := parseCSVList(m.FilterForm.ExtInput.Value())
	langFilter := strings.TrimSpace(m.FilterForm.LangInput.Value())

	sortBy := ""
	if m.FilterForm.SortIdx >= 0 && m.FilterForm.SortIdx < len(SortOptions) {
		sortBy = SortOptions[m.FilterForm.SortIdx].Code
	}
	orderMode := "asc"
	if m.FilterForm.OrderDesc {
		orderMode = "desc"
	}

	serverChanged := !stringSliceEqual(m.SearchOpts.Topics, topics) ||
		!stringSliceEqual(m.SearchOpts.Columns, cols) ||
		m.SearchOpts.SortBy != sortBy ||
		m.SearchOpts.OrderMode != orderMode ||
		m.SearchOpts.PerPage != m.FilterForm.PerPage ||
		m.SearchOpts.GoogleMode != m.FilterForm.GoogleMode

	m.SearchOpts.Topics = topics
	m.SearchOpts.Columns = cols
	m.SearchOpts.SortBy = sortBy
	m.SearchOpts.OrderMode = orderMode
	m.SearchOpts.PerPage = m.FilterForm.PerPage
	m.SearchOpts.GoogleMode = m.FilterForm.GoogleMode
	m.ExtFilter = extFilter
	m.LangFilter = langFilter

	if serverChanged && m.Query != "" {
		newM, cmd := m.startSearch(m.Query, 1)
		nm := newM.(Model)
		toastCmd := nm.showToast(ToastInfo, "Filters applied", "Refreshing results...")
		return nm, tea.Batch(cmd, toastCmd)
	}

	m.applyFilters()
	m.Cursor = 0
	m.ListOffset = 0
	return m, tea.Batch(
		m.showToast(ToastInfo, "Filters applied", fmt.Sprintf("%d books shown", len(m.VisibleBooks))),
		m.scheduleSelectedInfo(),
	)
}

func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.Modal != ModalNone {
		return m, nil
	}

	bodyTop := 3
	bodyH := m.BodyHeight()
	drawerH := m.DrawerHeight()
	drawerTop := bodyTop + bodyH

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		if drawerH > 0 && msg.Y >= drawerTop && msg.Y < m.Height-1 {
			if m.DownloadCursor > 0 {
				m.DownloadCursor--
			}
			return m, nil
		}
		if m.isPointInDetail(msg.X, msg.Y, bodyTop, bodyH) {
			if m.DetailScroll > 0 {
				m.DetailScroll--
			}
			return m, nil
		}
		if m.Cursor > 0 {
			m.Cursor--
			m.DetailScroll = 0
			m.ensureCursorVisible()
			return m, m.scheduleSelectedInfo()
		}
		return m, nil

	case tea.MouseButtonWheelDown:
		if drawerH > 0 && msg.Y >= drawerTop && msg.Y < m.Height-1 {
			if m.DownloadCursor < len(m.Downloads)-1 {
				m.DownloadCursor++
			}
			return m, nil
		}
		if m.isPointInDetail(msg.X, msg.Y, bodyTop, bodyH) {
			m.DetailScroll++
			m.clampDetailScroll()
			return m, nil
		}
		if len(m.VisibleBooks) > 0 && m.Cursor < len(m.VisibleBooks)-1 {
			m.Cursor++
			m.DetailScroll = 0
			m.ensureCursorVisible()
			return m, m.scheduleSelectedInfo()
		}
		return m, nil

	case tea.MouseButtonLeft:
		if msg.Action != tea.MouseActionPress {
			return m, nil
		}
		// Row 1: Search bar
		if msg.Y == 1 {
			m.Focus = FocusSearch
			m.SearchInput.Focus()
			m.SearchInput.CursorEnd()
			return m, textinput.Blink
		}
		// Row 2: Filter strip
		if msg.Y == 2 {
			m.SearchInput.Blur()
			m.FilterForm = newFilterFormState(m.SearchOpts, m.ExtFilter, m.LangFilter, m.Theme)
			m.Modal = ModalFilters
			return m, nil
		}
		// Downloads drawer click
		if drawerH > 0 && msg.Y >= drawerTop && msg.Y < m.Height-1 {
			m.SearchInput.Blur()
			m.Focus = FocusDownloads
			idx := msg.Y - drawerTop - 1
			if idx >= 0 && idx < len(m.Downloads) {
				m.DownloadCursor = idx
			}
			return m, nil
		}
		// Main body click
		if msg.Y >= bodyTop && msg.Y < drawerTop {
			m.SearchInput.Blur()
			if m.isPointInDetail(msg.X, msg.Y, bodyTop, bodyH) {
				m.Focus = FocusDetail
				// Clicking tab bar line inside detail pane switches tabs.
				if msg.Y == bodyTop+1 {
					leftW := m.splitLeftWidth()
					relX := msg.X
					detailW := m.Width
					if m.IsSplit() {
						relX = msg.X - leftW
						detailW = m.Width - leftW
					}
					innerW := detailW - 2
					t1, t2 := 15, 35
					if innerW < 44 {
						t1, t2 = 10, 22
					}
					switch {
					case relX < t1:
						m.DetailTab = DetailOverview
						m.DetailScroll = 0
					case relX < t2:
						m.DetailTab = DetailMirrors
						m.DetailScroll = 0
					default:
						m.DetailTab = DetailBibTeX
						m.DetailScroll = 0
					}
				}
				return m, m.fetchSelectedInfoNow()
			}
			m.Focus = FocusResults
			// Results rows begin at bodyTop + 2 (1 top border + 1 table header).
			rowIdx := m.ListOffset + (msg.Y - (bodyTop + 2))
			if rowIdx >= 0 && rowIdx < len(m.VisibleBooks) {
				m.Cursor = rowIdx
				m.DetailScroll = 0
				m.ensureCursorVisible()
				return m, m.scheduleSelectedInfo()
			}
		}
	}

	return m, nil
}

func (m Model) splitLeftWidth() int {
	if !m.IsSplit() {
		return m.Width
	}
	if m.IsWide() {
		return m.Width * 58 / 100
	}
	return m.Width * 55 / 100
}

func (m Model) isPointInDetail(x, y, bodyTop, bodyH int) bool {
	if y < bodyTop || y >= bodyTop+bodyH {
		return false
	}
	if m.IsSplit() {
		return x >= m.splitLeftWidth()
	}
	return m.Focus == FocusDetail
}

func (m Model) startSearch(query string, page int) (tea.Model, tea.Cmd) {
	if m.searchCancel != nil {
		m.searchCancel()
	}
	searchCtx, cancel := context.WithCancel(m.baseCtx())
	m.searchCancel = cancel
	m.searchSeq++

	if query != m.Query {
		m.Result = nil
		m.VisibleBooks = nil
		m.Cursor = 0
		m.ListOffset = 0
		m.DetailScroll = 0
	}

	m.Query = query
	m.SearchOpts.Query = query
	if page < 1 {
		page = 1
	}
	m.SearchOpts.Page = page
	m.Searching = true
	m.SearchErr = ""

	return m, searchCmd(searchCtx, m.client, m.SearchOpts, m.searchSeq)
}

func (m *Model) scheduleSelectedInfo() tea.Cmd {
	book, ok := m.SelectedBook()
	if !ok || book.MD5 == "" {
		return nil
	}
	if m.InfoCache[book.MD5] != nil || m.InfoLoading[book.MD5] {
		return nil
	}
	m.infoDebounceSeq++
	return debounceInfoCmd(m.infoDebounceSeq, book.MD5, infoDebounceDelay)
}

func (m *Model) fetchSelectedInfoNow() tea.Cmd {
	book, ok := m.SelectedBook()
	if !ok || book.MD5 == "" {
		return nil
	}
	if m.InfoCache[book.MD5] != nil || m.InfoLoading[book.MD5] {
		return nil
	}
	m.InfoLoading[book.MD5] = true
	delete(m.InfoErrors, book.MD5)
	return fetchInfoCmd(m.baseCtx(), m.client, book.MD5)
}

func (m Model) startSelectedDownload() (tea.Model, tea.Cmd) {
	book, ok := m.SelectedBook()
	if !ok {
		return m, nil
	}
	if book.MD5 == "" {
		return m, m.showToast(ToastError, "Download", "Selected book has no MD5 hash")
	}
	// Prevent duplicate active downloads of the same MD5.
	for _, existing := range m.Downloads {
		if existing.MD5 == book.MD5 && existing.IsActive() {
			m.DownloadDrawerOpen = true
			return m, m.showToast(ToastWarning, "Download", "Already downloading "+truncateText(book.Title, 28))
		}
	}

	m.nextDownloadID++
	title := book.Title
	if title == "" {
		title = book.MD5
	}
	cancel, events := startDownload(m.baseCtx(), m.client, m.downloadBulkhead, m.nextDownloadID, book.MD5, m.OutputDir, false, nil)
	item := &DownloadItem{
		ID:         m.nextDownloadID,
		MD5:        book.MD5,
		Title:      title,
		Status:     DownloadQueued,
		StatusText: "Queued...",
		StartedAt:  time.Now(),
		cancel:     cancel,
		events:     events,
	}
	// Prepend most recent download to top of drawer.
	m.Downloads = append([]*DownloadItem{item}, m.Downloads...)
	m.DownloadCursor = 0
	m.DownloadDrawerOpen = true
	m.ensureCursorVisible()

	return m, tea.Batch(
		waitDownloadEventCmd(events),
		m.showToast(ToastInfo, "Download started", truncateText(title, 34)),
	)
}

func (m Model) retryDownloadItem(item *DownloadItem) (tea.Model, tea.Cmd) {
	m.nextDownloadID++
	item.ID = m.nextDownloadID
	cancel, events := startDownload(m.baseCtx(), m.client, m.downloadBulkhead, item.ID, item.MD5, m.OutputDir, false, nil)
	item.Status = DownloadQueued
	item.StatusText = "Retrying..."
	item.Error = ""
	item.Downloaded = 0
	item.Total = 0
	item.SpeedBps = 0
	item.StartedAt = time.Now()
	item.FinishedAt = time.Time{}
	item.cancel = cancel
	item.events = events

	return m, tea.Batch(
		waitDownloadEventCmd(events),
		m.showToast(ToastInfo, "Retrying download", truncateText(item.Title, 32)),
	)
}

func (m Model) switchDownloadToIPFS(item *DownloadItem) (tea.Model, tea.Cmd) {
	var waitPrev <-chan tea.Msg
	if item.IsActive() {
		if item.cancel != nil {
			item.cancel()
		}
		waitPrev = item.events
	}
	m.nextDownloadID++
	item.ID = m.nextDownloadID
	cancel, events := startDownload(m.baseCtx(), m.client, m.downloadBulkhead, item.ID, item.MD5, m.OutputDir, true, waitPrev)
	item.Status = DownloadFallback
	item.StatusText = "Switching to IPFS gateways..."
	item.Error = ""
	item.SpeedBps = 0
	item.StartedAt = time.Now()
	item.FinishedAt = time.Time{}
	item.cancel = cancel
	item.events = events

	return m, tea.Batch(
		waitDownloadEventCmd(events),
		m.showToast(ToastInfo, "IPFS fallback", "Switching "+truncateText(item.Title, 28)+" to IPFS"),
	)
}

func (m Model) copySelectedBibTeX() (tea.Model, tea.Cmd) {
	book, ok := m.SelectedBook()
	if !ok || book.MD5 == "" {
		return m, nil
	}
	cached := m.InfoCache[book.MD5]
	return m, copyBibTeXCmd(m.baseCtx(), m.client, book.MD5, cached, m.OutputDir, m.copyFn)
}

func (m Model) copySelectedURL() (tea.Model, tea.Cmd) {
	book, ok := m.SelectedBook()
	if !ok || book.MD5 == "" {
		return m, nil
	}
	cached := m.InfoCache[book.MD5]
	return m, copyDownloadURLCmd(m.baseCtx(), m.client, book.MD5, cached, m.copyFn)
}

func (m *Model) applyFilters() {
	if m.Result == nil {
		m.VisibleBooks = nil
		return
	}
	extSet := make(map[string]bool, len(m.ExtFilter))
	for _, e := range m.ExtFilter {
		if lower := strings.ToLower(strings.TrimSpace(e)); lower != "" {
			extSet[lower] = true
		}
	}
	langLower := strings.ToLower(strings.TrimSpace(m.LangFilter))

	if len(extSet) == 0 && langLower == "" {
		m.VisibleBooks = append([]libgen.Book(nil), m.Result.Books...)
		return
	}

	filtered := make([]libgen.Book, 0, len(m.Result.Books))
	for _, b := range m.Result.Books {
		if len(extSet) > 0 && !extSet[strings.ToLower(strings.TrimSpace(b.Extension))] {
			continue
		}
		if langLower != "" && !strings.Contains(strings.ToLower(b.Language), langLower) {
			continue
		}
		filtered = append(filtered, b)
	}
	m.VisibleBooks = filtered
}

func (m *Model) ensureCursorVisible() {
	n := len(m.VisibleBooks)
	if n == 0 {
		m.Cursor = 0
		m.ListOffset = 0
		return
	}
	if m.Cursor < 0 {
		m.Cursor = 0
	}
	if m.Cursor >= n {
		m.Cursor = n - 1
	}
	vp := m.ListViewportHeight()
	if m.Cursor < m.ListOffset {
		m.ListOffset = m.Cursor
	}
	if m.Cursor >= m.ListOffset+vp {
		m.ListOffset = m.Cursor - vp + 1
	}
	maxOffset := n - vp
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.ListOffset > maxOffset {
		m.ListOffset = maxOffset
	}
	if m.ListOffset < 0 {
		m.ListOffset = 0
	}
}

func (m *Model) showToast(level ToastLevel, title, message string) tea.Cmd {
	m.nextToastID++
	id := m.nextToastID
	m.Toast = &Toast{
		ID:      id,
		Title:   title,
		Message: message,
		Level:   level,
	}
	dur := 3500 * time.Millisecond
	if level == ToastWarning || level == ToastError {
		dur = 5 * time.Second
	}
	return toastExpireCmd(id, dur)
}

func (m Model) findDownload(id int) *DownloadItem {
	for _, d := range m.Downloads {
		if d.ID == id {
			return d
		}
	}
	return nil
}

func (m Model) baseCtx() context.Context {
	if m.ctx != nil {
		return m.ctx
	}
	return context.Background()
}

func (m Model) cancelAll() {
	if m.searchCancel != nil {
		m.searchCancel()
	}
	if m.mirrorProbeCancel != nil {
		m.mirrorProbeCancel()
	}
	for _, d := range m.Downloads {
		if d.cancel != nil {
			d.cancel()
		}
	}
}

func newFilterFormState(opts libgen.SearchOptions, extFilter []string, langFilter string, theme Theme) FilterFormState {
	topics := make(map[string]bool, len(TopicOptions))
	if len(opts.Topics) == 0 {
		for _, t := range TopicOptions {
			topics[t.Code] = true
		}
	} else {
		for _, c := range opts.Topics {
			topics[c] = true
		}
	}

	cols := make(map[string]bool, len(ColumnOptions))
	if len(opts.Columns) == 0 {
		for _, c := range ColumnOptions {
			cols[c.Code] = true
		}
	} else {
		for _, c := range opts.Columns {
			cols[c] = true
		}
	}

	extIn := textinput.New()
	extIn.Placeholder = "pdf,epub,djvu"
	extIn.Prompt = ""
	extIn.Width = 28
	extIn.SetValue(strings.Join(extFilter, ","))
	extIn.Blur()

	langIn := textinput.New()
	langIn.Placeholder = "english"
	langIn.Prompt = ""
	langIn.Width = 28
	langIn.SetValue(langFilter)
	langIn.Blur()

	if theme.NoColor {
		applyNoColorInput(&extIn)
		applyNoColorInput(&langIn)
	} else {
		extIn.TextStyle = lipgloss.NewStyle().Foreground(theme.Palette.Text)
		extIn.PlaceholderStyle = lipgloss.NewStyle().Foreground(theme.Palette.Muted)
		langIn.TextStyle = lipgloss.NewStyle().Foreground(theme.Palette.Text)
		langIn.PlaceholderStyle = lipgloss.NewStyle().Foreground(theme.Palette.Muted)
	}

	perPage := opts.PerPage
	if perPage != 25 && perPage != 50 && perPage != 100 {
		perPage = 25
	}

	return FilterFormState{
		Section:    0,
		ItemCursor: 0,
		Topics:     topics,
		Columns:    cols,
		ExtInput:   extIn,
		LangInput:  langIn,
		SortIdx:    sortIndexFor(opts.SortBy),
		OrderDesc:  strings.ToLower(opts.OrderMode) != "asc",
		PerPage:    perPage,
		GoogleMode: opts.GoogleMode,
	}
}

func sortIndexFor(sortBy string) int {
	norm := strings.ToLower(strings.TrimSpace(sortBy))
	switch norm {
	case "f_id":
		norm = "id"
	case "time_added":
		norm = "time"
	case "filesize":
		norm = "size"
	case "extension":
		norm = "ext"
	}
	for i, opt := range SortOptions {
		if opt.Code == norm {
			return i
		}
	}
	return 0
}

func cyclePerPage(cur, delta int) int {
	idx := 0
	for i, v := range PerPageOptions {
		if v == cur {
			idx = i
			break
		}
	}
	return PerPageOptions[(idx+delta+len(PerPageOptions))%len(PerPageOptions)]
}

func normalizeExtSlice(in []string) []string {
	var out []string
	seen := make(map[string]bool)
	for _, raw := range in {
		for _, part := range strings.Split(raw, ",") {
			p := strings.ToLower(strings.TrimSpace(part))
			if p != "" && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

func parseCSVList(raw string) []string {
	return normalizeExtSlice([]string{raw})
}

func stringSliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (m *Model) clampDetailScroll() {
	maxScroll := detailMaxScroll(*m)
	if m.DetailScroll > maxScroll {
		m.DetailScroll = maxScroll
	}
	if m.DetailScroll < 0 {
		m.DetailScroll = 0
	}
}

func applyNoColorInput(ti *textinput.Model) {
	plain := lipgloss.NewStyle()
	ti.TextStyle = plain
	ti.PlaceholderStyle = plain
	ti.PromptStyle = plain
	ti.CompletionStyle = plain
	ti.Cursor.Style = plain
	ti.Cursor.TextStyle = plain
	_ = ti.Cursor.SetMode(cursor.CursorHide)
}

func truncateText(s string, maxRunes int) string {
	r := []rune(strings.TrimSpace(s))
	if maxRunes <= 0 || len(r) <= maxRunes {
		return string(r)
	}
	if maxRunes == 1 {
		return "…"
	}
	return string(r[:maxRunes-1]) + "…"
}
