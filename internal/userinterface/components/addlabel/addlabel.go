// Package addlabel is the steps of :add-label that the dashboard, the
// repository pull request list and the pull request workspace share: load the
// repository's labels, pick one (by the name typed after the command, or from
// a picker), ask y/N, and add it. The view owns the Flow, forwards its
// messages and keys to it, and draws what Render returns over its own screen.
package addlabel

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/components/picker"
	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
	"github.com/MikePors/strigidae/internal/userinterface/theme"
)

// maximumPages bounds how many pages of labels are loaded; with 100 to a page
// that is more than any repository needs picking from.
const maximumPages = 10

// Target is the pull request that gets the label.
type Target struct {
	Repository github.Repository
	Number     int
	// PullRequestIdentifier is PullRequest.Identifier.
	PullRequestIdentifier string
}

// Options is what a Flow needs from the view that starts it.
type Options struct {
	// Owner is the view; WrittenMessage carries it back so the view can tell
	// its own write from another view's.
	Owner    any
	Client   github.Client
	Timeouts userinterface.Timeouts
	Theme    theme.Theme
	// Agreed wraps the write that runs on a yes. A view that has to know
	// about the yes first (the workspace counts writes in flight) passes it;
	// nil runs the write as it is.
	Agreed func(write tea.Cmd) tea.Cmd
}

// Flow is one run of :add-label. A command that starts another run replaces
// it, and a result meant for the replaced run is ignored.
type Flow struct {
	options  Options
	target   Target
	argument string
	loading  bool
	// truncated says the label list was cut at maximumPages.
	truncated bool
	labels    []github.Label
	picker    *picker.Model
}

// LoadedMessage is the repository's labels. Only the Flow that asked for them
// takes it.
type LoadedMessage struct {
	flow      *Flow
	labels    []github.Label
	truncated bool
	err       error
}

// WrittenMessage is the result of the write that followed a yes. The error is
// already marked as a possible success when it is a timeout. The notice for
// the status bar is sent with it, so it shows even if the view was left.
type WrittenMessage struct {
	Owner any
	Err   error
}

// MayHaveChanged reports whether the pull request now may have the label: the
// write went through, or timed out and may have. A view that shows labels
// reloads then.
func (message WrittenMessage) MayHaveChanged() bool {
	return message.Err == nil || userinterface.IsWriteTimeout(message.Err)
}

// Start loads the repository's labels. argument is what followed the command:
// the name of the label, or empty to pick from a list.
func Start(options Options, target Target, argument string) (*Flow, tea.Cmd) {
	flow := &Flow{options: options, target: target, argument: strings.TrimSpace(argument), loading: true}
	client, timeouts := options.Client, options.Timeouts
	return flow, func() tea.Msg {
		ctx, cancel := timeouts.LoadContext()
		defer cancel()
		var labels []github.Label
		request := github.PageRequest{Limit: github.MaximumPageSize}
		for range maximumPages {
			page, err := client.ListLabels(ctx, target.Repository, request)
			if err != nil {
				return LoadedMessage{flow: flow, err: err}
			}
			labels = append(labels, page.Items...)
			if !page.HasMore() {
				return LoadedMessage{flow: flow, labels: labels}
			}
			request.After = page.Next
		}
		return LoadedMessage{flow: flow, labels: labels, truncated: true}
	}
}

// Loading reports whether the labels are still being loaded. It is safe on a
// nil Flow.
func (flow *Flow) Loading() bool { return flow != nil && flow.loading }

// CapturesKeys reports whether the picker is open and owns the keyboard. It is
// safe on a nil Flow.
func (flow *Flow) CapturesKeys() bool { return flow != nil && flow.picker != nil }

// Loaded takes the labels: it asks y/N for the one named, opens the picker, or
// says why it cannot. It is safe on a nil Flow and ignores other Flows'
// messages.
func (flow *Flow) Loaded(message LoadedMessage) tea.Cmd {
	if flow == nil || message.flow != flow || !flow.loading {
		return nil
	}
	flow.loading = false
	switch {
	case message.err != nil:
		return userinterface.Error(terminaltext.SafeError(fmt.Errorf("list labels: %w", message.err)))
	case len(message.labels) == 0:
		return userinterface.Info("no labels in " + terminaltext.Clean(flow.target.Repository.String()))
	}
	flow.labels, flow.truncated = message.labels, message.truncated
	if flow.argument != "" {
		return flow.named()
	}
	items := make([]string, len(flow.labels))
	for i, label := range flow.labels {
		items[i] = terminaltext.Clean(label.Name)
	}
	flow.picker = picker.New(flow.options.Theme, "Add label", items)
	if flow.truncated {
		flow.picker.SetNote(fmt.Sprintf("only the first %d labels are listed", len(flow.labels)))
	}
	return nil
}

// named asks about the label that has the name typed after the command. Label
// names do not differ by case on GitHub, so neither does the match.
func (flow *Flow) named() tea.Cmd {
	for _, label := range flow.labels {
		if strings.EqualFold(label.Name, flow.argument) {
			return flow.confirm(label)
		}
	}
	text := fmt.Sprintf("no label named %q in %s", terminaltext.Clean(flow.argument), terminaltext.Clean(flow.target.Repository.String()))
	if flow.truncated {
		text += fmt.Sprintf(" (searched the first %d labels)", len(flow.labels))
	}
	return userinterface.Error(errors.New(text))
}

// Key feeds a raw key to the open picker. It is safe on a nil Flow.
func (flow *Flow) Key(message tea.KeyPressMsg) tea.Cmd {
	if !flow.CapturesKeys() {
		return nil
	}
	result := flow.picker.Update(message)
	switch result.Outcome {
	case picker.Cancelled:
		flow.picker = nil
	case picker.Chosen:
		flow.picker = nil
		return flow.confirm(flow.labels[result.Index])
	case picker.Open:
	}
	return nil
}

// Render draws the open picker sized to fit within width x height, or returns
// "" when there is none. It is safe on a nil Flow.
func (flow *Flow) Render(width, height int) string {
	if !flow.CapturesKeys() {
		return ""
	}
	return flow.picker.Render(width, height)
}

// subject names the pull request in the question and the notice.
func (flow *Flow) subject() string {
	return fmt.Sprintf("%s#%d", terminaltext.Clean(flow.target.Repository.String()), flow.target.Number)
}

// confirm asks y/N before the label goes on. The pull request is not read
// again: GitHub checks the label and the pull request itself when the write
// arrives, and a label added twice changes nothing.
func (flow *Flow) confirm(label github.Label) tea.Cmd {
	write := flow.write(label)
	if flow.options.Agreed != nil {
		write = flow.options.Agreed(write)
	}
	return userinterface.Confirm(fmt.Sprintf("Add label \"%s\" to %s?", terminaltext.Clean(label.Name), flow.subject()), write)
}

// write is the command that adds the label. Its notice travels with the result
// so it shows even when the view has been left.
func (flow *Flow) write(label github.Label) tea.Cmd {
	options, target, subject := flow.options, flow.target, flow.subject()
	return func() tea.Msg {
		ctx, cancel := options.Timeouts.RequestContext()
		defer cancel()
		err := userinterface.WriteError(options.Client.AddLabels(ctx, github.AddLabelsInput{
			Repository: target.Repository, Number: target.Number,
			PullRequestIdentifier: target.PullRequestIdentifier, LabelIdentifiers: []string{label.Identifier},
		}))
		written := func() tea.Msg { return WrittenMessage{Owner: options.Owner, Err: err} }
		if err != nil {
			shown := terminaltext.SafeError(fmt.Errorf("add label %q to %s: %w", terminaltext.Clean(label.Name), subject, err))
			return tea.BatchMsg{written, userinterface.Error(shown)}
		}
		return tea.BatchMsg{written, userinterface.Info(fmt.Sprintf("Added label \"%s\" to %s", terminaltext.Clean(label.Name), subject))}
	}
}
