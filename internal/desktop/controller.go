package desktop

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/failsafe-go/failsafe-go"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/alexrios/libgen/internal/libgen"
)

// SubmitSearch switches to Explore, updates QueryInput/ActiveQuery, and fetches page 1.
func (s *Store) SubmitSearch(query string) {
	q := strings.TrimSpace(query)
	s.QueryInput.Set(q)
	if q == "" {
		s.Notify(ui.ToastInfo, "Enter a search query", "Try a title, author, ISBN, or pick a starter card.")
		return
	}
	s.Section.Set(NavExplore)
	s.ActiveQuery.Set(q)
	opts := s.SearchOpts.Get()
	opts.Query = q
	opts.Page = 1
	s.SearchOpts.Set(opts)
	s.Search(1)
}

// Search executes an async LibGen+ search with stale-sequence gating.
// On failure, previous results are cleared so stale rows are never displayed.
func (s *Store) Search(page int) {
	opts := s.SearchOpts.Get()
	if strings.TrimSpace(opts.Query) == "" {
		opts.Query = strings.TrimSpace(s.ActiveQuery.Get())
	}
	if opts.Query == "" {
		return
	}
	if page < 1 {
		page = 1
	}
	opts.Page = page
	s.SearchOpts.Set(opts)

	if s.searchCancel != nil {
		s.searchCancel()
		s.searchCancel = nil
	}
	s.searchSeq++
	seq := s.searchSeq
	reqCtx, cancel := context.WithCancel(s.ctx)
	s.searchCancel = cancel
	client := s.client

	s.Searching.Set(true)
	s.SearchErr.Set("")

	go func() {
		defer cancel()
		res, err := client.Search(reqCtx, opts)
		s.post(func() {
			if seq != s.searchSeq {
				return
			}
			s.Searching.Set(false)
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				s.Result.Set(nil)
				s.VisibleBooks.Set(nil)
				s.SelectedIdx.Set(0)
				s.SearchErr.Set(err.Error())
				s.Notify(ui.ToastError, "Search failed", err.Error())
				return
			}
			s.Result.Set(res)
			s.SearchErr.Set("")
			s.SelectedIdx.Set(0)
			s.ResultsScroll.ScrollTo(core.Point{}, false)
			s.ApplyFilter()
			if book, ok := s.SelectedBook(); ok {
				s.ScheduleInfo(book.MD5)
			}
		})
	}()
}

// SelectBook highlights row idx and loads detailed metadata.
func (s *Store) SelectBook(idx int) {
	books := s.VisibleBooks.Get()
	if len(books) == 0 {
		s.SelectedIdx.Set(0)
		return
	}
	if idx < 0 {
		idx = 0
	}
	if idx >= len(books) {
		idx = len(books) - 1
	}
	s.SelectedIdx.Set(idx)
	s.ScheduleInfo(books[idx].MD5)
}

// MoveSelection shifts the active book selection by delta and keeps the row visible.
func (s *Store) MoveSelection(delta int) {
	books := s.VisibleBooks.Get()
	if len(books) == 0 {
		return
	}
	next := s.SelectedIdx.Get() + delta
	if next < 0 {
		next = 0
	}
	if next >= len(books) {
		next = len(books) - 1
	}
	s.SelectBook(next)
	s.scrollResultsTo(next)
}

func (s *Store) scrollResultsTo(idx int) {
	if s.ResultsScroll == nil {
		return
	}
	if idx <= 0 {
		s.ResultsScroll.ScrollTo(core.Point{}, false)
		return
	}
	const estRowH core.Points = 58
	s.ResultsScroll.ScrollTo(core.Point{Y: core.Points(idx) * estRowH}, false)
}

// ScheduleInfo debounces lazy GetInfo loading for md5.
func (s *Store) ScheduleInfo(md5 string) {
	if s.infoDebounceStop != nil {
		s.infoDebounceStop()
		s.infoDebounceStop = nil
	}
	key := strings.ToLower(strings.TrimSpace(md5))
	if key == "" {
		return
	}
	if _, cached := s.infoCache.Get(key); cached {
		return
	}
	if s.after == nil {
		s.LoadInfo(key, false)
		return
	}
	s.infoDebounceStop = s.after(InfoDebounceDelay, func() {
		s.LoadInfo(key, false)
	})
}

// LoadInfo fetches BookInfo for md5 (skipping cache when force is true).
func (s *Store) LoadInfo(md5 string, force bool) {
	key := strings.ToLower(strings.TrimSpace(md5))
	if key == "" {
		return
	}
	if !force {
		if _, ok := s.infoCache.Get(key); ok {
			return
		}
	}
	if s.infoLoading[key] {
		return
	}
	s.infoLoading[key] = true
	delete(s.infoErrors, key)
	s.InfoRev.Update(func(v int) int { return v + 1 })

	reqCtx := s.ctx
	client := s.client

	go func() {
		info, err := client.GetInfo(reqCtx, key)
		s.post(func() {
			delete(s.infoLoading, key)
			if err != nil {
				if !errors.Is(err, context.Canceled) {
					s.infoErrors[key] = err.Error()
				}
				s.InfoRev.Update(func(v int) int { return v + 1 })
				return
			}
			s.infoCache.Set(key, info)
			delete(s.infoErrors, key)
			s.InfoRev.Update(func(v int) int { return v + 1 })
		})
	}()
}

// StartDownload launches a download for book, enforcing duplicate-active guard
// and failsafe-go bulkhead concurrency limit (max 2).
func (s *Store) StartDownload(book libgen.Book, forceIPFS bool) bool {
	md5 := strings.ToLower(strings.TrimSpace(book.MD5))
	if md5 == "" {
		s.Notify(ui.ToastWarning, "Cannot download", "This entry has no MD5 hash.")
		return false
	}

	var waitPrev <-chan struct{}
	for _, item := range s.Downloads.Get() {
		if strings.EqualFold(item.MD5, md5) && item.IsActive() {
			if !forceIPFS {
				s.Notify(ui.ToastWarning, "Already downloading", SanitizeSingleLine(book.Title))
				return false
			}
			if cancelFn := s.downloadCancels[item.ID]; cancelFn != nil {
				cancelFn()
			}
			waitPrev = s.downloadDoneCh[item.ID]
			break
		}
	}

	s.nextDownloadID++
	id := s.nextDownloadID
	s.nextDownloadRev++
	title := SanitizeSingleLine(book.Title)
	if title == "" {
		title = md5
	}

	item := DownloadItem{
		ID:         id,
		Rev:        s.nextDownloadRev,
		MD5:        md5,
		Title:      title,
		Author:     SanitizeSingleLine(book.Author),
		Extension:  FormatLabel(book.Extension),
		Status:     DownloadQueued,
		StatusText: "Waiting for download slot…",
		Total:      -1,
		StartedAt:  time.Now(),
	}

	dlCtx, cancel := context.WithCancel(s.ctx)
	doneCh := make(chan struct{})
	s.downloadCancels[id] = cancel
	s.downloadDoneCh[id] = doneCh

	cur := s.Downloads.Get()
	next := make([]DownloadItem, 0, len(cur)+1)
	next = append(next, item)
	next = append(next, cur...)
	s.Downloads.Set(next)

	if forceIPFS {
		s.Notify(ui.ToastInfo, "Switching to IPFS", title)
	} else {
		s.Notify(ui.ToastInfo, "Download started", title)
	}

	client := s.client
	bh := s.downloadBulkhead
	outDir := s.OutputDir.Get()

	go func() {
		defer close(doneCh)
		defer cancel()

		if waitPrev != nil {
			<-waitPrev
		}

		updateItem := func(fn func(d *DownloadItem)) {
			s.post(func() {
				s.mutateDownload(id, fn)
			})
		}

		run := func() (*libgen.DownloadResult, error) {
			initStatus := DownloadResolving
			initText := "Resolving download link…"
			if forceIPFS {
				initStatus = DownloadFallback
				initText = "Trying IPFS gateways…"
			}
			updateItem(func(d *DownloadItem) {
				d.Status = initStatus
				d.StatusText = initText
			})

			var lastEmit time.Time
			var lastBytes int64
			var ewmaSpeed float64
			hasSample := false

			return client.Download(dlCtx, md5, libgen.DownloadOptions{
				OutputDir:    outDir,
				VerifyMD5:    true,
				Overwrite:    false,
				Retries:      3,
				FallbackIPFS: true,
				ForceIPFS:    forceIPFS,
				OnStatus: func(msg string) {
					lower := strings.ToLower(msg)
					status := DownloadRunning
					switch {
					case strings.Contains(lower, "ipfs") || strings.Contains(lower, "fallback"):
						status = DownloadFallback
					case strings.Contains(lower, "retry") || strings.Contains(lower, "resum"):
						status = DownloadRetrying
					}
					updateItem(func(d *DownloadItem) {
						d.Status = status
						d.StatusText = msg
					})
				},
				Progress: func(downloaded, total int64) {
					now := time.Now()
					if !hasSample {
						hasSample = true
						lastEmit = now
						lastBytes = downloaded
						updateItem(func(d *DownloadItem) {
							d.Status = DownloadRunning
							d.Downloaded = downloaded
							d.Total = total
						})
						return
					}
					dt := now.Sub(lastEmit)
					if dt < 200*time.Millisecond && (total <= 0 || downloaded < total) {
						return
					}
					delta := downloaded - lastBytes
					if delta >= 0 && dt > 0 {
						inst := float64(delta) / dt.Seconds()
						if ewmaSpeed == 0 {
							ewmaSpeed = inst
						} else {
							ewmaSpeed = 0.25*inst + 0.75*ewmaSpeed
						}
					}
					lastEmit = now
					lastBytes = downloaded
					spd := ewmaSpeed
					updateItem(func(d *DownloadItem) {
						d.Downloaded = downloaded
						d.Total = total
						d.SpeedBps = spd
					})
				},
			})
		}

		var (
			res *libgen.DownloadResult
			err error
		)
		if bh != nil {
			res, err = failsafe.With(bh).WithContext(dlCtx).Get(run)
		} else {
			res, err = run()
		}

		s.post(func() {
			delete(s.downloadCancels, id)
			delete(s.downloadDoneCh, id)
			s.mutateDownload(id, func(d *DownloadItem) {
				d.FinishedAt = time.Now()
				d.SpeedBps = 0
				switch {
				case err == nil && res != nil:
					d.Status = DownloadDone
					d.FileName = res.FileName
					d.Path = res.Path
					d.Downloaded = res.BytesWritten
					if res.TotalBytes > 0 {
						d.Total = res.TotalBytes
					} else {
						d.Total = res.BytesWritten
					}
					d.MD5Verified = res.MD5Verified
					if res.MD5Verified {
						d.StatusText = "Saved · MD5 verified"
					} else {
						d.StatusText = "Saved"
					}
					s.Notify(ui.ToastSuccess, "Download complete", res.FileName)
				case errors.Is(err, context.Canceled):
					d.Status = DownloadCanceled
					d.StatusText = "Canceled"
					d.Error = ""
				default:
					d.Status = DownloadFailed
					if err != nil {
						d.Error = err.Error()
						d.StatusText = err.Error()
						s.Notify(ui.ToastError, "Download failed", err.Error())
					} else {
						d.Error = "unknown download error"
						d.StatusText = d.Error
					}
				}
			})
		})
	}()
	return true
}

func (s *Store) mutateDownload(id int, fn func(d *DownloadItem)) {
	cur := s.Downloads.Get()
	idx := -1
	for i := range cur {
		if cur[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	s.nextDownloadRev++
	next := slices.Clone(cur)
	fn(&next[idx])
	next[idx].Rev = s.nextDownloadRev
	s.Downloads.Set(next)
}

// CancelOrDismissDownload cancels an active download or removes a finished one.
func (s *Store) CancelOrDismissDownload(id int) {
	cur := s.Downloads.Get()
	idx := -1
	for i := range cur {
		if cur[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	if cur[idx].IsActive() {
		if fn := s.downloadCancels[id]; fn != nil {
			fn()
		}
		s.mutateDownload(id, func(d *DownloadItem) {
			d.Status = DownloadCanceled
			d.StatusText = "Canceling…"
		})
		return
	}
	next := make([]DownloadItem, 0, len(cur)-1)
	next = append(next, cur[:idx]...)
	next = append(next, cur[idx+1:]...)
	s.Downloads.Set(next)
}

// RetryDownload restarts a failed or canceled download.
func (s *Store) RetryDownload(id int) bool {
	for _, d := range s.Downloads.Get() {
		if d.ID == id {
			if d.IsActive() {
				return false
			}
			return s.StartDownload(libgen.Book{
				MD5:       d.MD5,
				Title:     d.Title,
				Author:    d.Author,
				Extension: strings.ToLower(d.Extension),
			}, false)
		}
	}
	return false
}

// ClearFinishedDownloads removes completed, failed, and canceled entries from the queue.
func (s *Store) ClearFinishedDownloads() {
	cur := s.Downloads.Get()
	kept := make([]DownloadItem, 0, len(cur))
	for _, d := range cur {
		if d.IsActive() {
			kept = append(kept, d)
		}
	}
	s.Downloads.Set(kept)
}

// ProbeMirrors concurrently probes all configured mirrors (10s timeout cap).
func (s *Store) ProbeMirrors() {
	if s.mirrorProbeCancel != nil {
		s.mirrorProbeCancel()
		s.mirrorProbeCancel = nil
	}
	s.mirrorProbeSeq++
	seq := s.mirrorProbeSeq
	probeCtx, cancel := context.WithCancel(s.ctx)
	s.mirrorProbeCancel = cancel

	probeTimeout := s.timeout
	if probeTimeout <= 0 || probeTimeout > 10*time.Second {
		probeTimeout = 10 * time.Second
	}

	cur := s.Mirrors.Get()
	next := make([]MirrorEntry, len(cur))
	for i, m := range cur {
		next[i] = MirrorEntry{URL: m.URL, Checking: true}
	}
	s.Mirrors.Set(next)
	checkFn := s.checkMirrorFn

	for i, m := range next {
		idx := i
		url := m.URL
		go func() {
			st := checkFn(probeCtx, url, probeTimeout)
			s.post(func() {
				if seq != s.mirrorProbeSeq {
					return
				}
				entries := slices.Clone(s.Mirrors.Get())
				if idx < 0 || idx >= len(entries) {
					return
				}
				entries[idx].Checking = false
				entries[idx].Checked = true
				entries[idx].Status = st
				s.Mirrors.Set(entries)

				if strings.EqualFold(entries[idx].URL, s.ActiveMirror.Get()) {
					if st.OK {
						s.ActiveMirrorLat.Set(st.Latency)
						s.ActiveMirrorErr.Set("")
					} else {
						s.ActiveMirrorLat.Set(0)
						s.ActiveMirrorErr.Set(st.Error)
					}
				}
			})
		}()
	}
}

// SwitchMirror switches the active mirror, rebuilds the client, and re-runs active search.
func (s *Store) SwitchMirror(mirrorURL string) {
	target := strings.TrimRight(strings.TrimSpace(mirrorURL), "/")
	if target == "" {
		return
	}
	s.ActiveMirror.Set(target)
	found := false
	for _, m := range s.Mirrors.Get() {
		if strings.EqualFold(m.URL, target) {
			if m.Checked && m.Status.OK {
				s.ActiveMirrorLat.Set(m.Status.Latency)
				s.ActiveMirrorErr.Set("")
			} else {
				s.ActiveMirrorLat.Set(0)
				s.ActiveMirrorErr.Set(m.Status.Error)
			}
			found = true
			break
		}
	}
	if !found {
		s.ActiveMirrorLat.Set(0)
		s.ActiveMirrorErr.Set("")
	}
	s.client = libgen.NewClient(target, s.timeout)
	s.Notify(ui.ToastSuccess, "Mirror switched", MirrorDisplayHost(target))
	if strings.TrimSpace(s.ActiveQuery.Get()) != "" {
		s.Search(1)
	}
}

// CopyText copies plain text using the desktop clipboard hook.
func (s *Store) CopyText(label, text string) {
	if s.copyFn == nil {
		s.Notify(ui.ToastWarning, "Clipboard unavailable", text)
		return
	}
	if err := s.copyFn(text); err != nil {
		s.Notify(ui.ToastWarning, "Copy failed", err.Error())
		return
	}
	s.Notify(ui.ToastSuccess, label+" copied", text)
}

// CopyBibTeX copies BibTeX for book, falling back to writing <OutputDir>/<md5>.bib on clipboard failure.
func (s *Store) CopyBibTeX(book libgen.Book) {
	md5 := strings.ToLower(strings.TrimSpace(book.MD5))
	if md5 == "" {
		s.Notify(ui.ToastWarning, "BibTeX unavailable", "This entry has no MD5 hash.")
		return
	}
	cached, _ := s.infoCache.Get(md5)
	client := s.client
	outDir := s.OutputDir.Get()
	ctx := s.ctx

	go func() {
		info := cached
		if info == nil && client != nil {
			if fetched, err := client.GetInfo(ctx, md5); err == nil && fetched != nil {
				info = fetched
			}
		}
		bib := ""
		usedLocal := false
		if info != nil && strings.TrimSpace(info.BibTeX) != "" {
			bib = strings.TrimSpace(info.BibTeX)
		} else {
			bib = SynthesizeBibTeX(book)
			usedLocal = true
		}

		// Marshal clipboard access onto the NSGo graph goroutine (cx.SetClipboard is single-goroutine).
		s.post(func() {
			if info != nil {
				s.infoCache.Set(md5, info)
				s.InfoRev.Update(func(v int) int { return v + 1 })
			}
			clipErr := errors.New("clipboard unavailable")
			if s.copyFn != nil {
				clipErr = s.copyFn(bib)
			}
			if clipErr != nil {
				dest, saveErr := SaveBibTeXFallback(outDir, md5, bib)
				if saveErr != nil {
					s.Notify(ui.ToastError, "BibTeX export failed", saveErr.Error())
					return
				}
				s.Notify(ui.ToastWarning, "Saved BibTeX file", filepath.Base(dest))
				return
			}
			if usedLocal {
				s.Notify(ui.ToastSuccess, "BibTeX preview copied", ShortHash(md5, 8))
				return
			}
			s.Notify(ui.ToastSuccess, "BibTeX copied", ShortHash(md5, 8))
		})
	}()
}

// SaveBibTeXFile explicitly writes the book's BibTeX entry to <OutputDir>/<md5>.bib.
func (s *Store) SaveBibTeXFile(book libgen.Book) {
	info, _, _ := s.SelectedInfo()
	bib := ""
	if info != nil && strings.TrimSpace(info.BibTeX) != "" {
		bib = info.BibTeX
	} else {
		bib = SynthesizeBibTeX(book)
	}
	dest, err := SaveBibTeXFallback(s.OutputDir.Get(), book.MD5, bib)
	if err != nil {
		s.Notify(ui.ToastError, "Could not save .bib", err.Error())
		return
	}
	s.Notify(ui.ToastSuccess, "Saved BibTeX", filepath.Base(dest))
}

// CopyDownloadURL resolves a fresh download key and copies the URL.
func (s *Store) CopyDownloadURL(book libgen.Book) {
	md5 := strings.ToLower(strings.TrimSpace(book.MD5))
	if md5 == "" {
		s.Notify(ui.ToastWarning, "No MD5 hash", "Cannot resolve download URL.")
		return
	}
	cached, _ := s.infoCache.Get(md5)
	client := s.client
	ctx := s.ctx

	go func() {
		dlURL, err := client.ResolveDownloadURL(ctx, md5)
		if err != nil {
			if cached != nil && strings.TrimSpace(cached.DownloadURL) != "" {
				dlURL = cached.DownloadURL
			} else {
				s.post(func() {
					s.Notify(ui.ToastError, "Failed to resolve URL", err.Error())
				})
				return
			}
		}
		// Marshal clipboard access onto the NSGo graph goroutine (cx.SetClipboard is single-goroutine).
		s.post(func() {
			if s.copyFn != nil {
				if copyErr := s.copyFn(dlURL); copyErr != nil {
					s.Notify(ui.ToastWarning, "Clipboard unavailable", dlURL)
					return
				}
			}
			s.Notify(ui.ToastSuccess, "Download URL copied", dlURL)
		})
	}()
}

// OpenExternalURL opens a URL in the system browser.
func (s *Store) OpenExternalURL(u string) {
	if s.openURLFn != nil && strings.TrimSpace(u) != "" {
		s.openURLFn(u)
	}
}

// OpenDownloadedFile opens a local file or folder in the default desktop app.
func (s *Store) OpenDownloadedFile(path string) {
	if s.openFileFn != nil && strings.TrimSpace(path) != "" {
		s.openFileFn(path)
	}
}

// RevealDownloadedFile highlights a downloaded file in the file manager.
func (s *Store) RevealDownloadedFile(path string) {
	if s.revealFileFn != nil && strings.TrimSpace(path) != "" {
		s.revealFileFn(path)
	}
}

// PickOutputDir opens the native OS folder chooser to update OutputDir.
func (s *Store) PickOutputDir() {
	if s.pickDirFn == nil {
		return
	}
	s.pickDirFn(s.OutputDir.Get(), func(dir string) {
		if strings.TrimSpace(dir) == "" {
			return
		}
		s.OutputDir.Set(dir)
		s.Notify(ui.ToastSuccess, "Output folder updated", CompactPath(dir))
	})
}

// SetAppearanceMode updates both reactive state and the native window appearance.
func (s *Store) SetAppearanceMode(mode AppearanceMode) {
	s.Appearance.Set(mode)
	if s.cx == nil {
		return
	}
	switch mode {
	case AppearanceLight:
		s.cx.SetAppearance(core.AppearanceLight)
	case AppearanceDark:
		s.cx.SetAppearance(core.AppearanceDark)
	default:
		s.cx.SetAppearance(core.AppearanceSystem)
	}
}

// SetQuickExt filters results by a single extension from the sidebar chips ("" = All).
func (s *Store) SetQuickExt(ext string) {
	clean := strings.ToLower(strings.TrimSpace(ext))
	if clean == "" {
		s.ExtFilter.Set(nil)
	} else {
		s.ExtFilter.Set([]string{clean})
	}
	s.ApplyFilter()
}

// SetSort updates server-side sort field and re-runs the active search.
func (s *Store) SetSort(sortBy string) {
	opts := s.SearchOpts.Get()
	if opts.SortBy == sortBy {
		return
	}
	opts.SortBy = sortBy
	s.SearchOpts.Set(opts)
	if strings.TrimSpace(s.ActiveQuery.Get()) != "" {
		s.Search(1)
	}
}

// ToggleSortOrder flips sort order between asc and desc and re-searches if active.
func (s *Store) ToggleSortOrder() {
	opts := s.SearchOpts.Get()
	if strings.EqualFold(opts.OrderMode, "asc") {
		opts.OrderMode = "desc"
	} else {
		opts.OrderMode = "asc"
	}
	s.SearchOpts.Set(opts)
	if strings.TrimSpace(s.ActiveQuery.Get()) != "" {
		s.Search(1)
	}
}

// OpenFiltersDialog syncs FilterForm with current state and opens the Filters dialog.
func (s *Store) OpenFiltersDialog() {
	opts := s.SearchOpts.Get()

	topics := make(map[string]bool)
	if len(opts.Topics) == 0 {
		for _, t := range TopicOptions {
			topics[t.Code] = true
		}
	} else {
		for _, code := range opts.Topics {
			topics[code] = true
		}
	}

	cols := make(map[string]bool)
	if len(opts.Columns) == 0 {
		for _, c := range ColumnOptions {
			cols[c.Code] = true
		}
	} else {
		for _, code := range opts.Columns {
			cols[code] = true
		}
	}

	perPage := opts.PerPage
	if perPage != 25 && perPage != 50 && perPage != 100 {
		perPage = 25
	}

	s.FilterForm.Topics.Set(topics)
	s.FilterForm.Columns.Set(cols)
	s.FilterForm.ExtInput.Set(strings.Join(s.ExtFilter.Get(), ","))
	s.FilterForm.LangInput.Set(s.LangFilter.Get())
	s.FilterForm.SortBy.Set(opts.SortBy)
	s.FilterForm.OrderDesc.Set(!strings.EqualFold(opts.OrderMode, "asc"))
	s.FilterForm.PerPage.Set(perPage)
	s.FilterForm.GoogleMode.Set(opts.GoogleMode)
	s.FiltersDialogOpen.Set(true)
}

// ApplyFilters applies FilterForm changes, re-searching when server options changed.
func (s *Store) ApplyFilters() {
	oldOpts := s.SearchOpts.Get()
	newOpts := oldOpts

	var topics []string
	tMap := s.FilterForm.Topics.Get()
	for _, opt := range TopicOptions {
		if tMap[opt.Code] {
			topics = append(topics, opt.Code)
		}
	}
	if len(topics) == len(TopicOptions) {
		topics = nil
	}
	newOpts.Topics = topics

	var cols []string
	cMap := s.FilterForm.Columns.Get()
	for _, opt := range ColumnOptions {
		if cMap[opt.Code] {
			cols = append(cols, opt.Code)
		}
	}
	if len(cols) == len(ColumnOptions) {
		cols = nil
	}
	newOpts.Columns = cols

	newOpts.SortBy = s.FilterForm.SortBy.Get()
	if s.FilterForm.OrderDesc.Get() {
		newOpts.OrderMode = "desc"
	} else {
		newOpts.OrderMode = "asc"
	}
	newOpts.PerPage = s.FilterForm.PerPage.Get()
	newOpts.GoogleMode = s.FilterForm.GoogleMode.Get()

	serverChanged := !equalSearchOpts(oldOpts, newOpts)
	s.SearchOpts.Set(newOpts)
	s.ExtFilter.Set(ParseExtCSV(s.FilterForm.ExtInput.Get()))
	s.LangFilter.Set(strings.TrimSpace(s.FilterForm.LangInput.Get()))
	s.FiltersDialogOpen.Set(false)

	if serverChanged && strings.TrimSpace(s.ActiveQuery.Get()) != "" {
		s.Search(1)
	} else {
		s.ApplyFilter()
		s.Notify(ui.ToastSuccess, "Filters applied", fmt.Sprintf("%d book(s) shown", len(s.VisibleBooks.Get())))
	}
}

// ResetFilterForm resets draft dialog fields to defaults.
func (s *Store) ResetFilterForm() {
	topics := make(map[string]bool)
	for _, t := range TopicOptions {
		topics[t.Code] = true
	}
	cols := make(map[string]bool)
	for _, c := range ColumnOptions {
		cols[c.Code] = true
	}
	s.FilterForm.Topics.Set(topics)
	s.FilterForm.Columns.Set(cols)
	s.FilterForm.ExtInput.Set("")
	s.FilterForm.LangInput.Set("")
	s.FilterForm.SortBy.Set("")
	s.FilterForm.OrderDesc.Set(true)
	s.FilterForm.PerPage.Set(25)
	s.FilterForm.GoogleMode.Set(false)
}

// ClearFilters resets all active client and server filters immediately.
func (s *Store) ClearFilters() {
	oldOpts := s.SearchOpts.Get()
	newOpts := libgen.SearchOptions{
		Query:     oldOpts.Query,
		Page:      1,
		PerPage:   25,
		OrderMode: "desc",
	}
	serverChanged := !equalSearchOpts(oldOpts, newOpts)
	s.SearchOpts.Set(newOpts)
	s.ExtFilter.Set(nil)
	s.LangFilter.Set("")
	if serverChanged && strings.TrimSpace(s.ActiveQuery.Get()) != "" {
		s.Search(1)
	} else {
		s.ApplyFilter()
	}
	s.Notify(ui.ToastInfo, "Filters cleared", "Showing default search settings.")
}

// ToggleFilterTopic toggles a topic checkbox in the Filters dialog draft.
func (s *Store) ToggleFilterTopic(code string) {
	next := maps.Clone(s.FilterForm.Topics.Get())
	if next[code] {
		delete(next, code)
	} else {
		next[code] = true
	}
	s.FilterForm.Topics.Set(next)
}

// ToggleFilterColumn toggles a column checkbox in the Filters dialog draft.
func (s *Store) ToggleFilterColumn(code string) {
	next := maps.Clone(s.FilterForm.Columns.Get())
	if next[code] {
		delete(next, code)
	} else {
		next[code] = true
	}
	s.FilterForm.Columns.Set(next)
}
