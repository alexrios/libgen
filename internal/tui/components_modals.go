package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// renderModal renders the currently active centered overlay modal.
func renderModal(m Model, totalW, totalH int) string {
	switch m.Modal {
	case ModalHelp:
		return renderHelpModal(m, totalW, totalH)
	case ModalMirrors:
		return renderMirrorsModal(m, totalW, totalH)
	case ModalFilters:
		return renderFiltersModal(m, totalW, totalH)
	default:
		return ""
	}
}

// --- Help Overlay Modal ---

type helpSection struct {
	title string
	items []keyHintPair
}

func renderHelpModal(m Model, totalW, totalH int) string {
	t := m.Theme

	maxW := min(84, totalW-4)
	if maxW < 28 {
		maxW = max(16, totalW-2)
	}
	maxH := min(totalH-2, 24)
	if maxH < 8 {
		maxH = max(5, totalH)
	}
	innerW := maxW - 2

	leftSections := []helpSection{
		{
			title: "Navigation",
			items: []keyHintPair{
				{"j/k, ↓/↑", "Move / scroll"},
				{"g / G", "Top / bottom"},
				{"Ctrl+D / U", "Page down / up"},
				{"n/p, →/←", "Next / prev page"},
				{"Tab / S-Tab", "Cycle pane focus"},
				{"Enter / i", "Detail / cycle tab"},
				{"Esc", "Back / close / clear"},
			},
		},
		{
			title: "Search & Filters",
			items: []keyHintPair{
				{"/", "Focus search bar"},
				{"f", "Open filter modal"},
				{"s / S", "Cycle sort / order"},
				{"e", "Quick-cycle ext"},
				{"c", "Clear all filters"},
				{"r", "Retry / refresh"},
			},
		},
	}

	rightSections := []helpSection{
		{
			title: "Book Actions & Detail",
			items: []keyHintPair{
				{"d", "Download book"},
				{"b", "Copy / save BibTeX"},
				{"u", "Copy direct URL"},
				{"1 / 2 / 3", "Detail sub-tabs"},
				{"[ / ]", "Prev / next tab"},
			},
		},
		{
			title: "Downloads, Mirrors & Global",
			items: []keyHintPair{
				{"D", "Downloads drawer"},
				{"x", "Cancel / dismiss"},
				{"r", "Retry failed dl"},
				{"m", "Mirror health"},
				{"?", "Toggle this help"},
				{"q / ^C", "Quit / force quit"},
			},
		},
	}

	bg := t.Palette.Surface
	bgStyle := lipgloss.NewStyle()
	if !t.NoColor {
		bgStyle = lipgloss.NewStyle().Background(bg)
	}
	leadPad := " "
	if !t.NoColor {
		leadPad = bgStyle.Render(" ")
	}

	var bodyLines []string
	if innerW >= 62 {
		// 2-column Limoni HelpOverlay layout
		colGap := 3
		colW := (innerW - 2 - colGap) / 2
		leftLines := renderHelpColumn(t, leftSections, colW)
		rightLines := renderHelpColumn(t, rightSections, colW)
		gapStr := repeatStr(" ", colGap)
		if !t.NoColor {
			gapStr = bgStyle.Render(gapStr)
		}
		rows := max(len(leftLines), len(rightLines))
		for i := 0; i < rows; i++ {
			l := fitLineWidth("", colW, bgStyle, !t.NoColor)
			if i < len(leftLines) {
				l = fitLineWidth(leftLines[i], colW, bgStyle, !t.NoColor)
			}
			r := fitLineWidth("", colW, bgStyle, !t.NoColor)
			if i < len(rightLines) {
				r = fitLineWidth(rightLines[i], colW, bgStyle, !t.NoColor)
			}
			bodyLines = append(bodyLines, fitLineWidth(leadPad+l+gapStr+r, innerW, bgStyle, !t.NoColor))
		}
	} else {
		// 1-column compact layout for narrow terminals
		colW := max(12, innerW-2)
		all := append(leftSections, rightSections...)
		for _, line := range renderHelpColumn(t, all, colW) {
			bodyLines = append(bodyLines, fitLineWidth(leadPad+line, innerW, bgStyle, !t.NoColor))
		}
	}

	// Footer line inside modal
	div := repeatStr("─", max(4, innerW-2))
	if !t.NoColor {
		div = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Border).Render(div)
	}
	hint := "Press Esc, ?, Enter, or q to close"
	if !t.NoColor {
		hint = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Muted).Render(hint)
	}

	// Trim body if terminal height is tight so footer stays visible.
	availBody := maxH - 2 - 2 // borders (2) + divider & footer (2)
	if availBody < 1 {
		availBody = 1
	}
	if len(bodyLines) > availBody {
		bodyLines = bodyLines[:availBody]
	}

	centeredHint := centerLineStyled(hint, max(4, innerW-2), bgStyle, !t.NoColor)
	finalLines := append(bodyLines, fitLineWidth(leadPad+div, innerW, bgStyle, !t.NoColor), fitLineWidth(leadPad+centeredHint, innerW, bgStyle, !t.NoColor))
	boxH := min(maxH, len(finalLines)+2)
	return renderTitledBox("◈ Keyboard Shortcuts", "? Help", strings.Join(finalLines, "\n"), maxW, boxH, t.Palette.FocusBorder, t.Palette.Accent, t.NoColor, true, bg)
}

func renderHelpColumn(t Theme, sections []helpSection, colW int) []string {
	// Dynamically size keyW from actual key labels in this column so descriptions never starve.
	keyW := 6
	for _, sec := range sections {
		for _, item := range sec.items {
			if kw := lipgloss.Width(item.key); kw > keyW {
				keyW = kw
			}
		}
	}
	maxKeyW := max(8, colW/2-1)
	if keyW > maxKeyW {
		keyW = maxKeyW
	}
	descW := max(6, colW-keyW-1)

	bg := t.Palette.Surface
	bgStyle := lipgloss.NewStyle()
	if !t.NoColor {
		bgStyle = lipgloss.NewStyle().Background(bg)
	}

	var out []string
	for si, sec := range sections {
		if si > 0 {
			out = append(out, fitLineWidth("", colW, bgStyle, !t.NoColor))
		}
		hdr := sec.title
		if !t.NoColor {
			hdr = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Accent).Bold(true).Render(hdr)
		} else {
			hdr = strings.ToUpper(hdr)
		}
		out = append(out, truncateStyled(hdr, colW))

		for _, item := range sec.items {
			k := padRight(truncatePlain(item.key, keyW), keyW)
			d := truncatePlain(item.desc, descW)
			if !t.NoColor {
				k = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Primary).Bold(true).Render(k)
				d = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Text).Render(d)
				sp := bgStyle.Render(" ")
				out = append(out, k+sp+d)
			} else {
				out = append(out, k+" "+d)
			}
		}
	}
	return out
}

// --- Mirror Switcher & Health Modal ---

func renderMirrorsModal(m Model, totalW, totalH int) string {
	t := m.Theme

	maxW := min(78, totalW-4)
	if maxW < 34 {
		maxW = max(20, totalW-2)
	}
	maxH := min(totalH-2, max(10, len(m.Mirrors)+7))
	if maxH < 7 {
		maxH = max(5, totalH)
	}
	innerW := maxW - 2

	bg := t.Palette.Surface
	bgStyle := lipgloss.NewStyle()
	mutedSurf := t.Muted
	leadPad := " "
	if !t.NoColor {
		bgStyle = lipgloss.NewStyle().Background(bg)
		mutedSurf = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Muted)
		leadPad = bgStyle.Render(" ")
	}

	// Column widths inside modal:
	// Prefix (4: "▸ ★ ") + Status (8) + URL (flex) + Latency (8) + Detail (optional)
	statusW := 8
	latW := 8
	showDetail := innerW >= 58
	detailW := 0
	urlW := innerW - 4 - statusW - latW - 4
	if showDetail {
		detailW = max(12, (innerW*28)/100)
		urlW = innerW - 4 - statusW - latW - detailW - 5
	}
	if urlW < 14 {
		showDetail = false
		detailW = 0
		urlW = max(10, innerW-4-statusW-latW-4)
	}

	// Table header & divider
	hdr := "    " + padRight("STATUS", statusW) + " " + padRight("MIRROR", urlW) + " " + padLeft("LATENCY", latW)
	if showDetail {
		hdr += "  " + padRight("DETAIL", detailW)
	}
	if !t.NoColor {
		hdr = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Muted).Bold(true).Render(padRight(hdr, innerW))
	} else {
		hdr = padRight(hdr, innerW)
	}

	div := repeatStr("─", max(4, innerW-2))
	if !t.NoColor {
		div = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Border).Render(div)
	}
	divLine := fitLineWidth(leadPad+div, innerW, bgStyle, !t.NoColor)

	// Build mirror rows, scrolling around MirrorCursor on short screens so header & footer stay pinned.
	// Interior overhead: header(1) + topDiv(1) + spacer(1) + botDiv(1) + footer(1) = 5 (or 4 without spacer).
	maxInnerH := max(3, maxH-2)
	showSpacer := maxInnerH >= 6
	overhead := 4
	if showSpacer {
		overhead = 5
	}
	availRows := max(1, maxInnerH-overhead)

	var rowLines []string
	if len(m.Mirrors) == 0 {
		rowLines = append(rowLines, fitLineWidth(leadPad+mutedSurf.Render("No mirrors configured."), innerW, bgStyle, !t.NoColor))
	} else {
		total := len(m.Mirrors)
		cursor := m.MirrorCursor
		if cursor < 0 {
			cursor = 0
		}
		if cursor >= total {
			cursor = total - 1
		}
		start := 0
		if cursor >= availRows {
			start = cursor - availRows + 1
		}
		if start+availRows > total {
			start = max(0, total-availRows)
		}
		end := min(total, start+availRows)

		for i := start; i < end; i++ {
			entry := m.Mirrors[i]
			selected := i == m.MirrorCursor
			active := entry.URL == m.ActiveMirror

			rowBg := bg
			if selected && !t.NoColor {
				rowBg = t.Palette.SelectedBg
			}
			rBgStyle := lipgloss.NewStyle()
			rText := lipgloss.NewStyle()
			rMuted := lipgloss.NewStyle()
			if !t.NoColor {
				rBgStyle = lipgloss.NewStyle().Background(rowBg)
				rText = lipgloss.NewStyle().Background(rowBg).Foreground(t.Palette.Text)
				if selected {
					rText = rText.Bold(true)
				}
				rMuted = lipgloss.NewStyle().Background(rowBg).Foreground(t.Palette.Muted)
			}
			sp := " "
			if !t.NoColor {
				sp = rBgStyle.Render(" ")
			}

			// Cursor + active marker (★ avoids double ● with ● OK)
			curMark := "  "
			if selected {
				if t.NoColor {
					curMark = "> "
				} else {
					curMark = lipgloss.NewStyle().Background(rowBg).Foreground(t.Palette.Accent).Bold(true).Render("▸ ")
				}
			} else if !t.NoColor {
				curMark = rBgStyle.Render("  ")
			}

			actMark := "  "
			if active {
				if t.NoColor {
					actMark = "* "
				} else {
					actMark = lipgloss.NewStyle().Background(rowBg).Foreground(t.Palette.Accent).Bold(true).Render("★ ")
				}
			} else if !t.NoColor {
				actMark = rBgStyle.Render("  ")
			}

			// Status cell
			var stCell string
			switch {
			case entry.Checking:
				raw := padRight(spinnerGlyph(m)+" probe", statusW)
				if t.NoColor {
					stCell = padRight("probe...", statusW)
				} else {
					stCell = lipgloss.NewStyle().Background(rowBg).Foreground(t.Palette.Primary).Render(raw)
				}
			case !entry.Checked:
				stCell = rMuted.Render(padRight("○ idle", statusW))
			case entry.Status.OK:
				if t.NoColor {
					stCell = padRight("[OK]", statusW)
				} else {
					stCell = lipgloss.NewStyle().Background(rowBg).Foreground(t.Palette.Success).Bold(true).Render(padRight("● OK", statusW))
				}
			default:
				if t.NoColor {
					stCell = padRight("[FAIL]", statusW)
				} else {
					stCell = lipgloss.NewStyle().Background(rowBg).Foreground(t.Palette.Error).Bold(true).Render(padRight("✕ FAIL", statusW))
				}
			}

			// URL cell
			urlCell := rText.Render(padRight(truncatePlain(entry.URL, urlW), urlW))

			// Latency cell
			latStr := "—"
			if entry.Checked && entry.Status.Latency > 0 {
				latStr = fmt.Sprintf("%dms", entry.Status.Latency.Milliseconds())
			}
			latCell := rMuted.Render(padLeft(latStr, latW))
			if !t.NoColor && entry.Checked && entry.Status.OK && entry.Status.Latency > 0 {
				ms := entry.Status.Latency.Milliseconds()
				latFg := t.Palette.Success
				if ms > 800 {
					latFg = t.Palette.Warning
				} else if ms > 400 {
					latFg = t.Palette.Text
				}
				latCell = lipgloss.NewStyle().Background(rowBg).Foreground(latFg).Render(padLeft(latStr, latW))
			}

			row := curMark + actMark + stCell + sp + urlCell + sp + latCell
			if showDetail {
				det := ""
				if entry.Checked {
					if entry.Status.OK {
						if entry.Status.Status > 0 {
							det = fmt.Sprintf("HTTP %d", entry.Status.Status)
						} else {
							det = "reachable"
						}
					} else {
						det = firstNonEmpty(entry.Status.Error, "unreachable")
					}
				}
				detCell := rMuted.Render(padRight(truncatePlain(det, detailW), detailW))
				row += sp + sp + detCell
			}

			rowLines = append(rowLines, fitLineWidth(row, innerW, rBgStyle, !t.NoColor))
		}
	}

	var lines []string
	lines = append(lines, hdr, divLine)
	lines = append(lines, rowLines...)
	if showSpacer {
		lines = append(lines, fitLineWidth("", innerW, bgStyle, !t.NoColor))
	}
	lines = append(lines, divLine)
	footer := renderModalKeyStrip(t, []keyHintPair{
		{"j/k", "select"},
		{"Enter", "switch"},
		{"r", "re-check"},
		{"Esc", "close"},
	}, max(8, innerW-2))
	lines = append(lines, fitLineWidth(leadPad+footer, innerW, bgStyle, !t.NoColor))

	rightTitle := "★ active"
	if t.NoColor {
		rightTitle = "* active"
	}
	boxH := min(maxH, len(lines)+2)
	return renderTitledBox("◈ Mirror Switcher & Health", rightTitle, strings.Join(lines, "\n"), maxW, boxH, t.Palette.FocusBorder, t.Palette.Accent, t.NoColor, true, bg)
}

// --- Filter Editor Modal ---

func renderFiltersModal(m Model, totalW, totalH int) string {
	t := m.Theme
	ff := m.FilterForm

	maxW := min(78, totalW-4)
	if maxW < 38 {
		maxW = max(24, totalW-2)
	}
	maxH := min(totalH-2, 22)
	if maxH < 7 {
		maxH = max(5, totalH)
	}
	innerW := maxW - 2
	bg := t.Palette.Surface

	bgStyle := lipgloss.NewStyle()
	leadPad := " "
	if !t.NoColor {
		bgStyle = lipgloss.NewStyle().Background(bg)
		leadPad = bgStyle.Render(" ")
	}

	labelW := 13
	valW := max(12, innerW-labelW-4)

	renderSectionRow := func(secIdx int, label, value string) string {
		active := ff.Section == secIdx
		cur := "  "
		if active {
			if t.NoColor {
				cur = "> "
			} else {
				cur = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Accent).Bold(true).Render("▸ ")
			}
		} else if !t.NoColor {
			cur = bgStyle.Render("  ")
		}

		lbl := padRight(label, labelW)
		if !t.NoColor {
			if active {
				lbl = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Accent).Bold(true).Render(lbl)
			} else {
				lbl = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Muted).Render(lbl)
			}
		}
		sp := " "
		if !t.NoColor {
			sp = bgStyle.Render(" ")
		}
		return fitLineWidth(cur+lbl+sp+value, innerW, bgStyle, !t.NoColor)
	}

	type formRow struct {
		sec  int
		line string
	}
	var formRows []formRow
	addRow := func(sec int, line string) {
		formRows = append(formRows, formRow{sec: sec, line: line})
	}

	// Section 0: Topics checkboxes (may wrap to 2 lines cleanly)
	topicLines := renderCheckboxGroup(t, TopicOptions, ff.Topics, ff.Section == 0, ff.ItemCursor, valW, bg)
	for i, tl := range topicLines {
		if i == 0 {
			addRow(0, renderSectionRow(0, "Topics", tl))
		} else {
			indent := repeatStr(" ", labelW+3)
			if !t.NoColor {
				indent = bgStyle.Render(indent)
			}
			addRow(0, fitLineWidth(indent+tl, innerW, bgStyle, !t.NoColor))
		}
	}

	// Section 1: Columns checkboxes
	colLines := renderCheckboxGroup(t, ColumnOptions, ff.Columns, ff.Section == 1, ff.ItemCursor, valW, bg)
	for i, cl := range colLines {
		if i == 0 {
			addRow(1, renderSectionRow(1, "Columns", cl))
		} else {
			indent := repeatStr(" ", labelW+3)
			if !t.NoColor {
				indent = bgStyle.Render(indent)
			}
			addRow(1, fitLineWidth(indent+cl, innerW, bgStyle, !t.NoColor))
		}
	}

	addRow(-1, fitLineWidth("", innerW, bgStyle, !t.NoColor))

	// Section 2 & 3: Extensions and Language text inputs — size textinput.Width to fit boxW cleanly (no bogus ellipsis).
	inputBoxW := min(valW, 38)
	inputTextW := max(6, inputBoxW-3)

	extIn := ff.ExtInput
	extIn.Prompt = ""
	extIn.Width = inputTextW
	extRaw := stripNewlines(extIn.View())
	if t.NoColor {
		extRaw = ansi.Strip(extRaw)
	}
	extVal := renderFilterInputBox(t, extRaw, ff.Section == 2, inputBoxW, bg)
	addRow(2, renderSectionRow(2, "Extensions", extVal))

	langIn := ff.LangInput
	langIn.Prompt = ""
	langIn.Width = inputTextW
	langRaw := stripNewlines(langIn.View())
	if t.NoColor {
		langRaw = ansi.Strip(langRaw)
	}
	langVal := renderFilterInputBox(t, langRaw, ff.Section == 3, inputBoxW, bg)
	addRow(3, renderSectionRow(3, "Language", langVal))

	addRow(-1, fitLineWidth("", innerW, bgStyle, !t.NoColor))

	// Section 4: Sort field selector
	sortIdx := ff.SortIdx
	if sortIdx < 0 || sortIdx >= len(SortOptions) {
		sortIdx = 0
	}
	sortLabel := SortOptions[sortIdx].Label
	sortVal := renderSelectorPill(t, "◀ "+sortLabel+" ▶", ff.Section == 4, bg)
	addRow(4, renderSectionRow(4, "Sort By", sortVal))

	// Section 5: Order toggle
	orderVal := renderSegmentedControl(t, []string{"↓ desc", "↑ asc"}, boolToIdx(!ff.OrderDesc), ff.Section == 5, bg)
	addRow(5, renderSectionRow(5, "Order", orderVal))

	// Section 6: Per-Page segmented control
	perIdx := 0
	perLabels := make([]string, len(PerPageOptions))
	for i, pp := range PerPageOptions {
		perLabels[i] = fmt.Sprintf("%d", pp)
		if pp == ff.PerPage {
			perIdx = i
		}
	}
	perVal := renderSegmentedControl(t, perLabels, perIdx, ff.Section == 6, bg)
	addRow(6, renderSectionRow(6, "Per Page", perVal))

	// Section 7: Google Mode toggle
	googleVal := renderSegmentedControl(t, []string{"OFF", "ON"}, boolToIdx(ff.GoogleMode), ff.Section == 7, bg)
	addRow(7, renderSectionRow(7, "Google Mode", googleVal))

	// Pin divider + footer at bottom and scroll formRows around active section if terminal height is tight.
	maxInnerH := max(3, maxH-2)
	showBottomSpacer := maxInnerH >= len(formRows)+3
	footerOverhead := 2
	if showBottomSpacer {
		footerOverhead = 3
	}
	availBody := max(1, maxInnerH-footerOverhead)

	startIdx := 0
	if len(formRows) > availBody {
		activeRow := 0
		for i, r := range formRows {
			if r.sec == ff.Section {
				activeRow = i
				break
			}
		}
		if activeRow >= availBody {
			startIdx = activeRow - availBody + 1
		}
		if startIdx+availBody > len(formRows) {
			startIdx = max(0, len(formRows)-availBody)
		}
	}
	endIdx := min(len(formRows), startIdx+availBody)

	lines := make([]string, 0, (endIdx-startIdx)+footerOverhead)
	for i := startIdx; i < endIdx; i++ {
		lines = append(lines, formRows[i].line)
	}
	if showBottomSpacer {
		lines = append(lines, fitLineWidth("", innerW, bgStyle, !t.NoColor))
	}

	div := repeatStr("─", max(4, innerW-2))
	if !t.NoColor {
		div = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Border).Render(div)
	}
	lines = append(lines, fitLineWidth(leadPad+div, innerW, bgStyle, !t.NoColor))

	footer := renderModalKeyStrip(t, []keyHintPair{
		{"Tab/j/k", "move"},
		{"h/l", "item"},
		{"Space", "toggle"},
		{"Enter", "apply"},
		{"^R", "reset"},
		{"Esc", "close"},
	}, max(8, innerW-2))
	lines = append(lines, fitLineWidth(leadPad+footer, innerW, bgStyle, !t.NoColor))

	boxH := min(maxH, len(lines)+2)
	return renderTitledBox("◈ Search & Result Filters", "Enter apply", strings.Join(lines, "\n"), maxW, boxH, t.Palette.FocusBorder, t.Palette.Accent, t.NoColor, true, bg)
}

func renderCheckboxGroup(t Theme, opts []FilterOption, checked map[string]bool, sectionActive bool, cursor int, maxW int, bg lipgloss.TerminalColor) []string {
	var lines []string
	curLine := ""
	curW := 0
	sp := "  "
	if !t.NoColor {
		sp = lipgloss.NewStyle().Background(bg).Render("  ")
	}

	for i, opt := range opts {
		isChecked := checked[opt.Code]
		isCur := sectionActive && i == cursor

		box := "[ ]"
		if isChecked {
			box = "[x]"
		}
		raw := fmt.Sprintf("%s %s(%s)", box, opt.Label, opt.Code)

		var chip string
		if t.NoColor {
			if isCur {
				chip = ">" + raw + "<"
			} else {
				chip = raw
			}
		} else {
			st := lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Muted)
			if isChecked {
				st = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Text)
			}
			if isCur {
				st = lipgloss.NewStyle().Background(t.Palette.SelectedBg).Foreground(t.Palette.Accent).Bold(true)
			}
			chip = st.Render(raw)
		}

		cw := lipgloss.Width(chip)
		if curLine == "" {
			curLine = chip
			curW = cw
			continue
		}
		if curW+2+cw <= maxW {
			curLine += sp + chip
			curW += 2 + cw
		} else {
			lines = append(lines, curLine)
			curLine = chip
			curW = cw
		}
	}
	if curLine != "" {
		lines = append(lines, curLine)
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines
}

func renderFilterInputBox(t Theme, content string, active bool, boxW int, bg lipgloss.TerminalColor) string {
	innerW := max(6, boxW-2)
	// Clip cleanly without adding a synthetic "…"; bubbles/textinput scrolls long values itself.
	clipped := ansi.Truncate(content, innerW, "")
	if t.NoColor {
		trimmed := strings.TrimRight(clipped, " ")
		if active {
			return "[ " + padRight(trimmed, innerW) + " ]"
		}
		return "  " + padRight(trimmed, innerW)
	}
	boxBg := t.Palette.BarBg
	if active {
		boxBg = t.Palette.SelectedBg
	}
	st := lipgloss.NewStyle().Background(boxBg).Foreground(t.Palette.Text).Padding(0, 1)
	return st.Render(fitLineWidth(clipped, innerW, lipgloss.NewStyle().Background(boxBg), true))
}

func renderSelectorPill(t Theme, text string, active bool, bg lipgloss.TerminalColor) string {
	if t.NoColor {
		if active {
			return "[" + text + "]"
		}
		return text
	}
	if active {
		return lipgloss.NewStyle().Background(t.Palette.SelectedBg).Foreground(t.Palette.Accent).Bold(true).Padding(0, 1).Render(text)
	}
	return lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(t.Palette.Text).Padding(0, 1).Render(text)
}

func renderSegmentedControl(t Theme, labels []string, activeIdx int, sectionActive bool, bg lipgloss.TerminalColor) string {
	var parts []string
	sp := " "
	if !t.NoColor {
		sp = lipgloss.NewStyle().Background(bg).Render(" ")
	}
	for i, lbl := range labels {
		sel := i == activeIdx
		if t.NoColor {
			if sel {
				parts = append(parts, "["+lbl+"]")
			} else {
				parts = append(parts, " "+lbl+" ")
			}
			continue
		}
		switch {
		case sel && sectionActive:
			parts = append(parts, lipgloss.NewStyle().Background(t.Palette.Accent).Foreground(t.Palette.AccentFg).Bold(true).Padding(0, 1).Render(lbl))
		case sel:
			parts = append(parts, lipgloss.NewStyle().Background(t.Palette.SelectedBg).Foreground(t.Palette.Primary).Bold(true).Padding(0, 1).Render(lbl))
		default:
			parts = append(parts, lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(t.Palette.Muted).Padding(0, 1).Render(lbl))
		}
	}
	return strings.Join(parts, sp)
}

// renderModalKeyStrip fits whole key-hint pairs inside maxW so no hint is ever clipped mid-word.
func renderModalKeyStrip(t Theme, hints []keyHintPair, maxW int) string {
	bg := t.Palette.Surface
	sp := "  "
	if !t.NoColor {
		sp = lipgloss.NewStyle().Background(bg).Render("  ")
	}

	var b strings.Builder
	curW := 0
	for _, h := range hints {
		var seg string
		if t.NoColor {
			seg = h.key + " " + h.desc
		} else {
			k := lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Primary).Bold(true).Render(h.key)
			d := lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Muted).Render(" " + h.desc)
			seg = k + d
		}
		segW := lipgloss.Width(seg)
		sepW := 0
		if curW > 0 {
			sepW = 2
		}
		if curW > 0 && curW+sepW+segW > maxW {
			break
		}
		if curW > 0 {
			b.WriteString(sp)
			curW += sepW
		}
		b.WriteString(seg)
		curW += segW
	}
	return b.String()
}

func boolToIdx(b bool) int {
	if b {
		return 1
	}
	return 0
}

// --- Floating Toast Notification Card ---

// renderToast renders a compact Limoni ToastManager rounded card anchored bottom-right.
func renderToast(m Model, maxW int) string {
	if m.Toast == nil || maxW < 14 {
		return ""
	}
	t := m.Theme
	toast := m.Toast

	borderColor := t.Palette.Primary
	titleColor := t.Palette.Primary
	plainBadge := "ℹ INFO"
	if t.NoColor {
		plainBadge = "[INFO]"
	}
	switch toast.Level {
	case ToastSuccess:
		borderColor = t.Palette.Success
		titleColor = t.Palette.Success
		if t.NoColor {
			plainBadge = "[OK]"
		} else {
			plainBadge = "✓ OK"
		}
	case ToastWarning:
		borderColor = t.Palette.Warning
		titleColor = t.Palette.Warning
		if t.NoColor {
			plainBadge = "[WARN]"
		} else {
			plainBadge = "⚠ WARN"
		}
	case ToastError:
		borderColor = t.Palette.Error
		titleColor = t.Palette.Error
		if t.NoColor {
			plainBadge = "[ERR]"
		} else {
			plainBadge = "✕ ERR"
		}
	}

	title := sanitizeSingleLine(toast.Title)
	msg := sanitizeSingleLine(toast.Message)

	headerTitle := plainBadge
	if title != "" {
		headerTitle = plainBadge + " " + title
	}

	innerMax := maxW - 4 // borders (2) + side padding (2)
	if innerMax < 8 {
		innerMax = 8
	}

	contentText := msg
	if contentText == "" {
		contentText = title
		headerTitle = plainBadge
	}

	contentLine := truncatePlain(contentText, innerMax)
	desiredW := max(lipgloss.Width(headerTitle)+6, lipgloss.Width(contentLine)+4)
	cardW := min(maxW, max(20, desiredW))
	innerW := cardW - 2

	body := " " + truncatePlain(contentText, max(4, innerW-2))
	if !t.NoColor {
		body = lipgloss.NewStyle().Background(t.Palette.Surface).Foreground(t.Palette.Text).Render(body)
	}

	return renderTitledBox(headerTitle, "", body, cardW, 3, borderColor, titleColor, t.NoColor, true, t.Palette.Surface)
}

func centerLineStyled(s string, width int, padStyle lipgloss.Style, applyPad bool) string {
	sw := lipgloss.Width(s)
	if sw >= width {
		return truncateStyled(s, width)
	}
	left := (width - sw) / 2
	right := width - sw - left
	lp := repeatStr(" ", left)
	rp := repeatStr(" ", right)
	if applyPad {
		lp = padStyle.Render(lp)
		rp = padStyle.Render(rp)
	}
	return lp + s + rp
}
