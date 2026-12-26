package desktop

import (
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// BuildApp builds the native desktop root tree, registers shortcuts, and initializes Store.
// Shared between live GTK execution (app.go) and headless nsgotest tests.
func BuildApp(cx *core.Scope, cfg Config) (core.Node, *Store) {
	s := NewStore(cx, cfg)
	registerShortcuts(cx, s)

	if strings.TrimSpace(cfg.InitialQuery) != "" {
		s.Search(1)
	}

	return renderRoot(cx, s), s
}

func registerShortcuts(cx *core.Scope, s *Store) {
	cx.OnKeyWith("mod+k", core.KeyOptions{When: core.KeyAlways, OverModals: true}, func() {
		s.CommandOpen.Update(func(open bool) bool { return !open })
	})
	cx.OnKeyWith("mod+f", core.KeyOptions{When: core.KeyAlways}, func() {
		s.Section.Set(NavExplore)
		s.SearchInputRef.Focus()
	})
	cx.OnKeyWith("mod+d", core.KeyOptions{When: core.KeyNotEditing}, func() {
		if b, ok := s.SelectedBook(); ok {
			s.StartDownload(b, false)
		}
	})
	cx.OnKeyWith("mod+q", core.KeyOptions{When: core.KeyAlways, OverModals: true}, func() {
		s.RequestQuit()
	})
	cx.OnKeyWith("down", core.KeyOptions{When: core.KeyNotEditing}, func() {
		if s.Section.Get() == NavExplore && !s.FiltersDialogOpen.Get() && !s.CommandOpen.Get() && !s.ConfirmQuitOpen.Get() {
			s.MoveSelection(1)
		}
	})
	cx.OnKeyWith("up", core.KeyOptions{When: core.KeyNotEditing}, func() {
		if s.Section.Get() == NavExplore && !s.FiltersDialogOpen.Get() && !s.CommandOpen.Get() && !s.ConfirmQuitOpen.Get() {
			s.MoveSelection(-1)
		}
	})
}

func renderRoot(cx *core.Scope, s *Store) core.Node {
	colors := ui.ColorsOf(cx)

	return core.View{
		TestID: "desktop-root",
		StyleFunc: func() core.Style {
			return core.Style{
				Width:      core.Pct(100),
				Height:     core.Pct(100),
				Direction:  core.Row,
				Background: colors.Background(),
				Color:      colors.Text(),
			}
		},
		Children: []core.Node{
			renderSidebar(cx, s),
			VerticalDivider(cx),
			core.View{
				Style: core.Style{
					FlexGrow: 1,
					MinWidth: core.Pt(0),
					Height:   core.Pct(100),
				},
				Children: []core.Node{
					core.Show{
						When: func() bool { return s.Section.Get() == NavExplore },
						Then: func(cx *core.Scope) core.Node { return renderExploreView(cx, s) },
					},
					core.Show{
						When: func() bool { return s.Section.Get() == NavDownloads },
						Then: func(cx *core.Scope) core.Node { return renderDownloadsView(cx, s) },
					},
					core.Show{
						When: func() bool { return s.Section.Get() == NavMirrors },
						Then: func(cx *core.Scope) core.Node { return renderMirrorsView(cx, s) },
					},
				},
			},
			renderDialogs(cx, s),
			ui.Toasts{
				Toaster:   s.Toaster,
				Placement: ui.ToastBottomEnd,
				Inset:     SpaceLG,
				TestID:    "desktop-toasts",
			},
		},
	}
}
