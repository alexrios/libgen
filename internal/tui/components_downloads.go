package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

// renderDownloadDrawer renders the collapsible Limoni download progress drawer at the bottom of the body.
func renderDownloadDrawer(m Model, w, h int, focused bool) string {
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

	active := m.ActiveDownloadCount()
	done := m.CompletedDownloadCount()
	failed := m.FailedDownloadCount()

	var counts []string
	if active > 0 {
		counts = append(counts, fmt.Sprintf("%d active", active))
	}
	if done > 0 {
		counts = append(counts, fmt.Sprintf("%d done", done))
	}
	if failed > 0 {
		counts = append(counts, fmt.Sprintf("%d failed", failed))
	}
	title := prefix + "Downloads"
	if len(counts) > 0 {
		title += " (" + strings.Join(counts, " · ") + ")"
	}

	rightTitle := "[D] hide · [x] cancel/clear"
	if w < 64 {
		rightTitle = "[D] hide"
	}

	innerW := w - 2
	rowsAvail := h - 2
	if innerW < 8 || rowsAvail < 1 {
		return renderTitledBox(title, rightTitle, "", w, h, borderColor, titleColor, t.NoColor, false, t.Palette.Surface)
	}

	total := len(m.Downloads)
	if total == 0 {
		return renderTitledBox(title, rightTitle, " "+t.Muted.Render("No downloads yet."), w, h, borderColor, titleColor, t.NoColor, false, t.Palette.Surface)
	}

	// Keep DownloadCursor visible inside the drawer window.
	cursor := m.DownloadCursor
	if cursor < 0 {
		cursor = 0
	}
	if cursor >= total {
		cursor = total - 1
	}
	start := 0
	if cursor >= rowsAvail {
		start = cursor - rowsAvail + 1
	}
	if start+rowsAvail > total {
		start = max(0, total-rowsAvail)
	}

	lines := make([]string, 0, rowsAvail)
	for i := 0; i < rowsAvail; i++ {
		idx := start + i
		if idx >= total {
			lines = append(lines, repeatStr(" ", innerW))
			continue
		}
		item := m.Downloads[idx]
		selected := focused && idx == cursor
		lines = append(lines, renderDownloadRow(m, item, selected, innerW))
	}

	return renderTitledBox(title, rightTitle, strings.Join(lines, "\n"), w, h, borderColor, titleColor, t.NoColor, false, t.Palette.Surface)
}

func renderDownloadRow(m Model, item *DownloadItem, selected bool, w int) string {
	t := m.Theme
	if item == nil {
		return repeatStr(" ", w)
	}

	bgStyle := lipgloss.NewStyle()
	textStyle := t.RowNormal
	mutedStyle := t.Muted
	applyBg := false
	if selected && !t.NoColor {
		bg := t.Palette.SelectedBg
		bgStyle = lipgloss.NewStyle().Background(bg)
		textStyle = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Text).Bold(true)
		mutedStyle = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Muted)
		applyBg = true
	}

	cursorStr := "  "
	if selected {
		if t.NoColor {
			cursorStr = "> "
		} else {
			cursorStr = lipgloss.NewStyle().Background(t.Palette.SelectedBg).Foreground(t.Palette.Accent).Bold(true).Render("▸ ")
		}
	} else if !t.NoColor && applyBg {
		cursorStr = bgStyle.Render("  ")
	}

	icon := renderDownloadIcon(m, item, selected)
	sp := " "
	if applyBg {
		sp = bgStyle.Render(" ")
	}

	name := firstNonEmpty(item.FileName, item.Title, item.MD5, "download")

	// Build right-side status/progress summary according to lifecycle state.
	var statusPart string
	switch item.Status {
	case DownloadRunning:
		statusPart = renderDownloadProgressPart(m, item, w, selected)
	case DownloadQueued:
		statusPart = mutedStyle.Render("Queued…")
	case DownloadResolving:
		txt := firstNonEmpty(item.StatusText, "Resolving download link…")
		statusPart = mutedStyle.Render(truncatePlain(txt, max(12, w/2)))
	case DownloadRetrying:
		txt := firstNonEmpty(item.StatusText, "Retrying…")
		if t.NoColor {
			statusPart = "[RETRY] " + truncatePlain(txt, max(12, w/2))
		} else {
			st := lipgloss.NewStyle().Foreground(t.Palette.Warning).Bold(true)
			if selected {
				st = st.Background(t.Palette.SelectedBg)
			}
			statusPart = st.Render(truncatePlain(txt, max(14, w/2)))
		}
	case DownloadFallback:
		if item.Downloaded > 0 {
			ipfsTag := "[IPFS]"
			if !t.NoColor {
				st := lipgloss.NewStyle().Foreground(t.Palette.Secondary).Bold(true)
				if selected {
					st = st.Background(t.Palette.SelectedBg)
				}
				ipfsTag = st.Render("◈ IPFS")
			}
			progW := max(24, w-8)
			statusPart = ipfsTag + sp + renderDownloadProgressPart(m, item, progW, selected)
		} else {
			txt := firstNonEmpty(item.StatusText, "IPFS fallback…")
			if t.NoColor {
				statusPart = "[IPFS] " + truncatePlain(txt, max(12, w/2))
			} else {
				st := lipgloss.NewStyle().Foreground(t.Palette.Secondary).Bold(true)
				if selected {
					st = st.Background(t.Palette.SelectedBg)
				}
				statusPart = st.Render(truncatePlain(txt, max(14, w/2)))
			}
		}
	case DownloadDone:
		badge := "Saved"
		if item.MD5Verified {
			badge = "Saved (MD5 ok)"
		}
		sizeStr := ""
		if item.Downloaded > 0 {
			sizeStr = "  " + m.FormatBytes(item.Downloaded)
		}
		if t.NoColor {
			statusPart = "[OK] " + badge + sizeStr
		} else {
			st := lipgloss.NewStyle().Foreground(t.Palette.Success).Bold(true)
			if selected {
				st = st.Background(t.Palette.SelectedBg)
			}
			statusPart = st.Render(badge) + mutedStyle.Render(sizeStr)
		}
	case DownloadFailed:
		errTxt := firstNonEmpty(item.Error, "download error")
		maxErr := max(10, (w*55)/100-12)
		if t.NoColor {
			statusPart = "Failed: " + truncatePlain(errTxt, maxErr) + " [r retry]"
		} else {
			errStyle := lipgloss.NewStyle().Foreground(t.Palette.Error).Bold(true)
			hintStyle := lipgloss.NewStyle().Foreground(t.Palette.Primary).Bold(true)
			if selected {
				errStyle = errStyle.Background(t.Palette.SelectedBg)
				hintStyle = hintStyle.Background(t.Palette.SelectedBg)
			}
			statusPart = errStyle.Render("Failed: "+truncatePlain(errTxt, maxErr)) + sp + hintStyle.Render("[r retry]")
		}
	case DownloadCanceled:
		statusPart = mutedStyle.Render("Canceled [x dismiss]")
	}

	prefixW := lipgloss.Width(cursorStr) + lipgloss.Width(icon) + 1
	statusW := lipgloss.Width(statusPart)
	nameMaxW := w - prefixW - statusW - 2
	if nameMaxW < 10 {
		nameMaxW = max(8, w/3)
	}
	nameRendered := textStyle.Render(truncatePlain(name, nameMaxW))

	left := cursorStr + icon + sp + nameRendered
	gap := w - lipgloss.Width(left) - statusW
	if gap < 2 {
		// Re-truncate statusPart if row is ultra-tight.
		availStatus := w - lipgloss.Width(left) - 2
		if availStatus > 4 {
			statusPart = truncateStyled(statusPart, availStatus)
			gap = w - lipgloss.Width(left) - lipgloss.Width(statusPart)
		} else {
			statusPart = ""
			gap = w - lipgloss.Width(left)
		}
	}
	if gap < 0 {
		gap = 0
	}

	gapStr := repeatStr(" ", gap)
	if applyBg {
		gapStr = bgStyle.Render(gapStr)
	}

	return fitLineWidth(left+gapStr+statusPart, w, bgStyle, applyBg)
}

func renderDownloadIcon(m Model, item *DownloadItem, selected bool) string {
	t := m.Theme
	styleFor := func(fg lipgloss.TerminalColor) lipgloss.Style {
		s := lipgloss.NewStyle().Foreground(fg).Bold(true)
		if selected {
			s = s.Background(t.Palette.SelectedBg)
		}
		return s
	}

	switch item.Status {
	case DownloadQueued, DownloadResolving, DownloadRunning:
		if t.NoColor {
			return "*"
		}
		return styleFor(t.Palette.Primary).Render(spinnerGlyph(m))
	case DownloadRetrying:
		if t.NoColor {
			return "R"
		}
		return styleFor(t.Palette.Warning).Render("↻")
	case DownloadFallback:
		if t.NoColor {
			return "I"
		}
		return styleFor(t.Palette.Secondary).Render("◈")
	case DownloadDone:
		if t.NoColor {
			return "+"
		}
		return styleFor(t.Palette.Success).Render("✓")
	case DownloadFailed:
		if t.NoColor {
			return "!"
		}
		return styleFor(t.Palette.Error).Render("✕")
	default:
		if t.NoColor {
			return "-"
		}
		return styleFor(t.Palette.Muted).Render("◌")
	}
}

func renderDownloadProgressPart(m Model, item *DownloadItem, rowW int, selected bool) string {
	t := m.Theme
	pct := item.Progress()

	barW := 16
	if rowW < 84 {
		barW = 10
	}
	if rowW < 64 {
		barW = 8
	}

	bar := renderProgressBar(t, pct, barW, selected)

	mutedStyle := t.Muted
	valStyle := t.RowNormal
	sp := " "
	if selected && !t.NoColor {
		bg := t.Palette.SelectedBg
		mutedStyle = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Muted)
		valStyle = lipgloss.NewStyle().Background(bg).Foreground(t.Palette.Text).Bold(true)
		sp = lipgloss.NewStyle().Background(bg).Render(" ")
	}

	var meta []string
	if pct >= 0 {
		meta = append(meta, valStyle.Render(fmt.Sprintf("%5.1f%%", pct*100)))
		meta = append(meta, mutedStyle.Render(fmt.Sprintf("%s/%s", m.FormatBytes(item.Downloaded), m.FormatBytes(item.Total))))
	} else {
		meta = append(meta, valStyle.Render(m.FormatBytes(item.Downloaded)))
	}

	if item.SpeedBps > 0 && rowW >= 78 {
		meta = append(meta, mutedStyle.Render(m.FormatBytes(int64(item.SpeedBps))+"/s"))
	}
	if eta := item.ETA(); eta > 0 && rowW >= 96 {
		meta = append(meta, mutedStyle.Render("ETA "+formatCompactDuration(eta)))
	}

	return bar + sp + strings.Join(meta, sp+sp)
}

func renderProgressBar(t Theme, pct float64, width int, selected bool) string {
	if width < 4 {
		width = 4
	}
	filled := 0
	if pct < 0 {
		// Indeterminate bar: subtle 1/3 active segment
		filled = width / 3
	} else {
		filled = int(pct*float64(width) + 0.5)
		if filled > width {
			filled = width
		}
		if filled < 0 {
			filled = 0
		}
	}
	empty := width - filled

	if t.NoColor {
		return "[" + repeatStr("=", filled) + repeatStr("-", empty) + "]"
	}

	fillStyle := lipgloss.NewStyle().Foreground(t.Palette.Primary)
	if pct >= 1.0 {
		fillStyle = lipgloss.NewStyle().Foreground(t.Palette.Success)
	}
	emptyStyle := lipgloss.NewStyle().Foreground(t.Palette.Muted)
	if selected {
		fillStyle = fillStyle.Background(t.Palette.SelectedBg)
		emptyStyle = emptyStyle.Background(t.Palette.SelectedBg)
	}
	return fillStyle.Render(repeatStr("█", filled)) + emptyStyle.Render(repeatStr("░", empty))
}

func formatCompactDuration(d time.Duration) string {
	if d < time.Second {
		return "<1s"
	}
	d = d.Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	mins := int(d.Minutes())
	secs := int(d.Seconds()) % 60
	if mins < 60 {
		return fmt.Sprintf("%dm%02ds", mins, secs)
	}
	hrs := mins / 60
	mins = mins % 60
	return fmt.Sprintf("%dh%02dm", hrs, mins)
}
