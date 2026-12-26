package desktop

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"github.com/alexrios/libgen/internal/libgen"
)

func renderExploreView(cx *core.Scope, s *Store) core.Node {
	return core.View{
		TestID: "view-explore",
		Style: core.Style{
			Width:     core.Pct(100),
			Height:    core.Pct(100),
			Direction: core.Column,
		},
		Children: []core.Node{
			renderExploreToolbar(cx, s),
			SoftDivider(cx),
			core.View{
				Style: core.Style{FlexGrow: 1, Width: core.Pct(100), MinHeight: core.Pt(0)},
				Children: []core.Node{
					core.Show{
						When: func() bool { return s.Searching.Get() && s.Result.Get() == nil },
						Then: func(cx *core.Scope) core.Node { return renderExploreLoading(cx, s) },
					},
					core.Show{
						When: func() bool { return s.SearchErr.Get() != "" && !s.Searching.Get() },
						Then: func(cx *core.Scope) core.Node { return renderExploreError(cx, s) },
					},
					core.Show{
						When: func() bool { return s.Result.Get() == nil && s.SearchErr.Get() == "" && !s.Searching.Get() },
						Then: func(cx *core.Scope) core.Node { return renderExploreWelcome(cx, s) },
					},
					core.Show{
						When: func() bool { return s.Result.Get() != nil && s.SearchErr.Get() == "" },
						Then: func(cx *core.Scope) core.Node { return renderExploreResultsSplit(cx, s) },
					},
				},
			},
		},
	}
}

func renderExploreToolbar(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	sortOpts := make([]ui.Option[string], len(SortOptions))
	for i, o := range SortOptions {
		sortOpts[i] = ui.Option[string]{Value: o.Code, Label: o.Label}
	}

	return core.View{
		TestID: "explore-toolbar",
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pct(100),
				Direction:  core.Row,
				AlignItems: core.AlignCenter,
				Gap:        SpaceSM,
				Padding:    core.Symmetric(SpaceMD, SpaceLG),
				Background: colors.Background(),
				FlexShrink: core.NoShrink,
			}
		},
		Children: []core.Node{
			ui.Input{
				TestID:      "explore-search-input",
				Ref:         s.SearchInputRef,
				Value:       s.QueryInput.Get,
				Placeholder: "Search title, author, publisher, ISBN, or MD5…",
				OnChange:    s.QueryInput.Set,
				OnSubmit:    s.SubmitSearch,
				Style: core.Style{
					FlexGrow: 1,
					Height:   core.Pt(34),
				},
			},
			ui.Button{
				Text:    "Search",
				Icon:    lucide.Search,
				Variant: ui.ButtonPrimary,
				Busy:    s.Searching.Get,
				TestID:  "btn-search-submit",
				Style:   core.Style{Height: core.Pt(34)},
				OnPress: func() { s.SubmitSearch(s.QueryInput.Get()) },
			},
			ui.Button{
				TextFunc: func() string {
					if n := s.ActiveFilterCount.Get(); n > 0 {
						return fmt.Sprintf("Filters (%d)", n)
					}
					return "Filters"
				},
				Icon:    lucide.SlidersHorizontal,
				Variant: ui.ButtonOutline,
				TestID:  "btn-toolbar-filters",
				Style:   core.Style{Height: core.Pt(34)},
				OnPress: s.OpenFiltersDialog,
			},
			ui.Select[string]{
				Options:     sortOpts,
				Placeholder: "Sort",
				TestID:      "select-sort",
				Value:       func() string { return s.SearchOpts.Get().SortBy },
				OnChange:    s.SetSort,
				Style:       core.Style{Width: core.Pt(136), Height: core.Pt(34)},
			},
			ui.IconButton{
				Icon: func() *core.SVG {
					if strings.EqualFold(s.SearchOpts.Get().OrderMode, "asc") {
						return lucide.ArrowUp()
					}
					return lucide.ArrowDown()
				},
				LabelFunc: func() string {
					if strings.EqualFold(s.SearchOpts.Get().OrderMode, "asc") {
						return "Sort ascending (click to flip)"
					}
					return "Sort descending (click to flip)"
				},
				Size:    34,
				TestID:  "btn-toggle-order",
				OnPress: s.ToggleSortOrder,
			},
		},
	}
}

func renderExploreWelcome(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	cards := make([]core.Node, 0, len(s.SampleQueries))
	for _, sq := range s.SampleQueries {
		q := sq
		cards = append(cards, core.View{
			TestID:  "starter-card-" + strings.ReplaceAll(strings.ToLower(q.Query), " ", "-"),
			NoFocus: true,
			OnPress: func(core.PressEvent) { s.SubmitSearch(q.Query) },
			StyleFunc: func() core.Style {
				st := SubtleCardStyle(cx)
				st.Width = core.Pt(256)
				st.Padding = core.All(SpaceMD + 2)
				st.Gap = SpaceXS
				st.Hover = ui.Hovered(cx)
				return st
			},
			Children: []core.Node{
				core.View{
					Style: core.Style{
						Direction:      core.Row,
						JustifyContent: core.JustifySpaceBetween,
						AlignItems:     core.AlignCenter,
					},
					Children: []core.Node{
						ui.Text(q.Title, FontSubheading, core.FontWeightSemibold, colors.Text),
						ui.Icon(lucide.ChevronRight, 14, colors.Muted),
					},
				},
				ui.Text(q.Hint, FontCaption, core.FontWeightNormal, colors.Muted),
			},
		})
	}

	return core.Scroll{
		Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
		Children: []core.Node{
			core.View{
				TestID: "explore-welcome",
				Style: core.Style{
					Width:          core.Pct(100),
					Padding:        core.All(48),
					AlignItems:     core.AlignCenter,
					JustifyContent: core.JustifyCenter,
					Gap:            SpaceLG,
				},
				Children: []core.Node{
					core.View{
						StyleFunc: func() core.Style {
							return core.Style{
								Width:          core.Pt(56),
								Height:         core.Pt(56),
								CornerRadius:   16,
								Background:     ui.Alpha(colors.Accent(), 0.14),
								BorderWidth:    1,
								BorderColor:    ui.Alpha(colors.Accent(), 0.25),
								JustifyContent: core.JustifyCenter,
								AlignItems:     core.AlignCenter,
							}
						},
						Children: []core.Node{
							ui.Icon(lucide.BookOpen, 26, colors.Accent),
						},
					},
					core.View{
						Style: core.Style{AlignItems: core.AlignCenter, Gap: SpaceXS + 2},
						Children: []core.Node{
							ui.Text("Search LibGen+", FontHero, core.FontWeightBold, colors.Text),
							ui.Text("Find books, articles, and manuals across mirrors. Inspect metadata, BibTeX, and download with automatic IPFS fallback.",
								FontBody, core.FontWeightNormal, colors.Muted),
						},
					},
					core.View{
						Style: core.Style{
							Direction:      core.Row,
							Wrap:           core.Wrap,
							JustifyContent: core.JustifyCenter,
							Gap:            SpaceMD,
							MaxWidth:       core.Pt(580),
							Padding:        core.Edges{Top: SpaceSM},
						},
						Children: cards,
					},
					ui.Text("Tip: Press Ctrl+K for the command palette or Ctrl+F to jump to search.", FontCaption, core.FontWeightNormal, colors.Faint),
				},
			},
		},
	}
}

func renderExploreLoading(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "explore-loading",
		Style: core.Style{
			Width:          core.Pct(100),
			Height:         core.Pct(100),
			JustifyContent: core.JustifyCenter,
			AlignItems:     core.AlignCenter,
			Gap:            SpaceMD,
		},
		Children: []core.Node{
			ui.Spinner{Size: 32, Label: "Searching mirrors"},
			ui.Textf(func() string {
				return fmt.Sprintf("Searching %s for “%s”…", MirrorDisplayHost(s.ActiveMirror.Get()), s.ActiveQuery.Get())
			}, FontBody, core.FontWeightMedium, colors.Muted),
		},
	}
}

func renderExploreError(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "explore-error",
		Style: core.Style{
			Width:          core.Pct(100),
			Height:         core.Pct(100),
			JustifyContent: core.JustifyCenter,
			AlignItems:     core.AlignCenter,
			Padding:        core.All(SpaceXL),
		},
		Children: []core.Node{
			core.View{
				StyleFunc: func() core.Style {
					st := SubtleCardStyle(cx)
					st.MaxWidth = core.Pt(480)
					st.Padding = core.All(SpaceXL)
					st.Gap = SpaceMD
					st.BorderColor = ui.Alpha(colors.Danger(), 0.35)
					return st
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: SpaceSM},
						Children: []core.Node{
							ui.Icon(lucide.CircleAlert, 20, colors.Danger),
							ui.Text("Search failed", FontSubheading, core.FontWeightSemibold, colors.Text),
						},
					},
					core.Text{
						ContentFunc: s.SearchErr.Get,
						StyleFunc: func() core.Style {
							return core.Style{FontSize: FontBody, Color: colors.Muted()}
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, Gap: SpaceSM},
						Children: []core.Node{
							ui.Button{
								Text:    "Retry Search",
								Icon:    lucide.RefreshCw,
								Variant: ui.ButtonPrimary,
								TestID:  "btn-error-retry",
								OnPress: func() { s.Search(1) },
							},
							ui.Button{
								Text:    "Switch Mirror",
								Icon:    lucide.Server,
								Variant: ui.ButtonOutline,
								TestID:  "btn-error-mirrors",
								OnPress: func() {
									s.Section.Set(NavMirrors)
									s.ProbeMirrors()
								},
							},
						},
					},
				},
			},
		},
	}
}

func renderExploreResultsSplit(cx *core.Scope, s *Store) core.Node {
	return ui.ResizablePanelGroup{
		Axis:   base.Horizontal,
		TestID: "explore-split",
		Style:  core.Style{Width: core.Pct(100), Height: core.Pct(100)},
		Panels: []base.ResizablePanel{
			{
				Size:     func() core.Points { return 560 },
				MinSize:  360,
				TestID:   "explore-results-panel",
				Children: []core.Node{renderResultsColumn(cx, s)},
			},
			{
				MinSize:  320,
				TestID:   "explore-inspector-panel",
				Children: []core.Node{renderInspectorPanel(cx, s)},
			},
		},
	}
}

func renderResultsColumn(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{
			Width:     core.Pct(100),
			Height:    core.Pct(100),
			Direction: core.Column,
		},
		Children: []core.Node{
			// Sub-header with count & pagination
			core.View{
				StyleFunc: func() core.Style {
					return core.Style{
						Width:          core.Pct(100),
						Direction:      core.Row,
						JustifyContent: core.JustifySpaceBetween,
						AlignItems:     core.AlignCenter,
						Padding:        core.Symmetric(SpaceSM, SpaceLG),
						Background:     colors.Background(),
						FlexShrink:     core.NoShrink,
					}
				},
				Children: []core.Node{
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: SpaceSM},
						Children: []core.Node{
							ui.Tabular(ui.Textf(func() string {
								res := s.Result.Get()
								if res == nil {
									return ""
								}
								vis := len(s.VisibleBooks.Get())
								if vis != len(res.Books) {
									return fmt.Sprintf("Showing %d of %d on page · %d total", vis, len(res.Books), res.TotalResults)
								}
								return fmt.Sprintf("%d result(s) · page %d of %d", res.TotalResults, res.Page, max(res.TotalPages, 1))
							}, FontCaption, core.FontWeightMedium, colors.Muted)),
							core.Show{
								When: s.Searching.Get,
								Then: func(*core.Scope) core.Node {
									return ui.Spinner{Size: 13, Label: "Updating results"}
								},
							},
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: SpaceXS},
						Children: []core.Node{
							ui.Button{
								Text:    "Prev",
								Variant: ui.ButtonGhost,
								Size:    ui.SizeSmall,
								TestID:  "btn-prev-page",
								Disabled: func() bool {
									res := s.Result.Get()
									return res == nil || res.Page <= 1 || s.Searching.Get()
								},
								OnPress: func() {
									if res := s.Result.Get(); res != nil && res.Page > 1 {
										s.Search(res.Page - 1)
									}
								},
							},
							ui.Button{
								Text:    "Next",
								Variant: ui.ButtonGhost,
								Size:    ui.SizeSmall,
								TestID:  "btn-next-page",
								Disabled: func() bool {
									res := s.Result.Get()
									return res == nil || res.Page >= res.TotalPages || s.Searching.Get()
								},
								OnPress: func() {
									if res := s.Result.Get(); res != nil && res.Page < res.TotalPages {
										s.Search(res.Page + 1)
									}
								},
							},
						},
					},
				},
			},
			SoftDivider(cx),
			// Scrollable results rows
			core.Scroll{
				Ref:   s.ResultsScroll,
				Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), MinWidth: core.Pt(0), Width: core.Pct(100)},
				Children: []core.Node{
					core.Show{
						When: func() bool { return len(s.VisibleBooks.Get()) == 0 },
						Then: func(*core.Scope) core.Node {
							return core.View{
								Style: core.Style{
									Width:      core.Pct(100),
									Padding:    core.All(SpaceXL),
									AlignItems: core.AlignCenter,
									Gap:        SpaceSM,
								},
								Children: []core.Node{
									ui.Text("No matching books", FontSubheading, core.FontWeightSemibold, colors.Text),
									ui.Text("Active client filters hid all results on this page.", FontBody, core.FontWeightNormal, colors.Muted),
									ui.Button{Text: "Clear Filters", Variant: ui.ButtonOutline, OnPress: s.ClearFilters},
								},
							}
						},
					},
					core.View{
						Style: core.Style{Padding: core.All(SpaceSM), Gap: SpaceXS},
						Children: []core.Node{
							core.Each(
								s.VisibleBooks.Get,
								func(b libgen.Book) string { return b.MD5 + "|" + b.FileID + "|" + b.Title },
								func(cx *core.Scope, item func() libgen.Book, idx func() int) core.Node {
									return renderBookRow(cx, s, item, idx)
								},
							),
						},
					},
				},
			},
		},
	}
}

func renderBookRow(cx *core.Scope, s *Store, item func() libgen.Book, idx func() int) core.Node {
	colors := ui.ColorsOf(cx)
	selected := func() bool { return idx() == s.SelectedIdx.Get() }

	return core.View{
		TestID:  fmt.Sprintf("book-row-%d", idx()),
		NoFocus: true,
		OnPress: func(core.PressEvent) { s.SelectBook(idx()) },
		StyleFunc: func() core.Style {
			bg := core.Transparent
			bc := core.Transparent
			if selected() {
				bg = SelectedRowBg(colors)
				bc = ui.Alpha(colors.Accent(), 0.35)
			}
			return core.Style{
				Width:        core.Pct(100),
				Direction:    core.Row,
				AlignItems:   core.AlignCenter,
				Gap:          SpaceMD,
				Padding:      core.Symmetric(SpaceSM+2, SpaceMD),
				CornerRadius: RadiusMD,
				Background:   bg,
				BorderWidth:  1,
				BorderColor:  bc,
				Hover:        ui.Hovered(cx),
			}
		},
		Children: []core.Node{
			// Main title + subtitle
			core.View{
				Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 2},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string {
							t := SanitizeSingleLine(item().Title)
							if t == "" {
								return "Untitled"
							}
							return t
						},
						MaxLines: 1,
						StyleFunc: func() core.Style {
							return core.Style{
								FontSize:   FontBody,
								FontWeight: core.FontWeightSemibold,
								Color:      colors.Text(),
							}
						},
					},
					core.Text{
						ContentFunc: func() string { return BookSubtitle(item()) },
						MaxLines:    1,
						StyleFunc: func() core.Style {
							return core.Style{
								FontSize: FontCaption,
								Color:    colors.Muted(),
							}
						},
					},
				},
			},
			// Format badge
			core.View{
				StyleFunc: func() core.Style {
					st := ExtBadgeStyle(colors, item().Extension)
					st.Padding = core.Symmetric(2, 7)
					st.FlexShrink = core.NoShrink
					return st
				},
				Children: []core.Node{
					core.Text{
						ContentFunc: func() string { return FormatLabel(item().Extension) },
						StyleFunc: func() core.Style {
							return core.Style{
								FontSize:   10.5,
								FontWeight: core.FontWeightSemibold,
								Color:      ExtBadgeColor(colors, item().Extension),
							}
						},
					},
				},
			},
			// Size (tabular)
			core.View{
				Style: core.Style{Width: core.Pt(68), AlignItems: core.AlignEnd, FlexShrink: core.NoShrink},
				Children: []core.Node{
					ui.Tabular(ui.Textf(func() string {
						sz := SanitizeSingleLine(item().Size)
						if sz == "" {
							return "—"
						}
						return sz
					}, FontCaption, core.FontWeightMedium, colors.Muted)),
				},
			},
			// Quick download action
			ui.IconButton{
				Icon:    lucide.Download,
				Label:   "Download book",
				Size:    28,
				TestID:  fmt.Sprintf("btn-row-download-%d", idx()),
				OnPress: func() { s.StartDownload(item(), false) },
			},
		},
	}
}

func renderInspectorPanel(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		TestID: "book-inspector",
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pct(100),
				Height:     core.Pct(100),
				Background: colors.Surface(),
			}
		},
		Children: []core.Node{
			core.Show{
				When: func() bool {
					_, ok := s.SelectedBook()
					return !ok
				},
				Then: func(*core.Scope) core.Node {
					return core.View{
						Style: core.Style{
							Width:          core.Pct(100),
							Height:         core.Pct(100),
							JustifyContent: core.JustifyCenter,
							AlignItems:     core.AlignCenter,
							Gap:            SpaceSM,
							Padding:        core.All(SpaceXL),
						},
						Children: []core.Node{
							ui.Icon(lucide.Book, 28, colors.Faint),
							ui.Text("Select a book to inspect", FontSubheading, core.FontWeightMedium, colors.Muted),
						},
					}
				},
				Else: func(cx *core.Scope) core.Node {
					return renderInspectorContent(cx, s)
				},
			},
		},
	}
}

func renderInspectorContent(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)

	return core.Scroll{
		Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), MinHeight: core.Pt(0), MinWidth: core.Pt(0)},
		Children: []core.Node{
			core.View{
				Style: core.Style{
					Width:   core.Pct(100),
					Padding: core.All(SpaceLG + 2),
					Gap:     SpaceMD + 2,
				},
				Children: []core.Node{
					// Header: title, author, pills
					core.View{
						Style: core.Style{Gap: SpaceSM - 2},
						Children: []core.Node{
							core.Text{
								ContentFunc: func() string {
									b, _ := s.SelectedBook()
									return SanitizeSingleLine(b.Title)
								},
								StyleFunc: func() core.Style {
									return core.Style{
										FontSize:   FontHeading - 1,
										FontWeight: core.FontWeightBold,
										Color:      colors.Text(),
									}
								},
							},
							core.Text{
								ContentFunc: func() string {
									b, _ := s.SelectedBook()
									if v := SanitizeSingleLine(b.Author); v != "" {
										return v
									}
									return "Unknown author"
								},
								StyleFunc: func() core.Style {
									return core.Style{FontSize: FontSubheading - 1, Color: colors.Muted()}
								},
							},
							core.View{
								Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: SpaceXS + 2, Padding: core.Edges{Top: SpaceXS}},
								Children: []core.Node{
									inspectorPill(cx, func() string {
										b, _ := s.SelectedBook()
										return FormatLabel(b.Extension)
									}),
									inspectorPill(cx, func() string {
										b, _ := s.SelectedBook()
										if b.Size == "" {
											return "Size —"
										}
										return b.Size
									}),
									core.Show{
										When: func() bool { b, _ := s.SelectedBook(); return b.Year != "" },
										Then: func(*core.Scope) core.Node {
											return inspectorPill(cx, func() string { b, _ := s.SelectedBook(); return b.Year })
										},
									},
									core.Show{
										When: func() bool { b, _ := s.SelectedBook(); return b.Language != "" },
										Then: func(*core.Scope) core.Node {
											return inspectorPill(cx, func() string { b, _ := s.SelectedBook(); return b.Language })
										},
									},
								},
							},
						},
					},

					// Action bar
					core.View{
						Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: SpaceSM},
						Children: []core.Node{
							ui.Button{
								Text:    "Download",
								Icon:    lucide.Download,
								Variant: ui.ButtonPrimary,
								TestID:  "inspector-btn-download",
								OnPress: func() {
									if b, ok := s.SelectedBook(); ok {
										s.StartDownload(b, false)
									}
								},
							},
							ui.Button{
								Text:    "Copy URL",
								Icon:    lucide.Link,
								Variant: ui.ButtonOutline,
								TestID:  "inspector-btn-copy-url",
								OnPress: func() {
									if b, ok := s.SelectedBook(); ok {
										s.CopyDownloadURL(b)
									}
								},
							},
							ui.Button{
								Text:    "BibTeX",
								Icon:    lucide.Quote,
								Variant: ui.ButtonOutline,
								TestID:  "inspector-btn-bibtex",
								OnPress: func() {
									if b, ok := s.SelectedBook(); ok {
										s.CopyBibTeX(b)
									}
								},
							},
							ui.IconButton{
								Icon:  lucide.ExternalLink,
								Label: "Open mirror page in browser",
								Size:  28,
								OnPress: func() {
									if b, ok := s.SelectedBook(); ok {
										if b.DirectLink != "" {
											s.OpenExternalURL(b.DirectLink)
										} else if len(b.Mirrors) > 0 {
											s.OpenExternalURL(b.Mirrors[0].URL)
										}
									}
								},
							},
							ui.IconButton{
								Icon:  lucide.RefreshCw,
								Label: "Refresh metadata",
								Size:  28,
								OnPress: func() {
									if b, ok := s.SelectedBook(); ok {
										s.LoadInfo(b.MD5, true)
									}
								},
							},
						},
					},

					// Clickable MD5 chip
					core.Show{
						When: func() bool { b, _ := s.SelectedBook(); return b.MD5 != "" },
						Then: func(*core.Scope) core.Node {
							return core.View{
								NoFocus: true,
								OnPress: func(core.PressEvent) {
									if b, ok := s.SelectedBook(); ok {
										s.CopyText("MD5", b.MD5)
									}
								},
								StyleFunc: func() core.Style {
									return core.Style{
										Direction:    core.Row,
										AlignItems:   core.AlignCenter,
										Gap:          SpaceSM,
										Padding:      core.Symmetric(5, SpaceSM),
										CornerRadius: RadiusMD,
										Background:   colors.Inset(),
										BorderWidth:  1,
										BorderColor:  colors.Line(),
										Hover:        ui.Hovered(cx),
									}
								},
								Children: []core.Node{
									ui.Icon(lucide.Hash, 12, colors.Muted),
									core.Text{
										ContentFunc: func() string { b, _ := s.SelectedBook(); return b.MD5 },
										StyleFunc: func() core.Style {
											return core.Style{FontFamily: ui.Mono, FontSize: 11.5, Color: colors.Muted(), FlexGrow: 1}
										},
									},
									ui.Icon(lucide.Copy, 12, colors.Faint),
								},
							}
						},
					},

					// Tabs
					ui.Tabs[DetailTab]{
						Variant: ui.TabsUnderline,
						Equal:   true,
						TestID:  "inspector-tabs",
						Value:   s.DetailTab.Get,
						OnChange: func(tab DetailTab) {
							s.DetailTab.Set(tab)
						},
						Options: []ui.Option[DetailTab]{
							{Value: DetailOverview, Label: "Overview"},
							{Value: DetailMirrors, Label: "Mirrors"},
							{Value: DetailBibTeX, Label: "BibTeX"},
						},
					},

					// Tab body
					core.Show{
						When: func() bool { return s.DetailTab.Get() == DetailOverview },
						Then: func(cx *core.Scope) core.Node { return renderInspectorOverview(cx, s) },
					},
					core.Show{
						When: func() bool { return s.DetailTab.Get() == DetailMirrors },
						Then: func(cx *core.Scope) core.Node { return renderInspectorMirrors(cx, s) },
					},
					core.Show{
						When: func() bool { return s.DetailTab.Get() == DetailBibTeX },
						Then: func(cx *core.Scope) core.Node { return renderInspectorBibTeX(cx, s) },
					},
				},
			},
		},
	}
}

func inspectorPill(cx *core.Scope, text func() string) core.Node {
	return ui.Badge{TextFunc: text, Variant: ui.BadgeNeutral}
}

func metadataRow(cx *core.Scope, label string, value func() string) core.Node {
	colors := ui.ColorsOf(cx)
	return core.Show{
		When: func() bool { return strings.TrimSpace(value()) != "" },
		Then: func(*core.Scope) core.Node {
			return core.View{
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignStart,
					Gap:        SpaceMD,
					Padding:    core.Symmetric(5, 0),
				},
				Children: []core.Node{
					core.Text{
						Content: label,
						StyleFunc: func() core.Style {
							return core.Style{Width: core.Pt(88), FontSize: FontCaption, FontWeight: core.FontWeightMedium, Color: colors.Muted(), FlexShrink: core.NoShrink}
						},
					},
					core.Text{
						ContentFunc: value,
						StyleFunc: func() core.Style {
							return core.Style{FlexGrow: 1, MinWidth: core.Pt(0), FontSize: FontBody - 0.5, Color: colors.Text()}
						},
					},
				},
			}
		},
	}
}

func renderInspectorOverview(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{Gap: SpaceXS},
		Children: []core.Node{
			metadataRow(cx, "Series", func() string { b, _ := s.SelectedBook(); return b.Series }),
			metadataRow(cx, "Publisher", func() string { b, _ := s.SelectedBook(); return b.Publisher }),
			metadataRow(cx, "Year", func() string { b, _ := s.SelectedBook(); return b.Year }),
			metadataRow(cx, "Language", func() string { b, _ := s.SelectedBook(); return b.Language }),
			metadataRow(cx, "Pages", func() string { b, _ := s.SelectedBook(); return b.Pages }),
			metadataRow(cx, "ISBN", func() string { b, _ := s.SelectedBook(); return b.ISBN }),
			metadataRow(cx, "Topic", func() string {
				if info, _, _ := s.SelectedInfo(); info != nil && info.Topic != "" {
					return info.Topic
				}
				b, _ := s.SelectedBook()
				return b.Topic
			}),
			metadataRow(cx, "File Name", func() string {
				if info, _, _ := s.SelectedInfo(); info != nil {
					return info.FileName
				}
				return ""
			}),
			metadataRow(cx, "OCR", func() string {
				if info, _, _ := s.SelectedInfo(); info != nil {
					return info.OCR
				}
				return ""
			}),
			core.Show{
				When: func() bool { _, loading, _ := s.SelectedInfo(); return loading },
				Then: func(*core.Scope) core.Node {
					return core.View{
						Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: SpaceSM, Padding: core.Edges{Top: SpaceSM}},
						Children: []core.Node{
							ui.Spinner{Size: 14, Label: "Loading metadata"},
							ui.Text("Fetching extended metadata…", FontCaption, core.FontWeightNormal, colors.Muted),
						},
					}
				},
			},
			core.Show{
				When: func() bool { _, _, errMsg := s.SelectedInfo(); return errMsg != "" },
				Then: func(*core.Scope) core.Node {
					return ui.Textf(func() string {
						_, _, errMsg := s.SelectedInfo()
						return "Extended metadata unavailable: " + errMsg
					}, FontCaption, core.FontWeightNormal, colors.Warn)
				},
			},
		},
	}
}

func renderInspectorMirrors(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	mirrorsList := func() []libgen.MirrorLink {
		if info, _, _ := s.SelectedInfo(); info != nil && len(info.Mirrors) > 0 {
			return info.Mirrors
		}
		if b, ok := s.SelectedBook(); ok {
			return b.Mirrors
		}
		return nil
	}

	return core.View{
		Style: core.Style{Gap: SpaceSM},
		Children: []core.Node{
			core.Each(
				mirrorsList,
				func(m libgen.MirrorLink) string { return m.Name + "|" + m.URL },
				func(_ *core.Scope, item func() libgen.MirrorLink, _ func() int) core.Node {
					return core.View{
						NoFocus: true,
						OnPress: func(core.PressEvent) { s.OpenExternalURL(item().URL) },
						StyleFunc: func() core.Style {
							return core.Style{
								Width:        core.Pct(100),
								Direction:    core.Row,
								AlignItems:   core.AlignCenter,
								Gap:          SpaceSM,
								Padding:      core.Symmetric(SpaceSM, SpaceMD),
								CornerRadius: RadiusMD,
								Background:   colors.Inset(),
								BorderWidth:  1,
								BorderColor:  colors.Line(),
								Hover:        ui.Hovered(cx),
							}
						},
						Children: []core.Node{
							ui.Icon(lucide.Globe, 14, colors.Accent),
							core.View{
								Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0)},
								Children: []core.Node{
									ui.Textf(func() string { return item().Name }, FontBody-0.5, core.FontWeightMedium, colors.Text),
									core.Text{
										ContentFunc: func() string { return item().URL },
										MaxLines:    1,
										StyleFunc:   func() core.Style { return core.Style{FontSize: 11, Color: colors.Muted()} },
									},
								},
							},
							ui.IconButton{
								Icon:    lucide.Copy,
								Label:   "Copy mirror URL",
								Size:    24,
								OnPress: func() { s.CopyText("Mirror URL", item().URL) },
							},
							ui.Icon(lucide.ExternalLink, 13, colors.Faint),
						},
					}
				},
			),
			core.Show{
				When: func() bool {
					info, _, _ := s.SelectedInfo()
					return info != nil && len(info.Hashes) > 0
				},
				Then: func(*core.Scope) core.Node {
					return core.View{
						Style: core.Style{Gap: SpaceXS, Padding: core.Edges{Top: SpaceSM}},
						Children: []core.Node{
							sidebarSectionTitle(cx, "FILE HASHES"),
							core.Text{
								ContentFunc: func() string {
									info, _, _ := s.SelectedInfo()
									if info == nil {
										return ""
									}
									var lines []string
									for _, k := range SortedMapKeys(info.Hashes) {
										lines = append(lines, fmt.Sprintf("%-7s %s", k+":", info.Hashes[k]))
									}
									return strings.Join(lines, "\n")
								},
								StyleFunc: func() core.Style {
									return core.Style{
										FontFamily:   ui.Mono,
										FontSize:     11,
										Color:        colors.Muted(),
										Background:   colors.Inset(),
										CornerRadius: RadiusMD,
										Padding:      core.All(SpaceSM),
										BorderWidth:  1,
										BorderColor:  colors.Line(),
									}
								},
							},
						},
					}
				},
			},
		},
	}
}

func renderInspectorBibTeX(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)
	return core.View{
		Style: core.Style{Gap: SpaceSM},
		Children: []core.Node{
			core.Show{
				When: func() bool {
					info, _, _ := s.SelectedInfo()
					return info == nil || strings.TrimSpace(info.BibTeX) == ""
				},
				Then: func(*core.Scope) core.Node {
					return ui.Text("Showing local BibTeX preview (server entry unavailable or still loading).",
						FontCaption, core.FontWeightNormal, colors.Muted)
				},
			},
			core.Text{
				ContentFunc: func() string {
					b, ok := s.SelectedBook()
					if !ok {
						return ""
					}
					if info, _, _ := s.SelectedInfo(); info != nil && strings.TrimSpace(info.BibTeX) != "" {
						return strings.TrimSpace(info.BibTeX)
					}
					return SynthesizeBibTeX(b)
				},
				StyleFunc: func() core.Style {
					return core.Style{
						Width:        core.Pct(100),
						FontFamily:   ui.Mono,
						FontSize:     11.5,
						LineHeight:   17,
						Color:        colors.Text(),
						Background:   colors.Inset(),
						BorderWidth:  1,
						BorderColor:  colors.Line(),
						CornerRadius: RadiusMD,
						Padding:      core.All(SpaceMD),
					}
				},
			},
			core.View{
				Style: core.Style{Direction: core.Row, Gap: SpaceSM},
				Children: []core.Node{
					ui.Button{
						Text:    "Copy BibTeX",
						Icon:    lucide.Copy,
						Variant: ui.ButtonPrimary,
						Size:    ui.SizeSmall,
						OnPress: func() {
							if b, ok := s.SelectedBook(); ok {
								s.CopyBibTeX(b)
							}
						},
					},
					ui.Button{
						Text:    "Save .bib File",
						Icon:    lucide.Save,
						Variant: ui.ButtonOutline,
						Size:    ui.SizeSmall,
						OnPress: func() {
							if b, ok := s.SelectedBook(); ok {
								s.SaveBibTeXFile(b)
							}
						},
					},
				},
			},
		},
	}
}
