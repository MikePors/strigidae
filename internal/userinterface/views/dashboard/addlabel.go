package dashboard

import (
	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/components/addlabel"
)

// commandAddLabel is the :add-label command, which the repository list and the
// workspace have too.
const commandAddLabel = "add-label"

// addLabel starts :add-label on the pull request under the cursor, in whichever
// section and repository it is. A second command while one is running
// replaces it.
func (view *View) addLabel(arguments string) tea.Cmd {
	pullRequest, ok := view.selected()
	if !ok {
		return userinterface.Info("no pull request to label")
	}
	flow, load := addlabel.Start(
		addlabel.Options{Owner: view, Client: view.client, Timeouts: view.timeouts, Theme: view.theme},
		addlabel.Target{Repository: pullRequest.Repository, Number: pullRequest.Number, PullRequestIdentifier: pullRequest.Identifier},
		arguments,
	)
	view.labelling = flow
	return load
}
