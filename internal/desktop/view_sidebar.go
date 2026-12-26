package desktop

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderSidebar(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)

	return core.View{
		TestID: "desktop-sidebar",
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pt(SidebarWidth),
				Height:     core.Pct(100),
				Direction:  core.Column,
				Background: colors.Surface(),
				Padding:    core.Edges{Top: SpaceLG, Bottom: SpaceMD, Left: SpaceMD, Right: SpaceMD},
				Gap:        SpaceLG,
				FlexShrink: core.NoShrink,
			}
		},
		Children: []core.Node{
			// Brand header
			core.View{
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Gap:        SpaceSM,
					Padding:    core.Symmetric(SpaceXS, SpaceXS),
				},
				Children: []core.Node{
					core.View{
						StyleFunc: func() core.Style {
							return core.Style{
								Width:          core.Pt(30),
								Height:         core.Pt(30),
								CornerRadius:   RadiusMD,
								Background:     colors.AccentFill(),
								JustifyContent: core.JustifyCenter,
								AlignItems:     core.AlignCenter,
								FlexShrink:     core.NoShrink,
							}
						},
						Children: []core.Node{
							ui.Icon(lucide.BookOpen, 16, colors.OnAccent),
						},
					},
					core.View{
						Style: core.Style{Gap: 1},
						Children: []core.Node{
							ui.Text("libgen", 15, core.FontWeightBold, colors.Text),
							ui.Text("Library Explorer", 11, core.FontWeightNormal, colors.Muted),
						},
					},
					ui.Spacer{},
					ui.IconButton{
						Icon:     lucide.Command,
						Label:    "Command Palette",
						Shortcut: "mod+k",
						Size:     26,
						TestID:   "btn-open-command",
						OnPress:  func() { s.CommandOpen.Set(true) },
					},
				},
			},

			// Primary navigation
			core.View{
				Style: core.Style{Gap: 3},
				Children: []core.Node{
					sidebarSectionTitle(cx, "LIBRARY"),
					sidebarNavItem(cx, s, NavExplore, "Explore", lucide.Compass, "nav-explore", nil, nil),
					sidebarNavItem(cx, s, NavDownloads, "Downloads", lucide.Download, "nav-downloads",
						func() string {
							n := s.ActiveDLCount.Get()
							if n > 0 {
								return fmt.Sprintf("%d", n)
							}
							return ""
						},
						func() ui.BadgeVariant { return ui.BadgeAccent },
					),
					sidebarNavItem(cx, s, NavMirrors, "Mirrors", lucide.Server, "nav-mirrors",
						func() string {
							if s.ActiveMirrorErr.Get() != "" {
								return "err"
							}
							return ""
						},
						func() ui.BadgeVariant { return ui.BadgeDanger },
					),
				},
			},

			SoftDivider(cx),

			// Quick format chips
			core.View{
				Style: core.Style{Gap: SpaceSM},
				Children: []core.Node{
					core.View{
						Style: core.Style{
							Direction:      core.Row,
							JustifyContent: core.JustifySpaceBetween,
							AlignItems:     core.AlignCenter,
						},
						Children: []core.Node{
							sidebarSectionTitle(cx, "FORMAT"),
							core.Show{
								When: func() bool { return s.ActiveFilterCount.Get() > 0 },
								Then: func(*core.Scope) core.Node {
									return ui.Button{
										Text:    "Reset",
										Variant: ui.ButtonGhost,
										Size:    ui.SizeSmall,
										TestID:  "sidebar-clear-filters",
										OnPress: s.ClearFilters,
									}
								},
							},
						},
					},
					renderQuickFormatGrid(cx, s),
					core.Show{
						When: func() bool { return s.LangFilter.Get() != "" },
						Then: func(*core.Scope) core.Node {
							return core.View{
								Style: core.Style{
									Direction:      core.Row,
									JustifyContent: core.JustifySpaceBetween,
									AlignItems:     core.AlignCenter,
									Padding:        core.Symmetric(SpaceXS, SpaceSM),
								},
								Children: []core.Node{
									ui.Textf(func() string { return "Lang: " + s.LangFilter.Get() }, FontCaption, core.FontWeightMedium, colors.Muted),
									ui.IconButton{
										Icon:    lucide.X,
										Label:   "Clear language filter",
										Size:    20,
										OnPress: func() { s.LangFilter.Set(""); s.ApplyFilter() },
									},
								},
							}
						},
					},
					ui.Button{
						Text:    "Advanced Filters…",
						Icon:    lucide.SlidersHorizontal,
						Variant: ui.ButtonOutline,
						Size:    ui.SizeSmall,
						Style:   core.Style{Width: core.Pct(100)},
						TestID:  "sidebar-advanced-filters",
						OnPress: s.OpenFiltersDialog,
					},
				},
			},

			ui.Spacer{},

			// Active mirror pill
			core.View{
				NoFocus: true,
				OnPress: func(core.PressEvent) {
					s.Section.Set(NavMirrors)
				},
				StyleFunc: func() core.Style {
					return core.Style{
						Direction:    core.Row,
						AlignItems:   core.AlignCenter,
						Gap:          SpaceSM,
						Padding:      core.Symmetric(SpaceSM, SpaceSM),
						CornerRadius: RadiusMD,
						Background:   colors.Inset(),
						BorderWidth:  1,
						BorderColor:  colors.Line(),
						Hover:        ui.Hovered(cx),
					}
				},
				Children: []core.Node{
					ui.Icon(lucide.Globe, 13, func() core.Color {
						if s.ActiveMirrorErr.Get() != "" {
							return colors.Danger()
						}
						if s.ActiveMirrorLat.Get() > 0 {
							return colors.Up()
						}
						return colors.Muted()
					}),
					ui.Textf(func() string {
						host := MirrorDisplayHost(s.ActiveMirror.Get())
						if lat := s.ActiveMirrorLat.Get(); lat > 0 {
							return fmt.Sprintf("%s · %dms", host, lat.Milliseconds())
						}
						return host
					}, FontCaption, core.FontWeightMedium, colors.Text),
				},
			},

			// Output folder card
			core.View{
				StyleFunc: func() core.Style {
					return core.Style{
						Gap:          SpaceSM,
						Padding:      core.All(SpaceSM + 2),
						CornerRadius: RadiusMD,
						Background:   colors.Inset(),
						BorderWidth:  1,
						BorderColor:  colors.Line(),
					}
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{
							Direction:      core.Row,
							JustifyContent: core.JustifySpaceBetween,
							AlignItems:     core.AlignCenter,
						},
						Children: []core.Node{
							sidebarSectionTitle(cx, "OUTPUT FOLDER"),
							ui.IconButton{
								Icon:    lucide.FolderOpen,
								Label:   "Open output folder",
								Size:    22,
								TestID:  "sidebar-open-folder",
								OnPress: func() { s.OpenDownloadedFile(s.OutputDir.Get()) },
							},
						},
					},
					core.Text{
						ContentFunc: func() string { return CompactPath(s.OutputDir.Get()) },
						MaxLines:    1,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: FontCaption, Color: colors.Text()}
						},
					},
					ui.Button{
						Text:    "Change Folder…",
						Variant: ui.ButtonSecondary,
						Size:    ui.SizeSmall,
						Style:   core.Style{Width: core.Pct(100)},
						TestID:  "sidebar-change-folder",
						OnPress: s.PickOutputDir,
					},
				},
			},

			// Appearance switcher (System / Light / Dark)
			ui.Tabs[AppearanceMode]{
				Variant: ui.TabsSegmented,
				Size:    ui.SizeSmall,
				Equal:   true,
				Label:   "Appearance",
				TestID:  "appearance-tabs",
				Value:   s.Appearance.Get,
				OnChange: func(m AppearanceMode) {
					s.SetAppearanceMode(m)
				},
				Options: []ui.Option[AppearanceMode]{
					{Value: AppearanceSystem, Label: "Auto", Icon: lucide.Monitor},
					{Value: AppearanceLight, Label: "Light", Icon: lucide.Sun},
					{Value: AppearanceDark, Label: "Dark", Icon: lucide.Moon},
				},
			},
		},
	}
}

func sidebarSectionTitle(cx *core.Scope, text string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Text{
		Content: text,
		StyleFunc: func() core.Style {
			return core.Style{
				FontSize:      10.5,
				FontWeight:    core.FontWeightSemibold,
				LetterSpacing: 0.6,
				Color:         colors.Faint(),
				Padding:       core.Symmetric(0, SpaceXS),
			}
		},
	}
}

func sidebarNavItem(
	cx *core.Scope,
	s *Store,
	target NavSection,
	label string,
	icon func() *core.SVG,
	testID string,
	badgeText func() string,
	badgeVariant func() ui.BadgeVariant,
) core.Node {
	colors := ui.ColorsOf(cx)
	active := func() bool { return s.Section.Get() == target }

	children := []core.Node{
		ui.Icon(icon, 15, func() core.Color {
			if active() {
				return colors.Accent()
			}
			return colors.Muted()
		}),
		core.Text{
			Content: label,
			StyleFunc: func() core.Style {
				w := core.FontWeightMedium
				c := colors.Text()
				if active() {
					w = core.FontWeightSemibold
					c = colors.Accent()
				}
				return core.Style{FontSize: FontBody, FontWeight: w, Color: c, FlexGrow: 1}
			},
		},
	}
	if badgeText != nil {
		children = append(children, core.Show{
			When: func() bool { return badgeText() != "" },
			Then: func(*core.Scope) core.Node {
				v := ui.BadgeNeutral
				if badgeVariant != nil {
					v = badgeVariant()
				}
				return ui.Badge{TextFunc: badgeText, Variant: v}
			},
		})
	}

	return core.View{
		TestID:  testID,
		NoFocus: true,
		OnPress: func(core.PressEvent) { s.Section.Set(target) },
		StyleFunc: func() core.Style {
			bg := core.Transparent
			if active() {
				bg = SelectedRowBg(colors)
			}
			return core.Style{
				Width:        core.Pct(100),
				Height:       core.Pt(32),
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          SpaceSM,
				Padding:      core.Symmetric(0, SpaceSM),
				CornerRadius: RadiusMD,
				Background:   bg,
				Hover:        ui.Hovered(cx),
			}
		},
		Children: children,
	}
}

func renderQuickFormatGrid(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	chips := make([]core.Node, 0, len(QuickFormatOptions))
	for _, opt := range QuickFormatOptions {
		o := opt
		isActive := func() bool {
			exts := s.ExtFilter.Get()
			if o.Code == "" {
				return len(exts) == 0
			}
			return len(exts) == 1 && strings.EqualFold(exts[0], o.Code)
		}
		chips = append(chips, core.View{
			TestID:  "fmt-chip-" + strings.ToLower(o.Label),
			NoFocus: true,
			OnPress: func(core.PressEvent) {
				s.SetQuickExt(o.Code)
			},
			StyleFunc: func() core.Style {
				bg := colors.Inset()
				bc := colors.Line()
				if isActive() {
					bg = SelectedRowBg(colors)
					bc = ui.Alpha(colors.Accent(), 0.45)
				}
				return core.Style{
					Padding:      core.Symmetric(4, 9),
					CornerRadius: RadiusPill,
					Background:   bg,
					BorderWidth:  1,
					BorderColor:  bc,
					Hover:        ui.Hovered(cx),
				}
			},
			Children: []core.Node{
				core.Text{
					Content: o.Label,
					StyleFunc: func() core.Style {
						c := colors.Muted()
						w := core.FontWeightMedium
						if isActive() {
							c = colors.Accent()
							w = core.FontWeightSemibold
						}
						return core.Style{FontSize: FontCaption, FontWeight: w, Color: c}
					},
				},
			},
		})
	}
	return core.View{
		Style: core.Style{
			Direction: core.Row,
			Wrap:      core.Wrap,
			Gap:       SpaceXS + 2,
		},
		Children: chips,
	}
}
