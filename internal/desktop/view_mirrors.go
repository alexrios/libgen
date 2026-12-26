package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderMirrorsView(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "view-mirrors",
		Style: core.Style{
			Width:     core.Pct(100),
			Height:    core.Pct(100),
			Direction: core.Column,
		},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:          core.Pct(100),
					Direction:      core.Row,
					JustifyContent: core.JustifySpaceBetween,
					AlignItems:     core.AlignCenter,
					Padding:        core.Symmetric(SpaceLG, SpaceXL),
					FlexShrink:     core.NoShrink,
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{Gap: 2},
						Children: []core.Node{
							ui.Text("Mirrors", FontHeading, core.FontWeightBold, colors.Text),
							ui.Textf(func() string {
								return "Active mirror: " + MirrorDisplayHost(s.ActiveMirror.Get())
							}, FontCaption, core.FontWeightNormal, colors.Muted),
						},
					},
					ui.Button{
						Text:    "Probe All Mirrors",
						Icon:    lucide.RefreshCw,
						Variant: ui.ButtonPrimary,
						TestID:  "btn-probe-mirrors",
						OnPress: s.ProbeMirrors,
					},
				},
			},
			SoftDivider(cx),
			core.Scroll{
				Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MinWidth: core.Pt(0), Width: core.Pct(100)},
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: core.All(SpaceXL), Gap: SpaceSM + 2, Width: core.Pct(100)},
						Children: []core.Node{
							core.Each(
								s.Mirrors.Get,
								func(m MirrorEntry) string { return m.URL },
								func(cx *core.Scope, item func() MirrorEntry, _ func() int) core.Node {
									return renderMirrorCard(cx, s, item)
								},
							),
						},
					},
				},
			},
		},
	}
}

func renderMirrorCard(cx *core.Scope, s *Store, item func() MirrorEntry) core.Node {
	colors := ui.ColorsOf(cx)
	isActive := func() bool { return strings.EqualFold(item().URL, s.ActiveMirror.Get()) }

	return core.View{
		StyleFunc: func() core.Style {
			st := SubtleCardStyle(cx)
			st.Width = core.Pct(100)
			st.Direction = core.Row
			st.AlignItems = core.AlignCenter
			st.Gap = SpaceMD
			st.Padding = core.Symmetric(SpaceMD+2, SpaceLG)
			if isActive() {
				st.BorderColor = ui.Alpha(colors.Accent(), 0.45)
				st.Background = SelectedRowBg(colors)
			}
			return st
		},
		Children: []core.Node{
			ui.Icon(lucide.Server, 18, func() core.Color {
				m := item()
				switch {
				case m.Checking:
					return colors.Warn()
				case m.Checked && m.Status.OK && m.Status.Latency >= 400*time.Millisecond:
					return colors.Warn()
				case m.Checked && m.Status.OK:
					return colors.Up()
				case m.Checked:
					return colors.Danger()
				default:
					return colors.Muted()
				}
			}),
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: SpaceSM},
						Children: []core.Node{
							ui.Textf(func() string { return MirrorDisplayHost(item().URL) }, FontSubheading, core.FontWeightSemibold, colors.Text),
							core.Show{
								When: isActive,
								Then: func(*core.Scope) core.Node {
									return ui.Badge{Text: "Active", Variant: ui.BadgeAccent}
								},
							},
						},
					},
					core.Text{
						ContentFunc: func() string {
							m := item()
							if m.Checked && !m.Status.OK && m.Status.Error != "" {
								return m.Status.Error
							}
							return m.URL
						},
						StyleFunc: func() core.Style {
							c := colors.Muted()
							if m := item(); m.Checked && !m.Status.OK {
								c = colors.Danger()
							}
							return core.Style{FontSize: FontCaption, Color: c}
						},
					},
				},
			},
			core.View{
				Style: core.Style{Width: core.Pt(76), AlignItems: core.AlignEnd, FlexShrink: core.NoShrink},
				Children: []core.Node{
					ui.Tabular(ui.Textf(func() string {
						m := item()
						if m.Checking {
							return "Checking…"
						}
						if m.Checked && m.Status.OK {
							return fmt.Sprintf("%s", m.Status.Latency.Round(time.Millisecond))
						}
						if m.Checked && m.Status.Status > 0 {
							return fmt.Sprintf("HTTP %d", m.Status.Status)
						}
						return "—"
					}, FontCaption, core.FontWeightMedium, colors.Muted)),
				},
			},
			core.View{
				Style: core.Style{Width: core.Pt(80), AlignItems: core.AlignCenter, FlexShrink: core.NoShrink},
				Children: []core.Node{
					ui.Badge{
						TextFunc: func() string {
							m := item()
							switch {
							case m.Checking:
								return "Probing"
							case m.Checked && m.Status.OK && m.Status.Latency >= 400*time.Millisecond:
								return "Slow"
							case m.Checked && m.Status.OK:
								return "Online"
							case m.Checked:
								return "Offline"
							default:
								return "Unchecked"
							}
						},
						VariantFunc: func() ui.BadgeVariant {
							m := item()
							switch {
							case m.Checking:
								return ui.BadgeWarn
							case m.Checked && m.Status.OK && m.Status.Latency >= 400*time.Millisecond:
								return ui.BadgeWarn
							case m.Checked && m.Status.OK:
								return ui.BadgeSuccess
							case m.Checked:
								return ui.BadgeDanger
							default:
								return ui.BadgeNeutral
							}
						},
					},
				},
			},
			ui.Button{
				Text:     "Use Mirror",
				Variant:  ui.ButtonOutline,
				Size:     ui.SizeSmall,
				Disabled: isActive,
				OnPress:  func() { s.SwitchMirror(item().URL) },
			},
			ui.IconButton{
				Icon:    lucide.ExternalLink,
				Label:   "Open mirror in browser",
				Size:    28,
				OnPress: func() { s.OpenExternalURL(item().URL) },
			},
		},
	}
}
