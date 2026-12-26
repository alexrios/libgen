package desktop

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/alexrios/libgen/internal/libgen"
)

func renderDownloadsView(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)

	return core.View{
		TestID: "view-downloads",
		Style: core.Style{
			Width:     core.Pct(100),
			Height:    core.Pct(100),
			Direction: core.Column,
		},
		Children: []core.Node{
			// Header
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
							ui.Text("Downloads", FontHeading, core.FontWeightBold, colors.Text),
							ui.Text("Up to 2 concurrent transfers with automatic resume and IPFS fallback.", FontCaption, core.FontWeightNormal, colors.Muted),
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, Gap: SpaceSM},
						Children: []core.Node{
							ui.Button{
								Text:    "Open Folder",
								Icon:    lucide.FolderOpen,
								Variant: ui.ButtonOutline,
								OnPress: func() { s.OpenDownloadedFile(s.OutputDir.Get()) },
							},
							ui.Button{
								Text:    "Clear Finished",
								Icon:    lucide.Trash,
								Variant: ui.ButtonSecondary,
								Disabled: func() bool {
									return s.DoneDLCount.Get() == 0 && s.FailedDLCount.Get() == 0 && len(s.Downloads.Get()) == s.ActiveDLCount.Get()
								},
								OnPress: s.ClearFinishedDownloads,
							},
						},
					},
				},
			},
			SoftDivider(cx),
			core.Scroll{
				Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MinWidth: core.Pt(0), Width: core.Pct(100)},
				Children: []core.Node{
					core.View{
						Style: core.Style{Padding: core.All(SpaceXL), Gap: SpaceLG, Width: core.Pct(100)},
						Children: []core.Node{
							// Summary metrics row
							core.View{
								Style: core.Style{Direction: core.Row, Gap: SpaceMD},
								Children: []core.Node{
									metricCard(cx, "Active", func() string { return fmt.Sprintf("%d", s.ActiveDLCount.Get()) }, colors.Accent),
									metricCard(cx, "Completed", func() string { return fmt.Sprintf("%d", s.DoneDLCount.Get()) }, colors.Up),
									metricCard(cx, "Failed", func() string { return fmt.Sprintf("%d", s.FailedDLCount.Get()) }, colors.Danger),
									core.View{
										StyleFunc: func() core.Style {
											st := SubtleCardStyle(cx)
											st.FlexGrow = 2
											st.Padding = core.All(SpaceMD)
											st.Gap = SpaceXS
											return st
										},
										Children: []core.Node{
											ui.Text("Destination", FontCaption, core.FontWeightMedium, colors.Muted),
											core.View{
												Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: SpaceSM},
												Children: []core.Node{
													core.Text{
														ContentFunc: func() string { return CompactPath(s.OutputDir.Get()) },
														MaxLines:    1,
														StyleFunc: func() core.Style {
															return core.Style{FlexGrow: 1, FontSize: FontBody, FontWeight: core.FontWeightMedium, Color: colors.Text()}
														},
													},
													ui.Button{Text: "Change…", Variant: ui.ButtonOutline, Size: ui.SizeSmall, OnPress: s.PickOutputDir},
												},
											},
										},
									},
								},
							},

							// Empty state
							core.Show{
								When: func() bool { return len(s.Downloads.Get()) == 0 },
								Then: func(*core.Scope) core.Node {
									return core.View{
										StyleFunc: func() core.Style {
											st := SubtleCardStyle(cx)
											st.Width = core.Pct(100)
											st.Padding = core.All(48)
											st.AlignItems = core.AlignCenter
											st.Gap = SpaceSM
											return st
										},
										Children: []core.Node{
											ui.Icon(lucide.Download, 28, colors.Faint),
											ui.Text("No downloads yet", FontSubheading, core.FontWeightSemibold, colors.Text),
											ui.Text("Search for a book in Explore and click Download to start transferring.", FontBody, core.FontWeightNormal, colors.Muted),
											ui.Button{
												Text:    "Go to Explore",
												Icon:    lucide.Compass,
												Variant: ui.ButtonPrimary,
												OnPress: func() { s.Section.Set(NavExplore) },
											},
										},
									}
								},
							},

							// Queue items
							core.View{
								Style: core.Style{Gap: SpaceSM + 2, Width: core.Pct(100)},
								Children: []core.Node{
									core.Each(
										s.Downloads.Get,
										func(d DownloadItem) int { return d.ID },
										func(cx *core.Scope, item func() DownloadItem, _ func() int) core.Node {
											return renderDownloadCard(cx, s, item)
										},
									),
								},
							},
						},
					},
				},
			},
		},
	}
}

func metricCard(cx *core.Scope, label string, value func() string, color func() core.Color) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		StyleFunc: func() core.Style {
			st := SubtleCardStyle(cx)
			st.FlexGrow = 1
			st.Padding = core.All(SpaceMD)
			st.Gap = SpaceXS
			return st
		},
		Children: []core.Node{
			ui.Text(label, FontCaption, core.FontWeightMedium, colors.Muted),
			ui.Tabular(ui.Textf(value, FontHeading+2, core.FontWeightBold, color)),
		},
	}
}

func renderDownloadCard(cx *core.Scope, s *Store, item func() DownloadItem) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: fmt.Sprintf("dl-card-%d", item().ID),
		StyleFunc: func() core.Style {
			st := SubtleCardStyle(cx)
			st.Width = core.Pct(100)
			st.Padding = core.All(SpaceLG)
			st.Gap = SpaceSM + 2
			return st
		},
		Children: []core.Node{
			// Top row: title/author + status badge + actions
			core.View{
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: SpaceMD},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string { return item().Title },
								MaxLines:    1,
								StyleFunc: func() core.Style {
									return core.Style{FontSize: FontSubheading, FontWeight: core.FontWeightSemibold, Color: colors.Text()}
								},
							},
							core.Text{
								ContentFunc: func() string {
									d := item()
									if d.Author != "" {
										return d.Author + " · " + ShortHash(d.MD5, 10)
									}
									return ShortHash(d.MD5, 12)
								},
								StyleFunc: func() core.Style { return core.Style{FontSize: FontCaption, Color: colors.Muted()} },
							},
						},
					},
					core.Show{
						When: func() bool { return item().MD5Verified },
						Then: func(*core.Scope) core.Node {
							return ui.Badge{Text: "MD5 Verified", Variant: ui.BadgeSuccess}
						},
					},
					ui.Badge{
						TextFunc:    func() string { return item().Status.Label() },
						VariantFunc: func() ui.BadgeVariant { return DownloadStatusVariant(item().Status) },
					},
				},
			},

			// Progress bar (for active or completed transfers)
			core.Show{
				When: func() bool {
					st := item().Status
					return st != DownloadCanceled && st != DownloadFailed
				},
				Then: func(*core.Scope) core.Node {
					return ui.Progress{
						Value: func() float32 {
							p := item().Progress()
							if p < 0 {
								return 0
							}
							return float32(p * 100)
						},
						Indeterminate: func() bool {
							d := item()
							return d.IsActive() && d.Progress() < 0
						},
						Label: "Download progress",
					}
				},
			},

			// Bottom row: metrics + status text + actions
			core.View{
				Style: core.Style{
					Direction:      core.Row,
					JustifyContent: core.JustifySpaceBetween,
					AlignItems:     core.AlignCenter,
					Gap:            SpaceMD,
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
						Children: []core.Node{
							ui.Tabular(func() core.Text {
								t := ui.Textf(func() string {
									d := item()
									if d.Status == DownloadFailed && d.Error != "" {
										return d.Error
									}
									metrics := FormatBytes(d.Downloaded)
									if d.Total > 0 {
										metrics += " / " + FormatBytes(d.Total)
									}
									if d.SpeedBps > 0 {
										metrics += " · " + FormatBytes(int64(d.SpeedBps)) + "/s"
									}
									if eta := FormatETA(d.ETA()); eta != "" {
										metrics += " · ETA " + eta
									}
									if d.StatusText != "" && d.Status != DownloadRunning {
										return d.StatusText + " · " + metrics
									}
									return metrics
								}, FontCaption, core.FontWeightNormal, func() core.Color {
									if item().Status == DownloadFailed {
										return colors.Danger()
									}
									return colors.Muted()
								})
								t.MaxLines = 2
								return t
							}()),
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, Gap: SpaceSM, FlexShrink: core.NoShrink},
						Children: []core.Node{
							core.Show{
								When: func() bool { d := item(); return d.Status == DownloadDone && d.Path != "" },
								Then: func(*core.Scope) core.Node {
									return core.Group{
										ui.Button{
											Text:    "Open File",
											Icon:    lucide.Play,
											Variant: ui.ButtonPrimary,
											Size:    ui.SizeSmall,
											OnPress: func() { s.OpenDownloadedFile(item().Path) },
										},
										ui.Button{
											Text:    "Show in Folder",
											Icon:    lucide.FolderOpen,
											Variant: ui.ButtonOutline,
											Size:    ui.SizeSmall,
											OnPress: func() { s.RevealDownloadedFile(item().Path) },
										},
									}
								},
							},
							core.Show{
								When: func() bool { d := item(); return d.Status != DownloadDone },
								Then: func(*core.Scope) core.Node {
									return ui.Button{
										Text:    "Try IPFS",
										Icon:    lucide.Globe,
										Variant: ui.ButtonOutline,
										Size:    ui.SizeSmall,
										OnPress: func() {
											d := item()
											s.StartDownload(libgen.Book{MD5: d.MD5, Title: d.Title, Author: d.Author, Extension: d.Extension}, true)
										},
									}
								},
							},
							core.Show{
								When: func() bool { st := item().Status; return st == DownloadFailed || st == DownloadCanceled },
								Then: func(*core.Scope) core.Node {
									return ui.Button{
										Text:    "Retry",
										Icon:    lucide.RotateCw,
										Variant: ui.ButtonSecondary,
										Size:    ui.SizeSmall,
										OnPress: func() { s.RetryDownload(item().ID) },
									}
								},
							},
							ui.Button{
								TextFunc: func() string {
									if item().IsActive() {
										return "Cancel"
									}
									return "Dismiss"
								},
								Icon:    lucide.X,
								Variant: ui.ButtonGhost,
								Size:    ui.SizeSmall,
								OnPress: func() { s.CancelOrDismissDownload(item().ID) },
							},
						},
					},
				},
			},
		},
	}
}
