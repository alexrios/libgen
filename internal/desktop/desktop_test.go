package desktop

import (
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

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/alexrios/libgen/internal/libgen"
)

func searchHTML(titles ...string) string {
	var rows strings.Builder
	for i, title := range titles {
		sum := md5.Sum([]byte(fmt.Sprintf("%d-%s", i, title)))
		h := hex.EncodeToString(sum[:])
		fmt.Fprintf(&rows, `<tr>
			<td><a href="edition.php?id=%d">%s</a></td>
			<td>Author %d</td>
			<td>Pub</td>
			<td>2024</td>
			<td>English</td>
			<td>120</td>
			<td><a href="file.php?id=%d">1.5 MB</a></td>
			<td>pdf</td>
			<td><a href="ads.php?md5=%s" title="libgen">1</a></td>
		</tr>`, i+1, title, i+1, i+1, h)
	}
	return `<!doctype html><html><body>
		<ul class="nav-tabs"><li><a href="#">Files <span class="badge">` + fmt.Sprint(len(titles)) + `</span></a></li></ul>
		<table id="tablelibgen"><tbody>` + rows.String() + `</tbody></table>
	</body></html>`
}

func startDesktopTestApp(t *testing.T, cfg Config) (*nsgotest.App, *Store) {
	t.Helper()
	var store *Store
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		node, s := BuildApp(cx, cfg)
		store = s
		return node
	}, nsgotest.Size(1280, 820))
	return app, store
}

func TestDesktopNavigationDialogsAndViews(t *testing.T) {
	picked := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.php":
			_, _ = w.Write([]byte(searchHTML("Moby-Dick", "SICP")))
		case "/ads.php":
			_, _ = w.Write([]byte(`<a href="/get.php?md5=0123456789abcdef0123456789abcdef&key=k1">GET</a><textarea id="bibtext">@book{m, title={Moby-Dick}}</textarea>`))
		case "/file.php":
			_, _ = w.Write([]byte(`<html><body><strong>File Name:</strong> moby.pdf</body></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := libgen.NewClient(srv.URL, 5*time.Second)
	client.FailoverMirrors = nil

	app, store := startDesktopTestApp(t, Config{
		Client:  client,
		Mirror:  srv.URL,
		Mirrors: []string{"https://m1.example", "https://m2.example"},
		CheckMirrorFunc: func(_ context.Context, u string, _ time.Duration) libgen.MirrorStatus {
			return libgen.MirrorStatus{URL: u, OK: true, Status: 200, Latency: 32 * time.Millisecond}
		},
		PickDirFunc: func(_ string, done func(string)) {
			picked = true
			done("/tmp/my-library")
		},
	})

	// Welcome view
	app.Find("id:desktop-sidebar")
	app.Find("id:explore-welcome")

	// Click starter card -> loads split results + inspector
	app.Press("id:starter-card-moby-dick")
	app.WaitUntil(3*time.Second, func() bool {
		return len(store.VisibleBooks.Get()) == 2
	})
	app.Find("id:explore-split")
	app.Find("id:book-inspector")

	// Switch inspector tabs
	store.DetailTab.Set(DetailMirrors)
	app.Settle()
	store.DetailTab.Set(DetailBibTeX)
	app.Settle()

	// Pick output folder
	app.Press("id:sidebar-change-folder")
	app.Settle()
	if !picked || store.OutputDir.Get() != "/tmp/my-library" {
		t.Fatalf("expected OutputDir updated via PickDirFunc, picked=%v dir=%q", picked, store.OutputDir.Get())
	}

	// Switch to Downloads view
	app.Press("id:nav-downloads")
	app.Find("id:view-downloads")

	// Switch to Mirrors view and probe
	app.Press("id:nav-mirrors")
	app.Find("id:view-mirrors")
	app.Press("id:btn-probe-mirrors")
	app.WaitUntil(2*time.Second, func() bool {
		ms := store.Mirrors.Get()
		return len(ms) == 2 && ms[0].Checked && ms[1].Checked
	})

	// Open & close Filters dialog and Command Palette
	app.Press("id:nav-explore")
	app.Press("id:btn-toolbar-filters")
	app.Find("id:dialog-filters")
	app.Press("id:btn-filters-cancel")
	app.Settle()
	if store.FiltersDialogOpen.Get() {
		t.Fatal("expected filters dialog closed")
	}

	app.Press("id:btn-open-command")
	app.Find("id:dialog-command")
	store.CommandOpen.Set(false)
	app.Settle()

	// Appearance switching
	store.SetAppearanceMode(AppearanceLight)
	if store.Appearance.Get() != AppearanceLight {
		t.Fatal("expected light appearance")
	}
	store.SetAppearanceMode(AppearanceDark)
	if store.Appearance.Get() != AppearanceDark {
		t.Fatal("expected dark appearance")
	}
}

func TestDesktopStaleSearchAndErrorClearsResults(t *testing.T) {
	firstStarted := make(chan struct{})
	releaseFirst := make(chan struct{})
	var failNext atomic.Bool

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failNext.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if r.URL.Query().Get("req") == "slow" {
			close(firstStarted)
			<-releaseFirst
			_, _ = w.Write([]byte(searchHTML("Stale Slow")))
			return
		}
		_, _ = w.Write([]byte(searchHTML("Fresh Fast")))
	}))
	defer srv.Close()

	client := libgen.NewClient(srv.URL, 5*time.Second)
	client.FailoverMirrors = nil
	app, store := startDesktopTestApp(t, Config{Client: client, Mirror: srv.URL})

	store.SubmitSearch("slow")
	<-firstStarted
	store.SubmitSearch("fast")

	app.WaitUntil(3*time.Second, func() bool {
		b := store.VisibleBooks.Get()
		return len(b) == 1 && b[0].Title == "Fresh Fast"
	})

	close(releaseFirst)
	time.Sleep(80 * time.Millisecond)
	app.Settle()
	if b := store.VisibleBooks.Get(); len(b) != 1 || b[0].Title != "Fresh Fast" {
		t.Fatalf("stale search overwrote results: %+v", b)
	}

	failNext.Store(true)
	store.SubmitSearch("boom")
	app.WaitUntil(5*time.Second, func() bool {
		return store.SearchErr.Get() != ""
	})
	if store.Result.Get() != nil || len(store.VisibleBooks.Get()) != 0 {
		t.Fatalf("expected old results cleared on failure")
	}
	app.Find("id:explore-error")
}

func TestDesktopDownloadsGuardsBulkheadRetryAndQuitConfirm(t *testing.T) {
	p1 := []byte("desktop payload one")
	p2 := []byte("desktop payload two")
	p3 := []byte("desktop payload three")
	h := func(b []byte) string {
		s := md5.Sum(b)
		return hex.EncodeToString(s[:])
	}
	m1, m2, m3 := h(p1), h(p2), h(p3)

	var (
		mu         sync.Mutex
		inFlight   int
		peakFlight int
		blockDL    = true
		releaseDL  = make(chan struct{})
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m := r.URL.Query().Get("md5")
		if r.URL.Path == "/ads.php" {
			_, _ = fmt.Fprintf(w, `<a href="/get.php?md5=%s&key=k">GET</a>`, m)
			return
		}
		if r.URL.Path == "/get.php" {
			mu.Lock()
			inFlight++
			if inFlight > peakFlight {
				peakFlight = inFlight
			}
			shouldBlock := blockDL
			mu.Unlock()

			if shouldBlock {
				select {
				case <-releaseDL:
				case <-r.Context().Done():
					mu.Lock()
					inFlight--
					mu.Unlock()
					return
				}
			}

			data := p3
			switch m {
			case m1:
				data = p1
			case m2:
				data = p2
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.bin"`, m[:8]))
			w.Header().Set("Content-Length", fmt.Sprint(len(data)))
			_, _ = w.Write(data)

			mu.Lock()
			inFlight--
			mu.Unlock()
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	client := libgen.NewClient(srv.URL, 5*time.Second)
	client.FailoverMirrors = nil
	app, store := startDesktopTestApp(t, Config{Client: client, Mirror: srv.URL, OutputDir: t.TempDir()})

	if !store.StartDownload(libgen.Book{MD5: m1, Title: "One"}, false) {
		t.Fatal("expected first download started")
	}
	if store.StartDownload(libgen.Book{MD5: m1, Title: "One"}, false) {
		t.Fatal("expected duplicate active download blocked")
	}
	if !store.StartDownload(libgen.Book{MD5: m2, Title: "Two"}, false) ||
		!store.StartDownload(libgen.Book{MD5: m3, Title: "Three"}, false) {
		t.Fatal("expected downloads 2 and 3 started")
	}

	store.RequestQuit()
	if !store.ConfirmQuitOpen.Get() {
		t.Fatal("expected ConfirmQuitOpen while downloads active")
	}
	store.ConfirmQuitOpen.Set(false)

	time.Sleep(150 * time.Millisecond)
	mu.Lock()
	peak := peakFlight
	mu.Unlock()
	if peak > MaxConcurrentDownloads {
		t.Fatalf("peak concurrent downloads = %d > %d", peak, MaxConcurrentDownloads)
	}

	var id3 int
	for _, d := range store.Downloads.Get() {
		if d.MD5 == m3 {
			id3 = d.ID
			break
		}
	}
	store.CancelOrDismissDownload(id3)
	mu.Lock()
	blockDL = false
	mu.Unlock()
	close(releaseDL)

	app.WaitUntil(5*time.Second, func() bool {
		return store.DoneDLCount.Get() >= 2
	})
	app.WaitUntil(2*time.Second, func() bool {
		for _, d := range store.Downloads.Get() {
			if d.ID == id3 {
				return !d.IsActive()
			}
		}
		return false
	})
	if !store.RetryDownload(id3) {
		t.Fatal("expected RetryDownload to restart canceled item")
	}
	app.WaitUntil(5*time.Second, func() bool {
		return store.DoneDLCount.Get() == 3
	})
	store.ClearFinishedDownloads()
	if len(store.Downloads.Get()) != 0 {
		t.Fatalf("expected queue cleared, got %d items", len(store.Downloads.Get()))
	}
}

func TestDesktopBibTeXFallbackAndCopyURL(t *testing.T) {
	testMD5 := "0123456789abcdef0123456789abcdef"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			_, _ = fmt.Fprintf(w, `<a href="/get.php?md5=%s&key=freshkey">GET</a><textarea id="bibtext">@book{d, title={Desktop Bib}}</textarea>`, testMD5)
		case "/file.php":
			_, _ = w.Write([]byte(`<html><body><strong>File Name:</strong> book.epub</body></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	outDir := t.TempDir()
	client := libgen.NewClient(srv.URL, 5*time.Second)
	client.FailoverMirrors = nil

	var copied string
	failClip := true
	app, store := startDesktopTestApp(t, Config{
		Client:    client,
		Mirror:    srv.URL,
		OutputDir: outDir,
		CopyFunc: func(text string) error {
			if failClip {
				return errors.New("clipboard unavailable")
			}
			copied = text
			return nil
		},
	})

	book := libgen.Book{MD5: testMD5, Title: "Desktop Bib"}
	store.CopyBibTeX(book)
	bibPath := filepath.Join(outDir, testMD5+".bib")
	app.WaitUntil(3*time.Second, func() bool {
		_, err := os.Stat(bibPath)
		return err == nil
	})
	data, err := os.ReadFile(bibPath)
	if err != nil || !strings.Contains(string(data), "Desktop Bib") {
		t.Fatalf("unexpected fallback bib: err=%v data=%q", err, string(data))
	}

	failClip = false
	store.CopyDownloadURL(book)
	app.WaitUntil(3*time.Second, func() bool {
		return strings.Contains(copied, "key=freshkey")
	})
}
