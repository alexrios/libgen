package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/alexrios/libgen/internal/libgen"
)

func sampleBooksFixture() []libgen.Book {
	return []libgen.Book{
		{
			FileID:     "115616439",
			EditionID:  "208263798",
			MD5:        "c96bf7c2c6de44daf2eda872339e3e6d",
			Title:      "Moby-Dick; or, The Whale — Annotated Centennial Edition with Extensive Commentary",
			Series:     "Penguin Classics Deluxe",
			Author:     "Herman Melville",
			Publisher:  "Penguin Books",
			Year:       "1851",
			Language:   "English",
			Pages:      "720",
			Size:       "4.2 MB",
			Extension:  "epub",
			ISBN:       "9780142437247",
			Topic:      "f",
			Type:       "Book",
			DirectLink: "https://libgen.li/ads.php?md5=c96bf7c2c6de44daf2eda872339e3e6d",
			Mirrors: []libgen.MirrorLink{
				{Name: "LibGen", URL: "https://libgen.li/ads.php?md5=c96bf7c2c6de44daf2eda872339e3e6d"},
				{Name: "Anna's Archive", URL: "https://annas-archive.org/md5/c96bf7c2c6de44daf2eda872339e3e6d"},
			},
		},
		{
			FileID:    "88397",
			MD5:       "1e629c8fca58f3acc2afb1d6fe838c1f",
			Title:     "Structure and Interpretation of Computer Programs (SICP)",
			Series:    "MIT Electrical Engineering",
			Author:    "Harold Abelson, Gerald Jay Sussman",
			Publisher: "MIT Press",
			Year:      "1996",
			Language:  "English",
			Pages:     "657",
			Size:      "12.8 MB",
			Extension: "pdf",
			ISBN:      "9780262510875",
			Topic:     "l",
			Type:      "Book",
		},
		{
			FileID:    "99102",
			MD5:       "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			Title:     "Meditations (Τὰ εἰς ἑαυτόν) — Bilingual Greek & English",
			Author:    "Marcus Aurelius",
			Publisher: "Loeb Classical Library",
			Year:      "2014",
			Language:  "English/Greek",
			Pages:     "412",
			Size:      "6.1 MB",
			Extension: "djvu",
			Topic:     "l",
		},
		{
			FileID:    "44201",
			MD5:       "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			Title:     "Pride and Prejudice",
			Author:    "Jane Austen",
			Year:      "1813",
			Language:  "English",
			Pages:     "384",
			Size:      "980 KB",
			Extension: "mobi",
		},
		{
			FileID:    "55001",
			MD5:       "cccccccccccccccccccccccccccccccc",
			Title:     "日本語のプログラミング入門：アルゴリズムとデータ構造",
			Author:    "山田 太郎",
			Year:      "2023",
			Language:  "Japanese",
			Pages:     "310",
			Size:      "3.4 MB",
			Extension: "cbr",
		},
		{
			FileID:    "66002",
			MD5:       "dddddddddddddddddddddddddddddddd",
			Title:     "",
			Author:    "",
			Extension: "verylongext",
		},
	}
}

func sampleBookInfoFixture() *libgen.BookInfo {
	return &libgen.BookInfo{
		MD5:         "c96bf7c2c6de44daf2eda872339e3e6d",
		FileID:      "115616439",
		Title:       "Moby-Dick; or, The Whale — Annotated Centennial Edition",
		Series:      "Penguin Classics Deluxe",
		Author:      "Herman Melville",
		Publisher:   "Penguin Books",
		Year:        "1851",
		ISBN:        "9780142437247",
		FileName:    "Herman Melville - Moby-Dick (1851).epub",
		FileSize:    "4.2 MB (4404019 B)",
		Extension:   "epub",
		Topic:       "Fiction",
		OCR:         "Yes",
		DownloadURL: "https://libgen.li/get.php?md5=c96bf7c2c6de44daf2eda872339e3e6d&key=TESTKEY12345",
		BibTeX: `@book{melville1851moby,
  title     = {Moby-Dick; or, The Whale},
  author    = {Herman Melville},
  publisher = {Penguin Books},
  year      = {1851},
  isbn      = {9780142437247}
}`,
		Hashes: map[string]string{
			"MD5":    "c96bf7c2c6de44daf2eda872339e3e6d",
			"SHA1":   "3a7bd3e2360a3d29eea436fcfb7e44c735d117c4",
			"SHA256": "42a391f92a20b57da8c6f8edeae29e33473d44d1e6c0033462b4f7ff480fb8fd",
			"IPFS":   "bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi",
		},
		Mirrors: []libgen.MirrorLink{
			{Name: "LibGen CDN", URL: "https://libgen.li/ads.php?md5=c96bf7c2c6de44daf2eda872339e3e6d"},
			{Name: "IPFS Gateway", URL: "https://ipfs.io/ipfs/bafybeigdyrzt5sfp7udm7hu76uh7y26nf3efuylqabf3oclgtqy55fbzdi"},
		},
	}
}

func makePopulatedModel(w, h int, noColor bool) Model {
	m := NewModel(Config{
		Mirror:    "https://libgen.li",
		OutputDir: "/home/user/Books",
		NoColor:   noColor,
	})
	m.Width = w
	m.Height = h
	m.Query = "moby dick"
	m.SearchInput.SetValue("moby dick")
	m.SearchOpts.Query = "moby dick"
	m.SearchOpts.Page = 1
	m.ActiveMirrorLatency = 142 * time.Millisecond
	books := sampleBooksFixture()
	m.Result = &libgen.SearchResult{
		Query:        "moby dick",
		Page:         1,
		PerPage:      25,
		TotalPages:   57,
		TotalResults: 1420,
		Books:        books,
	}
	m.VisibleBooks = books
	m.InfoCache[books[0].MD5] = sampleBookInfoFixture()
	return m
}

func assertCanvasInvariants(t *testing.T, label, rendered string, wantW, wantH int, noColor bool) {
	t.Helper()
	if strings.Contains(rendered, "\r") {
		t.Errorf("%s (%dx%d): rendered view contains stray CR character", label, wantW, wantH)
	}
	lines := strings.Split(rendered, "\n")
	if len(lines) != wantH {
		t.Errorf("%s (%dx%d): got %d lines, want exact %d", label, wantW, wantH, len(lines), wantH)
	}
	for i, line := range lines {
		lw := lipgloss.Width(line)
		if lw > wantW {
			t.Errorf("%s (%dx%d): line %d exceeds width: lipgloss.Width=%d > %d (plain=%q)",
				label, wantW, wantH, i+1, lw, wantW, ansi.Strip(line))
		}
		if noColor && strings.Contains(line, "\x1b[") {
			t.Errorf("%s (%dx%d): NoColor mode emitted ANSI escape sequence on line %d: %q",
				label, wantW, wantH, i+1, line)
		}
	}
}

func TestLayoutInvariantsAllSizesAndStates(t *testing.T) {
	sizes := []struct {
		w, h int
	}{
		{10, 3},
		{20, 5},
		{32, 6},
		{40, 12},
		{60, 18},
		{80, 24},
		{100, 30},
		{120, 36},
		{160, 45},
	}

	buildStates := func(w, h int, noColor bool) []struct {
		name string
		m    Model
	} {
		// 1. Welcome state
		welcome := NewModel(Config{Mirror: "https://libgen.li", NoColor: noColor})
		welcome.Width, welcome.Height = w, h

		// 2. Loading state
		loading := NewModel(Config{Mirror: "https://libgen.li", InitialQuery: "moby dick", NoColor: noColor})
		loading.Width, loading.Height = w, h

		// 3. Error state
		errState := NewModel(Config{Mirror: "https://libgen.li", NoColor: noColor})
		errState.Width, errState.Height = w, h
		errState.Query = "moby dick"
		errState.SearchErr = "database overloaded (error 3307): mirror temporarily busy, please retry or switch mirror"
		errState.ActiveMirrorErr = "HTTP 503"

		// 4. Empty server results
		noResServer := NewModel(Config{Mirror: "https://libgen.li", NoColor: noColor})
		noResServer.Width, noResServer.Height = w, h
		noResServer.Query = "zzzznonexistentbook"
		noResServer.Result = &libgen.SearchResult{Query: "zzzznonexistentbook", Page: 1, TotalPages: 1}

		// 5. Filtered-out locally
		noResFiltered := makePopulatedModel(w, h, noColor)
		noResFiltered.ExtFilter = []string{"azw3"}
		noResFiltered.VisibleBooks = nil

		// 6. Populated Results + active filters + GoogleMode
		results := makePopulatedModel(w, h, noColor)
		results.SearchOpts.Topics = []string{"l", "f"}
		results.SearchOpts.SortBy = "year"
		results.SearchOpts.OrderMode = "desc"
		results.SearchOpts.PerPage = 50
		results.SearchOpts.GoogleMode = true
		results.ExtFilter = []string{"pdf", "epub"}
		results.LangFilter = "english"

		// 7. FocusSearch active
		searching := makePopulatedModel(w, h, noColor)
		searching.Focus = FocusSearch
		searching.SearchInput.Focus()

		// 8. Detail pane tabs (Overview, Mirrors, BibTeX real, BibTeX synthesized, Detail loading, Detail err)
		detOverview := makePopulatedModel(w, h, noColor)
		detOverview.Focus = FocusDetail
		detOverview.DetailTab = DetailOverview

		detMirrors := makePopulatedModel(w, h, noColor)
		detMirrors.Focus = FocusDetail
		detMirrors.DetailTab = DetailMirrors
		detMirrors.DetailScroll = 2

		detBibTeX := makePopulatedModel(w, h, noColor)
		detBibTeX.Focus = FocusDetail
		detBibTeX.DetailTab = DetailBibTeX

		detBibSynth := makePopulatedModel(w, h, noColor)
		detBibSynth.Focus = FocusDetail
		detBibSynth.DetailTab = DetailBibTeX
		detBibSynth.Cursor = 1 // no cached BookInfo

		detLoading := makePopulatedModel(w, h, noColor)
		detLoading.Focus = FocusDetail
		detLoading.Cursor = 1
		detLoading.InfoLoading[detLoading.VisibleBooks[1].MD5] = true

		detErr := makePopulatedModel(w, h, noColor)
		detErr.Focus = FocusDetail
		detErr.Cursor = 1
		detErr.InfoErrors[detErr.VisibleBooks[1].MD5] = "timeout fetching /ads.php"

		// 9. Downloads drawer open with all lifecycle statuses
		dlDrawer := makePopulatedModel(w, h, noColor)
		dlDrawer.DownloadDrawerOpen = true
		dlDrawer.Focus = FocusDownloads
		dlDrawer.Downloads = []*DownloadItem{
			{
				ID: 1, MD5: "c96bf7c2c6de44daf2eda872339e3e6d",
				Title: "Moby-Dick.epub", FileName: "Moby-Dick.epub",
				Status: DownloadRunning, Downloaded: 2_800_000, Total: 4_200_000, SpeedBps: 940_000,
			},
			{
				ID: 2, MD5: "1e629c8fca58f3acc2afb1d6fe838c1f",
				Title: "SICP.pdf", Status: DownloadRetrying,
				StatusText: "Retrying (2/3) in 2s after HTTP 503...",
			},
			{
				ID: 3, MD5: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				Title: "Meditations.djvu", Status: DownloadFallback,
				StatusText: "IPFS fallback via ipfs.io...",
			},
			{
				ID: 4, MD5: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
				Title: "Pride.mobi", FileName: "Pride.mobi",
				Status: DownloadDone, Downloaded: 980_000, Total: 980_000, MD5Verified: true,
			},
			{
				ID: 5, MD5: "cccccccccccccccccccccccccccccccc",
				Title: "Broken.pdf", Status: DownloadFailed, Error: "HTTP 503 Service Unavailable",
			},
			{
				ID: 6, MD5: "dddddddddddddddddddddddddddddddd",
				Title: "Canceled.epub", Status: DownloadCanceled, Error: "canceled",
			},
		}

		// 10. Help modal
		helpModal := makePopulatedModel(w, h, noColor)
		helpModal.Modal = ModalHelp

		// 11. Mirrors modal with mixed probe states
		mirrorsModal := makePopulatedModel(w, h, noColor)
		mirrorsModal.Modal = ModalMirrors
		mirrorsModal.Mirrors = []MirrorEntry{
			{URL: "https://libgen.li", Checked: true, Status: libgen.MirrorStatus{URL: "https://libgen.li", OK: true, Status: 200, Latency: 142 * time.Millisecond}},
			{URL: "https://libgen.la", Checked: true, Status: libgen.MirrorStatus{URL: "https://libgen.la", OK: true, Status: 200, Latency: 920 * time.Millisecond}},
			{URL: "https://libgen.bz", Checking: true},
			{URL: "https://libgen.gl", Checked: true, Status: libgen.MirrorStatus{URL: "https://libgen.gl", OK: false, Error: "connection refused"}},
			{URL: "https://libgen.vg", Checked: false},
		}
		mirrorsModal.MirrorCursor = 1

		// 12. Filters modal
		filtersModal := makePopulatedModel(w, h, noColor)
		filtersModal.Modal = ModalFilters
		filtersModal.FilterForm = newFilterFormState(filtersModal.SearchOpts, []string{"pdf", "epub"}, "english", filtersModal.Theme)
		filtersModal.FilterForm.Section = 4

		// 13. Toast variants & ConfirmQuit
		toastSuccess := makePopulatedModel(w, h, noColor)
		toastSuccess.Toast = &Toast{ID: 1, Title: "Saved", Message: "Moby-Dick.epub (MD5 verified)", Level: ToastSuccess}

		toastErr := makePopulatedModel(w, h, noColor)
		toastErr.Toast = &Toast{ID: 2, Title: "Download failed", Message: "HTTP 503 from cdn5", Level: ToastError}

		confirmQuit := makePopulatedModel(w, h, noColor)
		confirmQuit.ConfirmQuit = true
		confirmQuit.Toast = &Toast{ID: 3, Title: "Active downloads", Message: "1 download(s) active — press q again to quit", Level: ToastWarning}

		return []struct {
			name string
			m    Model
		}{
			{"welcome", welcome},
			{"loading", loading},
			{"error", errState},
			{"no_results_server", noResServer},
			{"no_results_filtered", noResFiltered},
			{"results_populated", results},
			{"focus_search", searching},
			{"detail_overview", detOverview},
			{"detail_mirrors", detMirrors},
			{"detail_bibtex", detBibTeX},
			{"detail_bibtex_synth", detBibSynth},
			{"detail_loading", detLoading},
			{"detail_error", detErr},
			{"downloads_drawer", dlDrawer},
			{"modal_help", helpModal},
			{"modal_mirrors", mirrorsModal},
			{"modal_filters", filtersModal},
			{"toast_success", toastSuccess},
			{"toast_error", toastErr},
			{"confirm_quit", confirmQuit},
		}
	}

	for _, noColor := range []bool{false, true} {
		mode := "color"
		if noColor {
			mode = "nocolor"
		}
		for _, sz := range sizes {
			for _, st := range buildStates(sz.w, sz.h, noColor) {
				label := fmt.Sprintf("%s/%s", mode, st.name)
				view := st.m.View()
				assertCanvasInvariants(t, label, view, sz.w, sz.h, noColor)
			}
		}
	}
}

func TestRenderedElementsPresence(t *testing.T) {
	t.Run("welcome_120x36", func(t *testing.T) {
		m := NewModel(Config{Mirror: "https://libgen.li"})
		m.Width, m.Height = 120, 36
		plain := ansi.Strip(m.View())
		for _, want := range []string{
			"libgen", "Ready", "libgen.li",
			"LibGen+ Terminal Explorer",
			"moby dick", "pride and prejudice", "sicp",
			"No Book Selected",
			"search", "help", "quit",
		} {
			if !strings.Contains(plain, want) {
				t.Errorf("welcome 120x36 missing expected text %q", want)
			}
		}
	})

	t.Run("split_120x36_results_and_detail", func(t *testing.T) {
		m := makePopulatedModel(120, 36, false)
		plain := ansi.Strip(m.View())
		for _, want := range []string{
			"◈ libgen", `"moby dick"`, "1,420 total", "p.1/57", "142ms",
			"Results", "Details", "Moby-Dick", "Herman Melville", "EPUB",
			"Overview", "Mirrors", "BibTeX", "Penguin Books", "9780142437247",
		} {
			if !strings.Contains(plain, want) {
				t.Errorf("split 120x36 missing expected text %q", want)
			}
		}
	})

	t.Run("narrow_80x24_switches_between_results_and_detail", func(t *testing.T) {
		m := makePopulatedModel(80, 24, false)
		resPlain := ansi.Strip(m.View())
		if !strings.Contains(resPlain, "[Results] / Details") {
			t.Errorf("narrow 80x24 Results pane missing '[Results] / Details' indicator")
		}
		if !strings.Contains(resPlain, "Moby-Dick") {
			t.Errorf("narrow 80x24 Results pane missing book title")
		}

		m.Focus = FocusDetail
		detPlain := ansi.Strip(m.View())
		if !strings.Contains(detPlain, "Results / [Details]") {
			t.Errorf("narrow 80x24 Detail pane missing 'Results / [Details]' indicator")
		}
		if !strings.Contains(detPlain, "Herman Melville") {
			t.Errorf("narrow 80x24 Detail pane missing author metadata")
		}
	})

	t.Run("wide_160x45_includes_row_numbers_and_language_column", func(t *testing.T) {
		m := makePopulatedModel(160, 45, false)
		plain := ansi.Strip(m.View())
		for _, want := range []string{"#", "TITLE", "AUTHOR", "YEAR", "EXT", "SIZE", "LANG", "English", "Japanese"} {
			if !strings.Contains(plain, want) {
				t.Errorf("wide 160x45 missing expected column/value %q", want)
			}
		}
	})

	t.Run("modals_and_toasts_render_cleanly", func(t *testing.T) {
		m := makePopulatedModel(120, 36, false)

		m.Modal = ModalHelp
		if p := ansi.Strip(m.View()); !strings.Contains(p, "Keyboard Shortcuts") || !strings.Contains(p, "Navigation") {
			t.Errorf("ModalHelp missing expected sections")
		}

		m.Modal = ModalMirrors
		m.Mirrors = []MirrorEntry{
			{URL: "https://libgen.li", Checked: true, Status: libgen.MirrorStatus{OK: true, Status: 200, Latency: 95 * time.Millisecond}},
			{URL: "https://libgen.la", Checked: true, Status: libgen.MirrorStatus{OK: false, Error: "timeout"}},
		}
		if p := ansi.Strip(m.View()); !strings.Contains(p, "Mirror Switcher") || !strings.Contains(p, "● OK") || !strings.Contains(p, "✕ FAIL") {
			t.Errorf("ModalMirrors missing expected status badges")
		}

		m.Modal = ModalFilters
		m.FilterForm = newFilterFormState(m.SearchOpts, []string{"epub"}, "english", m.Theme)
		if p := ansi.Strip(m.View()); !strings.Contains(p, "Search & Result Filters") || !strings.Contains(p, "Topics") || !strings.Contains(p, "Google Mode") {
			t.Errorf("ModalFilters missing expected form fields")
		}

		m.Modal = ModalNone
		m.Toast = &Toast{ID: 1, Title: "Saved", Message: "Book.epub (MD5 verified)", Level: ToastSuccess}
		if p := ansi.Strip(m.View()); !strings.Contains(p, "✓ OK") || !strings.Contains(p, "Book.epub") {
			t.Errorf("Floating toast card missing expected badge/message")
		}
	})

	t.Run("short_screen_inline_toast_in_footer", func(t *testing.T) {
		m := makePopulatedModel(100, 16, false)
		m.Toast = &Toast{ID: 1, Title: "Saved", Message: "Book.epub", Level: ToastSuccess}
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		footer := lines[len(lines)-1]
		if !strings.Contains(footer, "✓ OK") || !strings.Contains(footer, "Saved") {
			t.Errorf("short screen (<18 rows) should render toast inline in footer, got footer=%q", footer)
		}
	})

	t.Run("downloads_drawer_progress_retry_ipfs_done_failed", func(t *testing.T) {
		m := makePopulatedModel(120, 36, false)
		m.DownloadDrawerOpen = true
		m.Downloads = []*DownloadItem{
			{ID: 1, Title: "Moby-Dick.epub", Status: DownloadRunning, Downloaded: 512 * 1024, Total: 1024 * 1024, SpeedBps: 256 * 1024},
			{ID: 2, Title: "SICP.pdf", Status: DownloadFallback, Downloaded: 300 * 1024, Total: 1000 * 1024, SpeedBps: 150 * 1024, StatusText: "IPFS fallback via ipfs.io"},
			{ID: 3, Title: "Pride.mobi", Status: DownloadDone, Downloaded: 2048, Total: 2048, MD5Verified: true},
		}
		plain := ansi.Strip(m.View())
		for _, want := range []string{"Downloads", "2 active", "1 done", "50.0%", "30.0%", "IPFS", "█", "░", "Saved (MD5 ok)"} {
			if !strings.Contains(plain, want) {
				t.Errorf("download drawer missing expected text %q", want)
			}
		}

		// Floating toast must NOT overwrite active download drawer rows
		m.Toast = &Toast{ID: 1, Title: "Saved", Message: "Pride.mobi (MD5 verified)", Level: ToastSuccess}
		lines := strings.Split(ansi.Strip(m.View()), "\n")
		drawerStart := len(lines) - 1 - m.DrawerHeight()
		drawerBlock := strings.Join(lines[drawerStart:len(lines)-1], "\n")
		if strings.Contains(drawerBlock, "✓ OK Saved") {
			t.Errorf("floating toast overlapped download drawer rows:\n%s", drawerBlock)
		}
	})

	t.Run("modals_polish_regression_checks", func(t *testing.T) {
		// Filters modal: no bogus trailing ellipsis on short text inputs & whole footer hints
		f := makePopulatedModel(80, 24, false)
		f.Modal = ModalFilters
		f.FilterForm = newFilterFormState(f.SearchOpts, []string{"pdf", "epub"}, "english", f.Theme)
		f.setFilterSection(2)
		fPlain := ansi.Strip(f.View())
		if strings.Contains(fPlain, "pdf,epub") && strings.Contains(fPlain, "…") {
			for _, line := range strings.Split(fPlain, "\n") {
				if (strings.Contains(line, "Extensions") || strings.Contains(line, "Language")) && strings.Contains(line, "…") {
					t.Errorf("Filter modal short input has bogus ellipsis: %q", line)
				}
			}
		}
		if strings.Contains(fPlain, "Esc c│") || strings.Contains(fPlain, "Esc clo│") {
			t.Errorf("Filter modal footer clipped mid-word")
		}

		// Mirrors modal uses distinct active star rather than double ●
		mm := makePopulatedModel(80, 24, false)
		mm.Modal = ModalMirrors
		mm.Mirrors = []MirrorEntry{
			{URL: "https://libgen.li", Checked: true, Status: libgen.MirrorStatus{OK: true, Status: 200, Latency: 120 * time.Millisecond}},
		}
		mmPlain := ansi.Strip(mm.View())
		if strings.Contains(mmPlain, "● ● OK") {
			t.Errorf("Mirrors modal still has double dot '● ● OK'")
		}
		if !strings.Contains(mmPlain, "★") {
			t.Errorf("Mirrors modal missing '★' active marker")
		}
	})
}

func TestNoColorHasZeroANSI(t *testing.T) {
	// Specifically exercise FocusSearch and FilterForm text inputs under NoColor,
	// because bubbles/textinput can emit SGR cursor codes if not configured carefully.
	m := makePopulatedModel(120, 36, true)
	m.Focus = FocusSearch
	m.SearchInput.Focus()
	assertCanvasInvariants(t, "nocolor_focus_search", m.View(), 120, 36, true)

	m.Focus = FocusResults
	m.SearchInput.Blur()
	m.Modal = ModalFilters
	m.FilterForm = newFilterFormState(m.SearchOpts, []string{"pdf"}, "english", m.Theme)
	m.setFilterSection(2)
	assertCanvasInvariants(t, "nocolor_filter_ext_input", m.View(), 120, 36, true)
}

func TestAuditVisualDump(t *testing.T) {
	if os.Getenv("AUDIT_DUMP") != "1" {
		t.Skip("set AUDIT_DUMP=1 to print rendered screens for visual inspection")
	}

	dump := func(label string, m Model) {
		fmt.Printf("\n==================== %s (%dx%d) ====================\n", label, m.Width, m.Height)
		fmt.Println(ansi.Strip(m.View()))
	}

	// 1. Welcome 80x24 & 120x36
	w80 := NewModel(Config{Mirror: "https://libgen.li"})
	w80.Width, w80.Height = 80, 24
	dump("WELCOME 80x24", w80)

	w120 := NewModel(Config{Mirror: "https://libgen.li"})
	w120.Width, w120.Height = 120, 36
	dump("WELCOME 120x36", w120)

	// 2. Results + Detail + Downloads Drawer 120x36 & 80x24
	r120 := makePopulatedModel(120, 36, false)
	r120.DownloadDrawerOpen = true
	r120.Downloads = []*DownloadItem{
		{ID: 1, Title: "Moby-Dick.epub", FileName: "Moby-Dick.epub", Status: DownloadRunning, Downloaded: 2_800_000, Total: 4_200_000, SpeedBps: 940_000},
		{ID: 2, Title: "SICP.pdf", Status: DownloadRetrying, StatusText: "Retrying (1/3) in 2s..."},
		{ID: 3, Title: "Pride.mobi", FileName: "Pride.mobi", Status: DownloadDone, Downloaded: 980_000, Total: 980_000, MD5Verified: true},
	}
	r120.Toast = &Toast{ID: 1, Title: "Saved", Message: "Pride.mobi (MD5 verified)", Level: ToastSuccess}
	dump("SPLIT RESULTS+DETAIL+DRAWER+TOAST 120x36", r120)

	r80 := makePopulatedModel(80, 24, false)
	dump("NARROW RESULTS 80x24", r80)
	r80.Focus = FocusDetail
	dump("NARROW DETAIL 80x24", r80)

	// 3. Modals at 80x24 and 120x36
	h80 := makePopulatedModel(80, 24, false)
	h80.Modal = ModalHelp
	dump("HELP MODAL 80x24", h80)

	f80 := makePopulatedModel(80, 24, false)
	f80.Modal = ModalFilters
	f80.FilterForm = newFilterFormState(f80.SearchOpts, []string{"pdf", "epub"}, "english", f80.Theme)
	f80.setFilterSection(2)
	dump("FILTERS MODAL 80x24", f80)

	f120 := makePopulatedModel(120, 36, false)
	f120.Modal = ModalFilters
	f120.FilterForm = newFilterFormState(f120.SearchOpts, []string{"pdf", "epub"}, "english", f120.Theme)
	f120.setFilterSection(2)
	dump("FILTERS MODAL 120x36", f120)

	m80 := makePopulatedModel(80, 24, false)
	m80.Modal = ModalMirrors
	m80.Mirrors = []MirrorEntry{
		{URL: "https://libgen.li", Checked: true, Status: libgen.MirrorStatus{OK: true, Status: 200, Latency: 142 * time.Millisecond}},
		{URL: "https://libgen.la", Checked: true, Status: libgen.MirrorStatus{OK: true, Status: 200, Latency: 920 * time.Millisecond}},
		{URL: "https://libgen.bz", Checking: true},
		{URL: "https://libgen.gl", Checked: true, Status: libgen.MirrorStatus{OK: false, Error: "connection refused"}},
	}
	dump("MIRRORS MODAL 80x24", m80)
}
