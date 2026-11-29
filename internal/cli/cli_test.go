package cli

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alexrios/libgen/internal/libgen"
)

func TestReorderFlags(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.Bool("i", false, "")
	fs.String("ext", "", "")
	fs.Int("page", 1, "")

	in := []string{"moby", "dick", "--ext", "pdf,epub", "-i", "--page=2"}
	got := reorderFlags(fs, in)
	want := []string{"--ext", "pdf,epub", "-i", "--page=2", "moby", "dick"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reorderFlags = %v, want %v", got, want)
	}
}

func TestParseTopicsAndColumns(t *testing.T) {
	topics, err := parseTopics("books,fiction,a,l")
	if err != nil {
		t.Fatalf("parseTopics error: %v", err)
	}
	wantTopics := []string{"l", "f", "a"}
	if !reflect.DeepEqual(topics, wantTopics) {
		t.Errorf("topics = %v, want %v", topics, wantTopics)
	}

	cols, err := parseColumns("title,author,isbn")
	if err != nil {
		t.Fatalf("parseColumns error: %v", err)
	}
	wantCols := []string{"t", "a", "i"}
	if !reflect.DeepEqual(cols, wantCols) {
		t.Errorf("cols = %v, want %v", cols, wantCols)
	}
}

func TestCLISearchDownloadAndInfoCommands(t *testing.T) {
	payload := []byte("cli integration test book content")
	sum := md5.Sum(payload)
	md5Hex := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body>
				<table id="tablelibgen"><tbody><tr>
					<td><a href="edition.php?id=1">Test Book</a></td>
					<td>Jane Doe</td><td>Press</td><td>2024</td><td>English</td><td>100</td>
					<td><a href="/file.php?id=9">1 MB</a></td><td>epub</td>
					<td><a title="libgen" href="/ads.php?md5=` + md5Hex + `">1</a></td>
				</tr></tbody></table>
			</body></html>`))
		case "/ads.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body><table id="main">
				<tr><td><a href="get.php?md5=` + md5Hex + `&key=K1">GET</a></td></tr>
				<tr><td>Title: Test Book<br>Author(s): Jane Doe<br></td></tr>
				<tr><td><textarea id="bibtext">@book{test, title={Test Book}}</textarea></td></tr>
			</table></body></html>`))
		case "/file.php":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<html><body><p><strong>Extension:</strong> epub</p></body></html>`))
		case "/get.php":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="Test Book.epub"`)
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	run := func(args ...string) (string, string, error) {
		var out, errOut bytes.Buffer
		app := &App{In: strings.NewReader(""), Out: &out, ErrOut: &errOut}
		err := app.Execute(context.Background(), args)
		return out.String(), errOut.String(), err
	}

	// 1. search --json
	out, _, err := run("--mirror", srv.URL, "search", "Test Book", "--json")
	if err != nil {
		t.Fatalf("search --json failed: %v", err)
	}
	var sr libgen.SearchResult
	if err := json.Unmarshal([]byte(out), &sr); err != nil || len(sr.Books) != 1 || sr.Books[0].MD5 != md5Hex {
		t.Fatalf("unexpected search JSON: err=%v out=%s", err, out)
	}

	// 2. info --bibtex
	out, _, err = run("--mirror", srv.URL, "info", md5Hex, "--bibtex")
	if err != nil || !strings.Contains(out, "@book{test") {
		t.Fatalf("info --bibtex failed: err=%v out=%q", err, out)
	}

	// 3. download into directory
	dlDir := filepath.Join(t.TempDir(), "Books")
	if err := os.MkdirAll(dlDir, 0o755); err != nil {
		t.Fatal(err)
	}
	out, _, err = run("--mirror", srv.URL, "download", md5Hex, "-o", dlDir)
	if err != nil || !strings.Contains(out, "MD5 verified") {
		t.Fatalf("download failed: err=%v out=%q", err, out)
	}

	// 4. version & tui --help
	out, _, err = run("--version")
	if err != nil || !strings.Contains(out, "libgen ") {
		t.Fatalf("--version failed: err=%v out=%q", err, out)
	}
	_, errOut, err := run("tui", "--help")
	if err != nil || !strings.Contains(errOut, "Usage: libgen tui") {
		t.Fatalf("tui --help failed: err=%v errOut=%q", err, errOut)
	}
}
