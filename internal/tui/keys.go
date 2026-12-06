package tui

import "github.com/charmbracelet/bubbles/key"

// KeyMap defines all keyboard shortcuts for the Limoni-inspired TUI.
type KeyMap struct {
	Quit, ForceQuit, Help, Search, FocusNext, FocusPrev, Back         key.Binding
	Up, Down, Top, Bottom, PageUp, PageDown                           key.Binding
	NextPage, PrevPage, Select, Download, BibTeX, CopyURL             key.Binding
	Filters, Mirrors, Downloads, Sort, SortOrder, QuickExt            key.Binding
	ClearFilters, Retry, CancelDownload, SwitchIPFS, TabPrev, TabNext key.Binding
}

// DefaultKeyMap returns the default vim-friendly keybindings matching the Limoni UX spec.
func DefaultKeyMap() KeyMap {
	return KeyMap{
		Quit: key.NewBinding(
			key.WithKeys("q"),
			key.WithHelp("q", "quit"),
		),
		ForceQuit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("ctrl+c", "force quit"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Search: key.NewBinding(
			key.WithKeys("/"),
			key.WithHelp("/", "search"),
		),
		FocusNext: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "next pane"),
		),
		FocusPrev: key.NewBinding(
			key.WithKeys("shift+tab"),
			key.WithHelp("shift+tab", "prev pane"),
		),
		Back: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "back / close"),
		),
		Up: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("j/k", "move"),
		),
		Down: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("j/k", "move"),
		),
		Top: key.NewBinding(
			key.WithKeys("g", "home"),
			key.WithHelp("g/G", "top / bottom"),
		),
		Bottom: key.NewBinding(
			key.WithKeys("G", "end"),
			key.WithHelp("G", "bottom"),
		),
		PageUp: key.NewBinding(
			key.WithKeys("pgup", "ctrl+u"),
			key.WithHelp("pgup", "page up"),
		),
		PageDown: key.NewBinding(
			key.WithKeys("pgdown", "ctrl+d"),
			key.WithHelp("pgdn", "page down"),
		),
		NextPage: key.NewBinding(
			key.WithKeys("n", "]", "right"),
			key.WithHelp("n/p", "next/prev page"),
		),
		PrevPage: key.NewBinding(
			key.WithKeys("p", "[", "left"),
			key.WithHelp("p", "prev page"),
		),
		Select: key.NewBinding(
			key.WithKeys("enter", "i"),
			key.WithHelp("enter", "detail"),
		),
		Download: key.NewBinding(
			key.WithKeys("d"),
			key.WithHelp("d", "download"),
		),
		BibTeX: key.NewBinding(
			key.WithKeys("b"),
			key.WithHelp("b", "BibTeX"),
		),
		CopyURL: key.NewBinding(
			key.WithKeys("u"),
			key.WithHelp("u", "copy URL"),
		),
		Filters: key.NewBinding(
			key.WithKeys("f"),
			key.WithHelp("f", "filters"),
		),
		Mirrors: key.NewBinding(
			key.WithKeys("m"),
			key.WithHelp("m", "mirrors"),
		),
		Downloads: key.NewBinding(
			key.WithKeys("D"),
			key.WithHelp("D", "downloads"),
		),
		Sort: key.NewBinding(
			key.WithKeys("s"),
			key.WithHelp("s/S", "sort / order"),
		),
		SortOrder: key.NewBinding(
			key.WithKeys("S"),
			key.WithHelp("S", "toggle order"),
		),
		QuickExt: key.NewBinding(
			key.WithKeys("e"),
			key.WithHelp("e", "cycle ext"),
		),
		ClearFilters: key.NewBinding(
			key.WithKeys("c"),
			key.WithHelp("c", "clear filters"),
		),
		Retry: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "retry / refresh"),
		),
		CancelDownload: key.NewBinding(
			key.WithKeys("x"),
			key.WithHelp("x", "cancel / dismiss"),
		),
		SwitchIPFS: key.NewBinding(
			key.WithKeys("g"),
			key.WithHelp("g", "switch to IPFS"),
		),
		TabPrev: key.NewBinding(
			key.WithKeys("["),
			key.WithHelp("[/]", "switch tab"),
		),
		TabNext: key.NewBinding(
			key.WithKeys("]"),
			key.WithHelp("]", "next tab"),
		),
	}
}
