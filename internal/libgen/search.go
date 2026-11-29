package libgen

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
)

var (
	defaultColumns = []string{"t", "a", "s", "y", "p", "i"}
	defaultTopics  = []string{"l", "c", "f", "a", "m", "r", "s"}

	reMD5       = regexp.MustCompile(`(?i)\b([0-9a-f]{32})\b`)
	rePaginator = regexp.MustCompile(`new\s+Paginator\([^,]+,\s*(\d+),\s*(\d+),\s*(\d+)`)
	reIDParam   = regexp.MustCompile(`[?&]id=(\d+)`)
)

// NormalizeSort maps friendly CLI sort names to LibGen+ order parameter values.
func NormalizeSort(sortBy string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "":
		return "", nil
	case "id", "f_id":
		return "f_id", nil
	case "time", "added", "time_added":
		return "time_added", nil
	case "title":
		return "title", nil
	case "series":
		return "series", nil
	case "author":
		return "author", nil
	case "publisher":
		return "publisher", nil
	case "year":
		return "year", nil
	case "size", "filesize":
		return "filesize", nil
	case "ext", "extension":
		return "extension", nil
	default:
		return "", fmt.Errorf("invalid sort field %q (valid: id, time, title, series, author, publisher, year, size, ext)", sortBy)
	}
}

// BuildSearchURL constructs the /index.php query URL for the given options.
func (c *Client) BuildSearchURL(opts SearchOptions) (string, error) {
	query := strings.TrimSpace(opts.Query)
	if query == "" {
		return "", fmt.Errorf("search query cannot be empty")
	}

	cols := opts.Columns
	if len(cols) == 0 {
		cols = defaultColumns
	}
	topics := opts.Topics
	if len(topics) == 0 {
		topics = defaultTopics
	}
	perPage := opts.PerPage
	if perPage != 25 && perPage != 50 && perPage != 100 {
		perPage = 25
	}
	filesUns := opts.FilesUns
	if filesUns == "" {
		filesUns = "all"
	}
	page := opts.Page
	if page < 1 {
		page = 1
	}

	sortField, err := NormalizeSort(opts.SortBy)
	if err != nil {
		return "", err
	}

	vals := url.Values{}
	vals.Set("req", query)
	for _, col := range cols {
		vals.Add("columns[]", col)
	}
	vals.Add("objects[]", "f")
	for _, topic := range topics {
		vals.Add("topics[]", topic)
	}
	vals.Set("res", strconv.Itoa(perPage))
	vals.Set("filesuns", filesUns)
	vals.Set("curtab", "f")
	if sortField != "" {
		vals.Set("order", sortField)
		mode := strings.ToLower(strings.TrimSpace(opts.OrderMode))
		if mode != "asc" && mode != "desc" {
			mode = "desc"
		}
		vals.Set("ordermode", mode)
	}
	if opts.GoogleMode {
		vals.Set("gmode", "on")
	}
	if page > 1 {
		vals.Set("page", strconv.Itoa(page))
	}

	return c.BaseURL + "/index.php?" + vals.Encode(), nil
}

// Search queries /index.php and parses the results table and pagination info.
func (c *Client) Search(ctx context.Context, opts SearchOptions) (*SearchResult, error) {
	searchURL, err := c.BuildSearchURL(opts)
	if err != nil {
		return nil, err
	}

	body, usedBase, err := c.fetchHTMLWithFailoverBase(ctx, searchURL, true)
	if err != nil {
		return nil, err
	}

	res, err := ParseSearchHTML(body, usedBase)
	if err != nil {
		return nil, err
	}
	res.Query = strings.TrimSpace(opts.Query)
	if res.Page == 0 {
		if opts.Page > 0 {
			res.Page = opts.Page
		} else {
			res.Page = 1
		}
	}
	if res.PerPage == 0 {
		if opts.PerPage > 0 {
			res.PerPage = opts.PerPage
		} else {
			res.PerPage = 25
		}
	}
	return res, nil
}

// ParseSearchHTML parses a LibGen+ /index.php HTML document into structured results.
func ParseSearchHTML(htmlBody, baseURL string) (*SearchResult, error) {
	doc, err := html.Parse(strings.NewReader(htmlBody))
	if err != nil {
		return nil, fmt.Errorf("parsing search HTML: %w", err)
	}

	result := &SearchResult{
		Page:    1,
		PerPage: 25,
	}

	// Extract pagination from inline Paginator JS call.
	if m := rePaginator.FindStringSubmatch(htmlBody); len(m) == 4 {
		result.TotalPages, _ = strconv.Atoi(m[1])
		result.PerPage, _ = strconv.Atoi(m[2])
		result.Page, _ = strconv.Atoi(m[3])
	}

	// Extract total file count from the active Files tab badge.
	result.TotalResults = extractFilesTabCount(doc)

	// Locate #tablelibgen (or #tablelibgen1 as fallback).
	table := findElementByID(doc, "tablelibgen")
	if table == nil {
		table = findElementByID(doc, "tablelibgen1")
	}
	if table == nil {
		// Distinguish a valid empty LibGen+ search page from unexpected/changed HTML markup.
		if !looksLikeLibgenSearchPage(doc, htmlBody) {
			return nil, ErrUnexpectedLayout
		}
		return result, nil
	}

	tbody := findFirstTag(table, "tbody")
	if tbody == nil {
		tbody = table
	}

	baseClient := &Client{BaseURL: strings.TrimRight(baseURL, "/")}

	for tr := tbody.FirstChild; tr != nil; tr = tr.NextSibling {
		if tr.Type != html.ElementNode || tr.Data != "tr" {
			continue
		}
		cells := directChildElements(tr, "td")
		if len(cells) < 9 {
			continue
		}
		// If covers are enabled, the first column is a cover thumbnail; shift by 1.
		offset := 0
		if len(cells) >= 10 && findFirstTag(cells[0], "img") != nil {
			offset = 1
		}
		if len(cells) < offset+9 {
			continue
		}

		book := parseResultRow(cells[offset:offset+9], baseClient)
		if book.Title != "" || book.MD5 != "" {
			result.Books = append(result.Books, book)
		}
	}

	if result.TotalResults == 0 && len(result.Books) > 0 {
		result.TotalResults = len(result.Books)
	}
	if result.TotalPages == 0 && len(result.Books) > 0 {
		result.TotalPages = 1
	}

	return result, nil
}

func looksLikeLibgenSearchPage(doc *html.Node, htmlBody string) bool {
	if findElementByID(doc, "formlibgen") != nil {
		return true
	}
	if strings.Contains(htmlBody, "Library Genesis") || strings.Contains(htmlBody, "nav-tabs") {
		return true
	}
	return false
}

func extractFilesTabCount(doc *html.Node) int {
	var count int
	walkNodes(doc, func(n *html.Node) bool {
		if n.Type == html.ElementNode && n.Data == "ul" && hasClass(n, "nav-tabs") {
			walkNodes(n, func(a *html.Node) bool {
				if a.Type == html.ElementNode && a.Data == "a" {
					txt := cleanSpace(textContent(a))
					if strings.HasPrefix(txt, "Files") {
						if badge := findFirstClass(a, "badge"); badge != nil {
							if v, err := strconv.Atoi(cleanSpace(textContent(badge))); err == nil {
								count = v
								return false
							}
						}
					}
				}
				return true
			})
			return false
		}
		return true
	})
	return count
}

func parseResultRow(cells []*html.Node, c *Client) Book {
	var b Book

	// Cell 0: Title, Series, ISBN, EditionID, Topic/Type badges.
	parseTitleCell(cells[0], &b)

	// Cells 1..7: Author, Publisher, Year, Language, Pages, Size (+ FileID), Ext.
	b.Author = cleanSpace(textContent(cells[1]))
	b.Publisher = cleanSpace(textContent(cells[2]))
	b.Year = cleanSpace(textContent(cells[3]))
	b.Language = cleanSpace(textContent(cells[4]))
	b.Pages = cleanSpace(textContent(cells[5]))
	b.Size = cleanSpace(textContent(cells[6]))
	b.Extension = strings.ToLower(cleanSpace(textContent(cells[7])))

	if fileLink := findFirstTag(cells[6], "a"); fileLink != nil {
		if m := reIDParam.FindStringSubmatch(getAttr(fileLink, "href")); len(m) == 2 {
			b.FileID = m[1]
		}
	}

	// Cell 8: Mirrors & MD5.
	walkNodes(cells[8], func(n *html.Node) bool {
		if n.Type == html.ElementNode && n.Data == "a" {
			href := strings.TrimSpace(getAttr(n, "href"))
			if href == "" {
				return true
			}
			resolved := c.resolveURL(href)
			name := strings.TrimSpace(getAttr(n, "title"))
			if name == "" {
				name = cleanSpace(textContent(n))
			}
			b.Mirrors = append(b.Mirrors, MirrorLink{
				Name: name,
				URL:  resolved,
			})
			if b.DirectLink == "" && (strings.Contains(href, "ads.php") || strings.Contains(href, "get.php")) {
				b.DirectLink = resolved
			}
			if b.MD5 == "" {
				if m := reMD5.FindStringSubmatch(href); len(m) == 2 {
					b.MD5 = strings.ToLower(m[1])
				}
			}
		}
		return true
	})

	return b
}

func parseTitleCell(cell *html.Node, b *Book) {
	// Collect candidate elements in order.
	var boldText string
	var titleText string
	var isbnText string

	// Inspect direct children to distinguish <b>Series</b><br><a href="edition.php?id=...">Title</a>.
	for child := cell.FirstChild; child != nil; child = child.NextSibling {
		if child.Type != html.ElementNode {
			continue
		}
		switch child.Data {
		case "b":
			if boldText == "" {
				boldText = cleanSpace(textContent(child))
				// Also extract EditionID if an edition link lives inside <b>.
				walkNodes(child, func(n *html.Node) bool {
					if n.Type == html.ElementNode && n.Data == "a" && b.EditionID == "" {
						href := getAttr(n, "href")
						if strings.Contains(href, "edition.php") {
							if m := reIDParam.FindStringSubmatch(href); len(m) == 2 {
								b.EditionID = m[1]
							}
						}
					}
					return true
				})
			}
		case "a":
			href := getAttr(child, "href")
			if strings.Contains(href, "edition.php") && b.EditionID == "" {
				if m := reIDParam.FindStringSubmatch(href); len(m) == 2 {
					b.EditionID = m[1]
				}
			}
			// Check if this anchor holds the green ISBN text.
			if font := findFirstTag(child, "font"); font != nil && strings.EqualFold(getAttr(font, "color"), "green") {
				if isbnText == "" {
					isbnText = cleanSpace(textContent(font))
				}
				continue
			}
			if titleText == "" && strings.Contains(href, "edition.php") {
				titleText = cleanSpace(textContent(child))
			}
		case "font":
			if strings.EqualFold(getAttr(child, "color"), "green") && isbnText == "" {
				isbnText = cleanSpace(textContent(child))
			}
		}
	}

	// Also check anywhere inside cell for badges and green ISBN font (in case of odd nesting).
	walkNodes(cell, func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return true
		}
		if n.Data == "font" && strings.EqualFold(getAttr(n, "color"), "green") && isbnText == "" {
			isbnText = cleanSpace(textContent(n))
		}
		if n.Data == "span" && hasClass(n, "badge") {
			if hasClass(n, "badge-primary") && b.Type == "" {
				if a := findFirstTag(n, "a"); a != nil {
					if t := strings.TrimSpace(getAttr(a, "title")); t != "" {
						b.Type = t
					} else {
						b.Type = cleanSpace(textContent(a))
					}
				} else {
					b.Type = cleanSpace(textContent(n))
				}
			} else if hasClass(n, "badge-secondary") && b.Topic == "" {
				raw := cleanSpace(textContent(n))
				if fields := strings.Fields(raw); len(fields) > 0 {
					b.Topic = fields[0]
				}
			}
		}
		return true
	})

	if titleText != "" {
		b.Title = titleText
		if boldText != "" && !strings.EqualFold(boldText, titleText) {
			b.Series = boldText
		}
	} else if boldText != "" {
		b.Title = boldText
	} else {
		// Last-resort fallback: first non-badge anchor text or stripped cell text.
		if a := findFirstTag(cell, "a"); a != nil {
			b.Title = cleanSpace(textContent(a))
		}
	}
	b.ISBN = isbnText
}
