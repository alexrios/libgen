//go:build linux && nsgotest && capture_screenshots

package desktop

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/alexrios/libgen/internal/libgen"
)

func TestMain(m *testing.M) {
	nsgotest.Main(m)
}

func sampleBooks() []libgen.Book {
	return []libgen.Book{
		{
			FileID:     "1048291",
			MD5:        "a1b2c3d4e5f60718293a4b5c6d7e8f90",
			Title:      "Structure and Interpretation of Computer Programs",
			Series:     "MIT Electrical Engineering and Computer Science",
			Author:     "Harold Abelson, Gerald Jay Sussman, Julie Sussman",
			Publisher:  "MIT Press",
			Year:       "1996",
			Language:   "English",
			Pages:      "657",
			Size:       "4.8 MiB",
			Extension:  "pdf",
			ISBN:       "9780262510875",
			Topic:      "Computers",
			DirectLink: "https://libgen.li/ads.php?md5=a1b2c3d4e5f60718293a4b5c6d7e8f90",
			Mirrors: []libgen.MirrorLink{
				{Name: "libgen.li (CDN)", URL: "https://libgen.li/ads.php?md5=a1b2c3d4e5f60718293a4b5c6d7e8f90"},
				{Name: "IPFS.io Gateway", URL: "https://ipfs.io/ipfs/QmSICPExampleCID0123456789abcdef"},
				{Name: "Cloudflare IPFS", URL: "https://dweb.link/ipfs/QmSICPExampleCID0123456789abcdef"},
			},
		},
		{
			FileID:    "892104",
			MD5:       "b2c3d4e5f60718293a4b5c6d7e8f90a1",
			Title:     "Moby-Dick; or, The Whale",
			Author:    "Herman Melville",
			Publisher: "Harper & Brothers",
			Year:      "1851",
			Language:  "English",
			Pages:     "635",
			Size:      "1.4 MiB",
			Extension: "epub",
			ISBN:      "9780142437247",
			Topic:     "Fiction",
		},
		{
			FileID:    "771203",
			MD5:       "c3d4e5f60718293a4b5c6d7e8f90a1b2",
			Title:     "Pride and Prejudice",
			Author:    "Jane Austen",
			Publisher: "T. Egerton, Whitehall",
			Year:      "1813",
			Language:  "English",
			Pages:     "432",
			Size:      "980 KiB",
			Extension: "epub",
			Topic:     "Fiction",
		},
		{
			FileID:    "645018",
			MD5:       "d4e5f60718293a4b5c6d7e8f90a1b2c3",
			Title:     "Meditations",
			Author:    "Marcus Aurelius",
			Publisher: "Modern Library",
			Year:      "2002",
			Language:  "English",
			Pages:     "254",
			Size:      "2.1 MiB",
			Extension: "djvu",
			ISBN:      "9780679642602",
			Topic:     "Philosophy",
		},
		{
			FileID:    "510442",
			MD5:       "e5f60718293a4b5c6d7e8f90a1b2c3d4",
			Title:     "The Art of War",
			Author:    "Sun Tzu",
			Publisher: "Oxford University Press",
			Year:      "1963",
			Language:  "English",
			Pages:     "197",
			Size:      "740 KiB",
			Extension: "mobi",
			Topic:     "History",
		},
		{
			FileID:    "409811",
			MD5:       "f60718293a4b5c6d7e8f90a1b2c3d4e5",
			Title:     "Leaves of Grass",
			Author:    "Walt Whitman",
			Publisher: "Penguin Classics",
			Year:      "1855",
			Language:  "English",
			Pages:     "464",
			Size:      "1.1 MiB",
			Extension: "azw3",
			Topic:     "Poetry",
		},
		{
			FileID:    "318502",
			MD5:       "0718293a4b5c6d7e8f90a1b2c3d4e5f6",
			Title:     "The Odyssey",
			Author:    "Homer (trans. Robert Fagles)",
			Publisher: "Viking Press",
			Year:      "1996",
			Language:  "English",
			Pages:     "541",
			Size:      "3.6 MiB",
			Extension: "pdf",
			ISBN:      "9780140268867",
			Topic:     "Classics",
		},
		{
			FileID:    "204917",
			MD5:       "18293a4b5c6d7e8f90a1b2c3d4e5f607",
			Title:     "The Republic",
			Author:    "Plato",
			Publisher: "Cambridge University Press",
			Year:      "2000",
			Language:  "English",
			Pages:     "382",
			Size:      "2.9 MiB",
			Extension: "pdf",
			ISBN:      "9780521484435",
			Topic:     "Philosophy",
		},
	}
}

func postAndWait(s *Store, fn func()) {
	done := make(chan struct{})
	s.post(func() {
		defer close(done)
		fn()
	})
	<-done
}

func savePNG(t *testing.T, app *nsgotest.App, outDir, name string) {
	t.Helper()
	app.Settle()
	// Give GTK/Pango/Cairo a moment to lay out and paint.
	time.Sleep(250 * time.Millisecond)
	app.Settle()
	data := app.CapturePNG()
	dest := filepath.Join(outDir, name)
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", dest, err)
	}
	t.Logf("saved %s (%d bytes)", dest, len(data))
}

func TestCaptureDesktopScreenshots(t *testing.T) {
	outDir := filepath.Clean(filepath.Join("..", "..", "docs", "screenshots"))
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	var store *Store
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		node, s := BuildApp(cx, Config{
			Mirror:    "https://libgen.li",
			OutputDir: "~/Books/LibGen",
			Mirrors: []string{
				"https://libgen.li",
				"https://libgen.la",
				"https://libgen.bz",
				"https://libgen.gl",
				"https://libgen.vg",
			},
			CopyFunc:       func(string) error { return nil },
			OpenURLFunc:    func(string) {},
			OpenFileFunc:   func(string) {},
			RevealFileFunc: func(string) {},
		})
		store = s
		return node
	}, nsgotest.Size(1280, 820))

	// Populate deterministic public-domain fixtures on the graph goroutine.
	books := sampleBooks()
	postAndWait(store, func() {
		store.QueryInput.Set("classic literature")
		store.ActiveQuery.Set("classic literature")
		store.Result.Set(&libgen.SearchResult{
			Query:        "classic literature",
			Page:         1,
			PerPage:      25,
			TotalPages:   4,
			TotalResults: 94,
			Books:        books,
		})
		store.ApplyFilter()
		store.SelectedIdx.Set(0)
		store.ActiveMirrorLat.Set(84 * time.Millisecond)

		store.infoCache.Set(books[0].MD5, &libgen.BookInfo{
			MD5:         books[0].MD5,
			FileID:      books[0].FileID,
			Title:       books[0].Title,
			Author:      books[0].Author,
			Publisher:   books[0].Publisher,
			Year:        books[0].Year,
			ISBN:        books[0].ISBN,
			FileName:    "abelson_sussman_sicp_2nd_ed.pdf",
			FileSize:    "4.8 MiB",
			Extension:   "pdf",
			Topic:       "Computers / Programming",
			OCR:         "Yes (searchable text layer)",
			DownloadURL: "https://libgen.li/get.php?md5=" + books[0].MD5 + "&key=EXAMPLEKEY",
			BibTeX: `@book{abelson1996sicp,
  title     = {Structure and Interpretation of Computer Programs},
  author    = {Abelson, Harold and Sussman, Gerald Jay and Sussman, Julie},
  publisher = {MIT Press},
  edition   = {2nd},
  year      = {1996},
  isbn      = {978-0-262-51087-5}
}`,
			Hashes: map[string]string{
				"MD5":    books[0].MD5,
				"SHA1":   "3a7bd3e2360a3d29eea436fcfb7e44c735d117c4",
				"SHA256": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
				"CRC32":  "8A91C042",
			},
			Mirrors: books[0].Mirrors,
		})
		store.InfoRev.Update(func(v int) int { return v + 1 })

		// 1. Explore — Dark mode, Overview tab
		store.SetAppearanceMode(AppearanceDark)
		store.Section.Set(NavExplore)
		store.DetailTab.Set(DetailOverview)
	})
	savePNG(t, app, outDir, "explore-dark.png")

	// 2. Explore — Light mode, BibTeX tab
	postAndWait(store, func() {
		store.SetAppearanceMode(AppearanceLight)
		store.DetailTab.Set(DetailBibTeX)
	})
	savePNG(t, app, outDir, "explore-light.png")

	// 3. Downloads — Dark mode, mixed states
	postAndWait(store, func() {
		store.SetAppearanceMode(AppearanceDark)
		store.Downloads.Set([]DownloadItem{
			{
				ID:         1,
				Rev:        10,
				MD5:        books[0].MD5,
				Title:      books[0].Title,
				Author:     "Harold Abelson, Gerald Jay Sussman",
				Extension:  "PDF",
				Status:     DownloadRunning,
				StatusText: "Downloading from libgen.li CDN",
				Downloaded: 3120000,
				Total:      5033164,
				SpeedBps:   1480000,
			},
			{
				ID:          2,
				Rev:         9,
				MD5:         books[1].MD5,
				Title:       books[1].Title,
				Author:      books[1].Author,
				Extension:   "EPUB",
				FileName:    "melville_moby_dick.epub",
				Path:        "/home/user/Books/LibGen/melville_moby_dick.epub",
				Status:      DownloadDone,
				StatusText:  "Saved · MD5 verified",
				Downloaded:  1468006,
				Total:       1468006,
				MD5Verified: true,
			},
			{
				ID:         3,
				Rev:        8,
				MD5:        books[3].MD5,
				Title:      books[3].Title,
				Author:     books[3].Author,
				Extension:  "DJVU",
				Status:     DownloadRetrying,
				StatusText: "Stream interrupted at 612 KiB; retrying via mirror (2/3)…",
				Downloaded: 626688,
				Total:      2202009,
			},
			{
				ID:         4,
				Rev:        7,
				MD5:        books[6].MD5,
				Title:      books[6].Title,
				Author:     books[6].Author,
				Extension:  "PDF",
				Status:     DownloadFailed,
				StatusText: "HTTP 503 Service Unavailable after 3 retries",
				Downloaded: 0,
				Total:      3774873,
				Error:      "HTTP 503 Service Unavailable after 3 retries — try IPFS fallback",
			},
		})
		store.Section.Set(NavDownloads)
	})
	savePNG(t, app, outDir, "downloads.png")

	// 4. Mirrors — Dark mode, mixed health statuses
	postAndWait(store, func() {
		store.Mirrors.Set([]MirrorEntry{
			{
				URL:     "https://libgen.li",
				Checked: true,
				Status:  libgen.MirrorStatus{URL: "https://libgen.li", OK: true, Status: 200, Latency: 84 * time.Millisecond},
			},
			{
				URL:     "https://libgen.la",
				Checked: true,
				Status:  libgen.MirrorStatus{URL: "https://libgen.la", OK: true, Status: 200, Latency: 142 * time.Millisecond},
			},
			{
				URL:     "https://libgen.bz",
				Checked: true,
				Status:  libgen.MirrorStatus{URL: "https://libgen.bz", OK: true, Status: 200, Latency: 618 * time.Millisecond},
			},
			{
				URL:     "https://libgen.gl",
				Checked: true,
				Status:  libgen.MirrorStatus{URL: "https://libgen.gl", OK: false, Status: 503, Error: "HTTP 503 · max_user_connections exceeded"},
			},
			{
				URL:      "https://libgen.vg",
				Checking: true,
			},
		})
		store.Section.Set(NavMirrors)
	})
	savePNG(t, app, outDir, "mirrors.png")
}
