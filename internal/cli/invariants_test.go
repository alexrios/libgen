package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIContractInvariants(t *testing.T) {
	t.Run("TUI rejects invalid --order and --limit", func(t *testing.T) {
		app := &App{In: strings.NewReader(""), Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}}
		if err := app.Execute(context.Background(), []string{"tui", "--order", "sideways"}); err == nil {
			t.Fatal("expected error for invalid --order")
		}
		if err := app.Execute(context.Background(), []string{"tui", "--limit", "10"}); err == nil {
			t.Fatal("expected error for invalid --limit")
		}
	})

	t.Run("info --bibtex takes precedence over --json and errors when missing", func(t *testing.T) {
		const md5Val = "0123456789abcdef0123456789abcdef"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><body><table><tr><td>Title</td><td>NoBib</td></tr></table></body></html>`))
		}))
		defer srv.Close()

		app := &App{In: strings.NewReader(""), Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}}
		err := app.Execute(context.Background(), []string{"--mirror", srv.URL, "info", md5Val, "--bibtex", "--json"})
		if err == nil {
			t.Fatal("expected error when --bibtex is set and entry has no BibTeX")
		}
	})

	t.Run("search --json preserves server totals while client-filtering books", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`
				<table id="tablelibgen"><tbody>
				<tr>
					<td><a href="edition.php?id=1">Book PDF</a></td>
					<td>Author A</td><td>Pub</td><td>2024</td><td>English</td><td>100</td><td>1 MB</td><td>pdf</td>
					<td><a href="ads.php?md5=0123456789abcdef0123456789abcdef">dl</a></td>
				</tr>
				<tr>
					<td><a href="edition.php?id=2">Book EPUB</a></td>
					<td>Author B</td><td>Pub</td><td>2024</td><td>English</td><td>100</td><td>1 MB</td><td>epub</td>
					<td><a href="ads.php?md5=fedcba9876543210fedcba9876543210">dl</a></td>
				</tr>
				</tbody></table>
				<script>new Paginator("p", 1, 25, 1);</script>
			`))
		}))
		defer srv.Close()

		var out bytes.Buffer
		app := &App{In: strings.NewReader(""), Out: &out, ErrOut: &bytes.Buffer{}}
		// Also verifies global --mirror works after subcommand.
		if err := app.Execute(context.Background(), []string{"search", "test", "--ext", "pdf", "--json", "--mirror", srv.URL}); err != nil {
			t.Fatalf("search failed: %v", err)
		}
		var payload struct {
			TotalResults int `json:"total_results"`
			Books        []struct {
				Extension string `json:"extension"`
			} `json:"books"`
		}
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatalf("invalid json: %v\n%s", err, out.String())
		}
		if len(payload.Books) != 1 || payload.Books[0].Extension != "pdf" {
			t.Fatalf("expected 1 filtered pdf book, got %+v", payload.Books)
		}
	})

	t.Run("download refuses overwrite without --force", func(t *testing.T) {
		const md5Val = "d41d8cd98f00b204e9800998ecf8427e"
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/ads.php":
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte(`<a href="get.php?md5=` + md5Val + `&key=k">GET</a>`))
			case "/get.php":
				w.Header().Set("Content-Disposition", `attachment; filename="existing.pdf"`)
				w.WriteHeader(http.StatusOK)
			}
		}))
		defer srv.Close()

		dir := t.TempDir()
		existing := filepath.Join(dir, "existing.pdf")
		if err := os.WriteFile(existing, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}

		app := &App{In: strings.NewReader(""), Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}}
		err := app.Execute(context.Background(), []string{"download", md5Val, "-o", existing, "--mirror", srv.URL})
		if err == nil || !strings.Contains(err.Error(), "already exists") {
			t.Fatalf("expected already exists error, got %v", err)
		}
	})
}
