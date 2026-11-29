package tui

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/alexrios/libgen/internal/libgen"
)

const testSearchPage1HTML = `<!DOCTYPE html>
<html><body>
<ul class="nav nav-tabs">
  <li class="nav-item"><a class="nav-link active" href="/index.php?curtab=f">Files <span class="badge badge-primary">120</span></a></li>
</ul>
<script type="text/javascript">
paginator_example_top = new Paginator("paginator_example_top", 5, 25, 1, "/index.php?req=moby+dick&page=");
</script>
<table class="table table-striped" id="tablelibgen">
<thead><tr><th>Title</th><th>Author(s)</th><th>Publisher</th><th>Year</th><th>Language</th><th>Pages</th><th>Size</th><th>Ext.</th><th>Mirrors</th></tr></thead>
<tbody>
<tr>
  <td>
    <b>Penguin Classics</b><br>
    <a href="edition.php?id=1001">Moby-Dick; or, The Whale <i></i></a><br>
    <a href="edition.php?id=1001"><i><font color="green"> 9780142437247</font></a></i>
    <nobr><span class="badge badge-primary"><a title="Book">b</a></span> <span class="badge badge-secondary">f 1001</span></nobr>
  </td>
  <td>Herman Melville</td>
  <td>Penguin Books</td>
  <td><nobr>1851</nobr></td>
  <td>English</td>
  <td>720</td>
  <td><nobr><a href="/file.php?id=1001">4 MB</a></nobr></td>
  <td>epub</td>
  <td>
    <a title="libgen" href="/ads.php?md5=%s"><span class="badge badge-primary">1</span></a>
  </td>
</tr>
<tr>
  <td>
    <a href="edition.php?id=1002">Moby Dick Study Guide <i></i></a>
    <nobr><span class="badge badge-primary"><a title="Book">b</a></span> <span class="badge badge-secondary">l 1002</span></nobr>
  </td>
  <td>Academic Press</td>
  <td>MIT</td>
  <td><nobr>2020</nobr></td>
  <td>Spanish</td>
  <td>120</td>
  <td><nobr><a href="/file.php?id=1002">2 MB</a></nobr></td>
  <td>pdf</td>
  <td>
    <a title="libgen" href="/ads.php?md5=%s"><span class="badge badge-primary">1</span></a>
  </td>
</tr>
</tbody>
</table>
</body></html>`

const testSearchPage2HTML = `<!DOCTYPE html>
<html><body>
<ul class="nav nav-tabs">
  <li class="nav-item"><a class="nav-link active" href="/index.php?curtab=f">Files <span class="badge badge-primary">120</span></a></li>
</ul>
<script type="text/javascript">
paginator_example_top = new Paginator("paginator_example_top", 5, 25, 2, "/index.php?req=moby+dick&page=");
</script>
<table class="table table-striped" id="tablelibgen">
<thead><tr><th>Title</th><th>Author(s)</th><th>Publisher</th><th>Year</th><th>Language</th><th>Pages</th><th>Size</th><th>Ext.</th><th>Mirrors</th></tr></thead>
<tbody>
<tr>
  <td>
    <a href="edition.php?id=2001">Page Two Whale Tales <i></i></a>
    <nobr><span class="badge badge-primary"><a title="Book">b</a></span> <span class="badge badge-secondary">l 2001</span></nobr>
  </td>
  <td>Melville Scholar</td>
  <td>Harbor Press</td>
  <td><nobr>2021</nobr></td>
  <td>English</td>
  <td>210</td>
  <td><nobr><a href="/file.php?id=2001">3 MB</a></nobr></td>
  <td>djvu</td>
  <td>
    <a title="libgen" href="/ads.php?md5=33333333333333333333333333333333"><span class="badge badge-primary">1</span></a>
  </td>
</tr>
</tbody>
</table>
</body></html>`

const testAdsHTML = `<!DOCTYPE html>
<html><body>
<table id="main">
  <tr>
    <td><a href="get.php?md5=%s&key=KEY999"><h2>GET</h2></a></td>
  </tr>
  <tr>
    <td><img src="/covers/1/cover.jpg"></td>
    <td>
      Title: Moby-Dick; or, The Whale<br>
      Series: Penguin Classics<br>
      Author(s): Herman Melville<br>
      Publisher: Penguin Books<br>
      Year: 1851<br>
      ISBN: 9780142437247<br>
    </td>
  </tr>
  <tr>
    <td><textarea id="bibtext">@book{melville1851,
  title = {Moby-Dick},
  author = {Herman Melville},
  year = {1851}
}</textarea></td>
  </tr>
</table>
</body></html>`

const testFileHTML = `<!DOCTYPE html>
<html><body>
<div>
  <p><strong>File ID:</strong> 1001</p>
  <strong>Filesize:</strong> <nobr>4 MB (4194304 B)</nobr>
  <p><strong>Extension:</strong> epub</p>
  <p><strong>File name:</strong> Herman Melville - Moby-Dick.epub</p>
  <p><strong>Topic:</strong> Fiction</p>
  <p><strong>OCR: </strong> Yes</p>
</div>
<div>
  <h4>Hashes:</h4>
  <label><strong>MD5: </strong></label>%s
  <p><label><strong>SHA256: </strong></label>ABCDEF0123456789</p>
</div>
<div>
  <h4>Mirrors:</h4>
  <a title="libgen" href="/ads.php?md5=%s"><span class="badge badge-primary">Libgen</span></a>
  <a title="ipfs" href="%s/ipfs/bafytestcid"><span class="badge badge-primary">IPFS</span></a>
</div>
</body></html>`

type mockLibgenEnv struct {
	server        *httptest.Server
	payload1      []byte
	md5Book1      string
	md5Book2      string
	searchCalls   atomic.Int32
	lastSearchURL atomic.Value
	failNextGet   atomic.Int32
	failSearch    atomic.Bool
}

func newMockLibgenEnv(t *testing.T) *mockLibgenEnv {
	t.Helper()
	p1 := []byte("Public domain test content for Moby-Dick EPUB verification.")
	sum1 := md5.Sum(p1)
	md5Book1 := hex.EncodeToString(sum1[:])
	md5Book2 := "22222222222222222222222222222222"

	env := &mockLibgenEnv{
		payload1: p1,
		md5Book1: md5Book1,
		md5Book2: md5Book2,
	}

	env.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.php":
			env.searchCalls.Add(1)
			env.lastSearchURL.Store(r.URL.String())
			if env.failSearch.Load() {
				http.Error(w, "upstream failure", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			page := r.URL.Query().Get("page")
			if page == "2" {
				_, _ = w.Write([]byte(testSearchPage2HTML))
				return
			}
			if r.URL.Query().Get("req") == "emptyquery" {
				_, _ = w.Write([]byte(`<html><body><table id="tablelibgen"><tbody></tbody></table></body></html>`))
				return
			}
			_, _ = fmt.Fprintf(w, testSearchPage1HTML, md5Book1, md5Book2)
		case "/ads.php":
			m := r.URL.Query().Get("md5")
			if m == "" {
				m = md5Book1
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, testAdsHTML, m)
		case "/file.php":
			m := r.URL.Query().Get("md5")
			if m == "" {
				m = md5Book1
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, testFileHTML, m, m, env.server.URL)
		case "/get.php":
			if env.failNextGet.Add(-1) >= 0 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("503 Service Unavailable"))
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="Moby-Dick.epub"`)
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(p1)))
			_, _ = w.Write(p1)
		case "/ipfs/bafytestcid":
			w.Header().Set("Content-Type", "application/epub+zip")
			_, _ = w.Write(p1)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(env.server.Close)
	return env
}

func keyRune(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func keyType(kt tea.KeyType) tea.KeyMsg {
	return tea.KeyMsg{Type: kt}
}

func updateModel(m Model, msg tea.Msg) (Model, tea.Cmd) {
	nm, cmd := m.Update(msg)
	return nm.(Model), cmd
}

// execCmd runs a tea.Cmd (flattening BatchMsg) and returns all non-timer messages
// that complete within a short deadline (skipping long toastExpire/debounce ticks).
func execCmd(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}
	return execCmdTimeout(cmd, 500*time.Millisecond)
}

func execCmdTimeout(cmd tea.Cmd, timeout time.Duration) []tea.Msg {
	if cmd == nil {
		return nil
	}
	ch := make(chan tea.Msg, 1)
	go func() {
		ch <- cmd()
	}()
	var msg tea.Msg
	select {
	case msg = <-ch:
	case <-time.After(timeout):
		return nil
	}
	if msg == nil {
		return nil
	}
	if batch, ok := msg.(tea.BatchMsg); ok {
		var wg sync.WaitGroup
		var mu sync.Mutex
		var out []tea.Msg
		for _, sub := range batch {
			if sub == nil {
				continue
			}
			wg.Add(1)
			go func(c tea.Cmd) {
				defer wg.Done()
				res := execCmdTimeout(c, timeout)
				if len(res) > 0 {
					mu.Lock()
					out = append(out, res...)
					mu.Unlock()
				}
			}(sub)
		}
		wg.Wait()
		return out
	}
	return []tea.Msg{msg}
}

// driveSearch executes the search command from cmd and feeds searchResultMsg into m.
func driveSearch(t *testing.T, m Model, cmd tea.Cmd) (Model, tea.Cmd) {
	t.Helper()
	msgs := execCmd(cmd)
	var nextCmds []tea.Cmd
	for _, msg := range msgs {
		if _, ok := msg.(searchResultMsg); ok {
			var c tea.Cmd
			m, c = updateModel(m, msg)
			if c != nil {
				nextCmds = append(nextCmds, c)
			}
		}
	}
	return m, tea.Batch(nextCmds...)
}

func TestSearchPaginationAndFilteringFlow(t *testing.T) {
	env := newMockLibgenEnv(t)
	m := NewModel(Config{
		Client:    libgen.NewClient(env.server.URL, 5*time.Second),
		Mirror:    env.server.URL,
		OutputDir: t.TempDir(),
	})

	// Resize to standard split screen.
	m, _ = updateModel(m, tea.WindowSizeMsg{Width: 120, Height: 36})

	// Press '/' to focus search, type query, press Enter.
	m, _ = updateModel(m, keyRune("/"))
	if m.Focus != FocusSearch {
		t.Fatalf("expected FocusSearch after '/', got %v", m.Focus)
	}
	for _, r := range "moby dick" {
		m, _ = updateModel(m, keyRune(string(r)))
	}
	var cmd tea.Cmd
	m, cmd = updateModel(m, keyType(tea.KeyEnter))
	if m.Focus != FocusResults || !m.Searching || m.Query != "moby dick" {
		t.Fatalf("expected Searching=true, FocusResults, Query='moby dick'; got focus=%v searching=%v query=%q", m.Focus, m.Searching, m.Query)
	}

	m, _ = driveSearch(t, m, cmd)
	if m.Searching {
		t.Fatalf("expected Searching=false after searchResultMsg")
	}
	if len(m.VisibleBooks) != 2 {
		t.Fatalf("expected 2 books, got %d", len(m.VisibleBooks))
	}

	// Navigation j/k/G/g
	m, _ = updateModel(m, keyRune("j"))
	if m.Cursor != 1 {
		t.Fatalf("expected Cursor=1 after 'j', got %d", m.Cursor)
	}
	m, _ = updateModel(m, keyRune("k"))
	if m.Cursor != 0 {
		t.Fatalf("expected Cursor=0 after 'k', got %d", m.Cursor)
	}
	m, _ = updateModel(m, keyRune("G"))
	if m.Cursor != 1 {
		t.Fatalf("expected Cursor=1 after 'G', got %d", m.Cursor)
	}
	m, _ = updateModel(m, keyRune("g"))
	if m.Cursor != 0 {
		t.Fatalf("expected Cursor=0 after 'g', got %d", m.Cursor)
	}

	// Quick extension cycle 'e': all -> pdf -> epub -> djvu -> all
	m, _ = updateModel(m, keyRune("e"))
	if len(m.ExtFilter) != 1 || m.ExtFilter[0] != "pdf" || len(m.VisibleBooks) != 1 || m.VisibleBooks[0].Extension != "pdf" {
		t.Fatalf("expected pdf filter with 1 visible book, got ext=%v visible=%d", m.ExtFilter, len(m.VisibleBooks))
	}
	m, _ = updateModel(m, keyRune("e"))
	if len(m.ExtFilter) != 1 || m.ExtFilter[0] != "epub" || len(m.VisibleBooks) != 1 || m.VisibleBooks[0].Extension != "epub" {
		t.Fatalf("expected epub filter with 1 visible book, got ext=%v visible=%d", m.ExtFilter, len(m.VisibleBooks))
	}
	m, _ = updateModel(m, keyRune("e"))
	if len(m.ExtFilter) != 1 || m.ExtFilter[0] != "djvu" || len(m.VisibleBooks) != 0 {
		t.Fatalf("expected djvu filter with 0 visible books, got ext=%v visible=%d", m.ExtFilter, len(m.VisibleBooks))
	}
	// Esc clears client-side ext filter!
	m, _ = updateModel(m, keyType(tea.KeyEsc))
	if len(m.ExtFilter) != 0 || len(m.VisibleBooks) != 2 {
		t.Fatalf("expected Esc to clear ext filter, got ext=%v visible=%d", m.ExtFilter, len(m.VisibleBooks))
	}

	// Pagination: 'p' on page 1 shows boundary toast; 'n' goes to page 2.
	m, _ = updateModel(m, keyRune("p"))
	if m.Toast == nil || !strings.Contains(m.Toast.Message, "first page") {
		t.Fatalf("expected first-page boundary toast, got %+v", m.Toast)
	}
	m, cmd = updateModel(m, keyRune("n"))
	m, _ = driveSearch(t, m, cmd)
	if m.SearchOpts.Page != 2 || len(m.VisibleBooks) != 1 || m.VisibleBooks[0].Title != "Page Two Whale Tales" {
		t.Fatalf("expected page 2 book, got page=%d books=%+v", m.SearchOpts.Page, m.VisibleBooks)
	}

	// Sort cycle 's' and order toggle 'S'
	m, cmd = updateModel(m, keyRune("s"))
	if m.SearchOpts.SortBy != "year" {
		t.Fatalf("expected SortBy='year' after first 's', got %q", m.SearchOpts.SortBy)
	}
	m, _ = driveSearch(t, m, cmd)
	if u, _ := env.lastSearchURL.Load().(string); !strings.Contains(u, "order=year") {
		t.Errorf("expected search URL to include order=year, got %q", u)
	}

	m, cmd = updateModel(m, keyRune("S"))
	if m.SearchOpts.OrderMode != "asc" {
		t.Fatalf("expected OrderMode='asc' after 'S', got %q", m.SearchOpts.OrderMode)
	}
	m, _ = driveSearch(t, m, cmd)

	// Clear all filters 'c'
	m, cmd = updateModel(m, keyRune("c"))
	if m.HasActiveFilters() {
		t.Fatalf("expected HasActiveFilters()=false after 'c'")
	}
	m, _ = driveSearch(t, m, cmd)
}

func TestWelcomeQuickStartSampleQueries(t *testing.T) {
	env := newMockLibgenEnv(t)
	m := NewModel(Config{
		Client: libgen.NewClient(env.server.URL, 5*time.Second),
		Mirror: env.server.URL,
	})
	m, cmd := updateModel(m, keyRune("1"))
	if !m.Searching || m.Query != "moby dick" {
		t.Fatalf("expected sample query '1' to start searching 'moby dick', got searching=%v query=%q", m.Searching, m.Query)
	}
	m, _ = driveSearch(t, m, cmd)
	if len(m.VisibleBooks) != 2 {
		t.Fatalf("expected 2 results from sample query, got %d", len(m.VisibleBooks))
	}
}

func TestFilterModalFullInteraction(t *testing.T) {
	env := newMockLibgenEnv(t)
	m := NewModel(Config{
		Client: libgen.NewClient(env.server.URL, 5*time.Second),
		Mirror: env.server.URL,
	})
	m, cmd := updateModel(m, keyRune("1"))
	m, _ = driveSearch(t, m, cmd)

	// Open Filter modal
	m, _ = updateModel(m, keyRune("f"))
	if m.Modal != ModalFilters || m.FilterForm.Section != 0 {
		t.Fatalf("expected ModalFilters at section 0, got modal=%v sec=%d", m.Modal, m.FilterForm.Section)
	}

	// Uncheck first topic ('l') with Space
	m, _ = updateModel(m, keyRune(" "))
	if m.FilterForm.Topics["l"] {
		t.Fatalf("expected topic 'l' unchecked after Space")
	}

	// Move to section 2 (ExtInput) and type "epub"
	m, _ = updateModel(m, keyType(tea.KeyTab)) // section 1
	m, _ = updateModel(m, keyType(tea.KeyTab)) // section 2
	if m.FilterForm.Section != 2 {
		t.Fatalf("expected section 2, got %d", m.FilterForm.Section)
	}
	for _, r := range "epub" {
		m, _ = updateModel(m, keyRune(string(r)))
	}

	// Move to section 3 (LangInput) and type "english"
	m, _ = updateModel(m, keyType(tea.KeyTab)) // section 3
	for _, r := range "english" {
		m, _ = updateModel(m, keyRune(string(r)))
	}

	// Move to section 4 (Sort), 5 (Order), 6 (PerPage), 7 (GoogleMode)
	m, _ = updateModel(m, keyType(tea.KeyTab)) // 4: Sort
	m, _ = updateModel(m, keyRune(" "))        // year
	m, _ = updateModel(m, keyType(tea.KeyTab)) // 5: Order
	m, _ = updateModel(m, keyRune(" "))        // asc
	m, _ = updateModel(m, keyType(tea.KeyTab)) // 6: PerPage
	m, _ = updateModel(m, keyRune(" "))        // 50
	m, _ = updateModel(m, keyType(tea.KeyTab)) // 7: GoogleMode
	m, _ = updateModel(m, keyRune(" "))        // true

	// Apply with Enter -> server changed so triggers search
	m, cmd = updateModel(m, keyType(tea.KeyEnter))
	if m.Modal != ModalNone {
		t.Fatalf("expected modal closed after Enter")
	}
	if !m.SearchOpts.GoogleMode || m.SearchOpts.PerPage != 50 || m.SearchOpts.SortBy != "year" || m.SearchOpts.OrderMode != "asc" {
		t.Fatalf("filter form did not apply server options: %+v", m.SearchOpts)
	}
	if len(m.ExtFilter) != 1 || m.ExtFilter[0] != "epub" || m.LangFilter != "english" {
		t.Fatalf("filter form did not apply client filters: ext=%v lang=%q", m.ExtFilter, m.LangFilter)
	}

	m, _ = driveSearch(t, m, cmd)
	if len(m.VisibleBooks) != 1 || m.VisibleBooks[0].Extension != "epub" {
		t.Fatalf("expected only 1 English epub book after filters, got %+v", m.VisibleBooks)
	}

	// Open Filter modal again and test Ctrl+R reset
	m, _ = updateModel(m, keyRune("f"))
	m, _ = updateModel(m, keyType(tea.KeyCtrlR))
	if m.FilterForm.GoogleMode || m.FilterForm.PerPage != 25 || m.FilterForm.ExtInput.Value() != "" {
		t.Fatalf("Ctrl+R did not reset filter form: %+v", m.FilterForm)
	}
	m, _ = updateModel(m, keyType(tea.KeyEsc))
	if m.Modal != ModalNone {
		t.Fatalf("Esc did not close filter modal")
	}
}

func TestDetailFetchBibTeXAndURLCopy(t *testing.T) {
	env := newMockLibgenEnv(t)
	var copiedText string
	var copyErr error

	outDir := t.TempDir()
	m := NewModel(Config{
		Client:    libgen.NewClient(env.server.URL, 5*time.Second),
		Mirror:    env.server.URL,
		OutputDir: outDir,
		CopyFunc: func(text string) error {
			if copyErr != nil {
				return copyErr
			}
			copiedText = text
			return nil
		},
	})

	// Run search
	m, cmd := updateModel(m, keyRune("1"))
	m, _ = driveSearch(t, m, cmd)

	// Press Enter -> FocusDetail + immediate fetchInfoCmd
	m, cmd = updateModel(m, keyType(tea.KeyEnter))
	if m.Focus != FocusDetail {
		t.Fatalf("expected FocusDetail after Enter, got %v", m.Focus)
	}
	for _, msg := range execCmd(cmd) {
		m, _ = updateModel(m, msg)
	}

	info, loading, errMsg := m.SelectedInfo()
	if loading || errMsg != "" || info == nil {
		t.Fatalf("expected cached BookInfo, got info=%v loading=%v err=%q", info, loading, errMsg)
	}
	if !strings.Contains(info.BibTeX, "@book{melville1851") {
		t.Errorf("unexpected BibTeX: %q", info.BibTeX)
	}

	// Switch Detail tabs via 2, 3, 1, [, ], i
	m, _ = updateModel(m, keyRune("2"))
	if m.DetailTab != DetailMirrors {
		t.Fatalf("expected DetailMirrors")
	}
	m, _ = updateModel(m, keyRune("3"))
	if m.DetailTab != DetailBibTeX {
		t.Fatalf("expected DetailBibTeX")
	}
	m, _ = updateModel(m, keyRune("["))
	if m.DetailTab != DetailMirrors {
		t.Fatalf("expected DetailMirrors after '['")
	}
	m, _ = updateModel(m, keyRune("]"))
	if m.DetailTab != DetailBibTeX {
		t.Fatalf("expected DetailBibTeX after ']'")
	}
	m, _ = updateModel(m, keyRune("i"))
	if m.DetailTab != DetailOverview {
		t.Fatalf("expected DetailOverview after 'i' wrap")
	}

	// Copy BibTeX via clipboard
	m, cmd = updateModel(m, keyRune("b"))
	for _, msg := range execCmd(cmd) {
		m, _ = updateModel(m, msg)
	}
	if !strings.Contains(copiedText, "@book{melville1851") {
		t.Errorf("expected BibTeX copied to clipboard, got %q", copiedText)
	}

	// Fallback: clipboard fails -> writes <md5>.bib in OutputDir
	copyErr = errors.New("no DISPLAY")
	m, cmd = updateModel(m, keyRune("b"))
	for _, msg := range execCmd(cmd) {
		m, _ = updateModel(m, msg)
	}
	bibPath := filepath.Join(outDir, env.md5Book1+".bib")
	data, err := os.ReadFile(bibPath)
	if err != nil {
		t.Fatalf("expected fallback .bib file at %s: %v", bibPath, err)
	}
	if !strings.Contains(string(data), "@book{melville1851") {
		t.Errorf("fallback .bib content mismatch: %q", string(data))
	}

	// Copy Download URL via 'u'
	copyErr = nil
	copiedText = ""
	m, cmd = updateModel(m, keyRune("u"))
	for _, msg := range execCmd(cmd) {
		m, _ = updateModel(m, msg)
	}
	if !strings.Contains(copiedText, "get.php?md5="+env.md5Book1+"&key=KEY999") {
		t.Errorf("expected resolved download URL copied, got %q", copiedText)
	}
}

func TestDownloadLifecycleProgressMD5CancelAndConfirmQuit(t *testing.T) {
	env := newMockLibgenEnv(t)
	outDir := t.TempDir()
	m := NewModel(Config{
		Client:    libgen.NewClient(env.server.URL, 5*time.Second),
		Mirror:    env.server.URL,
		OutputDir: outDir,
	})
	m, cmd := updateModel(m, keyRune("1"))
	m, _ = driveSearch(t, m, cmd)

	// Start download with 'd'
	m, cmd = updateModel(m, keyRune("d"))
	if !m.DownloadDrawerOpen || len(m.Downloads) != 1 {
		t.Fatalf("expected download drawer open with 1 item, got open=%v len=%d", m.DownloadDrawerOpen, len(m.Downloads))
	}

	// Duplicate download while active is blocked with warning toast
	m, _ = updateModel(m, keyRune("d"))
	if len(m.Downloads) != 1 || m.Toast == nil || m.Toast.Level != ToastWarning {
		t.Fatalf("expected duplicate active download warning, got len=%d toast=%+v", len(m.Downloads), m.Toast)
	}

	// Confirm-quit protection while download is active: first 'q' warns, does NOT quit.
	var qCmd tea.Cmd
	m, qCmd = updateModel(m, keyRune("q"))
	if !m.ConfirmQuit {
		t.Fatalf("expected ConfirmQuit=true on first 'q' during active download")
	}
	for _, msg := range execCmd(qCmd) {
		if _, isQuit := msg.(tea.QuitMsg); isQuit {
			t.Fatalf("first 'q' during active download must not emit tea.QuitMsg")
		}
	}
	// Pressing another key resets ConfirmQuit
	m, _ = updateModel(m, keyRune("j"))
	if m.ConfirmQuit {
		t.Fatalf("expected ConfirmQuit reset on non-q key")
	}

	// Drain streaming download events until DownloadDone
	waitCmd := cmd
	for step := 0; step < 50 && m.Downloads[0].IsActive(); step++ {
		msgs := execCmd(waitCmd)
		waitCmd = nil
		for _, msg := range msgs {
			switch msg.(type) {
			case downloadStatusMsg, downloadProgressMsg, downloadDoneMsg:
				var next tea.Cmd
				m, next = updateModel(m, msg)
				if next != nil {
					waitCmd = next
				}
			}
		}
	}

	dl := m.Downloads[0]
	if dl.Status != DownloadDone {
		t.Fatalf("expected DownloadDone, got status=%v err=%q", dl.Status, dl.Error)
	}
	if !dl.MD5Verified {
		t.Errorf("expected MD5Verified=true")
	}
	savedBytes, err := os.ReadFile(dl.Path)
	if err != nil || string(savedBytes) != string(env.payload1) {
		t.Fatalf("downloaded file mismatch at %q: err=%v", dl.Path, err)
	}

	// Focus Downloads drawer via Tab -> Detail -> Tab -> Downloads, then dismiss completed item with 'x'
	m, _ = updateModel(m, keyType(tea.KeyTab))
	m, _ = updateModel(m, keyType(tea.KeyTab))
	if m.Focus != FocusDownloads {
		t.Fatalf("expected FocusDownloads after two Tabs, got %v", m.Focus)
	}
	m, _ = updateModel(m, keyRune("x"))
	if len(m.Downloads) != 0 || m.DownloadDrawerOpen || m.Focus != FocusResults {
		t.Fatalf("expected dismissing last download to close drawer and return FocusResults, got len=%d open=%v focus=%v",
			len(m.Downloads), m.DownloadDrawerOpen, m.Focus)
	}
}

func TestDownloadStatusTransitionsRetryAndIPFSFallback(t *testing.T) {
	// Exercise retry and IPFS fallback status transitions and progress interaction without sleeping 14s.
	m := NewModel(Config{Mirror: "https://libgen.li", OutputDir: t.TempDir()})
	ch := make(chan tea.Msg, 8)
	item := &DownloadItem{
		ID:     1,
		MD5:    "c96bf7c2c6de44daf2eda872339e3e6d",
		Title:  "Moby-Dick",
		Status: DownloadResolving,
		events: ch,
	}
	m.Downloads = []*DownloadItem{item}
	m.DownloadDrawerOpen = true

	// Retry status arrives
	m, _ = updateModel(m, downloadStatusMsg{id: 1, status: DownloadRetrying, text: "Retrying (1/3) in 2s..."})
	if item.Status != DownloadRetrying || !strings.Contains(item.StatusText, "Retrying") {
		t.Fatalf("expected DownloadRetrying, got %v %q", item.Status, item.StatusText)
	}

	// IPFS fallback status arrives
	m, _ = updateModel(m, downloadStatusMsg{id: 1, status: DownloadFallback, text: "Trying IPFS fallback ipfs.io..."})
	if item.Status != DownloadFallback || !strings.Contains(item.StatusText, "IPFS") {
		t.Fatalf("expected DownloadFallback, got %v %q", item.Status, item.StatusText)
	}

	// Progress arrives during IPFS fallback -> user should see progress bar & bytes
	m, _ = updateModel(m, downloadProgressMsg{id: 1, downloaded: 500, total: 1000, speedBps: 250})
	if item.Downloaded != 500 || item.Total != 1000 {
		t.Fatalf("progress not updated: %+v", item)
	}

	// Failed -> retry with 'r' in FocusDownloads
	m, _ = updateModel(m, downloadDoneMsg{id: 1, err: errors.New("HTTP 503")})
	if item.Status != DownloadFailed {
		t.Fatalf("expected DownloadFailed, got %v", item.Status)
	}

	// Cancel test on active item
	canceled := false
	item.Status = DownloadRunning
	item.cancel = func() { canceled = true }
	m.Focus = FocusDownloads
	m, _ = updateModel(m, keyRune("x"))
	if !canceled || item.Status != DownloadCanceled {
		t.Fatalf("expected cancel func invoked and status DownloadCanceled, got canceled=%v status=%v", canceled, item.Status)
	}
}

func TestMirrorsModalProbeAndSwitch(t *testing.T) {
	env1 := newMockLibgenEnv(t)
	env2 := newMockLibgenEnv(t)

	var probedMu sync.Mutex
	probed := make(map[string]int)

	m := NewModel(Config{
		Client:  libgen.NewClient(env1.server.URL, 5*time.Second),
		Mirror:  env1.server.URL,
		Mirrors: []string{env1.server.URL, env2.server.URL},
		CheckMirrorFunc: func(ctx context.Context, mirrorURL string, timeout time.Duration) libgen.MirrorStatus {
			probedMu.Lock()
			probed[mirrorURL]++
			probedMu.Unlock()
			if mirrorURL == env2.server.URL {
				return libgen.MirrorStatus{URL: mirrorURL, OK: true, Status: 200, Latency: 55 * time.Millisecond}
			}
			return libgen.MirrorStatus{URL: mirrorURL, OK: false, Error: "HTTP 503"}
		},
	})

	// Initial query on env1
	m, cmd := updateModel(m, keyRune("1"))
	m, _ = driveSearch(t, m, cmd)

	// Open Mirrors modal ('m') -> launches probes for both mirrors
	m, cmd = updateModel(m, keyRune("m"))
	if m.Modal != ModalMirrors {
		t.Fatalf("expected ModalMirrors, got %v", m.Modal)
	}
	for _, msg := range execCmd(cmd) {
		m, _ = updateModel(m, msg)
	}

	if m.Mirrors[0].Status.OK || !m.Mirrors[1].Status.OK {
		t.Fatalf("unexpected mirror statuses: %+v", m.Mirrors)
	}
	if m.ActiveMirrorErr != "HTTP 503" {
		t.Errorf("expected ActiveMirrorErr='HTTP 503', got %q", m.ActiveMirrorErr)
	}

	// Re-probe with 'r'
	m, cmd = updateModel(m, keyRune("r"))
	for _, msg := range execCmd(cmd) {
		m, _ = updateModel(m, msg)
	}
	probedMu.Lock()
	c1, c2 := probed[env1.server.URL], probed[env2.server.URL]
	probedMu.Unlock()
	if c1 != 2 || c2 != 2 {
		t.Errorf("expected 2 probes each after 'r', got %d, %d", c1, c2)
	}

	// Select second mirror ('j' + Enter) -> switches ActiveMirror & re-runs query on env2
	m, _ = updateModel(m, keyRune("j"))
	m, cmd = updateModel(m, keyType(tea.KeyEnter))
	if m.Modal != ModalNone || m.ActiveMirror != env2.server.URL {
		t.Fatalf("expected mirror switched to %s, got modal=%v active=%s", env2.server.URL, m.Modal, m.ActiveMirror)
	}
	if m.ActiveMirrorLatency != 55*time.Millisecond || m.ActiveMirrorErr != "" {
		t.Errorf("expected latency=55ms err='', got %v %q", m.ActiveMirrorLatency, m.ActiveMirrorErr)
	}
	m, _ = driveSearch(t, m, cmd)
	if env2.searchCalls.Load() != 1 {
		t.Errorf("expected switched mirror env2 to receive 1 search call, got %d", env2.searchCalls.Load())
	}
}

func TestSearchErrorRecoveryAndStaleSequenceGating(t *testing.T) {
	env := newMockLibgenEnv(t)
	env.failSearch.Store(true)

	m := NewModel(Config{
		Client: libgen.NewClient(env.server.URL, 5*time.Second),
		Mirror: env.server.URL,
	})

	// First search fails
	m, cmd := updateModel(m, keyRune("1"))
	m, _ = driveSearch(t, m, cmd)
	if m.SearchErr == "" || m.Toast == nil || m.Toast.Level != ToastError {
		t.Fatalf("expected SearchErr and error toast, got err=%q toast=%+v", m.SearchErr, m.Toast)
	}

	// Stale searchResultMsg with old seq must be ignored
	staleSeq := m.searchSeq - 1
	m, _ = updateModel(m, searchResultMsg{seq: staleSeq, result: &libgen.SearchResult{Books: sampleBooksFixture()}})
	if len(m.VisibleBooks) != 0 {
		t.Fatalf("stale searchResultMsg should have been ignored")
	}

	// Recover via 'r' after server heals
	env.failSearch.Store(false)
	m, cmd = updateModel(m, keyRune("r"))
	m, _ = driveSearch(t, m, cmd)
	if m.SearchErr != "" || len(m.VisibleBooks) != 2 {
		t.Fatalf("expected retry recovery with 2 books, got err=%q books=%d", m.SearchErr, len(m.VisibleBooks))
	}

	// New query that fails must clear stale results from previous query
	env.failSearch.Store(true)
	m, _ = updateModel(m, keyRune("/"))
	m, _ = updateModel(m, keyType(tea.KeyCtrlU))
	for _, r := range "new failing query" {
		m, _ = updateModel(m, keyRune(string(r)))
	}
	m, cmd = updateModel(m, keyType(tea.KeyEnter))
	if len(m.VisibleBooks) != 0 || m.Result != nil {
		t.Fatalf("expected new query to clear stale results immediately, got books=%d result=%v", len(m.VisibleBooks), m.Result)
	}
	m, _ = driveSearch(t, m, cmd)
	if m.SearchErr == "" || len(m.VisibleBooks) != 0 {
		t.Fatalf("expected error state with 0 stale books, got err=%q books=%d", m.SearchErr, len(m.VisibleBooks))
	}
}

func TestDetailScrollClampingBottomAndCompactTabMouseHit(t *testing.T) {
	// Test at 100x30 (compact Detail tabs: right pane=45, innerW=43 < 44)
	m := makePopulatedModel(100, 18, false)
	m.Focus = FocusDetail

	// Jump to bottom with 'G' -> clamped to detailMaxScroll(m)
	m, _ = updateModel(m, keyRune("G"))
	maxS := detailMaxScroll(m)
	if maxS <= 0 {
		t.Fatalf("expected scrollable detail pane at 100x18, got maxScroll=%d", maxS)
	}
	if m.DetailScroll != maxS {
		t.Fatalf("expected DetailScroll=%d after 'G', got %d", maxS, m.DetailScroll)
	}
	// Further 'j' presses must stay clamped so a single 'k' immediately scrolls up
	m, _ = updateModel(m, keyRune("j"))
	m, _ = updateModel(m, keyRune("j"))
	if m.DetailScroll != maxS {
		t.Fatalf("DetailScroll exceeded maxScroll (%d > %d)", m.DetailScroll, maxS)
	}
	m, _ = updateModel(m, keyRune("k"))
	if m.DetailScroll != maxS-1 {
		t.Fatalf("expected immediate scroll up to %d, got %d", maxS-1, m.DetailScroll)
	}

	// Compact tab mouse click hit-test at 100x18 (leftW=55; tab bar at bodyTop+1 = Y=4)
	// relX=12 should hit tab 2 ("2 Mirrors"), relX=24 should hit tab 3 ("3 BibTeX"), relX=4 should hit tab 1 ("1 Info")
	m, _ = updateModel(m, tea.MouseMsg{X: 55 + 12, Y: 4, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.DetailTab != DetailMirrors {
		t.Fatalf("expected compact tab click relX=12 to select DetailMirrors, got %v", m.DetailTab)
	}
	m, _ = updateModel(m, tea.MouseMsg{X: 55 + 24, Y: 4, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.DetailTab != DetailBibTeX {
		t.Fatalf("expected compact tab click relX=24 to select DetailBibTeX, got %v", m.DetailTab)
	}
	m, _ = updateModel(m, tea.MouseMsg{X: 55 + 4, Y: 4, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.DetailTab != DetailOverview {
		t.Fatalf("expected compact tab click relX=4 to select DetailOverview, got %v", m.DetailTab)
	}
}

func TestMouseAndRapidResize(t *testing.T) {
	m := makePopulatedModel(120, 36, false)

	// Click search bar (Y=1)
	m, _ = updateModel(m, tea.MouseMsg{X: 10, Y: 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.Focus != FocusSearch {
		t.Fatalf("expected FocusSearch on Y=1 click, got %v", m.Focus)
	}

	// Click result row 1 (bodyTop=3, +2 header/border = Y=5 is row 0, Y=6 is row 1)
	m, _ = updateModel(m, tea.MouseMsg{X: 10, Y: 6, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if m.Focus != FocusResults || m.Cursor != 1 {
		t.Fatalf("expected FocusResults Cursor=1 on Y=6 click, got focus=%v cursor=%d", m.Focus, m.Cursor)
	}

	// Mouse wheel down in results
	m, _ = updateModel(m, tea.MouseMsg{X: 10, Y: 6, Button: tea.MouseButtonWheelDown})
	if m.Cursor != 2 {
		t.Fatalf("expected Cursor=2 on wheel down, got %d", m.Cursor)
	}

	// Rapid resize stress across extreme sizes (must never panic and always maintain valid layout)
	sizes := [][2]int{{160, 45}, {40, 12}, {10, 3}, {80, 24}, {100, 30}, {20, 5}, {120, 36}, {1, 1}}
	for _, sz := range sizes {
		m, _ = updateModel(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		_ = m.View()
	}
}

func TestHeadlessProgramRunAndQuit(t *testing.T) {
	env := newMockLibgenEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	defer pr.Close()
	go func() {
		defer pw.Close()
		_, _ = pw.Write([]byte("?"))
		time.Sleep(50 * time.Millisecond)
		_, _ = pw.Write([]byte("\x1b"))
		time.Sleep(50 * time.Millisecond)
		_, _ = pw.Write([]byte("q"))
	}()

	var out bytes.Buffer
	err = Run(ctx, Config{
		Client: libgen.NewClient(env.server.URL, 5*time.Second),
		Mirror: env.server.URL,
		ProgramOpts: []tea.ProgramOption{
			tea.WithInput(pr),
			tea.WithOutput(&out),
			tea.WithoutRenderer(),
		},
	})
	if err != nil {
		t.Fatalf("headless Run failed: %v", err)
	}
}
