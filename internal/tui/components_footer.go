package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

type keyHintPair struct {
	key  string
	desc string
}

// renderFooterBar renders the 1-line Limoni StatusBar-style footer with context-aware keybind hints.
func renderFooterBar(m Model, width int) string {
	t := m.Theme
	bar := t.Bar

	// Build right zone first (second priority, compact status/page/toast).
	right := renderFooterRightZone(m, width)
	rightW := lipgloss.Width(right)

	// Build left zone (highest priority: active context keybinding hints).
	hints := footerHintsForContext(m)

	maxLeft := width - rightW - 2
	if maxLeft < 16 {
		right = ""
		rightW = 0
		maxLeft = width
	}

	var leftBuilder strings.Builder
	leftBuilder.WriteString(bar.Render(" "))
	curW := 1

	for i, h := range hints {
		seg := renderFooterHint(t, h.key, h.desc)
		segW := lipgloss.Width(seg)
		sep := ""
		sepW := 0
		if i > 0 {
			sep = bar.Render("  ")
			sepW = 2
		}
		if curW+sepW+segW > maxLeft {
			break
		}
		leftBuilder.WriteString(sep)
		leftBuilder.WriteString(seg)
		curW += sepW + segW
	}

	left := leftBuilder.String()
	gap := width - lipgloss.Width(left) - rightW
	if gap < 0 {
		gap = 0
	}

	return fitLineWidth(left+bar.Render(repeatStr(" ", gap))+right, width, bar, !t.NoColor)
}

func renderFooterHint(t Theme, k, desc string) string {
	if t.NoColor {
		return k + " " + desc
	}
	return t.KeyHint.Render(k) + t.KeyDesc.Render(" "+desc)
}

func footerHintsForContext(m Model) []keyHintPair {
	switch m.Modal {
	case ModalHelp:
		return []keyHintPair{
			{"Esc/?/q", "close help"},
		}
	case ModalMirrors:
		return []keyHintPair{
			{"j/k", "select"},
			{"Enter", "switch mirror"},
			{"r", "re-probe"},
			{"Esc", "close"},
		}
	case ModalFilters:
		return []keyHintPair{
			{"Tab/j/k", "section"},
			{"h/l", "item"},
			{"Space", "toggle"},
			{"Enter", "apply"},
			{"Ctrl+R", "reset"},
			{"Esc", "close"},
		}
	}

	switch m.Focus {
	case FocusSearch:
		return []keyHintPair{
			{"Enter", "search"},
			{"Esc", "cancel"},
			{"Ctrl+U", "clear"},
		}
	case FocusDetail:
		return []keyHintPair{
			{"Tab", "results"},
			{"1/2/3", "tabs"},
			{"j/k", "scroll"},
			{"d", "download"},
			{"b", "BibTeX"},
			{"u", "copy URL"},
			{"Esc", "back"},
		}
	case FocusDownloads:
		return []keyHintPair{
			{"j/k", "select"},
			{"g", "IPFS"},
			{"x", "cancel/dismiss"},
			{"r", "retry"},
			{"D", "close"},
			{"Tab", "results"},
		}
	default: // FocusResults
		if m.Query == "" && m.Result == nil {
			return []keyHintPair{
				{"/", "search"},
				{"1-4", "quick query"},
				{"f", "filters"},
				{"m", "mirrors"},
				{"?", "help"},
				{"q", "quit"},
			}
		}
		return []keyHintPair{
			{"/", "search"},
			{"j/k", "move"},
			{"Enter", "detail"},
			{"d", "download"},
			{"f", "filter"},
			{"s", "sort"},
			{"n/p", "page"},
			{"m", "mirrors"},
			{"D", "downloads"},
			{"?", "help"},
			{"q", "quit"},
		}
	}
}

func renderFooterRightZone(m Model, width int) string {
	t := m.Theme
	bar := t.Bar

	// Confirm-quit prompt takes highest visibility in footer right zone.
	if m.ConfirmQuit {
		msg := "⚠ Press q again to quit "
		if t.NoColor {
			return "[Press q again to quit] "
		}
		return lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(t.Palette.Warning).Bold(true).Render(msg)
	}

	// On short terminals (or when drawer leaves < 18 lines for body), display toast inline in footer right-zone.
	if m.Toast != nil && m.Height > 0 && (m.Height-m.DrawerHeight() < 18 || m.Width < 36) {
		maxToast := width / 2
		if maxToast < 18 {
			maxToast = 18
		}
		text := m.Toast.Message
		if m.Toast.Title != "" && text != "" {
			text = m.Toast.Title + ": " + text
		} else if m.Toast.Title != "" {
			text = m.Toast.Title
		}
		badge := renderBarToastBadge(t, m.Toast.Level)
		msg := truncatePlain(text, max(6, maxToast-lipgloss.Width(badge)-3))
		if t.NoColor {
			return badge + " " + msg + " "
		}
		return badge + bar.Render(" "+msg+" ")
	}

	// Default right zone: pagination indicator or focus tag.
	if m.Result != nil && len(m.Result.Books) > 0 {
		page := m.Result.Page
		if page <= 0 {
			page = 1
		}
		totalPages := m.Result.TotalPages
		if totalPages <= 0 {
			totalPages = 1
		}
		pos := ""
		if len(m.VisibleBooks) > 0 {
			pos = fmt.Sprintf("%d/%d · ", m.Cursor+1, len(m.VisibleBooks))
		}
		return t.BarMuted.Render(fmt.Sprintf("%sp.%d/%d ", pos, page, totalPages))
	}

	return t.BarMuted.Render("? help ")
}

func renderBarToastBadge(t Theme, level ToastLevel) string {
	if t.NoColor {
		return t.StatusBadge(level)
	}
	fg := t.Palette.Primary
	label := "ℹ INFO"
	switch level {
	case ToastSuccess:
		fg = t.Palette.Success
		label = "✓ OK"
	case ToastWarning:
		fg = t.Palette.Warning
		label = "⚠ WARN"
	case ToastError:
		fg = t.Palette.Error
		label = "✕ ERR"
	}
	return lipgloss.NewStyle().Background(t.Palette.BarBg).Foreground(fg).Bold(true).Render(label)
}
