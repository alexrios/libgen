package libgen

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

const sampleSearchHTML = `<!DOCTYPE html>
<html><body>
<ul class="nav nav-tabs">
  <li class="nav-item"><a class="nav-link active" href="/index.php?curtab=f">Files <span class="badge badge-primary">1715</span></a></li>
  <li class="nav-item"><a class="nav-link" href="/index.php?curtab=e">Editions <span class="badge badge-primary">1727</span></a></li>
</ul>
<script type="text/javascript">
paginator_example_top = new Paginator("paginator_example_top", 69, 25, 1, "/index.php?req=Moby+Dick&page=");
</script>
<table class="table table-striped" id="tablelibgen">
<thead><tr><th>Title</th><th>Author(s)</th><th>Publisher</th><th>Year</th><th>Language</th><th>Pages</th><th>Size</th><th>Ext.</th><th>Mirrors</th></tr></thead>
<tbody>
<tr>
  <td>
    <b>Go Mini Reference 2022</b><br>
    <a href="edition.php?id=208263798">A Quick Guide to the Modern Go Programming Language <i></i></a><br>
    <a href="edition.php?id=208263798"><i><font color="green"> 2147483648; 9782147483649</font></a></i>
    <nobr><span class="badge badge-primary"><a title="Book">b</a></span> <span class="badge badge-secondary"">l 8035648</span></nobr>
  </td>
  <td>Harry Yoon</td>
  <td>O'Reilly</td>
  <td><nobr>2022</nobr></td>
  <td>English</td>
  <td>240</td>
  <td><nobr><a href="/file.php?id=115616439">2 MB</a></nobr></td>
  <td>epub</td>
  <td>
    <a title="libgen" href="/ads.php?md5=c96bf7c2c6de44daf2eda872339e3e6d"><span class="badge badge-primary">1</span></a>
    <a title="anna's archive" href="https://en.annas-archive.gl/md5/c96bf7c2c6de44daf2eda872339e3e6d"><span class="badge badge-primary">3</span></a>
  </td>
</tr>
<tr>
  <td>
    <b><a href="series.php?id=398442">Moby Dick (L')</a><a href="edition.php?id=142626897"><i></i></a></b>
    <nobr><span class="badge badge-primary"><a title="Comics issue">c</a></span> <span class="badge badge-secondary"">c 1304085</span></nobr>
  </td>
  <td>Bill Sienkiewicz</td>
  <td></td>
  <td><nobr></nobr></td>
  <td>Spanish</td>
  <td>33</td>
  <td><nobr><a href="/file.php?id=88397">12 MB</a></nobr></td>
  <td>cbr</td>
  <td>
    <a title="libgen" href="/get.php?md5=1e629c8fca58f3acc2afb1d6fe838c1f"><span class="badge badge-primary">Libgen</span></a>
  </td>
</tr>
</tbody>
</table>
</body></html>`

const sampleAdsHTML = `<!DOCTYPE html>
<html><body>
<table id="main">
  <tr>
    <td><a href="get.php?md5=c96bf7c2c6de44daf2eda872339e3e6d&key=TESTKEY12345"><h2>GET</h2></a></td>
  </tr>
  <tr>
    <td>
      <img src="/covers/8035000/c96bf7c2c6de44daf2eda872339e3e6d.jpg" width="300">
    </td>
    <td>
      Title: A Quick Guide to Go<br>
      Series: Go Mini Reference 2022<br>
      Author(s): Harry Yoon<br>
      Publisher: O'Reilly<br>
      Year: 2022<br>
      ISBN: 9782147483649<br>
    </td>
  </tr>
  <tr>
    <td><textarea id="bibtext">@book{book:{115616439},
   title = {A Quick Guide to Go},
   author = {Harry Yoon}
}</textarea></td>
  </tr>
</table>
</body></html>`

const sampleFileHTML = `<!DOCTYPE html>
<html><body>
<div>
  <p><strong>File ID:</strong> 115616439</p>
  <strong>Filesize:</strong> <nobr>2 MB (1963785 B)</nobr>
  <p><strong>Extension:</strong> epub</p>
  <p><strong>File name:</strong> Harry Yoon - Go.epub</p>
  <p><strong>Topic:</strong> Libgen</p>
  <p><strong>OCR: </strong> Yes</p>
</div>
<div>
  <h4>Hashes:</h4>
  <label><strong>MD5: </strong></label>c96bf7c2c6de44daf2eda872339e3e6d
  <p><label><strong>SHA256: </strong></label>42A391F92A20B57DA8C6F8EDEAE29E33473D44D1E6C0033462B4F7FF480FB8FD</p>
</div>
<div>
  <h4>Mirrors:</h4>
  <a title="libgen" href="/ads.php?md5=c96bf7c2c6de44daf2eda872339e3e6d"><span class="badge badge-primary">Libgen</span></a>
  <a title="magnet" href="magnet:?xt=urn:sha1:ABC"><span class="badge badge-primary">Gnutella</span></a>
</div>
</body></html>`

func TestParseSearchHTML(t *testing.T) {
	res, err := ParseSearchHTML(sampleSearchHTML, "https://libgen.li")
	if err != nil {
		t.Fatalf("ParseSearchHTML failed: %v", err)
	}
	if res.TotalResults != 1715 {
		t.Errorf("TotalResults = %d, want 1715", res.TotalResults)
	}
	if res.TotalPages != 69 || res.PerPage != 25 || res.Page != 1 {
		t.Errorf("pagination = (%d, %d, %d), want (69, 25, 1)", res.TotalPages, res.PerPage, res.Page)
	}
	if len(res.Books) != 2 {
		t.Fatalf("len(Books) = %d, want 2", len(res.Books))
	}

	b0 := res.Books[0]
	if b0.Title != "A Quick Guide to the Modern Go Programming Language" {
		t.Errorf("b0.Title = %q", b0.Title)
	}
	if b0.Series != "Go Mini Reference 2022" {
		t.Errorf("b0.Series = %q", b0.Series)
	}
	if b0.Author != "Harry Yoon" || b0.Year != "2022" || b0.Extension != "epub" || b0.Size != "2 MB" {
		t.Errorf("unexpected metadata on b0: %+v", b0)
	}
	if b0.FileID != "115616439" || b0.EditionID != "208263798" {
		t.Errorf("unexpected IDs on b0: file=%q edition=%q", b0.FileID, b0.EditionID)
	}
	if b0.MD5 != "c96bf7c2c6de44daf2eda872339e3e6d" {
		t.Errorf("b0.MD5 = %q", b0.MD5)
	}
	if b0.ISBN != "2147483648; 9782147483649" {
		t.Errorf("b0.ISBN = %q", b0.ISBN)
	}
	if b0.Topic != "l" || b0.Type != "Book" {
		t.Errorf("b0 topic/type = (%q, %q)", b0.Topic, b0.Type)
	}
	if len(b0.Mirrors) != 2 {
		t.Errorf("len(b0.Mirrors) = %d, want 2", len(b0.Mirrors))
	}

	// Second row has title only inside <b>.
	b1 := res.Books[1]
	if b1.Title != "Moby Dick (L')" {
		t.Errorf("b1.Title = %q, want %q", b1.Title, "Moby Dick (L')")
	}
	if b1.MD5 != "1e629c8fca58f3acc2afb1d6fe838c1f" {
		t.Errorf("b1.MD5 = %q", b1.MD5)
	}
}

func TestParseAdsDownloadURL(t *testing.T) {
	u, err := ParseAdsDownloadURL(sampleAdsHTML, "https://libgen.li")
	if err != nil {
		t.Fatalf("ParseAdsDownloadURL failed: %v", err)
	}
	want := "https://libgen.li/get.php?md5=c96bf7c2c6de44daf2eda872339e3e6d&key=TESTKEY12345"
	if u != want {
		t.Errorf("got %q, want %q", u, want)
	}
}

func TestNormalizeMD5(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"C96BF7C2C6DE44DAF2EDA872339E3E6D", "c96bf7c2c6de44daf2eda872339e3e6d", false},
		{"https://libgen.li/ads.php?md5=c96bf7c2c6de44daf2eda872339e3e6d", "c96bf7c2c6de44daf2eda872339e3e6d", false},
		{"not-an-md5", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeMD5(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("NormalizeMD5(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
		}
		if got != tc.want {
			t.Errorf("NormalizeMD5(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	if got := sanitizeFilename(`../../etc/passwd`, "fallback"); got != "passwd" {
		t.Errorf("traversal not stripped: %q", got)
	}
	if got := sanitizeFilename(`..\evil\book.pdf`, "fallback"); got != "book.pdf" {
		t.Errorf("windows traversal not stripped: %q", got)
	}
	if got := sanitizeFilename("", "abc123"); got != "abc123" {
		t.Errorf("empty fallback failed: %q", got)
	}
}

func TestEndToEndDownloadAndInfo(t *testing.T) {
	payload := []byte("sample epub binary payload for testing md5 verification")
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])

	adsHTML := strings.ReplaceAll(sampleAdsHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)
	fileHTML := strings.ReplaceAll(sampleFileHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(adsHTML))
		case "/file.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(fileHTML))
		case "/get.php":
			if r.URL.Query().Get("key") != "TESTKEY12345" {
				http.Error(w, "missing key", http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="Go Guide.epub"`)
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)

	info, err := client.GetInfo(context.Background(), payloadMD5)
	if err != nil {
		t.Fatalf("GetInfo failed: %v", err)
	}
	if info.Title != "A Quick Guide to Go" || info.Author != "Harry Yoon" {
		t.Errorf("unexpected info: %+v", info)
	}
	if info.Extension != "epub" || info.Hashes["SHA256"] == "" {
		t.Errorf("missing file.php fields: %+v", info)
	}
	if !strings.Contains(info.BibTeX, "@book{") {
		t.Errorf("missing bibtex: %q", info.BibTeX)
	}

	tmpDir := t.TempDir()
	res, err := client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputPath: tmpDir,
		VerifyMD5:  true,
	})
	if err != nil {
		t.Fatalf("Download failed: %v", err)
	}
	if !res.MD5Verified || res.ActualMD5 != payloadMD5 {
		t.Errorf("MD5 verification failed: %+v", res)
	}
	wantPath := filepath.Join(tmpDir, "Go Guide.epub")
	if res.Path != wantPath {
		t.Errorf("Path = %q, want %q", res.Path, wantPath)
	}
	gotBytes, err := os.ReadFile(res.Path)
	if err != nil || string(gotBytes) != string(payload) {
		t.Errorf("downloaded file mismatch: err=%v len=%d", err, len(gotBytes))
	}
}

func TestDownloadRetriesOn503(t *testing.T) {
	payload := []byte("recovered payload after transient 503")
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])

	adsHTML := strings.ReplaceAll(sampleAdsHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)
	attempts := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(adsHTML))
		case "/get.php":
			attempts++
			if attempts < 3 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("<h1>503 Service Temporarily Unavailable</h1>"))
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="RetryBook.pdf"`)
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputPath: t.TempDir(),
		VerifyMD5:  true,
		Retries:    3,
		RetryBase:  5 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("expected retry to succeed, got error: %v", err)
	}
	if attempts != 3 {
		t.Errorf("attempts = %d, want 3", attempts)
	}
	if !res.MD5Verified {
		t.Errorf("expected MD5Verified=true")
	}
}

func TestSearchRetriesOnTransientHTTP503(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(sampleSearchHTML))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Search(context.Background(), SearchOptions{Query: "Moby Dick"})
	if err != nil {
		t.Fatalf("expected Search retry to succeed, got error: %v", err)
	}
	if attempts != 2 {
		t.Errorf("attempts = %d, want 2", attempts)
	}
	if len(res.Books) != 2 {
		t.Errorf("len(Books) = %d, want 2", len(res.Books))
	}
}

func TestDownloadResumesAfterMidStreamDrops(t *testing.T) {
	// 128-byte payload split across 8 forced mid-stream drops (more than Retries: 2).
	payload := []byte(strings.Repeat("0123456789abcdef", 8))
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])

	adsHTML := strings.ReplaceAll(sampleAdsHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)
	getCalls := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(adsHTML))
		case "/get.php":
			getCalls++
			offset := 0
			if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
				parts := strings.Split(strings.TrimPrefix(rng, "bytes="), "-")
				if v, err := strconv.Atoi(parts[0]); err == nil {
					offset = v
				}
			}
			// Send only 16 bytes then close connection early (simulating Cloudflare mid-stream drop).
			chunkEnd := offset + 16
			if chunkEnd > len(payload) {
				chunkEnd = len(payload)
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="LargeBook.pdf"`)
			w.Header().Set("Accept-Ranges", "bytes")
			if offset > 0 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, len(payload)-1, len(payload)))
				w.Header().Set("Content-Length", strconv.Itoa(len(payload)-offset))
				w.WriteHeader(http.StatusPartialContent)
			} else {
				w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			}
			_, _ = w.Write(payload[offset:chunkEnd])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			if chunkEnd < len(payload) {
				if hj, ok := w.(http.Hijacker); ok {
					if conn, _, err := hj.Hijack(); err == nil {
						_ = conn.Close()
					}
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputPath: t.TempDir(),
		VerifyMD5:  true,
		Retries:    2,
		RetryBase:  5 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("expected resumable download to succeed, got error: %v", err)
	}
	if !res.MD5Verified || res.BytesWritten != int64(len(payload)) {
		t.Errorf("unexpected result: %+v", res)
	}
	if getCalls != 8 {
		t.Errorf("getCalls = %d, want 8 segments", getCalls)
	}
	got, err := os.ReadFile(res.Path)
	if err != nil || string(got) != string(payload) {
		t.Errorf("final file mismatch: err=%v len=%d", err, len(got))
	}
}

func TestDownloadRecoversFromStreamStall(t *testing.T) {
	payload := []byte("first-half-of-file||second-half-after-stall-recovery")
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])

	adsHTML := strings.ReplaceAll(sampleAdsHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)
	stalledOnce := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(adsHTML))
		case "/get.php":
			offset := 0
			if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
				parts := strings.Split(strings.TrimPrefix(rng, "bytes="), "-")
				if v, err := strconv.Atoi(parts[0]); err == nil {
					offset = v
				}
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="StallBook.epub"`)
			if offset > 0 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, len(payload)-1, len(payload)))
				w.Header().Set("Content-Length", strconv.Itoa(len(payload)-offset))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(payload[offset:])
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			if !stalledOnce {
				stalledOnce = true
				_, _ = w.Write(payload[:20])
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
				// Stall until client cancels the hung segment.
				<-r.Context().Done()
				return
			}
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputPath:  t.TempDir(),
		VerifyMD5:   true,
		Retries:     2,
		RetryBase:   5 * time.Millisecond,
		IdleTimeout: 60 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("expected stall recovery to succeed, got error: %v", err)
	}
	if !res.MD5Verified || res.BytesWritten != int64(len(payload)) {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestDownloadIPFSFallbackOnPersistent503(t *testing.T) {
	payload := []byte("ipfs fallback payload when cdn5 is down")
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			adsHTML := strings.ReplaceAll(sampleAdsHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(adsHTML))
		case "/get.php":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("503 Service Unavailable"))
		case "/file.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			htmlResp := `<html><body>
				<p><strong>File name:</strong> FallbackBook.pdf</p>
				<a title="ipfs" href="` + srv.URL + `/ipfs/bafytestcid123"><span class="badge badge-primary">IPFS</span></a>
			</body></html>`
			_, _ = w.Write([]byte(htmlResp))
		case "/ipfs/bafytestcid123":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputPath:   t.TempDir(),
		VerifyMD5:    true,
		Retries:      1,
		RetryBase:    5 * time.Millisecond,
		FallbackIPFS: true,
	})
	if err != nil {
		t.Fatalf("expected IPFS fallback to succeed, got error: %v", err)
	}
	if res.FileName != "FallbackBook.pdf" {
		t.Errorf("FileName = %q, want FallbackBook.pdf", res.FileName)
	}
	if !res.MD5Verified {
		t.Errorf("expected MD5Verified=true")
	}
}

func TestSearchRetriesOnDatabaseOverloaded(t *testing.T) {
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if attempts == 1 {
			_, _ = w.Write([]byte(`<div class="alert alert-danger">Could not connect to the database 3307</div>`))
			return
		}
		_, _ = w.Write([]byte(sampleSearchHTML))
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Search(context.Background(), SearchOptions{Query: "Moby Dick"})
	if err != nil {
		t.Fatalf("expected Search DB-overload retry to succeed, got error: %v", err)
	}
	if attempts != 2 {
		t.Errorf("attempts = %d, want 2", attempts)
	}
	if len(res.Books) != 2 {
		t.Errorf("len(Books) = %d, want 2", len(res.Books))
	}
}

func TestDownloadPersistentResumeAcrossSessions(t *testing.T) {
	payload := []byte("first-session-bytes||second-session-resumed-bytes-1234567890")
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])
	adsHTML := strings.ReplaceAll(sampleAdsHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)

	tmpDir := t.TempDir()
	destPath := filepath.Join(tmpDir, "ResumeAcrossRuns.epub")
	partPath := partFilePath(destPath, payloadMD5)
	if err := os.WriteFile(partPath, payload[:21], 0o644); err != nil {
		t.Fatalf("writing seed part file: %v", err)
	}

	sawRange := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(adsHTML))
		case "/get.php":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="ResumeAcrossRuns.epub"`)
			w.Header().Set("Accept-Ranges", "bytes")
			if rng := r.Header.Get("Range"); rng == "bytes=21-" {
				sawRange = true
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 21-%d/%d", len(payload)-1, len(payload)))
				w.Header().Set("Content-Length", strconv.Itoa(len(payload)-21))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(payload[21:])
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputDir: tmpDir,
		VerifyMD5: true,
		Retries:   2,
		RetryBase: 5 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("persistent resume failed: %v", err)
	}
	if !sawRange {
		t.Errorf("expected Range: bytes=21- request to resume existing .part file")
	}
	if !res.MD5Verified || res.BytesWritten != int64(len(payload)) {
		t.Errorf("unexpected result: %+v", res)
	}
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Errorf("expected .part file to be removed after finalization")
	}
}

func TestDownloadOutputDirCreatesMissingDirectory(t *testing.T) {
	payload := []byte("output dir test content")
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])
	adsHTML := strings.ReplaceAll(sampleAdsHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(adsHTML))
		case "/get.php":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="DirBook.pdf"`)
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Note: no trailing slash and directory does not exist yet.
	missingDir := filepath.Join(t.TempDir(), "Books")
	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputDir: missingDir,
		VerifyMD5: true,
	})
	if err != nil {
		t.Fatalf("Download with OutputDir failed: %v", err)
	}
	want := filepath.Join(missingDir, "DirBook.pdf")
	if res.Path != want {
		t.Errorf("Path = %q, want %q", res.Path, want)
	}
}

func TestFilenameFromHeaderSuccinct(t *testing.T) {
	cases := []struct{ in, want string }{
		{
			`Weinberg on Writing_ The Fieldstone Method{Gerald M. Weinberg}(2011, Weinberg &amp_ Weinberg){114860839} libgen.li.pdf`,
			"Weinberg on Writing - Gerald M. Weinberg (2011).pdf",
		},
		{
			`[Computer science series - Computer science series] The psychology of computer programming{Gerald M Weinberg}(1971, New York, Van Nostrand Reinhold){91968008} libgen.li.pdf`,
			"The psychology of computer programming - Gerald M Weinberg (1971).pdf",
		},
		{
			`[The Nature of Order - The Nature of Order] The Luminous Ground_ The Nature of Order, Book 4_ An Essay on the Art of Building and the Nature ...{Christopher Alexander}(2003, CES Publishing){917562.pdf`,
			"The Luminous Ground - Christopher Alexander (2003).pdf",
		},
		{
			`[The Nature of Order - The Nature of Order] The Process of Creating Life_ Nature of Order, Book 2_ An Essay on the Art of Building and the Na...{Christopher Alexander}(2004, Center for Environment.pdf`,
			"The Process of Creating Life - Christopher Alexander (2004).pdf",
		},
		{
			`A Long Title Without Subtitle ...{Jane Doe}(1999, Pub.epub`,
			"A Long Title Without Subtitle - Jane Doe (1999).epub",
		},
		{`DirBook.pdf`, "DirBook.pdf"},
	}
	for _, tc := range cases {
		cd := `attachment; filename="` + tc.in + `"`
		if got := filenameFromHeader(cd, "fallback"); got != tc.want {
			t.Errorf("filenameFromHeader(%q)\n got  %q\n want %q", tc.in, got, tc.want)
		}
	}
}

func TestSanitizeFilenameUTF8HTMLAndFAT32(t *testing.T) {
	got := sanitizeFilename(`A &amp; B: Title? *Test*.pdf`, "fallback")
	if got != "A & B_ Title_ _Test_.pdf" {
		t.Errorf("sanitizeFilename = %q", got)
	}
	longUTF8 := strings.Repeat("ção", 80) + ".epub"
	trunc := sanitizeFilename(longUTF8, "fallback")
	if len(trunc) > 200 || !utf8.ValidString(trunc) || !strings.HasSuffix(trunc, ".epub") {
		t.Errorf("invalid UTF-8 truncation: len=%d valid=%v name=%q", len(trunc), utf8.ValidString(trunc), trunc)
	}
}

func TestMirrorStatusJSONLatencyMS(t *testing.T) {
	raw, err := json.Marshal(MirrorStatus{
		URL:     "https://libgen.li",
		OK:      true,
		Status:  200,
		Latency: 432 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}
	if decoded["latency_ms"] != float64(432) {
		t.Errorf("latency_ms = %v, want 432", decoded["latency_ms"])
	}
}

func TestParseSearchHTMLUnexpectedLayout(t *testing.T) {
	if _, err := ParseSearchHTML("<html><body><div>Something unrelated</div></body></html>", "https://libgen.li"); !errors.Is(err, ErrUnexpectedLayout) {
		t.Errorf("expected ErrUnexpectedLayout, got %v", err)
	}
	res, err := ParseSearchHTML(`<html><body><form id="formlibgen"></form></body></html>`, "https://libgen.li")
	if err != nil || len(res.Books) != 0 {
		t.Errorf("expected valid empty result, got res=%+v err=%v", res, err)
	}
}

func TestCrossMirrorFailover(t *testing.T) {
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer primary.Close()

	backup := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(sampleSearchHTML))
	}))
	defer backup.Close()

	client := NewClient(primary.URL, 5*time.Second)
	client.FailoverMirrors = []string{backup.URL}

	res, err := client.Search(context.Background(), SearchOptions{Query: "Moby Dick"})
	if err != nil {
		t.Fatalf("expected failover to backup mirror to succeed, got %v", err)
	}
	if len(res.Books) != 2 {
		t.Errorf("len(Books) = %d, want 2", len(res.Books))
	}
	if !strings.HasPrefix(res.Books[0].DirectLink, backup.URL+"/") {
		t.Errorf("DirectLink = %q, want prefix %q (backup mirror base URL)", res.Books[0].DirectLink, backup.URL+"/")
	}
}

func TestIPFSFallbackResumesAfterMidStreamDrop(t *testing.T) {
	payload := []byte(strings.Repeat("ipfs-chunk-data!", 4)) // 64 bytes
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])

	ipfsCalls := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			adsHTML := strings.ReplaceAll(sampleAdsHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(adsHTML))
		case "/get.php":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/file.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body>
				<p><strong>File name:</strong> IPFSResume.pdf</p>
				<a title="ipfs" href="` + srv.URL + `/ipfs/bafyresume123"><span class="badge badge-primary">IPFS</span></a>
			</body></html>`))
		case "/ipfs/bafyresume123":
			ipfsCalls++
			offset := 0
			if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
				parts := strings.Split(strings.TrimPrefix(rng, "bytes="), "-")
				if v, err := strconv.Atoi(parts[0]); err == nil {
					offset = v
				}
			}
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Accept-Ranges", "bytes")
			if offset > 0 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, len(payload)-1, len(payload)))
				w.Header().Set("Content-Length", strconv.Itoa(len(payload)-offset))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(payload[offset:])
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			_, _ = w.Write(payload[:32])
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputDir:    t.TempDir(),
		VerifyMD5:    true,
		Retries:      0,
		FallbackIPFS: true,
	})
	if err != nil {
		t.Fatalf("expected resumable IPFS fallback to succeed, got %v", err)
	}
	if ipfsCalls != 2 || !res.MD5Verified {
		t.Errorf("ipfsCalls=%d verified=%v, want 2 and true", ipfsCalls, res.MD5Verified)
	}
}

func TestDownloadPartFileFlockPreventsConcurrentCorruption(t *testing.T) {
	payload := []byte("locked-part-file-test-payload")
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])
	adsHTML := strings.ReplaceAll(sampleAdsHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)

	tmpDir := t.TempDir()
	destPath := filepath.Join(tmpDir, "LockedBook.epub")
	partPath := partFilePath(destPath, payloadMD5)
	holder, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatalf("open lock holder: %v", err)
	}
	defer func() {
		unlockFile(holder)
		_ = holder.Close()
	}()
	if err := tryLockFile(holder); err != nil {
		t.Fatalf("acquire test lock: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(adsHTML))
		case "/get.php":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="LockedBook.epub"`)
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	_, err = client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputDir: tmpDir,
		VerifyMD5: true,
		Retries:   2,
		RetryBase: 5 * time.Millisecond,
	})
	if !errors.Is(err, ErrPartLocked) {
		t.Fatalf("expected ErrPartLocked, got %v", err)
	}
}

func TestDownloadAbortsSlowDripAndRecovers(t *testing.T) {
	payload := []byte("slow-drip-prefix||fast-recovered-remainder-after-zombie-detect")
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])
	adsHTML := strings.ReplaceAll(sampleAdsHTML, "c96bf7c2c6de44daf2eda872339e3e6d", payloadMD5)

	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ads.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(adsHTML))
		case "/get.php":
			attempts++
			offset := 0
			if rng := r.Header.Get("Range"); strings.HasPrefix(rng, "bytes=") {
				parts := strings.Split(strings.TrimPrefix(rng, "bytes="), "-")
				if v, err := strconv.Atoi(parts[0]); err == nil {
					offset = v
				}
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="ZombieBook.pdf"`)
			w.Header().Set("Accept-Ranges", "bytes")
			if attempts == 1 {
				w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
				// Trickle 1 byte every 25ms (~40 B/s) to trigger slow-drip detection.
				for i := 0; i < 6; i++ {
					_, _ = w.Write(payload[i : i+1])
					if f, ok := w.(http.Flusher); ok {
						f.Flush()
					}
					select {
					case <-r.Context().Done():
						return
					case <-time.After(25 * time.Millisecond):
					}
				}
				return
			}
			if offset > 0 {
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", offset, len(payload)-1, len(payload)))
				w.Header().Set("Content-Length", strconv.Itoa(len(payload)-offset))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(payload[offset:])
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputDir:           t.TempDir(),
		VerifyMD5:           true,
		Retries:             2,
		RetryBase:           5 * time.Millisecond,
		MinSpeedBytesPerSec: 1000, // 1 KB/s floor vs ~40 B/s trickle
		MinSpeedWindow:      60 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("expected slow-drip recovery to succeed, got %v", err)
	}
	if attempts < 2 || !res.MD5Verified {
		t.Errorf("attempts=%d verified=%v, want >=2 and true", attempts, res.MD5Verified)
	}
}

func TestDownloadForceIPFSSkipsPrimaryCDN(t *testing.T) {
	payload := []byte("direct-ipfs-forced-payload-skipping-slow-cdn")
	sum := md5.Sum(payload)
	payloadMD5 := hex.EncodeToString(sum[:])

	primaryHit := false
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/get.php":
			primaryHit = true
			w.WriteHeader(http.StatusInternalServerError)
		case "/file.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body>
				<p><strong>File name:</strong> DirectIPFS.pdf</p>
				<a title="ipfs" href="` + srv.URL + `/ipfs/bafydirect123"><span class="badge badge-primary">IPFS</span></a>
			</body></html>`))
		case "/ipfs/bafydirect123":
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, 5*time.Second)
	res, err := client.Download(context.Background(), payloadMD5, DownloadOptions{
		OutputDir: t.TempDir(),
		VerifyMD5: true,
		ForceIPFS: true,
	})
	if err != nil {
		t.Fatalf("ForceIPFS failed: %v", err)
	}
	if primaryHit {
		t.Errorf("expected ForceIPFS to skip primary /get.php CDN")
	}
	if !res.MD5Verified || res.FileName != "DirectIPFS.pdf" {
		t.Errorf("unexpected result: %+v", res)
	}
}
