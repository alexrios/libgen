package tui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/alexrios/libgen/internal/libgen"
)

// renderDetailPane renders the live book metadata, mirrors/hashes, and BibTeX inspector pane.
func renderDetailPane(m Model, w, h int, focused bool) string {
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

	title := prefix + "Details"
	rightTitle := ""
	if !m.IsSplit() {
		rightTitle = "Results / [Details]"
	}

	innerW := w - 2
	innerH := h - 2
	if innerW < 6 || innerH < 1 {
		return renderTitledBox(title, rightTitle, "", w, h, borderColor, titleColor, t.NoColor, false, t.Palette.Surface)
	}

	book, ok := m.SelectedBook()
	if !ok {
		placeholder := renderDetailEmpty(t, innerW, innerH)
		return renderTitledBox(title, rightTitle, placeholder, w, h, borderColor, titleColor, t.NoColor, false, t.Palette.Surface)
	}

	info, infoLoading, infoErr := m.SelectedInfo()

	// Build sub-tab header (1 line) + hairline divider (1 line) if height allows.
	var headerLines []string
	if innerH >= 3 {
		headerLines = append(headerLines, renderDetailTabBar(m, innerW, infoLoading))
		div := repeatStr("─", innerW)
		if !t.NoColor {
			div = lipgloss.NewStyle().Foreground(t.Palette.Border).Render(div)
		}
		headerLines = append(headerLines, div)
	}

	viewportH := innerH - len(headerLines)
	if viewportH < 1 {
		viewportH = 1
	}

	// Render full scrollable content for the active DetailTab.
	bodyLines := buildDetailBodyLines(m, book, info, infoLoading, infoErr, innerW)

	// Apply vertical scrolling safely.
	totalLines := len(bodyLines)
	maxScroll := totalLines - viewportH
	if maxScroll < 0 {
		maxScroll = 0
	}
	scroll := m.DetailScroll
	if scroll < 0 {
		scroll = 0
	}
	if scroll > maxScroll {
		scroll = maxScroll
	}

	if maxScroll > 0 {
		pct := ((scroll + viewportH) * 100) / totalLines
		if pct > 100 {
			pct = 100
		}
		scrollTag := fmt.Sprintf("↕ %d%%", pct)
		if rightTitle != "" {
			rightTitle = scrollTag + " · " + rightTitle
		} else {
			rightTitle = scrollTag
		}
	}

	visible := make([]string, 0, len(headerLines)+viewportH)
	visible = append(visible, headerLines...)
	for i := 0; i < viewportH; i++ {
		idx := scroll + i
		if idx < len(bodyLines) {
			visible = append(visible, bodyLines[idx])
		} else {
			visible = append(visible, repeatStr(" ", innerW))
		}
	}

	return renderTitledBox(title, rightTitle, strings.Join(visible, "\n"), w, h, borderColor, titleColor, t.NoColor, false, t.Palette.Surface)
}

func buildDetailBodyLines(m Model, book libgen.Book, info *libgen.BookInfo, infoLoading bool, infoErr string, innerW int) []string {
	switch m.DetailTab {
	case DetailMirrors:
		return buildDetailMirrorsLines(m, book, info, infoLoading, infoErr, innerW)
	case DetailBibTeX:
		return buildDetailBibTeXLines(m, book, info, infoLoading, infoErr, innerW)
	default:
		return buildDetailOverviewLines(m, book, info, infoLoading, infoErr, innerW)
	}
}

// detailMaxScroll returns the maximum valid DetailScroll offset for the current
// terminal dimensions, selected book, and active DetailTab.
func detailMaxScroll(m Model) int {
	book, ok := m.SelectedBook()
	if !ok {
		return 0
	}
	_, detailW, bodyH := paneDimensions(m)
	innerW := detailW - 2
	innerH := bodyH - 2
	if innerW < 6 || innerH < 1 {
		return 0
	}
	headerH := 0
	if innerH >= 3 {
		headerH = 2
	}
	viewportH := innerH - headerH
	if viewportH < 1 {
		viewportH = 1
	}
	info, infoLoading, infoErr := m.SelectedInfo()
	bodyLines := buildDetailBodyLines(m, book, info, infoLoading, infoErr, innerW)
	maxScroll := len(bodyLines) - viewportH
	if maxScroll < 0 {
		return 0
	}
	return maxScroll
}

func renderDetailEmpty(t Theme, w, h int) string {
	var lines []string
	icon := "◈ No Book Selected"
	if !t.NoColor {
		icon = lipgloss.NewStyle().Foreground(t.Palette.Muted).Bold(true).Render(icon)
	}
	lines = append(lines, centerLine(icon, w))
	lines = append(lines, "")

	msg := "Run a search and highlight a book to inspect metadata, mirrors, hashes, and BibTeX."
	for _, wl := range wrapText(msg, min(w-4, 40)) {
		if !t.NoColor {
			wl = t.Muted.Render(wl)
		}
		lines = append(lines, centerLine(wl, w))
	}
	return verticallyCenter(lines, w, h)
}

func renderDetailTabBar(m Model, w int, loading bool) string {
	t := m.Theme
	type tabDef struct {
		tab   DetailTab
		key   string
		label string
		short string
	}
	tabs := []tabDef{
		{DetailOverview, "1", "Overview", "Info"},
		{DetailMirrors, "2", "Mirrors & Hashes", "Mirrors"},
		{DetailBibTeX, "3", "BibTeX", "BibTeX"},
	}

	compact := w < 44
	var renderedTabs []string
	for _, td := range tabs {
		lbl := td.label
		if compact {
			lbl = td.short
		}
		active := m.DetailTab == td.tab
		if t.NoColor {
			if active {
				renderedTabs = append(renderedTabs, fmt.Sprintf("[%s:%s*]", td.key, lbl))
			} else {
				renderedTabs = append(renderedTabs, fmt.Sprintf(" %s:%s ", td.key, lbl))
			}
			continue
		}
		if active {
			renderedTabs = append(renderedTabs, lipgloss.NewStyle().
				Background(t.Palette.Surface).
				Foreground(t.Palette.Accent).
				Bold(true).
				Padding(0, 1).
				Render(td.key+" "+lbl))
		} else {
			renderedTabs = append(renderedTabs, t.Muted.Render(" "+td.key+" "+lbl+" "))
		}
	}

	left := strings.Join(renderedTabs, " ")
	right := ""
	if loading {
		spin := spinnerGlyph(m)
		if !t.NoColor {
			spin = lipgloss.NewStyle().Foreground(t.Palette.Accent).Render(spin)
		}
		if w >= 48 {
			right = spin + t.Muted.Render(" info…")
		} else {
			right = spin
		}
	}

	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return truncateStyled(left, w)
	}
	return left + repeatStr(" ", gap) + right
}

func buildDetailOverviewLines(m Model, book libgen.Book, info *libgen.BookInfo, infoLoading bool, infoErr string, w int) []string {
	t := m.Theme
	var lines []string
	contentW := max(8, w-2)

	// Title (prefer BookInfo if richer, fallback to Book)
	title := firstNonEmpty(infoTitle(info), book.Title, "(untitled)")
	for _, wl := range wrapText(title, contentW) {
		if !t.NoColor {
			wl = t.Title.Render(wl)
		}
		lines = append(lines, " "+wl)
	}

	// Series subtitle
	series := firstNonEmpty(infoSeries(info), book.Series)
	if series != "" {
		for _, wl := range wrapText("Series: "+series, contentW) {
			if !t.NoColor {
				wl = t.Secondary.Render(wl)
			}
			lines = append(lines, " "+wl)
		}
	}

	lines = append(lines, "")

	// Metadata pill strip (Ext, Year, Size, Pages, Language, OCR)
	ext := firstNonEmpty(infoExt(info), book.Extension)
	yr := firstNonEmpty(infoYear(info), book.Year)
	sz := firstNonEmpty(infoSize(info), book.Size)
	ocr := ""
	if info != nil {
		ocr = sanitizeSingleLine(info.OCR)
	}

	var pills []string
	if ext != "" {
		pills = append(pills, t.ExtBadge(ext))
	}
	if yr != "" {
		pills = append(pills, renderDetailMetaPill(t, yr))
	}
	if sz != "" {
		pills = append(pills, renderDetailMetaPill(t, sz))
	}
	if book.Pages != "" {
		pills = append(pills, renderDetailMetaPill(t, book.Pages+" pp"))
	}
	if book.Language != "" {
		pills = append(pills, renderDetailMetaPill(t, truncatePlain(book.Language, 14)))
	}
	if ocr != "" {
		pills = append(pills, renderDetailMetaPill(t, "OCR:"+truncatePlain(ocr, 8)))
	}
	if len(pills) > 0 {
		lines = append(lines, wrapInlinePills(pills, contentW, " ")...)
		lines = append(lines, "")
	}

	// Key-value metadata table
	kv := func(label, val string) {
		val = sanitizeSingleLine(val)
		if val == "" {
			return
		}
		lines = append(lines, renderKVLines(t, label, val, contentW)...)
	}

	kv("Author", firstNonEmpty(infoAuthor(info), book.Author))
	kv("Publisher", firstNonEmpty(infoPublisher(info), book.Publisher))
	kv("ISBN", firstNonEmpty(infoISBN(info), book.ISBN))
	kv("Topic", firstNonEmpty(infoTopic(info), book.Topic))
	kv("Type", book.Type)
	if info != nil && info.FileName != "" {
		kv("File", info.FileName)
	}
	kv("File ID", firstNonEmpty(infoFileID(info), book.FileID))
	kv("Edition", book.EditionID)
	kv("MD5", book.MD5)

	// Extended info status / error notice
	if infoErr != "" {
		lines = append(lines, "")
		warnPrefix := "⚠ Extended info unavailable: "
		if !t.NoColor {
			warnPrefix = t.Warning.Render(warnPrefix)
		}
		for i, wl := range wrapText(infoErr, max(8, contentW-4)) {
			if i == 0 {
				lines = append(lines, " "+truncateStyled(warnPrefix+wl, contentW))
			} else {
				lines = append(lines, "   "+t.Muted.Render(wl))
			}
		}
	} else if infoLoading && info == nil {
		lines = append(lines, "")
		spin := spinnerGlyph(m)
		if !t.NoColor {
			spin = lipgloss.NewStyle().Foreground(t.Palette.Accent).Render(spin)
		}
		lines = append(lines, " "+spin+" "+t.Muted.Render("Fetching extended metadata, mirrors & BibTeX…"))
	}

	// Quick actions footer inside Overview
	lines = append(lines, "")
	actions := renderInlineKeyCue(t, "d", "Download") + "  " +
		renderInlineKeyCue(t, "b", "BibTeX") + "  " +
		renderInlineKeyCue(t, "u", "Copy URL")
	lines = append(lines, " "+truncateStyled(actions, contentW))

	return lines
}

func buildDetailMirrorsLines(m Model, book libgen.Book, info *libgen.BookInfo, infoLoading bool, infoErr string, w int) []string {
	t := m.Theme
	var lines []string
	contentW := max(8, w-2)

	// Direct Download URL
	dlURL := ""
	if info != nil && info.DownloadURL != "" {
		dlURL = info.DownloadURL
	} else if book.DirectLink != "" {
		dlURL = book.DirectLink
	}
	if dlURL != "" {
		lines = append(lines, " "+sectionHeading(t, "Direct Download Link"))
		for _, wl := range wrapText(dlURL, contentW) {
			if !t.NoColor {
				wl = lipgloss.NewStyle().Foreground(t.Palette.Primary).Render(wl)
			}
			lines = append(lines, " "+wl)
		}
		lines = append(lines, "")
	}

	// Mirrors
	mirrors := book.Mirrors
	if info != nil && len(info.Mirrors) > 0 {
		mirrors = info.Mirrors
	}
	lines = append(lines, " "+sectionHeading(t, fmt.Sprintf("Mirrors (%d)", len(mirrors))))
	if len(mirrors) == 0 {
		if infoLoading {
			lines = append(lines, " "+spinnerGlyph(m)+" "+t.Muted.Render("Loading mirror list…"))
		} else {
			lines = append(lines, " "+t.Muted.Render("No mirror links listed."))
		}
	} else {
		for i, ml := range mirrors {
			name := firstNonEmpty(ml.Name, fmt.Sprintf("Mirror %d", i+1))
			num := fmt.Sprintf("%d. ", i+1)
			if !t.NoColor {
				num = lipgloss.NewStyle().Foreground(t.Palette.Accent).Bold(true).Render(num)
				name = t.Title.Render(name)
			}
			lines = append(lines, " "+truncateStyled(num+name, contentW))
			if ml.URL != "" {
				for _, wl := range wrapText(ml.URL, max(8, contentW-3)) {
					if !t.NoColor {
						wl = lipgloss.NewStyle().Foreground(t.Palette.Primary).Render(wl)
					}
					lines = append(lines, "    "+wl)
				}
			}
		}
	}

	lines = append(lines, "")

	// Cryptographic Hashes
	lines = append(lines, " "+sectionHeading(t, "Cryptographic Hashes"))
	if book.MD5 != "" {
		lines = append(lines, renderKVLines(t, "MD5", book.MD5, contentW)...)
	}
	if info != nil && len(info.Hashes) > 0 {
		keys := make([]string, 0, len(info.Hashes))
		for k := range info.Hashes {
			if strings.EqualFold(k, "md5") && strings.EqualFold(info.Hashes[k], book.MD5) {
				continue
			}
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			lines = append(lines, renderKVLines(t, strings.ToUpper(k), info.Hashes[k], contentW)...)
		}
	} else if infoLoading {
		lines = append(lines, " "+spinnerGlyph(m)+" "+t.Muted.Render("Fetching additional hashes (SHA1/SHA256/IPFS)…"))
	} else if infoErr != "" {
		lines = append(lines, " "+t.Warning.Render("⚠ "+truncatePlain(infoErr, max(8, contentW-2))))
	}

	return lines
}

func buildDetailBibTeXLines(m Model, book libgen.Book, info *libgen.BookInfo, infoLoading bool, infoErr string, w int) []string {
	t := m.Theme
	var lines []string
	contentW := max(8, w-2)

	if info != nil && strings.TrimSpace(info.BibTeX) != "" {
		lines = append(lines, " "+sectionHeading(t, "BibTeX Citation")+"  "+renderInlineKeyCue(t, "b", "copy / export"))
		lines = append(lines, "")
		rawLines := strings.Split(strings.TrimSpace(info.BibTeX), "\n")
		for _, rl := range rawLines {
			lines = append(lines, renderBibTeXLine(t, rl, contentW)...)
		}
		return lines
	}

	if infoLoading {
		lines = append(lines, " "+spinnerGlyph(m)+" "+t.Muted.Render("Fetching BibTeX citation…"))
		return lines
	}

	// Fallback preview synthesized from Book fields so the tab is immediately useful.
	lines = append(lines, " "+sectionHeading(t, "BibTeX Preview")+"  "+renderInlineKeyCue(t, "b", "copy / export"))
	if infoErr != "" {
		lines = append(lines, " "+t.Warning.Render("⚠ Server BibTeX unavailable — showing local preview"))
	} else {
		lines = append(lines, " "+t.Muted.Render("Synthesized preview from search metadata:"))
	}
	lines = append(lines, "")

	preview := synthesizeBibTeX(book)
	for _, rl := range strings.Split(preview, "\n") {
		lines = append(lines, renderBibTeXLine(t, rl, contentW)...)
	}
	return lines
}

func renderBibTeXLine(t Theme, raw string, maxW int) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return []string{""}
	}
	if t.NoColor {
		var out []string
		for _, wl := range wrapText(raw, maxW) {
			out = append(out, " "+wl)
		}
		return out
	}

	// Entry header: @book{key,
	if strings.HasPrefix(trimmed, "@") {
		return []string{" " + lipgloss.NewStyle().Foreground(t.Palette.Secondary).Bold(true).Render(truncatePlain(trimmed, maxW))}
	}
	// Closing brace
	if trimmed == "}" {
		return []string{" " + t.Muted.Render("}")}
	}
	// Field assignment: key = {value},
	if eq := strings.IndexByte(trimmed, '='); eq > 0 {
		keyPart := strings.TrimSpace(trimmed[:eq])
		valPart := strings.TrimSpace(trimmed[eq+1:])
		kStyled := lipgloss.NewStyle().Foreground(t.Palette.Primary).Bold(true).Render("  " + keyPart)
		eqStyled := t.Muted.Render(" = ")
		prefixW := lipgloss.Width("  " + keyPart + " = ")
		remW := maxW - prefixW
		if remW < 10 {
			return []string{" " + truncateStyled(kStyled+eqStyled+lipgloss.NewStyle().Foreground(t.Palette.Text).Render(valPart), maxW)}
		}
		wrappedVal := wrapText(valPart, remW)
		var out []string
		valStyle := lipgloss.NewStyle().Foreground(t.Palette.Text)
		indent := repeatStr(" ", prefixW+1)
		for i, wl := range wrappedVal {
			if i == 0 {
				out = append(out, " "+kStyled+eqStyled+valStyle.Render(wl))
			} else {
				out = append(out, indent+valStyle.Render(wl))
			}
		}
		return out
	}

	var out []string
	for _, wl := range wrapText(trimmed, maxW) {
		out = append(out, " "+lipgloss.NewStyle().Foreground(t.Palette.Text).Render(wl))
	}
	return out
}

func synthesizeBibTeX(book libgen.Book) string {
	key := "libgen"
	if len(book.MD5) >= 8 {
		key = "book_" + strings.ToLower(book.MD5[:8])
	}
	var b strings.Builder
	b.WriteString("@book{" + key + ",\n")
	if book.Title != "" {
		b.WriteString("  title     = {" + sanitizeSingleLine(book.Title) + "},\n")
	}
	if book.Author != "" {
		b.WriteString("  author    = {" + sanitizeSingleLine(book.Author) + "},\n")
	}
	if book.Publisher != "" {
		b.WriteString("  publisher = {" + sanitizeSingleLine(book.Publisher) + "},\n")
	}
	if book.Year != "" {
		b.WriteString("  year      = {" + sanitizeSingleLine(book.Year) + "},\n")
	}
	if book.Series != "" {
		b.WriteString("  series    = {" + sanitizeSingleLine(book.Series) + "},\n")
	}
	if book.ISBN != "" {
		b.WriteString("  isbn      = {" + sanitizeSingleLine(book.ISBN) + "},\n")
	}
	b.WriteString("}")
	return b.String()
}

func renderDetailMetaPill(t Theme, label string) string {
	if t.NoColor {
		return "[" + label + "]"
	}
	return lipgloss.NewStyle().
		Background(t.Palette.Surface).
		Foreground(t.Palette.Text).
		Padding(0, 1).
		Render(label)
}

func wrapInlinePills(pills []string, maxW int, prefix string) []string {
	var lines []string
	cur := ""
	curW := 0
	for _, p := range pills {
		pw := lipgloss.Width(p)
		if cur == "" {
			cur = p
			curW = pw
			continue
		}
		if curW+1+pw <= maxW {
			cur += " " + p
			curW += 1 + pw
		} else {
			lines = append(lines, prefix+cur)
			cur = p
			curW = pw
		}
	}
	if cur != "" {
		lines = append(lines, prefix+cur)
	}
	return lines
}

func renderKVLines(t Theme, label, val string, maxW int) []string {
	labelW := 10
	if maxW < 28 {
		labelW = 8
	}
	lbl := padRight(truncatePlain(label, labelW), labelW)
	if !t.NoColor {
		lbl = t.Muted.Render(lbl)
	}
	valMaxW := maxW - labelW - 1
	if valMaxW < 6 {
		return []string{" " + truncateStyled(lbl+" "+val, maxW)}
	}

	wrapped := wrapText(val, valMaxW)
	var out []string
	valStyle := lipgloss.NewStyle()
	if !t.NoColor {
		valStyle = lipgloss.NewStyle().Foreground(t.Palette.Text)
	}
	indent := repeatStr(" ", labelW+2)
	for i, wl := range wrapped {
		if i == 0 {
			out = append(out, " "+lbl+" "+valStyle.Render(wl))
		} else {
			out = append(out, indent+valStyle.Render(wl))
		}
	}
	return out
}

func sectionHeading(t Theme, label string) string {
	if t.NoColor {
		return strings.ToUpper(label)
	}
	return lipgloss.NewStyle().Foreground(t.Palette.Accent).Bold(true).Render(label)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := sanitizeSingleLine(v); s != "" {
			return s
		}
	}
	return ""
}

func infoTitle(info *libgen.BookInfo) string {
	if info == nil {
		return ""
	}
	return info.Title
}
func infoSeries(info *libgen.BookInfo) string {
	if info == nil {
		return ""
	}
	return info.Series
}
func infoAuthor(info *libgen.BookInfo) string {
	if info == nil {
		return ""
	}
	return info.Author
}
func infoPublisher(info *libgen.BookInfo) string {
	if info == nil {
		return ""
	}
	return info.Publisher
}
func infoYear(info *libgen.BookInfo) string {
	if info == nil {
		return ""
	}
	return info.Year
}
func infoISBN(info *libgen.BookInfo) string {
	if info == nil {
		return ""
	}
	return info.ISBN
}
func infoTopic(info *libgen.BookInfo) string {
	if info == nil {
		return ""
	}
	return info.Topic
}
func infoExt(info *libgen.BookInfo) string {
	if info == nil {
		return ""
	}
	return info.Extension
}
func infoSize(info *libgen.BookInfo) string {
	if info == nil {
		return ""
	}
	return info.FileSize
}
func infoFileID(info *libgen.BookInfo) string {
	if info == nil {
		return ""
	}
	return info.FileID
}
