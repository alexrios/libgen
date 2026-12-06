package libgen

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientTransportAndPolicyInvariants(t *testing.T) {
	t.Run("DownloadClient has no overall timeout and shares cookie jar", func(t *testing.T) {
		c := NewClient("https://example.invalid", 15*time.Second)
		if c.DownloadClient.Timeout != 0 {
			t.Fatalf("DownloadClient.Timeout = %v, want 0 (must not cap streaming downloads)", c.DownloadClient.Timeout)
		}
		if c.HTTPClient.Timeout != 15*time.Second {
			t.Fatalf("HTTPClient.Timeout = %v, want 15s", c.HTTPClient.Timeout)
		}
		if c.HTTPClient.Jar == nil || c.DownloadClient.Jar == nil {
			t.Fatal("HTTPClient and DownloadClient must have non-nil cookie jar")
		}
		if c.HTTPClient.Jar != c.DownloadClient.Jar {
			t.Fatal("HTTPClient and DownloadClient must share the same cookie jar")
		}
		if !strings.Contains(c.UserAgent, "Mozilla/") {
			t.Fatalf("default UserAgent %q must look like a browser UA", c.UserAgent)
		}
	})

	t.Run("FailoverMirrors populated only for KnownMirrors", func(t *testing.T) {
		known := NewClient(DefaultMirror, 5*time.Second)
		if len(known.FailoverMirrors) != len(KnownMirrors)-1 {
			t.Fatalf("len(FailoverMirrors) = %d, want %d", len(known.FailoverMirrors), len(KnownMirrors)-1)
		}
		custom := NewClient("http://127.0.0.1:12345", 5*time.Second)
		if len(custom.FailoverMirrors) != 0 {
			t.Fatalf("custom mirror must not populate FailoverMirrors, got %v", custom.FailoverMirrors)
		}
	})

	t.Run("CheckMirror does not retry on 5xx", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		status := CheckMirror(context.Background(), srv.URL, 2*time.Second)
		if status.OK {
			t.Fatal("expected OK=false on 503")
		}
		if got := hits.Load(); got != 1 {
			t.Fatalf("CheckMirror made %d requests, want 1 (no retries)", got)
		}
	})

	t.Run("Download does not amplify /ads.php retries", func(t *testing.T) {
		var adsHits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/ads.php" {
				adsHits.Add(1)
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte("Could not connect to the database"))
				return
			}
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()

		c := NewClient(srv.URL, 5*time.Second)
		_, err := c.Download(context.Background(), "0123456789abcdef0123456789abcdef", DownloadOptions{
			OutputDir:    t.TempDir(),
			Retries:      1,
			RetryBase:    1 * time.Millisecond,
			FallbackIPFS: false,
		})
		if err == nil {
			t.Fatal("expected error on persistent /ads.php DB overload")
		}
		if got := adsHits.Load(); got != 2 {
			t.Fatalf("/ads.php hit %d times with Retries=1, want 2 (1 initial + 1 retry, no inner retry amplification)", got)
		}
	})

	t.Run("Download sends browser User-Agent and Referer header", func(t *testing.T) {
		payload := []byte("referer check payload")
		sum := md5.Sum(payload)
		md5Hex := hex.EncodeToString(sum[:])

		var gotUA, gotReferer string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/ads.php":
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte(`<a href="get.php?md5=` + md5Hex + `&key=K1">GET</a>`))
			case "/get.php":
				gotUA = r.Header.Get("User-Agent")
				gotReferer = r.Header.Get("Referer")
				w.Header().Set("Content-Disposition", `attachment; filename="test.pdf"`)
				_, _ = w.Write(payload)
			default:
				w.WriteHeader(http.StatusNotFound)
			}
		}))
		defer srv.Close()

		c := NewClient(srv.URL, 5*time.Second)
		_, err := c.Download(context.Background(), md5Hex, DownloadOptions{
			OutputDir: t.TempDir(),
			VerifyMD5: true,
		})
		if err != nil {
			t.Fatalf("Download failed: %v", err)
		}
		if !strings.Contains(gotUA, "Mozilla/") {
			t.Fatalf("User-Agent = %q, want browser UA", gotUA)
		}
		wantRef := srv.URL + "/ads.php?md5=" + md5Hex
		if gotReferer != wantRef {
			t.Fatalf("Referer = %q, want %q", gotReferer, wantRef)
		}
	})
}
