package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Palette holds adaptive color tokens inspired by thebanri/limoni's dark-first aesthetic.
type Palette struct {
	Accent      lipgloss.TerminalColor
	AccentFg    lipgloss.TerminalColor
	Primary     lipgloss.TerminalColor
	Secondary   lipgloss.TerminalColor
	Surface     lipgloss.TerminalColor
	BarBg       lipgloss.TerminalColor
	SelectedBg  lipgloss.TerminalColor
	Border      lipgloss.TerminalColor
	FocusBorder lipgloss.TerminalColor
	Text        lipgloss.TerminalColor
	Muted       lipgloss.TerminalColor
	Success     lipgloss.TerminalColor
	Warning     lipgloss.TerminalColor
	Error       lipgloss.TerminalColor
}

// Theme bundles the palette and prebuilt Lip Gloss styles for the TUI.
type Theme struct {
	NoColor     bool
	Palette     Palette
	BrandPill   lipgloss.Style
	Bar         lipgloss.Style
	BarMuted    lipgloss.Style
	SearchPill  lipgloss.Style
	SearchDim   lipgloss.Style
	Pill        lipgloss.Style
	PillActive  lipgloss.Style
	RowNormal   lipgloss.Style
	RowSelected lipgloss.Style
	Title       lipgloss.Style
	Muted       lipgloss.Style
	KeyHint     lipgloss.Style
	KeyDesc     lipgloss.Style
	Success     lipgloss.Style
	Warning     lipgloss.Style
	Error       lipgloss.Style
	Secondary   lipgloss.Style
	ModalBox    lipgloss.Style
}

// NewTheme constructs a Limoni-inspired theme. When noColor is true, all color
// escape codes are omitted while structural affordances remain intact.
func NewTheme(noColor bool) Theme {
	if noColor {
		nc := lipgloss.NoColor{}
		p := Palette{
			Accent:      nc,
			AccentFg:    nc,
			Primary:     nc,
			Secondary:   nc,
			Surface:     nc,
			BarBg:       nc,
			SelectedBg:  nc,
			Border:      nc,
			FocusBorder: nc,
			Text:        nc,
			Muted:       nc,
			Success:     nc,
			Warning:     nc,
			Error:       nc,
		}
		plain := lipgloss.NewStyle()
		return Theme{
			NoColor:     true,
			Palette:     p,
			BrandPill:   plain,
			Bar:         plain,
			BarMuted:    plain,
			SearchPill:  plain,
			SearchDim:   plain,
			Pill:        plain,
			PillActive:  plain,
			RowNormal:   plain,
			RowSelected: plain,
			Title:       plain,
			Muted:       plain,
			KeyHint:     plain,
			KeyDesc:     plain,
			Success:     plain,
			Warning:     plain,
			Error:       plain,
			Secondary:   plain,
			ModalBox:    lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1),
		}
	}

	p := Palette{
		Accent:      lipgloss.AdaptiveColor{Light: "#B47800", Dark: "#FAD23C"},
		AccentFg:    lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#141414"},
		Primary:     lipgloss.AdaptiveColor{Light: "#1E5AB4", Dark: "#64C8FF"},
		Secondary:   lipgloss.AdaptiveColor{Light: "#6432A0", Dark: "#B478FF"},
		Surface:     lipgloss.AdaptiveColor{Light: "#E6E8EE", Dark: "#191C24"},
		BarBg:       lipgloss.AdaptiveColor{Light: "#DCE0E8", Dark: "#232630"},
		SelectedBg:  lipgloss.AdaptiveColor{Light: "#D4E0F2", Dark: "#262B3A"},
		Border:      lipgloss.AdaptiveColor{Light: "#646973", Dark: "#464B5A"},
		FocusBorder: lipgloss.AdaptiveColor{Light: "#1E5AB4", Dark: "#FAD23C"},
		Text:        lipgloss.AdaptiveColor{Light: "#191C23", Dark: "#DCE1EB"},
		Muted:       lipgloss.AdaptiveColor{Light: "#5F646E", Dark: "#7D8291"},
		Success:     lipgloss.AdaptiveColor{Light: "#148C4B", Dark: "#50DC8C"},
		Warning:     lipgloss.AdaptiveColor{Light: "#B47800", Dark: "#FFD250"},
		Error:       lipgloss.AdaptiveColor{Light: "#BE1E23", Dark: "#FF5A5A"},
	}

	return Theme{
		NoColor:     false,
		Palette:     p,
		BrandPill:   lipgloss.NewStyle().Background(p.Accent).Foreground(p.AccentFg).Bold(true),
		Bar:         lipgloss.NewStyle().Background(p.BarBg).Foreground(p.Text),
		BarMuted:    lipgloss.NewStyle().Background(p.BarBg).Foreground(p.Muted),
		SearchPill:  lipgloss.NewStyle().Background(p.Accent).Foreground(p.AccentFg).Bold(true),
		SearchDim:   lipgloss.NewStyle().Background(p.Surface).Foreground(p.Muted).Bold(true),
		Pill:        lipgloss.NewStyle().Background(p.Surface).Foreground(p.Muted).Padding(0, 1),
		PillActive:  lipgloss.NewStyle().Background(p.Surface).Foreground(p.Accent).Bold(true).Padding(0, 1),
		RowNormal:   lipgloss.NewStyle().Foreground(p.Text),
		RowSelected: lipgloss.NewStyle().Background(p.SelectedBg).Foreground(p.Text).Bold(true),
		Title:       lipgloss.NewStyle().Foreground(p.Text).Bold(true),
		Muted:       lipgloss.NewStyle().Foreground(p.Muted),
		KeyHint:     lipgloss.NewStyle().Background(p.BarBg).Foreground(p.Primary).Bold(true),
		KeyDesc:     lipgloss.NewStyle().Background(p.BarBg).Foreground(p.Muted),
		Success:     lipgloss.NewStyle().Foreground(p.Success).Bold(true),
		Warning:     lipgloss.NewStyle().Foreground(p.Warning).Bold(true),
		Error:       lipgloss.NewStyle().Foreground(p.Error).Bold(true),
		Secondary:   lipgloss.NewStyle().Foreground(p.Secondary),
		ModalBox: lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(p.FocusBorder).
			Background(p.Surface).
			Foreground(p.Text).
			Padding(0, 1),
	}
}

// ExtBadge returns a compact, width-bounded format badge (<= 6 cells wide).
func (t Theme) ExtBadge(ext string) string {
	clean := strings.ToUpper(strings.TrimSpace(ext))
	if clean == "" {
		clean = "-"
	}
	if len(clean) > 4 {
		clean = clean[:4]
	}
	if t.NoColor {
		return "[" + clean + "]"
	}

	var fg lipgloss.TerminalColor
	switch clean {
	case "PDF":
		fg = t.Palette.Primary
	case "EPUB":
		fg = t.Palette.Success
	case "DJVU", "MOBI", "AZW3", "FB2":
		fg = t.Palette.Secondary
	case "CBR", "CBZ":
		fg = t.Palette.Warning
	default:
		fg = t.Palette.Muted
	}
	return lipgloss.NewStyle().
		Foreground(fg).
		Background(t.Palette.Surface).
		Bold(true).
		Padding(0, 1).
		Render(clean)
}

// StatusBadge returns a styled severity badge for toasts and status banners.
func (t Theme) StatusBadge(level ToastLevel) string {
	if t.NoColor {
		switch level {
		case ToastSuccess:
			return "[OK]"
		case ToastWarning:
			return "[WARN]"
		case ToastError:
			return "[ERR]"
		default:
			return "[INFO]"
		}
	}

	switch level {
	case ToastSuccess:
		return t.Success.Render("✓ OK")
	case ToastWarning:
		return t.Warning.Render("⚠ WARN")
	case ToastError:
		return t.Error.Render("✕ ERR")
	default:
		return lipgloss.NewStyle().Foreground(t.Palette.Primary).Bold(true).Render("ℹ INFO")
	}
}
