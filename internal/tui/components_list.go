package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/alexrios/libgen/internal/libgen"
)

// renderResultsPane renders the Results list/table pane (or welcome/loading/error/empty states).
func renderResultsPane(m Model, w, h int, focused bool) string {
	t := m.Theme

	borderColor := t.Palette.Border
	titleColor := t.Palette.Muted
	prefix := ""
	if focused {
		borderColor = t.Palette.FocusBorder
		titleColor = t.Palette.Accent
		if t.NoColor {
			prefix = "[ACTIVE] "
		} else {
			prefix = "▸ "
		}
	}

	title := prefix + "Results"
	if m.Searching {
		title += " " + spinnerGlyph(m)
	} else if m.Result != nil {
		if len(m.VisibleBooks) != len(m.Result.Books) {
			title += fmt.Sprintf(" (%d/%d filtered)", len(m.VisibleBooks), len(m.Result.Books))
		} else if m.Result.TotalResults > 0 {
			title += fmt.Sprintf(" (%d / %s)", len(m.VisibleBooks), formatIntComma(m.Result.TotalResults))
		} else {
			title += fmt.Sprintf(" (%d)", len(m.VisibleBooks))
		}
	}

	rightTitle := buildResultsRightTitle(m)

	innerW := w - 2
	innerH := h - 2
	if innerW < 4 || innerH < 1 {
		return renderTitledBox(title, rightTitle, "", w, h, borderColor, titleColor, t.NoColor, false, t.Palette.Surface)
	}

	var content string
	switch {
	case m.Searching && len(m.VisibleBooks) == 0:
		content = renderResultsLoading(m, innerW, innerH)
	case m.SearchErr != "" && len(m.VisibleBooks) == 0:
		content = renderResultsError(m, innerW, innerH)
	case m.Query == "" && m.Result == nil:
		content = renderWelcomeState(m, innerW, innerH)
	case len(m.VisibleBooks) == 0:
		content = renderNoResultsState(m, innerW, innerH)
	default:
		content = renderResultsTable(m, innerW, innerH, focused)
	}

	return renderTitledBox(title, rightTitle, content, w, h, borderColor, titleColor, t.NoColor, false, t.Palette.Surface)
}

func buildResultsRightTitle(m Model) string {
	var parts []string
	if m.Result != nil && (len(m.Result.Books) > 0 || m.Result.TotalPages > 0) {
		p := m.Result.Page
		if p <= 0 {
			p = 1
		}
		tp := m.Result.TotalPages
		if tp <= 0 {
			tp = 1
		}
		parts = append(parts, fmt.Sprintf("p.%d/%d", p, tp))
	}
	if !m.IsSplit() {
		parts = append(parts, "[Results] / Details")
	}
	return strings.Join(parts, " · ")
}

func renderWelcomeState(m Model, w, h int) string {
	t := m.Theme

	var lines []string

	// Title block
	heading := "◈ LibGen+ Terminal Explorer"
	if !t.NoColor {
		heading = lipgloss.NewStyle().Foreground(t.Palette.Accent).Bold(true).Render(heading)
	}
	lines = append(lines, centerLine(heading, w))

	if h >= 12 {
		sub := "Search, inspect BibTeX & download with IPFS fallback"
		if lipgloss.Width(sub) <= w-2 {
			if !t.NoColor {
				sub = t.Muted.Render(sub)
			}
			lines = append(lines, centerLine(sub, w))
		} else {
			for _, wl := range wrapText(sub, max(12, w-4)) {
				if !t.NoColor {
					wl = t.Muted.Render(wl)
				}
				lines = append(lines, centerLine(wl, w))
			}
		}
		lines = append(lines, "")
	}

	// Quick tips row
	tips := renderInlineKeyCue(t, "/", "Search") + "   " +
		renderInlineKeyCue(t, "m", "Mirrors") + "   " +
		renderInlineKeyCue(t, "f", "Filters") + "   " +
		renderInlineKeyCue(t, "?", "Shortcuts")
	if lipgloss.Width(tips) > w-2 {
		tips = renderInlineKeyCue(t, "/", "Search") + "  " +
			renderInlineKeyCue(t, "m", "Mirrors") + "  " +
			renderInlineKeyCue(t, "?", "Help")
	}
	lines = append(lines, centerLine(truncateStyled(tips, w), w))

	// Divider + sample queries
	if h >= 9 && len(m.SampleQueries) > 0 {
		lines = append(lines, "")
		divW := min(w-6, 48)
		if divW > 8 {
			div := repeatStr("─", divW)
			if !t.NoColor {
				div = lipgloss.NewStyle().Foreground(t.Palette.Border).Render(div)
			}
			lines = append(lines, centerLine(div, w))
		}

		hdr := "Quick-Start Public Domain Queries"
		if !t.NoColor {
			hdr = t.Title.Render(hdr)
		}
		lines = append(lines, centerLine(truncateStyled(hdr, w), w))
		if h >= 14 {
			lines = append(lines, "")
		}

		cardW := min(w-1, 65)
		leftPad := max(1, (w-cardW)/2)
		if leftPad+cardW > w {
			cardW = max(1, w-leftPad)
		}
		pad := repeatStr(" ", leftPad)

		for _, sq := range m.SampleQueries {
			if len(lines) >= h {
				break
			}
			keyBadge := "[" + sq.Key + "]"
			if !t.NoColor {
				keyBadge = lipgloss.NewStyle().Foreground(t.Palette.Primary).Bold(true).Render(keyBadge)
			}
			qStyle := lipgloss.NewStyle()
			if !t.NoColor {
				qStyle = lipgloss.NewStyle().Foreground(t.Palette.Text).Bold(true)
			}
			qStr := qStyle.Render(sq.Query)

			row := keyBadge + " " + qStr
			rem := cardW - lipgloss.Width(row) - 3
			if rem >= 10 && sq.Hint != "" {
				hint := truncatePlain(sq.Hint, rem)
				if !t.NoColor {
					hint = t.Muted.Render("— " + hint)
				} else {
					hint = "- " + hint
				}
				row += " " + hint
			}
			lines = append(lines, pad+truncateStyled(row, cardW))
		}
	}

	return verticallyCenter(lines, w, h)
}

func renderResultsLoading(m Model, w, h int) string {
	t := m.Theme
	spin := spinnerGlyph(m)
	if !t.NoColor {
		spin = lipgloss.NewStyle().Foreground(t.Palette.Accent).Bold(true).Render(spin)
	}

	host := shortMirrorHost(m.ActiveMirror)
	if host == "" {
		host = "mirror"
	}
	msg := fmt.Sprintf("Searching \"%s\" on %s…", truncatePlain(m.Query, max(10, w-26)), host)
	if !t.NoColor {
		msg = t.Title.Render(msg)
	}

	var lines []string
	lines = append(lines, centerLine(spin+" "+msg, w))
	lines = append(lines, "")

	// Subtle Limoni skeleton rows so the loading state feels crisp and structured.
	skelCount := min(5, max(0, h-6))
	barW := min(w-8, 56)
	if barW >= 16 && skelCount > 0 {
		skelStyle := lipgloss.NewStyle()
		if !t.NoColor {
			skelStyle = lipgloss.NewStyle().Foreground(t.Palette.Border)
		}
		widths := []int{barW, (barW * 82) / 100, (barW * 91) / 100, (barW * 74) / 100, (barW * 86) / 100}
		for i := 0; i < skelCount; i++ {
			sw := widths[i%len(widths)]
			row := skelStyle.Render(repeatStr("░", sw))
			lines = append(lines, centerLine(row, w))
		}
		lines = append(lines, "")
	}

	hint := renderInlineKeyCue(t, "Esc", "cancel") + "   " + renderInlineKeyCue(t, "m", "switch mirror")
	lines = append(lines, centerLine(truncateStyled(hint, w), w))

	return verticallyCenter(lines, w, h)
}

func renderResultsError(m Model, w, h int) string {
	t := m.Theme
	var lines []string

	hdr := "✕ Search Failed"
	if !t.NoColor {
		hdr = t.Error.Render(hdr)
	}
	lines = append(lines, centerLine(hdr, w))
	lines = append(lines, "")

	errWrapW := min(w-6, 62)
	if errWrapW < 12 {
		errWrapW = max(4, w-2)
	}
	for _, wl := range wrapText(m.SearchErr, errWrapW) {
		if !t.NoColor {
			wl = lipgloss.NewStyle().Foreground(t.Palette.Text).Render(wl)
		}
		lines = append(lines, centerLine(wl, w))
	}

	lines = append(lines, "")
	cues := renderInlineKeyCue(t, "r", "Retry") + "   " +
		renderInlineKeyCue(t, "m", "Switch Mirror") + "   " +
		renderInlineKeyCue(t, "/", "New Search")
	lines = append(lines, centerLine(truncateStyled(cues, w), w))

	return verticallyCenter(lines, w, h)
}

func renderNoResultsState(m Model, w, h int) string {
	t := m.Theme
	var lines []string

	if m.Result != nil && len(m.Result.Books) > 0 {
		hdr := fmt.Sprintf("0 of %d books match active filters", len(m.Result.Books))
		if !t.NoColor {
			hdr = t.Warning.Render("⚠ " + hdr)
		}
		lines = append(lines, centerLine(truncateStyled(hdr, w), w))
		lines = append(lines, "")

		sub := "Client-side extension or language filters hid all rows on this page."
		if !t.NoColor {
			sub = t.Muted.Render(truncatePlain(sub, w-4))
		} else {
			sub = truncatePlain(sub, w-4)
		}
		lines = append(lines, centerLine(sub, w))
		lines = append(lines, "")

		cues := renderInlineKeyCue(t, "c", "Clear Filters") + "   " + renderInlineKeyCue(t, "f", "Edit Filters")
		lines = append(lines, centerLine(truncateStyled(cues, w), w))
	} else {
		hdr := fmt.Sprintf("No books found for \"%s\"", truncatePlain(m.Query, max(8, w-24)))
		if !t.NoColor {
			hdr = t.Title.Render(hdr)
		}
		lines = append(lines, centerLine(truncateStyled(hdr, w), w))
		lines = append(lines, "")

		sub := "Try shorter keywords, different topics, or another mirror."
		if !t.NoColor {
			sub = t.Muted.Render(truncatePlain(sub, w-4))
		} else {
			sub = truncatePlain(sub, w-4)
		}
		lines = append(lines, centerLine(sub, w))
		lines = append(lines, "")

		cues := renderInlineKeyCue(t, "/", "Search") + "   " +
			renderInlineKeyCue(t, "f", "Filters") + "   " +
			renderInlineKeyCue(t, "m", "Mirrors")
		lines = append(lines, centerLine(truncateStyled(cues, w), w))
	}

	return verticallyCenter(lines, w, h)
}

type resultsColSpec struct {
	showNum    bool
	showAuthor bool
	showYear   bool
	showSize   bool
	showLang   bool
	numW       int
	titleW     int
	authorW    int
	yearW      int
	extW       int
	sizeW      int
	langW      int
}

func computeResultsColumns(innerW int) resultsColSpec {
	// Prefix is always 2 cells ("▸ " or "  ").
	avail := innerW - 2
	if avail < 12 {
		return resultsColSpec{titleW: max(4, avail), extW: 0}
	}

	// Wide table: #, Title, Author, Year, Ext, Size, Lang (triggered only when results pane is truly wide)
	if innerW >= 86 {
		c := resultsColSpec{
			showNum:    true,
			showAuthor: true,
			showYear:   true,
			showSize:   true,
			showLang:   true,
			numW:       3,
			yearW:      4,
			extW:       6,
			sizeW:      8,
			langW:      8,
		}
		// 6 gaps of 1 space between 7 columns
		fixed := c.numW + c.yearW + c.extW + c.sizeW + c.langW + 6
		rem := avail - fixed
		c.authorW = max(12, min(22, (rem*30)/100))
		c.titleW = max(12, rem-c.authorW)
		return c
	}

	// Standard/Narrow table: Title, Author, Year, Ext, Size
	if innerW >= 50 {
		c := resultsColSpec{
			showAuthor: true,
			showYear:   true,
			showSize:   true,
			yearW:      4,
			extW:       6,
			sizeW:      8,
		}
		// 4 gaps of 1 space between 5 columns
		fixed := c.yearW + c.extW + c.sizeW + 4
		rem := avail - fixed
		c.authorW = max(10, min(18, (rem*30)/100))
		c.titleW = max(10, rem-c.authorW)
		return c
	}

	// Compact table: Title + Ext
	c := resultsColSpec{extW: 6}
	c.titleW = max(4, avail-c.extW-1)
	return c
}

func renderResultsTable(m Model, w, h int, focused bool) string {
	t := m.Theme
	cols := computeResultsColumns(w)

	// Header row (exact 1 line so rows == h - 1 == ListViewportHeight()).
	hdrLine := renderResultsHeaderRow(t, cols, w)

	rowsAvail := h - 1
	if rowsAvail < 1 {
		return hdrLine
	}

	// Safe scroll window around ListOffset/Cursor.
	offset := m.ListOffset
	if offset < 0 {
		offset = 0
	}
	if m.Cursor < offset {
		offset = m.Cursor
	}
	if m.Cursor >= offset+rowsAvail {
		offset = m.Cursor - rowsAvail + 1
	}
	if maxOff := len(m.VisibleBooks) - rowsAvail; maxOff >= 0 && offset > maxOff {
		offset = maxOff
	}
	if offset < 0 {
		offset = 0
	}

	lines := make([]string, 0, h)
	lines = append(lines, hdrLine)

	pageNum := 1
	perPage := 25
	if m.Result != nil {
		if m.Result.Page > 0 {
			pageNum = m.Result.Page
		}
		if m.Result.PerPage > 0 {
			perPage = m.Result.PerPage
		}
	}
	baseIdx := (pageNum - 1) * perPage

	for i := 0; i < rowsAvail; i++ {
		idx := offset + i
		if idx >= len(m.VisibleBooks) {
			lines = append(lines, repeatStr(" ", w))
			continue
		}
		book := m.VisibleBooks[idx]
		selected := idx == m.Cursor
		rowNum := baseIdx + idx + 1
		lines = append(lines, renderBookRow(t, cols, book, rowNum, selected, focused, w))
	}

	return strings.Join(lines, "\n")
}

func renderResultsHeaderRow(t Theme, c resultsColSpec, w int) string {
	var cells []string
	if c.showNum {
		cells = append(cells, padLeft("#", c.numW))
	}
	cells = append(cells, padRight("TITLE", c.titleW))
	if c.showAuthor {
		cells = append(cells, padRight("AUTHOR", c.authorW))
	}
	if c.showYear {
		cells = append(cells, padLeft("YEAR", c.yearW))
	}
	if c.extW > 0 {
		extHdr := " EXT"
		if t.NoColor {
			extHdr = "EXT"
		}
		cells = append(cells, padRight(extHdr, c.extW))
	}
	if c.showSize {
		cells = append(cells, padLeft("SIZE", c.sizeW))
	}
	if c.showLang {
		cells = append(cells, padRight("LANG", c.langW))
	}
	raw := "  " + strings.Join(cells, " ")
	raw = padRight(raw, w)
	if t.NoColor {
		return raw
	}
	return lipgloss.NewStyle().Foreground(t.Palette.Muted).Bold(true).Render(raw)
}

func renderBookRow(t Theme, c resultsColSpec, book libgen.Book, rowNum int, selected, focused bool, w int) string {
	var rowStyle, dimStyle, markerStyle, seriesStyle lipgloss.Style
	var sp string

	if selected {
		if t.NoColor {
			rowStyle = lipgloss.NewStyle()
			dimStyle = lipgloss.NewStyle()
			markerStyle = lipgloss.NewStyle()
			seriesStyle = lipgloss.NewStyle()
			sp = " "
		} else {
			bg := t.Palette.SelectedBg
			rowStyle = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Text).Bold(true)
			dimStyle = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Muted)
			markerFg := t.Palette.Primary
			if focused {
				markerFg = t.Palette.Accent
			}
			markerStyle = lipgloss.NewStyle().Background(bg).Foreground(markerFg).Bold(true)
			seriesStyle = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Secondary)
			sp = lipgloss.NewStyle().Background(bg).Render(" ")
		}
	} else {
		rowStyle = t.RowNormal
		dimStyle = t.Muted
		markerStyle = t.Muted
		seriesStyle = t.Secondary
		sp = " "
	}

	prefix := "  "
	if selected {
		prefix = "▸ "
	}

	var parts []string
	parts = append(parts, markerStyle.Render(prefix))

	var cols []string
	if c.showNum {
		numStr := fmt.Sprintf("%d", rowNum)
		cols = append(cols, dimStyle.Render(padLeft(truncatePlain(numStr, c.numW), c.numW)))
	}

	// Title (+ subtle Series tag on wide rows if room remains)
	titleText := sanitizeSingleLine(book.Title)
	if titleText == "" {
		titleText = "(untitled)"
	}
	titleCell := renderTitleCell(titleText, sanitizeSingleLine(book.Series), c.titleW, rowStyle, seriesStyle, t.NoColor)
	cols = append(cols, titleCell)

	if c.showAuthor {
		author := sanitizeSingleLine(book.Author)
		if author == "" {
			author = "—"
		}
		cols = append(cols, dimStyle.Render(padRight(truncatePlain(author, c.authorW), c.authorW)))
	}

	if c.showYear {
		yr := sanitizeSingleLine(book.Year)
		if yr == "" {
			yr = "—"
		}
		cols = append(cols, dimStyle.Render(padLeft(truncatePlain(yr, c.yearW), c.yearW)))
	}

	if c.extW > 0 {
		badge := t.ExtBadge(book.Extension)
		bw := lipgloss.Width(badge)
		if bw < c.extW {
			padSpaces := repeatStr(" ", c.extW-bw)
			if selected && !t.NoColor {
				padSpaces = lipgloss.NewStyle().Background(t.Palette.SelectedBg).Render(padSpaces)
			}
			badge += padSpaces
		} else if bw > c.extW {
			badge = truncateStyled(badge, c.extW)
		}
		cols = append(cols, badge)
	}

	if c.showSize {
		sz := sanitizeSingleLine(book.Size)
		if sz == "" {
			sz = "—"
		}
		cols = append(cols, dimStyle.Render(padLeft(truncatePlain(sz, c.sizeW), c.sizeW)))
	}

	if c.showLang {
		lang := sanitizeSingleLine(book.Language)
		if lang == "" {
			lang = "—"
		}
		cols = append(cols, dimStyle.Render(padRight(truncatePlain(lang, c.langW), c.langW)))
	}

	parts = append(parts, strings.Join(cols, sp))
	line := strings.Join(parts, "")

	padFill := lipgloss.NewStyle()
	applyPad := false
	if selected && !t.NoColor {
		padFill = lipgloss.NewStyle().Background(t.Palette.SelectedBg)
		applyPad = true
	}
	return fitLineWidth(line, w, padFill, applyPad)
}

func renderTitleCell(title, series string, maxW int, titleStyle, seriesStyle lipgloss.Style, noColor bool) string {
	if maxW <= 0 {
		return ""
	}
	tw := lipgloss.Width(title)
	if series != "" && tw+5 < maxW && maxW >= 28 {
		rem := maxW - tw - 1
		if rem >= 6 {
			tag := "[" + truncatePlain(series, rem-2) + "]"
			rendered := titleStyle.Render(title) + titleStyle.Render(" ") + seriesStyle.Render(tag)
			rw := lipgloss.Width(rendered)
			if rw < maxW {
				rendered += titleStyle.Render(repeatStr(" ", maxW-rw))
			}
			return rendered
		}
	}
	tTrunc := padRight(truncatePlain(title, maxW), maxW)
	if noColor {
		return tTrunc
	}
	return titleStyle.Render(tTrunc)
}

func centerLine(s string, width int) string {
	sw := lipgloss.Width(s)
	if sw >= width {
		return truncateStyled(s, width)
	}
	left := (width - sw) / 2
	return repeatStr(" ", left) + s
}

func verticallyCenter(lines []string, w, h int) string {
	if len(lines) >= h {
		return strings.Join(lines[:h], "\n")
	}
	topPad := (h - len(lines)) / 2
	out := make([]string, 0, h)
	for i := 0; i < topPad; i++ {
		out = append(out, repeatStr(" ", w))
	}
	out = append(out, lines...)
	for len(out) < h {
		out = append(out, repeatStr(" ", w))
	}
	return strings.Join(out, "\n")
}
