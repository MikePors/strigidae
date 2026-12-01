package workspace

import (
	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/components/addlabel"
)

// :add-label loads the repository's labels, takes the one named or one picked
// from a list, asks y/N and adds it (see the addlabel package). Here the yes
// is a write in flight, so the guard's busy states apply to it like to any
// other write (also once the pull request has been read, before the question),
// and the pull request is read again before the question, after the yes and
// when it is done.

// addLabel starts the flow for the loaded pull request. A second command while
// one is running replaces it.
func (view *View) addLabel(arguments string) tea.Cmd {
	if view.detail == nil {
		return userinterface.Info("pull request not loaded yet")
	}
	flow, load := addlabel.Start(
		addlabel.Options{
			Owner: view, Client: view.client, Timeouts: view.timeouts, Theme: view.theme,
			Agreed: func(write tea.Cmd) tea.Cmd { return view.agreed(writeLabel, write) },
			Busy:   func() tea.Cmd { return view.guardState().busy(writeLabel) },
		},
		addlabel.Target{Repository: view.repository, Number: view.number, PullRequestIdentifier: view.detail.Identifier},
		arguments,
	)
	view.labelling = flow
	return load
}

// labelWritten ends the write the yes started, and reloads the pull request so
// the Overview shows its labels. The notice or the error came with the result.
func (view *View) labelWritten(message addlabel.WrittenMessage) tea.Cmd {
	view.writeDone()
	if message.MayHaveChanged() {
		return view.reloadPullRequest()
	}
	return nil
}
