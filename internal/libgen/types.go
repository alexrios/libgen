package libgen

// KnownMirrors lists official LibGen+ domains announced on libgen.li.
var KnownMirrors = []string{
	"https://libgen.li",
	"https://libgen.la",
	"https://libgen.bz",
	"https://libgen.gl",
	"https://libgen.vg",
}

// DefaultMirror is the primary LibGen+ host.
const DefaultMirror = "https://libgen.li"

// SearchOptions controls query parameters sent to /index.php.
type SearchOptions struct {
	Query      string
	Columns    []string // t, a, s, y, p, i
	Topics     []string // l, c, f, a, m, r, s
	Page       int
	PerPage    int    // 25, 50, 100
	SortBy     string // f_id, time_added, title, series, author, publisher, year, filesize, extension
	OrderMode  string // asc, desc
	FilesUns   string // all, sort, unsort
	GoogleMode bool
}

// MirrorLink represents a download mirror listed for a file.
type MirrorLink struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Book represents a single file row from a search results table.
type Book struct {
	FileID     string       `json:"file_id,omitempty"`
	EditionID  string       `json:"edition_id,omitempty"`
	MD5        string       `json:"md5"`
	Title      string       `json:"title"`
	Series     string       `json:"series,omitempty"`
	Author     string       `json:"author,omitempty"`
	Publisher  string       `json:"publisher,omitempty"`
	Year       string       `json:"year,omitempty"`
	Language   string       `json:"language,omitempty"`
	Pages      string       `json:"pages,omitempty"`
	Size       string       `json:"size,omitempty"`
	Extension  string       `json:"extension,omitempty"`
	ISBN       string       `json:"isbn,omitempty"`
	Topic      string       `json:"topic,omitempty"`
	Type       string       `json:"type,omitempty"`
	Mirrors    []MirrorLink `json:"mirrors,omitempty"`
	DirectLink string       `json:"direct_link,omitempty"` // Relative or absolute link from mirror 1 (ads.php or get.php)
}

// SearchResult holds a single page of search results and pagination metadata.
type SearchResult struct {
	Query        string `json:"query"`
	Page         int    `json:"page"`
	PerPage      int    `json:"per_page"`
	TotalPages   int    `json:"total_pages"`
	TotalResults int    `json:"total_results"`
	Books        []Book `json:"books"`
}

// BookInfo aggregates detailed metadata from /ads.php and /file.php.
type BookInfo struct {
	MD5         string            `json:"md5"`
	FileID      string            `json:"file_id,omitempty"`
	Title       string            `json:"title,omitempty"`
	Series      string            `json:"series,omitempty"`
	Author      string            `json:"author,omitempty"`
	Publisher   string            `json:"publisher,omitempty"`
	Year        string            `json:"year,omitempty"`
	ISBN        string            `json:"isbn,omitempty"`
	FileName    string            `json:"file_name,omitempty"`
	FileSize    string            `json:"file_size,omitempty"`
	Extension   string            `json:"extension,omitempty"`
	Topic       string            `json:"topic,omitempty"`
	OCR         string            `json:"ocr,omitempty"`
	CoverURL    string            `json:"cover_url,omitempty"`
	DownloadURL string            `json:"download_url,omitempty"`
	BibTeX      string            `json:"bibtex,omitempty"`
	Hashes      map[string]string `json:"hashes,omitempty"`
	Mirrors     []MirrorLink      `json:"mirrors,omitempty"`
}

// DownloadResult describes a completed file download.
type DownloadResult struct {
	Path          string
	FileName      string
	BytesWritten  int64
	TotalBytes    int64
	ActualMD5     string
	ExpectedMD5   string
	MD5Verified   bool
	ResolvedURL   string
}

// ProgressFunc is called periodically during download with bytes downloaded and total bytes (-1 if unknown).
type ProgressFunc func(downloaded, total int64)
