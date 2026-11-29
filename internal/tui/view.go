package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// renderApp is the root view entrypoint invoked by Model.View().
// It guarantees exact m.Height lines and lipgloss.Width(line) <= m.Width across all terminal sizes.
func renderApp(m Model) string {
	w, h := m.Width, m.Height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}

	// Ultra-tiny terminal safety guard.
	if h < 4 || w < 12 {
		out := clampCanvas(renderTinyFallback(m, w, h), w, h)
		if m.Theme.NoColor {
			out = clampCanvas(ansi.Strip(out), w, h)
		}
		return out
	}

	drawerH := m.DrawerHeight()
	if h < 7 {
		// Compact vertical stack for very short terminals (4..6 rows).
		drawerH = 0
		header := renderHeaderBar(m, w)
		footer := renderFooterBar(m, w)
		bodyH := h - 2
		var sections []string
		sections = append(sections, header)
		if h >= 6 {
			sections = append(sections, renderSearchBar(m, w))
			bodyH = h - 3
		}
		sections = append(sections, renderMainBody(m, w, bodyH))
		sections = append(sections, footer)
		canvas := clampCanvas(strings.Join(sections, "\n"), w, h)
		out := applyOverlays(m, canvas, w, h, 0)
		if m.Theme.NoColor {
			out = clampCanvas(ansi.Strip(out), w, h)
		}
		return out
	}

	bodyH := h - 4 - drawerH
	if bodyH < 3 {
		drawerH = 0
		bodyH = h - 4
	}

	header := renderHeaderBar(m, w)
	searchBar := renderSearchBar(m, w)
	filterStrip := renderFilterStrip(m, w)
	body := renderMainBody(m, w, bodyH)
	footer := renderFooterBar(m, w)

	var sections []string
	sections = append(sections, header, searchBar, filterStrip, body)
	if drawerH > 0 {
		sections = append(sections, renderDownloadDrawer(m, w, drawerH, m.Focus == FocusDownloads))
	}
	sections = append(sections, footer)

	canvas := clampCanvas(strings.Join(sections, "\n"), w, h)
	out := applyOverlays(m, canvas, w, h, drawerH)
	if m.Theme.NoColor {
		out = clampCanvas(ansi.Strip(out), w, h)
	}
	return out
}

// bodyDimensions returns the width and height of the Results and Detail panes
// matching renderMainBody so scroll calculations stay 100% synchronized.
func paneDimensions(m Model) (resultsW, detailW, bodyH int) {
	w, h := m.Width, m.Height
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	drawerH := m.DrawerHeight()
	if h < 7 {
		drawerH = 0
		if h >= 6 {
			bodyH = h - 3
		} else {
			bodyH = max(1, h-2)
		}
	} else {
		bodyH = h - 4 - drawerH
		if bodyH < 3 {
			bodyH = max(1, h-4)
		}
	}

	if m.IsSplit() {
		var leftW int
		if m.IsWide() {
			leftW = (w * 58) / 100
		} else {
			leftW = (w * 55) / 100
		}
		if leftW < 36 {
			leftW = 36
		}
		rightW := w - leftW
		if rightW < 28 {
			rightW = 28
			leftW = w - rightW
		}
		return leftW, rightW, bodyH
	}
	return w, w, bodyH
}

func renderTinyFallback(m Model, w, h int) string {
	lines := make([]string, 0, h)
	lines = append(lines, renderHeaderBar(m, w))
	if h >= 3 {
		msg := "Resize terminal for full view"
		if m.Searching {
			msg = m.Spinner.View() + " Searching..."
		} else if len(m.VisibleBooks) > 0 {
			if book, ok := m.SelectedBook(); ok {
				msg = "▸ " + book.Title
			}
		}
		for i := 1; i < h-1; i++ {
			if i == 1 {
				lines = append(lines, padRight(truncatePlain(msg, w), w))
			} else {
				lines = append(lines, repeatStr(" ", w))
			}
		}
	}
	if h >= 2 {
		lines = append(lines, renderFooterBar(m, w))
	}
	return strings.Join(lines, "\n")
}

func renderMainBody(m Model, w, h int) string {
	if m.IsSplit() {
		var leftW int
		if m.IsWide() {
			leftW = (w * 58) / 100
		} else {
			leftW = (w * 55) / 100
		}
		if leftW < 36 {
			leftW = 36
		}
		rightW := w - leftW
		if rightW < 28 {
			rightW = 28
			leftW = w - rightW
		}

		leftPane := renderResultsPane(m, leftW, h, m.Focus == FocusResults)
		rightPane := renderDetailPane(m, rightW, h, m.Focus == FocusDetail)
		return joinHorizontalExact(leftPane, rightPane, leftW, rightW, h)
	}

	// Narrow single-pane layout: show Detail when focused on Detail, otherwise Results.
	if m.Focus == FocusDetail {
		return renderDetailPane(m, w, h, true)
	}
	return renderResultsPane(m, w, h, m.Focus == FocusResults)
}

func applyOverlays(m Model, canvas string, w, h, drawerH int) string {
	// Floating toast notification (only when no modal is open and body has room above drawer).
	if m.Modal == ModalNone && m.Toast != nil && h-drawerH >= 18 && w >= 36 {
		toastW := 46
		if w-4 < toastW {
			toastW = w - 4
		}
		toast := renderToast(m, toastW)
		canvas = overlayBottomRight(canvas, toast, w, h, 1+drawerH, 2, m.Theme.NoColor)
	}

	// Centered modal overlays.
	if m.Modal != ModalNone {
		modal := renderModal(m, w, h)
		if modal != "" {
			canvas = overlayCenter(canvas, modal, w, h, m.Theme)
		}
	}

	return clampCanvas(canvas, w, h)
}

// --- Core Limoni Layout & ANSI-Safe Primitives ---

// renderTitledBox renders a Limoni widgets.Block-style rounded frame with titles
// embedded directly into the top border line (zero wasted interior header rows).
func renderTitledBox(title, rightTitle, content string, w, h int, borderColor, titleColor lipgloss.TerminalColor, noColor bool, surfaceBg bool, surfaceColor lipgloss.TerminalColor) string {
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	innerW := w - 2
	innerH := h - 2

	borderStyle := lipgloss.NewStyle()
	titleStyle := lipgloss.NewStyle()
	fillStyle := lipgloss.NewStyle()
	if !noColor {
		borderStyle = borderStyle.Foreground(borderColor)
		titleStyle = titleStyle.Foreground(titleColor).Bold(true)
		if surfaceBg {
			borderStyle = borderStyle.Background(surfaceColor)
			titleStyle = titleStyle.Background(surfaceColor)
			fillStyle = fillStyle.Background(surfaceColor)
		}
	}

	// Build top border: ╭─ title ──── rightTitle ─╮
	topLine := buildTopBorder(title, rightTitle, w, borderStyle, titleStyle)

	// Build interior lines (exact innerH rows, each exact innerW cells).
	rawLines := strings.Split(content, "\n")
	if content == "" {
		rawLines = nil
	}

	leftEdge := borderStyle.Render("│")
	rightEdge := borderStyle.Render("│")

	out := make([]string, 0, h)
	out = append(out, topLine)
	for i := 0; i < innerH; i++ {
		var line string
		if i < len(rawLines) {
			line = rawLines[i]
		}
		fitted := fitLineWidth(line, innerW, fillStyle, surfaceBg && !noColor)
		out = append(out, leftEdge+fitted+rightEdge)
	}

	// Bottom border: ╰─────────╯
	bottomLine := borderStyle.Render("╰" + repeatStr("─", innerW) + "╯")
	out = append(out, bottomLine)

	return strings.Join(out, "\n")
}

func buildTopBorder(title, rightTitle string, w int, borderStyle, titleStyle lipgloss.Style) string {
	innerW := w - 2
	if innerW <= 0 {
		return borderStyle.Render("╭╮")
	}

	leftCorner := borderStyle.Render("╭")
	rightCorner := borderStyle.Render("╮")

	title = strings.TrimSpace(title)
	rightTitle = strings.TrimSpace(rightTitle)

	if title == "" && rightTitle == "" {
		return leftCorner + borderStyle.Render(repeatStr("─", innerW)) + rightCorner
	}

	// Reserve 1 dash on left ("─") and 1 dash on right ("─") when space allows.
	var leftSeg, rightSeg string
	leftSegW, rightSegW := 0, 0

	if title != "" {
		maxLeft := innerW - 2
		if rightTitle != "" && innerW > 20 {
			maxLeft = innerW - 10
		}
		if maxLeft < 1 {
			maxLeft = 1
		}
		t := truncateStyled(title, maxLeft)
		leftSeg = borderStyle.Render("─") + titleStyle.Render(" "+t+" ")
		leftSegW = 1 + lipgloss.Width(t) + 2
		if leftSegW > innerW {
			t = truncateStyled(title, max(0, innerW-2))
			leftSeg = titleStyle.Render(" " + t + " ")
			leftSegW = lipgloss.Width(t) + 2
		}
	}

	if rightTitle != "" && innerW-leftSegW >= 6 {
		maxRight := innerW - leftSegW - 4
		if maxRight >= 3 {
			rt := truncateStyled(rightTitle, maxRight)
			rightSeg = borderStyle.Render(" ") + titleStyle.Bold(false).Render(rt) + borderStyle.Render(" ─")
			rightSegW = 1 + lipgloss.Width(rt) + 2
		}
	}

	dashCount := innerW - leftSegW - rightSegW
	if dashCount < 0 {
		dashCount = 0
	}

	line := leftCorner + leftSeg + borderStyle.Render(repeatStr("─", dashCount)) + rightSeg + rightCorner
	if lipgloss.Width(line) > w {
		line = ansi.Truncate(line, w, "")
	}
	return line
}

// fitLineWidth forces a single line (which may contain ANSI codes) to exact width cells.
func fitLineWidth(line string, width int, padStyle lipgloss.Style, applyPadStyle bool) string {
	if width <= 0 {
		return ""
	}
	// Strip any stray carriage returns or newlines.
	line = strings.ReplaceAll(line, "\r", "")
	if idx := strings.IndexByte(line, '\n'); idx >= 0 {
		line = line[:idx]
	}
	lw := lipgloss.Width(line)
	if lw > width {
		line = ansi.Truncate(line, width, "")
		lw = lipgloss.Width(line)
	}
	if lw < width {
		pad := repeatStr(" ", width-lw)
		if applyPadStyle {
			pad = padStyle.Render(pad)
		}
		line += pad
	}
	return line
}

func joinHorizontalExact(left, right string, leftW, rightW, h int) string {
	lLines := strings.Split(left, "\n")
	rLines := strings.Split(right, "\n")
	emptyL := repeatStr(" ", leftW)
	emptyR := repeatStr(" ", rightW)

	out := make([]string, h)
	for i := 0; i < h; i++ {
		l := emptyL
		if i < len(lLines) {
			l = padRight(lLines[i], leftW)
		}
		r := emptyR
		if i < len(rLines) {
			r = padRight(rLines[i], rightW)
		}
		out[i] = l + r
	}
	return strings.Join(out, "\n")
}

// overlayCenter composites a centered modal over a dimmed copy of base.
func overlayCenter(base, overlay string, totalW, totalH int, theme Theme) string {
	baseLines := strings.Split(base, "\n")
	for len(baseLines) < totalH {
		baseLines = append(baseLines, repeatStr(" ", totalW))
	}
	ovLines := strings.Split(overlay, "\n")
	ovH := len(ovLines)
	if ovH > totalH {
		ovLines = ovLines[:totalH]
		ovH = totalH
	}
	ovW := 0
	for _, l := range ovLines {
		if lw := lipgloss.Width(l); lw > ovW {
			ovW = lw
		}
	}
	if ovW > totalW {
		ovW = totalW
	}

	top := (totalH - ovH) / 2
	left := (totalW - ovW) / 2
	if top < 0 {
		top = 0
	}
	if left < 0 {
		left = 0
	}

	dimStyle := lipgloss.NewStyle()
	if !theme.NoColor {
		dimStyle = dimStyle.Foreground(theme.Palette.Muted)
	}

	out := make([]string, totalH)
	for y := 0; y < totalH; y++ {
		plainBase := padRight(ansi.Strip(baseLines[y]), totalW)
		if y < top || y >= top+ovH {
			if theme.NoColor {
				out[y] = plainBase
			} else {
				out[y] = dimStyle.Render(plainBase)
			}
			continue
		}

		ovRow := padRight(ovLines[y-top], ovW)
		leftPart := ansi.Cut(plainBase, 0, left)
		rightPart := ansi.Cut(plainBase, left+ovW, totalW)

		if theme.NoColor {
			out[y] = leftPart + ovRow + rightPart
		} else {
			out[y] = dimStyle.Render(leftPart) + ovRow + dimStyle.Render(rightPart)
		}
	}
	return strings.Join(out, "\n")
}

// overlayBottomRight composites a floating card (e.g. toast) at the bottom-right without dimming base.
func overlayBottomRight(base, overlay string, totalW, totalH, bottomMargin, rightMargin int, noColor bool) string {
	baseLines := strings.Split(base, "\n")
	for len(baseLines) < totalH {
		baseLines = append(baseLines, repeatStr(" ", totalW))
	}
	ovLines := strings.Split(overlay, "\n")
	ovH := len(ovLines)
	ovW := 0
	for _, l := range ovLines {
		if lw := lipgloss.Width(l); lw > ovW {
			ovW = lw
		}
	}
	if ovW == 0 || ovH == 0 || ovW >= totalW || ovH >= totalH {
		return base
	}

	top := totalH - bottomMargin - ovH
	left := totalW - rightMargin - ovW
	if top < 0 {
		top = 0
	}
	if left < 0 {
		left = 0
	}

	reset := "\x1b[0m"
	if noColor {
		reset = ""
	}

	out := make([]string, totalH)
	copy(out, baseLines[:totalH])
	for i := 0; i < ovH && top+i < totalH; i++ {
		row := padRight(baseLines[top+i], totalW)
		ovRow := padRight(ovLines[i], ovW)
		leftPart := ansi.Cut(row, 0, left)
		rightPart := ansi.Cut(row, left+ovW, totalW)
		out[top+i] = leftPart + reset + ovRow + reset + rightPart
	}
	return strings.Join(out, "\n")
}

// clampCanvas enforces exact height lines and every line <= width display cells.
func clampCanvas(s string, w, h int) string {
	lines := strings.Split(s, "\n")
	if len(lines) > h {
		lines = lines[:h]
	}
	for len(lines) < h {
		lines = append(lines, repeatStr(" ", w))
	}
	for i, line := range lines {
		if lipgloss.Width(line) > w {
			lines[i] = ansi.Truncate(line, w, "")
		}
	}
	return strings.Join(lines, "\n")
}

// --- Text & Width Helpers ---

func truncatePlain(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	s = sanitizeSingleLine(s)
	if lipgloss.Width(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return ansi.Truncate(s, 1, "")
	}
	return ansi.Truncate(s, maxW, "…")
}

func truncateStyled(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= maxW {
		return s
	}
	if maxW == 1 {
		return ansi.Truncate(s, 1, "")
	}
	return ansi.Truncate(s, maxW, "…")
}

func padRight(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w > width {
		s = ansi.Truncate(s, width, "")
		w = lipgloss.Width(s)
	}
	if w < width {
		s += repeatStr(" ", width-w)
	}
	return s
}

func padLeft(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := lipgloss.Width(s)
	if w > width {
		return ansi.Truncate(s, width, "")
	}
	if w < width {
		return repeatStr(" ", width-w) + s
	}
	return s
}

func sanitizeSingleLine(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(s)
}

func stripNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return s
}

func spinnerGlyph(m Model) string {
	g := strings.TrimSpace(ansi.Strip(m.Spinner.View()))
	if g == "" {
		return "⠋"
	}
	return g
}

func repeatStr(s string, n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(s, n)
}

// wrapText wraps plain text cleanly to maxW display cells per line without breaking words mid-word unless needed.
func wrapText(text string, maxW int) []string {
	if maxW <= 1 {
		if maxW == 1 {
			return []string{truncatePlain(text, 1)}
		}
		return nil
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	paragraphs := strings.Split(text, "\n")
	var out []string
	for _, para := range paragraphs {
		if strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		cur := ""
		for _, word := range words {
			// Hard-break a single token longer than maxW (e.g., long URLs or hashes).
			for lipgloss.Width(word) > maxW {
				if cur != "" {
					out = append(out, cur)
					cur = ""
				}
				chunk := ansi.Truncate(word, maxW, "")
				if chunk == "" {
					break
				}
				out = append(out, chunk)
				word = word[len(chunk):]
			}
			if word == "" {
				continue
			}
			if cur == "" {
				cur = word
			} else if lipgloss.Width(cur)+1+lipgloss.Width(word) <= maxW {
				cur += " " + word
			} else {
				out = append(out, cur)
				cur = word
			}
		}
		if cur != "" {
			out = append(out, cur)
		}
	}
	return out
}

func formatIntComma(n int) string {
	if n < 0 {
		return "-" + formatIntComma(-n)
	}
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte(',')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
