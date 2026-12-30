package workspace

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/userinterface/components/search"
	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
)

// Identities of Files pane rows: the paths are prefixed so no file can look
// like Overview.
const (
	overviewKey   = "overview"
	fileKeyPrefix = "file:"
)

// PromptRequest implements userinterface.Prompter.
func (view *View) PromptRequest() (prefix string, ok bool) {
	return search.Prefix, view.comments.search.TakeRequest() || view.search.TakeRequest() || view.filePane.TakeSearchRequest()
}

// searchHelp lists the search keys, which act on the focused pane.
func (view *View) searchHelp() []key.Binding {
	searchKey, next, previous := view.globalKeys.Search, view.globalKeys.NextMatch, view.globalKeys.PreviousMatch
	searchKey.SetHelp(searchKey.Help().Key, "search the focused pane (Files, Comments or diff)")
	next.SetHelp(next.Help().Key, "next match in the focused pane")
	previous.SetHelp(previous.Help().Key, "previous match in the focused pane")
	return []key.Binding{searchKey, next, previous}
}

// searchList lets the search read and move the Files pane rows. Row 0 is
// Overview, which has no text to match.
func (view *View) searchList() search.List {
	return search.List{
		Items: func() []search.Item {
			var items []search.Item
			for _, entry := range view.rows {
				if entry == 0 {
					items = append(items, search.Item{Identity: overviewKey})
					continue
				}
				if entry == commentsEntry {
					items = append(items, search.Item{Identity: "comments"})
					continue
				}
				file := view.files()[entry-1]
				items = append(items, search.Item{Text: terminaltext.Clean(file.Path), Identity: fileKeyPrefix + file.Path})
			}
			return items
		},
		Cursor: view.window.Cursor,
		GoTo: func(row int) tea.Cmd {
			previous := view.window.Cursor()
			view.window.GotoRow(row)
			if view.window.Cursor() != previous {
				view.cursorMoved()
			}
			view.layout()
			return nil
		},
	}
}
