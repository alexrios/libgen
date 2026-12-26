package desktop

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	SidebarWidth   core.Points = 232
	SpaceXS        core.Points = 4
	SpaceSM        core.Points = 8
	SpaceMD        core.Points = 12
	SpaceLG        core.Points = 16
	SpaceXL        core.Points = 24
	RadiusMD       core.Points = 8
	RadiusCard     core.Points = 12
	RadiusPill     core.Points = 999
	FontCaption    core.Points = 11.5
	FontBody       core.Points = 13
	FontSubheading core.Points = 14.5
	FontHeading    core.Points = 19
	FontHero       core.Points = 24
)

// ExtBadgeColor returns a crisp semantic color for book file format pills.
func ExtBadgeColor(colors ui.Colors, ext string) core.Color {
	switch strings.ToUpper(strings.TrimSpace(ext)) {
	case "PDF":
		return core.RGB(0x2563EB)
	case "EPUB":
		return core.RGB(0x059669)
	case "DJVU", "FB2":
		return core.RGB(0x7C3AED)
	case "MOBI", "AZW3":
		return core.RGB(0xD97706)
	case "CBR", "CBZ":
		return core.RGB(0xDC2626)
	default:
		return colors.Muted()
	}
}

// ExtBadgeStyle returns a subtle tinted capsule style for a file extension badge.
func ExtBadgeStyle(colors ui.Colors, ext string) core.Style {
	c := ExtBadgeColor(colors, ext)
	return core.Style{
		Background:   ui.Alpha(c, 0.14),
		BorderColor:  ui.Alpha(c, 0.28),
		BorderWidth:  1,
		Color:        c,
		FontWeight:   core.FontWeightSemibold,
		CornerRadius: RadiusPill,
	}
}

// FormatLabel returns an uppercase display label for a file format.
func FormatLabel(ext string) string {
	clean := strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(ext, ".")))
	if clean == "" {
		return "FILE"
	}
	return clean
}

// DownloadStatusVariant maps DownloadStatus to a ui.BadgeVariant.
func DownloadStatusVariant(st DownloadStatus) ui.BadgeVariant {
	switch st {
	case DownloadDone:
		return ui.BadgeSuccess
	case DownloadFailed:
		return ui.BadgeDanger
	case DownloadRetrying, DownloadFallback:
		return ui.BadgeWarn
	case DownloadRunning, DownloadResolving:
		return ui.BadgeAccent
	default:
		return ui.BadgeNeutral
	}
}

// SubtleCardStyle builds a clean bordered card surface using active theme tokens.
func SubtleCardStyle(cx *core.Scope) core.Style {
	s := ui.CardStyle(cx)
	s.CornerRadius = RadiusCard
	return s
}

// SelectedRowBg returns a crisp translucent accent tint for active rows/items.
func SelectedRowBg(colors ui.Colors) core.Color {
	return ui.Alpha(colors.Accent(), 0.12)
}

// SoftDivider returns a 1-point horizontal hairline using the theme line color.
func SoftDivider(cx *core.Scope) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pct(100),
				Height:     core.Pt(1),
				Background: ui.ColorsOf(cx).Line(),
				FlexShrink: core.NoShrink,
			}
		},
	}
}

// VerticalDivider returns a 1-point vertical hairline using the theme line color.
func VerticalDivider(cx *core.Scope) core.Node {
	return core.View{
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pt(1),
				Height:     core.Pct(100),
				Background: ui.ColorsOf(cx).Line(),
				FlexShrink: core.NoShrink,
			}
		},
	}
}
