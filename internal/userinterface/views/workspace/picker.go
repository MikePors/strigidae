package workspace

import (
	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/userinterface/components/picker"
	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
)

// Replace the picker and its targets together so a row index can only
// refer to the list that produced it.
type pickerState struct {
	picker         *picker.Model
	pickerPaths    []string // resolve by path if a refresh replaces the file list
	pickerChecks   []github.Check
	pickerCommits  commitList
	pickerComment  *commentSelection
	pickerReaction *commentTarget
}

func (view *View) openPicker() {
	files := view.files()
	if len(files) == 0 {
		return
	}
	items := make([]string, len(files))
	paths := make([]string, len(files))
	for i, file := range files {
		items[i] = terminaltext.Clean(file.Path)
		paths[i] = file.Path
	}
	view.pickerState = pickerState{picker: picker.New(view.theme, "Go to file", items), pickerPaths: paths}
}

// pickerKey feeds a raw key to the open picker. Choosing a check opens its
// page in the browser; choosing a file selects it.
func (view *View) pickerKey(message tea.KeyPressMsg) tea.Cmd {
	result := view.picker.Update(message)
	switch result.Outcome {
	case picker.Cancelled:
		view.pickerState = pickerState{}
	case picker.Chosen:
		current := view.pickerState
		view.pickerState = pickerState{}
		if commits := current.pickerCommits; commits.list != nil {
			return view.chooseCommit(commits, result.Index)
		}
		if selection := current.pickerComment; selection != nil {
			selection.call.target.comment = selection.targets[result.Index]
			return view.invoke(selection.action, selection.call)
		}
		if target := current.pickerReaction; target != nil {
			return view.invoke(view.entryNamed("react"), invocation{arguments: github.ReactionContents[result.Index].Shortcode(), target: resolvedTarget{comment: *target}})
		}
		if checks := current.pickerChecks; checks != nil {
			return view.openCheck(checks[result.Index])
		}
		path := current.pickerPaths[result.Index]
		for i, file := range view.files() {
			if file.Path == path {
				view.selectEntry(i + 1)
			}
		}
	case picker.Open:
	}
	return nil
}
