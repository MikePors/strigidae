package workspace

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
)

// :add-label <name> puts one of the repository's labels on the pull request.
// The pull request is re-read from GitHub first, so a label that is already
// on it is never asked about, then y/N, and busy is checked again after the
// yes. A name the repository does not have comes back from GitHub as an error.

type (
	// addLabelReadMessage is the pull request freshly read before asking.
	addLabelReadMessage struct {
		origin   origin
		sequence int
		name     string
		detail   github.PullRequestDetail
		err      error
	}
	// addLabelDoneMessage is the result of the mutation, or of the re-read
	// after the yes: refusal is set when nothing was sent because the pull
	// request already had the label.
	addLabelDoneMessage struct {
		refusal string
		origin  origin
		name    string
		err     error
	}
)

// checkAddLabelArguments refuses a command without a name.
func checkAddLabelArguments(arguments string) tea.Cmd {
	if strings.TrimSpace(arguments) == "" {
		return userinterface.Error(errors.New("usage: :add-label <name>"))
	}
	return nil
}

// addLabelRefusal is the notice for a pull request that already has the label,
// or "" when it does not. GitHub compares names without regard to case.
func addLabelRefusal(detail github.PullRequestDetail, name string, number int) string {
	if slices.ContainsFunc(detail.Labels, func(label github.Label) bool { return strings.EqualFold(label.Name, name) }) {
		return fmt.Sprintf("#%d already has the label %s", number, terminaltext.Clean(name))
	}
	return ""
}

// addLabel re-reads the pull request, which addLabelRead then asks about.
func (view *View) addLabel(arguments string) tea.Cmd {
	name := strings.TrimSpace(arguments)
	origin, client, timeouts := view.origin(), view.client, view.timeouts
	view.commentSequence++ // a newer request supersedes this read
	sequence := view.commentSequence
	return func() tea.Msg {
		ctx, cancel := timeouts.LoadContext()
		defer cancel()
		detail, err := client.GetPullRequest(ctx, origin.repository, origin.number)
		return addLabelReadMessage{origin: origin, sequence: sequence, name: name, detail: detail, err: err}
	}
}

// addLabelRead refuses on what GitHub has now, or asks.
func (view *View) addLabelRead(message addLabelReadMessage) tea.Cmd {
	if message.err != nil {
		return userinterface.Error(terminaltext.SafeError(fmt.Errorf("read pull request: %w", message.err)))
	}
	if refusal := addLabelRefusal(message.detail, message.name, message.origin.number); refusal != "" {
		return tea.Batch(userinterface.Info(refusal), view.reloadPullRequest()) // the screen was stale
	}
	if busy := view.guardState().busy(writeLabel); busy != nil {
		return busy
	}
	input := github.AddLabelInput{Repository: message.origin.repository, Number: message.origin.number, PullRequestIdentifier: message.detail.Identifier, Name: message.name}
	question := fmt.Sprintf("Add the label %s to #%d?", terminaltext.Clean(message.name), message.origin.number)
	return userinterface.Confirm(question, view.agreed(writeLabel, view.sendLabel(input)))
}

// sendLabel is the command that runs on the yes.
func (view *View) sendLabel(input github.AddLabelInput) tea.Cmd {
	origin, client, timeouts := view.origin(), view.client, view.timeouts
	return func() tea.Msg {
		// Read again after the yes: the pull request may have changed while
		// the question was open, and a stale yes never writes.
		loadContext, cancelLoad := timeouts.LoadContext()
		defer cancelLoad()
		fresh, readErr := client.GetPullRequest(loadContext, origin.repository, origin.number)
		if readErr != nil {
			return withShownError(addLabelDoneMessage{origin: origin, name: input.Name, err: readErr}, terminaltext.SafeError(fmt.Errorf("read pull request: %w", readErr)))
		}
		if refusal := addLabelRefusal(fresh, input.Name, origin.number); refusal != "" {
			return addLabelDoneMessage{origin: origin, name: input.Name, refusal: refusal}
		}
		input.PullRequestIdentifier = fresh.Identifier
		ctx, cancel := timeouts.RequestContext()
		defer cancel()
		err := userinterface.WriteError(client.AddLabel(ctx, input))
		result := addLabelDoneMessage{origin: origin, name: input.Name, err: err}
		if err == nil {
			return result
		}
		return withShownError(result, terminaltext.SafeError(fmt.Errorf("add label: %w", err)))
	}
}

// addLabelDone reloads, so the header shows the new label.
func (view *View) addLabelDone(message addLabelDoneMessage) tea.Cmd {
	view.writeDone()
	if message.refusal != "" {
		return tea.Batch(userinterface.Info(message.refusal), view.reloadPullRequest()) // the screen was stale
	}
	if userinterface.IsWriteTimeout(message.err) {
		return view.reloadPullRequest() // the error is already shown
	}
	if message.err != nil {
		return nil // the error is already shown
	}
	notice := fmt.Sprintf("added the label %s to #%d", terminaltext.Clean(message.name), message.origin.number)
	return tea.Batch(userinterface.Info(notice), view.reloadPullRequest())
}
