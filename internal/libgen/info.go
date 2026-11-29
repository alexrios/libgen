package libgen

import (
	"context"
	"fmt"
	"strings"

	"golang.org/x/net/html"
)

// GetInfo retrieves detailed book/file metadata, BibTeX, hashes, and mirrors for an MD5.
func (c *Client) GetInfo(ctx context.Context, md5 string) (*BookInfo, error) {
	md5, err := NormalizeMD5(md5)
	if err != nil {
		return nil, err
	}

	info := &BookInfo{
		MD5:    md5,
		Hashes: make(map[string]string),
	}

	// Fetch /ads.php?md5=... for bibliographic fields, BibTeX, cover, and direct GET URL.
	adsURL := fmt.Sprintf("%s/ads.php?md5=%s", c.BaseURL, md5)
	if adsHTML, usedBase, err := c.fetchHTMLWithFailoverBase(ctx, adsURL, true); err == nil {
		parseAdsHTML(adsHTML, &Client{BaseURL: usedBase}, info)
	}

	// Fetch /file.php?md5=... for file-level metadata, hashes, and full mirror list.
	fileURL := fmt.Sprintf("%s/file.php?md5=%s", c.BaseURL, md5)
	fileHTML, usedBase, fileErr := c.fetchHTMLWithFailoverBase(ctx, fileURL, true)
	if fileErr == nil {
		parseFileHTML(fileHTML, &Client{BaseURL: usedBase}, info)
	}

	if info.Title == "" && info.FileName == "" && info.DownloadURL == "" && fileErr != nil {
		return nil, fmt.Errorf("failed to fetch info for %s: %w", md5, fileErr)
	}

	return info, nil
}

// ParseAdsDownloadURL extracts the direct get.php?md5=...&key=... URL from /ads.php HTML.
func ParseAdsDownloadURL(adsHTML, baseURL string) (string, error) {
	doc, err := html.Parse(strings.NewReader(adsHTML))
	if err != nil {
		return "", fmt.Errorf("parsing ads HTML: %w", err)
	}

	c := &Client{BaseURL: strings.TrimRight(baseURL, "/")}
	var foundWithKey string
	var foundAny string

	walkNodes(doc, func(n *html.Node) bool {
		if n.Type == html.ElementNode && n.Data == "a" {
			href := strings.TrimSpace(getAttr(n, "href"))
			lower := strings.ToLower(href)
			if strings.Contains(lower, "get.php") {
				resolved := c.resolveURL(href)
				if strings.Contains(lower, "key=") {
					foundWithKey = resolved
					return false
				}
				if foundAny == "" {
					foundAny = resolved
				}
			}
		}
		return true
	})

	if foundWithKey != "" {
		return foundWithKey, nil
	}
	if foundAny != "" {
		return foundAny, nil
	}
	return "", fmt.Errorf("could not find download link (get.php) on ads page")
}

func parseAdsHTML(adsHTML string, c *Client, info *BookInfo) {
	doc, err := html.Parse(strings.NewReader(adsHTML))
	if err != nil {
		return
	}

	if dlURL, err := ParseAdsDownloadURL(adsHTML, c.BaseURL); err == nil {
		info.DownloadURL = dlURL
	}

	// Extract BibTeX from <textarea id="bibtext">.
	if bib := findElementByID(doc, "bibtext"); bib != nil {
		info.BibTeX = strings.TrimSpace(textContent(bib))
	}

	// Extract cover image & metadata lines from #main table.
	mainTable := findElementByID(doc, "main")
	if mainTable == nil {
		mainTable = doc
	}

	walkNodes(mainTable, func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return true
		}
		if n.Data == "img" && info.CoverURL == "" {
			src := strings.TrimSpace(getAttr(n, "src"))
			if strings.Contains(src, "/covers/") {
				info.CoverURL = c.resolveURL(src)
			}
		}
		if n.Data == "td" {
			lines := extractTextLines(n)
			for _, line := range lines {
				key, val, ok := strings.Cut(line, ":")
				if !ok {
					continue
				}
				val = strings.TrimSpace(val)
				if val == "" {
					continue
				}
				switch strings.ToLower(strings.TrimSpace(key)) {
				case "title":
					if info.Title == "" {
						info.Title = val
					}
				case "series":
					if info.Series == "" {
						info.Series = val
					}
				case "author(s)", "author":
					if info.Author == "" {
						info.Author = val
					}
				case "publisher":
					if info.Publisher == "" {
						info.Publisher = val
					}
				case "year":
					if info.Year == "" {
						info.Year = val
					}
				case "isbn":
					if info.ISBN == "" {
						info.ISBN = val
					}
				}
			}
		}
		return true
	})
}

func parseFileHTML(fileHTML string, c *Client, info *BookInfo) {
	doc, err := html.Parse(strings.NewReader(fileHTML))
	if err != nil {
		return
	}

	seenMirrors := make(map[string]bool)

	walkNodes(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode {
			return true
		}
		if n.Data == "img" && info.CoverURL == "" {
			src := strings.TrimSpace(getAttr(n, "src"))
			if strings.Contains(src, "/covers/") {
				info.CoverURL = c.resolveURL(src)
			}
		}
		// Extract <strong>Label:</strong> Value pairs.
		if n.Data == "strong" {
			label := strings.TrimRight(cleanSpace(textContent(n)), ":")
			val := nextSiblingValue(n)
			if val == "" {
				return true
			}
			switch strings.ToLower(label) {
			case "file id":
				if info.FileID == "" {
					info.FileID = val
				}
			case "filesize":
				info.FileSize = val
			case "extension":
				info.Extension = strings.ToLower(val)
			case "file name":
				info.FileName = val
			case "topic":
				info.Topic = val
			case "ocr":
				info.OCR = val
			case "md5", "sha1", "sha256", "tth", "crc32", "edonkey", "aich":
				info.Hashes[strings.ToUpper(label)] = val
			}
		}
		// Extract mirror badges inside the Mirrors section.
		if n.Data == "a" && findFirstClass(n, "badge") != nil {
			href := strings.TrimSpace(getAttr(n, "href"))
			if href == "" {
				return true
			}
			resolved := href
			if !strings.HasPrefix(href, "magnet:") && !strings.HasPrefix(href, "ed2k:") {
				resolved = c.resolveURL(href)
			}
			if seenMirrors[resolved] {
				return true
			}
			seenMirrors[resolved] = true
			name := cleanSpace(textContent(n))
			if name == "" {
				name = strings.TrimSpace(getAttr(n, "title"))
			}
			info.Mirrors = append(info.Mirrors, MirrorLink{Name: name, URL: resolved})
		}
		return true
	})
}

func nextSiblingValue(strong *html.Node) string {
	// Sometimes <strong>Label:</strong> is wrapped inside <label>...</label>Value
	start := strong.NextSibling
	if start == nil && strong.Parent != nil && strong.Parent.Data == "label" {
		start = strong.Parent.NextSibling
	}
	var parts []string
	for cur := start; cur != nil; cur = cur.NextSibling {
		if cur.Type == html.ElementNode && (cur.Data == "p" || cur.Data == "br" || cur.Data == "div" || cur.Data == "strong" || cur.Data == "label") {
			break
		}
		if t := cleanSpace(textContent(cur)); t != "" {
			parts = append(parts, t)
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}
