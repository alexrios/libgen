package desktop

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func renderDialogs(cx *core.Scope, s *Store) core.Node {
	return core.Group{
		renderFiltersDialog(cx, s),
		renderConfirmQuitDialog(cx, s),
		renderCommandPalette(cx, s),
	}
}

func renderFiltersDialog(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)

	topicChecks := make([]core.Node, 0, len(TopicOptions))
	for _, opt := range TopicOptions {
		o := opt
		topicChecks = append(topicChecks, ui.Checkbox{
			Text:    o.Label,
			Checked: func() bool { return s.FilterForm.Topics.Get()[o.Code] },
			OnChange: func(bool) {
				s.ToggleFilterTopic(o.Code)
			},
		})
	}

	colChecks := make([]core.Node, 0, len(ColumnOptions))
	for _, opt := range ColumnOptions {
		o := opt
		colChecks = append(colChecks, ui.Checkbox{
			Text:    o.Label,
			Checked: func() bool { return s.FilterForm.Columns.Get()[o.Code] },
			OnChange: func(bool) {
				s.ToggleFilterColumn(o.Code)
			},
		})
	}

	sortOpts := make([]ui.Option[string], len(SortOptions))
	for i, o := range SortOptions {
		sortOpts[i] = ui.Option[string]{Value: o.Code, Label: o.Label}
	}

	perPageOpts := make([]ui.Option[int], len(PerPageOptions))
	for i, pp := range PerPageOptions {
		perPageOpts[i] = ui.Option[int]{Value: pp, Label: fmt.Sprintf("%d per page", pp)}
	}

	return ui.Dialog{
		Open:        s.FiltersDialogOpen.Get,
		Title:       "Advanced Search Filters",
		Description: "Combine server-side LibGen+ filters with instant client-side refinement.",
		TestID:      "dialog-filters",
		Style:       core.Style{Width: core.Pt(560)},
		OnOpenChange: func(open bool, _ base.Reason) {
			s.FiltersDialogOpen.Set(open)
		},
		OnConfirm: s.ApplyFilters,
		Children: []core.Node{
			core.View{
				Style: core.Style{Gap: SpaceMD + 2},
				Children: []core.Node{
					core.View{
						Style: core.Style{Gap: SpaceXS + 2},
						Children: []core.Node{
							ui.Text("Topics", FontCaption, core.FontWeightSemibold, colors.Muted),
							core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: SpaceMD}, Children: topicChecks},
						},
					},
					core.View{
						Style: core.Style{Gap: SpaceXS + 2},
						Children: []core.Node{
							ui.Text("Search Columns", FontCaption, core.FontWeightSemibold, colors.Muted),
							core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: SpaceMD}, Children: colChecks},
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, Gap: SpaceMD},
						Children: []core.Node{
							core.View{
								Style: core.Style{FlexGrow: 1, Gap: SpaceXS},
								Children: []core.Node{
									ui.Text("Extensions (CSV, client-side)", FontCaption, core.FontWeightSemibold, colors.Muted),
									ui.Input{
										TestID:      "dialog-ext-input",
										Value:       s.FilterForm.ExtInput.Get,
										OnChange:    s.FilterForm.ExtInput.Set,
										Placeholder: "pdf, epub, djvu",
									},
								},
							},
							core.View{
								Style: core.Style{FlexGrow: 1, Gap: SpaceXS},
								Children: []core.Node{
									ui.Text("Language (contains, client-side)", FontCaption, core.FontWeightSemibold, colors.Muted),
									ui.Input{
										TestID:      "dialog-lang-input",
										Value:       s.FilterForm.LangInput.Get,
										OnChange:    s.FilterForm.LangInput.Set,
										Placeholder: "English",
									},
								},
							},
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, Gap: SpaceMD, AlignItems: core.AlignEnd},
						Children: []core.Node{
							core.View{
								Style: core.Style{FlexGrow: 1, Gap: SpaceXS},
								Children: []core.Node{
									ui.Text("Sort By", FontCaption, core.FontWeightSemibold, colors.Muted),
									ui.Select[string]{
										Options:  sortOpts,
										Value:    s.FilterForm.SortBy.Get,
										OnChange: s.FilterForm.SortBy.Set,
										Style:    core.Style{Width: core.Pct(100)},
									},
								},
							},
							core.View{
								Style: core.Style{FlexGrow: 1, Gap: SpaceXS},
								Children: []core.Node{
									ui.Text("Results per Page", FontCaption, core.FontWeightSemibold, colors.Muted),
									ui.Select[int]{
										Options:  perPageOpts,
										Value:    s.FilterForm.PerPage.Get,
										OnChange: s.FilterForm.PerPage.Set,
										Style:    core.Style{Width: core.Pct(100)},
									},
								},
							},
						},
					},
					core.View{
						Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter},
						Children: []core.Node{
							core.View{
								Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: SpaceSM},
								Children: []core.Node{
									ui.Switch{
										Label:    "Descending order",
										Checked:  s.FilterForm.OrderDesc.Get,
										OnChange: s.FilterForm.OrderDesc.Set,
									},
									ui.Text("Descending order", FontBody, core.FontWeightNormal, colors.Text),
								},
							},
							core.View{
								Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: SpaceSM},
								Children: []core.Node{
									ui.Switch{
										Label:    "Google mode",
										Checked:  s.FilterForm.GoogleMode.Get,
										OnChange: s.FilterForm.GoogleMode.Set,
									},
									ui.Text("Google mode", FontBody, core.FontWeightNormal, colors.Text),
								},
							},
						},
					},
				},
			},
		},
		Footer: []core.Node{
			ui.Button{Text: "Reset", Variant: ui.ButtonGhost, TestID: "btn-filters-reset", OnPress: s.ResetFilterForm},
			ui.Spacer{},
			ui.Button{Text: "Cancel", Variant: ui.ButtonOutline, TestID: "btn-filters-cancel", OnPress: func() { s.FiltersDialogOpen.Set(false) }},
			ui.Button{Text: "Apply Filters", Variant: ui.ButtonPrimary, TestID: "btn-filters-apply", OnPress: s.ApplyFilters},
		},
	}
}

func renderConfirmQuitDialog(cx *core.Scope, s *Store) core.Node {
	_ = cx
	return ui.AlertDialog{
		Open:   s.ConfirmQuitOpen.Get,
		Title:  "Downloads in progress",
		TestID: "dialog-confirm-quit",
		DescriptionFunc: func() string {
			return fmt.Sprintf("%d download(s) are still active. Quitting will cancel them (partial files stay resumable).", s.ActiveDLCount.Get())
		},
		OnOpenChange: func(open bool, _ base.Reason) {
			s.ConfirmQuitOpen.Set(open)
		},
		Actions: []ui.AlertAction{
			{
				Text:    "Keep Downloading",
				Variant: ui.ButtonOutline,
				Role:    core.AlertCancel,
				Default: true,
				TestID:  "btn-quit-cancel",
				OnPress: func() { s.ConfirmQuitOpen.Set(false) },
			},
			{
				Text:    "Quit & Cancel",
				Variant: ui.ButtonDanger,
				Role:    core.AlertDestructive,
				TestID:  "btn-quit-confirm",
				OnPress: s.ForceQuit,
			},
		},
	}
}

func renderCommandPalette(cx *core.Scope, s *Store) core.Node {
	_ = cx
	return ui.CommandDialog{
		Open:   s.CommandOpen.Get,
		TestID: "dialog-command",
		OnOpenChange: func(open bool, _ base.Reason) {
			s.CommandOpen.Set(open)
		},
		Command: ui.Command{
			Label:       "Command Palette",
			Placeholder: "Type a command or starter search…",
			Items: func() []base.CommandItem {
				items := []base.CommandItem{
					{ID: "focus-search", Label: "Focus Search Bar", Group: "Navigation", Shortcut: "mod+f", Icon: lucide.Search()},
					{ID: "nav-explore", Label: "Go to Explore", Group: "Navigation", Icon: lucide.Compass()},
					{ID: "nav-downloads", Label: "Go to Downloads", Group: "Navigation", Icon: lucide.Download()},
					{ID: "nav-mirrors", Label: "Go to Mirrors", Group: "Navigation", Icon: lucide.Server()},
					{ID: "open-filters", Label: "Open Advanced Filters", Group: "Actions", Icon: lucide.SlidersHorizontal()},
					{ID: "probe-mirrors", Label: "Probe All Mirrors", Group: "Actions", Icon: lucide.RefreshCw()},
					{ID: "pick-folder", Label: "Choose Output Folder…", Group: "Actions", Icon: lucide.FolderOpen()},
					{ID: "clear-filters", Label: "Clear All Filters", Group: "Actions", Icon: lucide.X()},
					{ID: "theme-system", Label: "Theme: Follow System", Group: "Appearance", Icon: lucide.Monitor()},
					{ID: "theme-light", Label: "Theme: Light", Group: "Appearance", Icon: lucide.Sun()},
					{ID: "theme-dark", Label: "Theme: Dark", Group: "Appearance", Icon: lucide.Moon()},
				}
				if _, ok := s.SelectedBook(); ok {
					items = append(items,
						base.CommandItem{ID: "dl-selected", Label: "Download Selected Book", Group: "Selected Book", Shortcut: "mod+d", Icon: lucide.Download()},
						base.CommandItem{ID: "bib-selected", Label: "Copy BibTeX for Selected Book", Group: "Selected Book", Icon: lucide.Quote()},
						base.CommandItem{ID: "url-selected", Label: "Copy Download URL for Selected Book", Group: "Selected Book", Icon: lucide.Link()},
					)
				}
				for _, sq := range s.SampleQueries {
					items = append(items, base.CommandItem{
						ID:          "sample:" + sq.Query,
						Label:       "Search: " + sq.Title,
						Description: sq.Hint,
						Group:       "Starter Queries",
						Icon:        lucide.BookOpen(),
					})
				}
				return items
			},
			OnCancel: func() { s.CommandOpen.Set(false) },
			OnSelect: func(id string) {
				s.CommandOpen.Set(false)
				switch {
				case id == "focus-search":
					s.Section.Set(NavExplore)
					s.SearchInputRef.Focus()
				case id == "nav-explore":
					s.Section.Set(NavExplore)
				case id == "nav-downloads":
					s.Section.Set(NavDownloads)
				case id == "nav-mirrors":
					s.Section.Set(NavMirrors)
				case id == "open-filters":
					s.OpenFiltersDialog()
				case id == "probe-mirrors":
					s.Section.Set(NavMirrors)
					s.ProbeMirrors()
				case id == "pick-folder":
					s.PickOutputDir()
				case id == "clear-filters":
					s.ClearFilters()
				case id == "theme-system":
					s.SetAppearanceMode(AppearanceSystem)
				case id == "theme-light":
					s.SetAppearanceMode(AppearanceLight)
				case id == "theme-dark":
					s.SetAppearanceMode(AppearanceDark)
				case id == "dl-selected":
					if b, ok := s.SelectedBook(); ok {
						s.StartDownload(b, false)
					}
				case id == "bib-selected":
					if b, ok := s.SelectedBook(); ok {
						s.CopyBibTeX(b)
					}
				case id == "url-selected":
					if b, ok := s.SelectedBook(); ok {
						s.CopyDownloadURL(b)
					}
				case len(id) > 7 && id[:7] == "sample:":
					s.SubmitSearch(id[7:])
				}
			},
		},
	}
}
