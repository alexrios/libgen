package tui

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// renderHeaderBar renders the 1-line Limoni zest-inspired top header bar.
func renderHeaderBar(m Model, width int) string {
	t := m.Theme
	bar := t.Bar
	barMuted := t.BarMuted

	// Brand pill: ◈ libgen
	brand := t.BrandPill.Render(" ◈ libgen ")
	if t.NoColor {
		brand = "[libgen]"
	}

	// Left status: spinner + query + result counts
	var leftParts []string
	leftParts = append(leftParts, brand)

	if m.Searching {
		spin := spinnerGlyph(m)
		if !t.NoColor {
			spin = lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(t.Palette.Accent).Bold(true).Render(spin)
		}
		qLabel := truncatePlain(m.Query, 24)
		if qLabel != "" {
			leftParts = append(leftParts, spin+bar.Render(" Searching \""+qLabel+"\"…"))
		} else {
			leftParts = append(leftParts, spin+bar.Render(" Searching…"))
		}
	} else if m.Query != "" {
		qText := truncatePlain(m.Query, max(12, width/4))
		qStyle := bar
		if !t.NoColor {
			qStyle = bar.Bold(true)
		}
		leftParts = append(leftParts, qStyle.Render("\""+qText+"\""))

		if m.Result != nil {
			countSummary := formatResultCounts(m)
			leftParts = append(leftParts, barMuted.Render("· "+countSummary))
		}
	} else {
		leftParts = append(leftParts, barMuted.Render("Ready"))
	}

	left := strings.Join(leftParts, bar.Render(" "))

	// Right status: mirror health + output dir + downloads pill
	mirrorPill := renderMirrorStatusPill(m)
	dlPill := renderHeaderDownloadsPill(m)
	outPill := ""
	if width >= 100 && m.OutputDir != "" {
		outPill = barMuted.Render("out: " + shortenHomePath(m.OutputDir, 18))
	}

	right := joinBarSegments(bar, dlPill, outPill, mirrorPill)

	// Fit left + right on exact width, dropping low-priority right items if cramped.
	minGap := 2
	if lipgloss.Width(left)+minGap+lipgloss.Width(right) > width {
		right = joinBarSegments(bar, dlPill, mirrorPill)
	}
	if lipgloss.Width(left)+minGap+lipgloss.Width(right) > width {
		right = mirrorPill
	}
	if lipgloss.Width(left)+minGap+lipgloss.Width(right) > width {
		availLeft := width - lipgloss.Width(right) - minGap
		if availLeft < 10 {
			right = ""
			left = truncateStyled(left, width)
		} else {
			left = truncateStyled(left, availLeft)
		}
	}

	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 0 {
		gap = 0
	}
	return fitLineWidth(left+bar.Render(repeatStr(" ", gap))+right, width, bar, !t.NoColor)
}

func formatResultCounts(m Model) string {
	if m.Result == nil {
		return ""
	}
	shown := len(m.VisibleBooks)
	pageTotal := len(m.Result.Books)
	total := m.Result.TotalResults
	page := m.Result.Page
	if page <= 0 {
		page = 1
	}
	totalPages := m.Result.TotalPages
	if totalPages <= 0 {
		totalPages = 1
	}

	var parts []string
	if shown != pageTotal {
		parts = append(parts, fmt.Sprintf("%d/%d filtered", shown, pageTotal))
	} else {
		parts = append(parts, fmt.Sprintf("%d shown", shown))
	}
	if total > 0 {
		parts = append(parts, fmt.Sprintf("%s total", formatIntComma(total)))
	}
	parts = append(parts, fmt.Sprintf("p.%d/%d", page, totalPages))
	return strings.Join(parts, " · ")
}

func renderMirrorStatusPill(m Model) string {
	t := m.Theme
	host := shortMirrorHost(m.ActiveMirror)
	if host == "" {
		host = "libgen"
	}

	if t.NoColor {
		if m.ActiveMirrorErr != "" {
			return "[ERR " + host + "]"
		}
		if m.ActiveMirrorLatency > 0 {
			return fmt.Sprintf("[OK %s %dms]", host, m.ActiveMirrorLatency.Milliseconds())
		}
		return "[" + host + "]"
	}

	barBg := t.Palette.BarBg
	if m.ActiveMirrorErr != "" {
		dot := lipgloss.NewStyle().Background(barBg).Foreground(t.Palette.Error).Bold(true).Render("✕ ")
		txt := lipgloss.NewStyle().Background(barBg).Foreground(t.Palette.Error).Render(host)
		return dot + txt + t.Bar.Render(" ")
	}
	if m.ActiveMirrorLatency > 0 {
		ms := m.ActiveMirrorLatency.Milliseconds()
		dotColor := t.Palette.Success
		if ms > 800 {
			dotColor = t.Palette.Warning
		}
		dot := lipgloss.NewStyle().Background(barBg).Foreground(dotColor).Bold(true).Render("● ")
		txt := t.Bar.Render(host)
		lat := t.BarMuted.Render(fmt.Sprintf(" %dms ", ms))
		return dot + txt + lat
	}
	dot := lipgloss.NewStyle().Background(barBg).Foreground(t.Palette.Primary).Render("● ")
	return dot + t.Bar.Render(host+" ")
}

func renderHeaderDownloadsPill(m Model) string {
	if len(m.Downloads) == 0 {
		return ""
	}
	active := m.ActiveDownloadCount()
	done := m.CompletedDownloadCount()
	failed := m.FailedDownloadCount()
	t := m.Theme

	var segs []string
	if active > 0 {
		s := fmt.Sprintf("↓%d", active)
		if !t.NoColor {
			s = lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(t.Palette.Primary).Bold(true).Render(s)
		}
		segs = append(segs, s)
	}
	if done > 0 {
		s := fmt.Sprintf("✓%d", done)
		if !t.NoColor {
			s = lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(t.Palette.Success).Bold(true).Render(s)
		}
		segs = append(segs, s)
	}
	if failed > 0 {
		s := fmt.Sprintf("✕%d", failed)
		if !t.NoColor {
			s = lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(t.Palette.Error).Bold(true).Render(s)
		}
		segs = append(segs, s)
	}
	if len(segs) == 0 {
		return ""
	}
	return strings.Join(segs, t.Bar.Render(" "))
}

func joinBarSegments(bar lipgloss.Style, segs ...string) string {
	var nonEmpty []string
	for _, s := range segs {
		if s != "" {
			nonEmpty = append(nonEmpty, s)
		}
	}
	return strings.Join(nonEmpty, bar.Render("  "))
}

// renderSearchBar renders the 1-line search input bar below the header.
func renderSearchBar(m Model, width int) string {
	t := m.Theme
	bar := t.Bar

	focused := m.Focus == FocusSearch && m.Modal == ModalNone
	var pill string
	if t.NoColor {
		if focused {
			pill = "[/]"
		} else {
			pill = " / "
		}
	} else if focused {
		pill = t.SearchPill.Render(" / ")
	} else {
		pill = t.SearchDim.Render(" / ")
	}

	// Right badges / hints
	var rightParts []string
	if m.SearchOpts.GoogleMode {
		gBadge := "[G]"
		if !t.NoColor {
			gBadge = lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(t.Palette.Secondary).Bold(true).Render("[G]")
		}
		rightParts = append(rightParts, gBadge)
	}
	if focused && width >= 66 {
		hint := t.KeyHint.Render("Enter") + t.KeyDesc.Render(" search ") + t.KeyHint.Render("Esc") + t.KeyDesc.Render(" cancel ")
		rightParts = append(rightParts, hint)
	} else if !focused && width >= 72 && m.Query == "" {
		rightParts = append(rightParts, t.BarMuted.Render("Press / to search "))
	}

	right := strings.Join(rightParts, bar.Render(" "))
	rightW := lipgloss.Width(right)
	pillW := lipgloss.Width(pill)

	availInput := width - pillW - rightW - 2
	if availInput < 8 {
		right = ""
		rightW = 0
		availInput = width - pillW - 2
	}
	if availInput < 4 {
		availInput = 4
	}

	// Work on a value copy of SearchInput to adapt width cleanly for this render frame.
	si := m.SearchInput
	si.Prompt = ""
	if availInput > 2 {
		si.Width = availInput - 1
	} else {
		si.Width = availInput
	}
	if !t.NoColor {
		si.TextStyle = lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(t.Palette.Text)
		si.PlaceholderStyle = lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(t.Palette.Muted)
	}
	rawInput := stripNewlines(si.View())
	if t.NoColor {
		rawInput = ansi.Strip(rawInput)
	}
	inputView := truncateStyled(rawInput, availInput)
	inputW := lipgloss.Width(inputView)

	gap := width - pillW - 1 - inputW - rightW
	if gap < 0 {
		gap = 0
	}

	line := pill + bar.Render(" ") + inputView + bar.Render(repeatStr(" ", gap)) + right
	return fitLineWidth(line, width, bar, !t.NoColor)
}

// renderFilterStrip renders the 1-line compact filter pill strip.
func renderFilterStrip(m Model, width int) string {
	t := m.Theme
	hasFilters := m.HasActiveFilters()

	var pills []string

	// Topics pill
	topicLabel, topicActive := summarizeTopics(m.SearchOpts.Topics)
	pills = append(pills, renderFilterPill(t, "Topics: "+topicLabel, topicActive))

	// Extension pill
	if len(m.ExtFilter) > 0 {
		pills = append(pills, renderFilterPill(t, "Ext: "+strings.Join(m.ExtFilter, ","), true))
	} else if width >= 92 {
		pills = append(pills, renderFilterPill(t, "Ext: All", false))
	}

	// Language pill
	if m.LangFilter != "" {
		pills = append(pills, renderFilterPill(t, "Lang: "+truncatePlain(m.LangFilter, 12), true))
	}

	// Sort pill
	sortLabel := "default"
	sortActive := false
	if m.SearchOpts.SortBy != "" {
		sortLabel = m.SearchOpts.SortBy
		sortActive = true
		arrow := "↓"
		if strings.EqualFold(m.SearchOpts.OrderMode, "asc") {
			arrow = "↑"
		}
		sortLabel += " " + arrow
	}
	pills = append(pills, renderFilterPill(t, "Sort: "+sortLabel, sortActive))

	// Columns pill (only when non-default or wide screen)
	colLabel, colActive := summarizeColumns(m.SearchOpts.Columns)
	if colActive || width >= 115 {
		pills = append(pills, renderFilterPill(t, "Cols: "+colLabel, colActive))
	}

	// Per-page pill (only when non-default)
	if m.SearchOpts.PerPage > 0 && m.SearchOpts.PerPage != 25 {
		pills = append(pills, renderFilterPill(t, fmt.Sprintf("Per: %d", m.SearchOpts.PerPage), true))
	}

	// Right-side action cues
	var cues []string
	if hasFilters {
		cues = append(cues, renderInlineKeyCue(t, "c", "clear"))
	}
	cues = append(cues, renderInlineKeyCue(t, "f", "filters"))
	right := strings.Join(cues, "  ")
	rightW := lipgloss.Width(right)

	// Assemble as many pills as fit without overflowing width.
	maxLeft := width - rightW - 2
	if maxLeft < 10 {
		right = ""
		rightW = 0
		maxLeft = width
	}

	var leftBuilder strings.Builder
	leftBuilder.WriteString(" ")
	curW := 1
	for i, p := range pills {
		pw := lipgloss.Width(p)
		sep := ""
		sepW := 0
		if i > 0 {
			sep = " "
			sepW = 1
		}
		if curW+sepW+pw > maxLeft {
			break
		}
		leftBuilder.WriteString(sep)
		leftBuilder.WriteString(p)
		curW += sepW + pw
	}

	left := leftBuilder.String()
	rightPad := ""
	if right != "" {
		rightPad = " "
	}
	gap := width - lipgloss.Width(left) - rightW - len(rightPad)
	if gap < 0 {
		gap = 0
	}
	return fitLineWidth(left+repeatStr(" ", gap)+right+rightPad, width, lipgloss.NewStyle(), false)
}

func renderFilterPill(t Theme, label string, active bool) string {
	if t.NoColor {
		if active {
			return "[*" + label + "]"
		}
		return "[" + label + "]"
	}
	if active {
		return t.PillActive.Render(label)
	}
	return t.Pill.Render(label)
}

func renderInlineKeyCue(t Theme, keyStr, desc string) string {
	if t.NoColor {
		return "[" + keyStr + "] " + desc
	}
	k := lipgloss.NewStyle().Foreground(t.Palette.Primary).Bold(true).Render("[" + keyStr + "]")
	d := t.Muted.Render(" " + desc)
	return k + d
}

func summarizeTopics(codes []string) (string, bool) {
	if len(codes) == 0 || len(codes) >= len(TopicOptions) {
		return "All", false
	}
	labels := make([]string, 0, len(codes))
	for _, c := range codes {
		found := c
		for _, opt := range TopicOptions {
			if opt.Code == c {
				found = opt.Label
				break
			}
		}
		labels = append(labels, found)
	}
	if len(labels) <= 2 {
		return strings.Join(labels, ","), true
	}
	return fmt.Sprintf("%s+%d", labels[0], len(labels)-1), true
}

func summarizeColumns(codes []string) (string, bool) {
	if len(codes) == 0 || len(codes) >= len(ColumnOptions) {
		return "All", false
	}
	labels := make([]string, 0, len(codes))
	for _, c := range codes {
		found := c
		for _, opt := range ColumnOptions {
			if opt.Code == c {
				found = opt.Label
				break
			}
		}
		labels = append(labels, found)
	}
	if len(labels) <= 2 {
		return strings.Join(labels, ","), true
	}
	return fmt.Sprintf("%s+%d", labels[0], len(labels)-1), true
}

func shortMirrorHost(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
		return u.Host
	}
	return strings.TrimPrefix(strings.TrimPrefix(rawURL, "https://"), "http://")
}

func shortenHomePath(p string, maxW int) string {
	if home, err := os.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(p, home) {
		p = "~" + strings.TrimPrefix(p, home)
	}
	return truncatePlain(p, maxW)
}
