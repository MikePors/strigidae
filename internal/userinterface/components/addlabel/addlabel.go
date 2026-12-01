// Package addlabel is the steps of :add-label that the dashboard, the
// repository pull request list and the pull request workspace share: load the
// repository's labels, pick one (by the name typed after the command, or from
// a picker), read the pull request to see it does not have the label yet, ask
// y/N, read it again and add the label. The view owns the Flow, forwards its
// messages and keys to it, and draws what Render returns over its own screen.
package addlabel

import (
	"errors"
	"fmt"
	"slices"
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
	// Busy is asked before the question, once the pull request has been read:
	// a command it returns (a notice that something else is being written)
	// replaces the question. nil never refuses.
	Busy func() tea.Cmd
}

// Flow is one run of :add-label. A command that starts another run replaces
// it, and a result meant for the replaced run is ignored.
type Flow struct {
	options  Options
	target   Target
	argument string
	loading  bool
	// checking is true while the pull request is read between the choice and
	// the question.
	checking bool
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

// CheckedMessage is the pull request read after the label was chosen. Only
// the Flow that asked for it takes it.
type CheckedMessage struct {
	flow   *Flow
	label  github.Label
	detail github.PullRequestDetail
	err    error
}

// StaleMessage says the pull request already had the label before anything was
// sent, so what the view shows is out of date. A view that shows labels
// reloads; the notice is sent with it.
type StaleMessage struct {
	Owner any
}

// WrittenMessage is the result of the write that followed a yes. The error is
// already marked as a possible success when it is a timeout. The notice for
// the status bar is sent with it, so it shows even if the view was left.
type WrittenMessage struct {
	Owner any
	Err   error
	// Stale is set when nothing was sent because the pull request had the
	// label by then.
	Stale bool
}

// MayHaveChanged reports whether the pull request now may have the label: the
// write went through, it timed out and may have, or it had the label already.
// A view that shows labels reloads then.
func (message WrittenMessage) MayHaveChanged() bool {
	return message.Err == nil || message.Stale || userinterface.IsWriteTimeout(message.Err)
}

// hasLabel reports whether the pull request has the label. GitHub does not
// tell label names apart by case, so neither does this.
func hasLabel(detail github.PullRequestDetail, name string) bool {
	return slices.ContainsFunc(detail.Labels, func(have github.Label) bool { return strings.EqualFold(have.Name, name) })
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

// Loading reports whether the labels or the pull request are still being
// loaded. It is safe on a nil Flow.
func (flow *Flow) Loading() bool { return flow != nil && (flow.loading || flow.checking) }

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
		return userinterface.Error(terminaltext.SafeError(message.err)) // the client says what it was listing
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

// confirm reads the pull request, which Checked then asks about, so a label it
// already has is never asked about.
func (flow *Flow) confirm(label github.Label) tea.Cmd {
	flow.checking = true
	client, timeouts, target := flow.options.Client, flow.options.Timeouts, flow.target
	return func() tea.Msg {
		ctx, cancel := timeouts.LoadContext()
		defer cancel()
		detail, err := client.GetPullRequest(ctx, target.Repository, target.Number)
		return CheckedMessage{flow: flow, label: label, detail: detail, err: err}
	}
}

// Checked refuses on what GitHub has now, or asks y/N. It is safe on a nil
// Flow and ignores other Flows' messages.
func (flow *Flow) Checked(message CheckedMessage) tea.Cmd {
	if flow == nil || message.flow != flow || !flow.checking {
		return nil
	}
	flow.checking = false
	if message.err != nil {
		return userinterface.Error(terminaltext.SafeError(message.err))
	}
	if hasLabel(message.detail, message.label.Name) {
		owner := flow.options.Owner
		stale := func() tea.Msg { return StaleMessage{Owner: owner} }
		return tea.Batch(userinterface.Info(flow.alreadyHas(message.label)), stale)
	}
	if flow.options.Busy != nil {
		if busy := flow.options.Busy(); busy != nil {
			return busy
		}
	}
	flow.target.PullRequestIdentifier = message.detail.Identifier
	write := flow.write(message.label)
	if flow.options.Agreed != nil {
		write = flow.options.Agreed(write)
	}
	return userinterface.Confirm(fmt.Sprintf("Add label \"%s\" to %s?", terminaltext.Clean(message.label.Name), flow.subject()), write)
}

// alreadyHas is the notice for a pull request that has the label.
func (flow *Flow) alreadyHas(label github.Label) string {
	return fmt.Sprintf("%s already has the label \"%s\"", flow.subject(), terminaltext.Clean(label.Name))
}

// write is the command that adds the label. The pull request is read again
// first: it may have changed while the question was open, and a stale yes
// never writes. Its notice travels with the result so it shows even when the
// view has been left.
func (flow *Flow) write(label github.Label) tea.Cmd {
	options, target, subject, already := flow.options, flow.target, flow.subject(), flow.alreadyHas(label)
	return func() tea.Msg {
		written := func(result WrittenMessage) tea.Cmd {
			result.Owner = options.Owner
			return func() tea.Msg { return result }
		}
		failed := func(result WrittenMessage, shown error) tea.Msg {
			return tea.BatchMsg{written(result), userinterface.Error(terminaltext.SafeError(shown))}
		}
		loadContext, cancelLoad := options.Timeouts.LoadContext()
		defer cancelLoad()
		fresh, err := options.Client.GetPullRequest(loadContext, target.Repository, target.Number)
		if err != nil {
			return failed(WrittenMessage{Err: err}, err)
		}
		if hasLabel(fresh, label.Name) {
			return tea.BatchMsg{written(WrittenMessage{Stale: true}), userinterface.Info(already)}
		}
		ctx, cancel := options.Timeouts.RequestContext()
		defer cancel()
		err = userinterface.WriteError(options.Client.AddLabels(ctx, github.AddLabelsInput{
			Repository: target.Repository, Number: target.Number,
			PullRequestIdentifier: fresh.Identifier, LabelIdentifiers: []string{label.Identifier},
		}))
		if err != nil {
			return failed(WrittenMessage{Err: err}, err) // the client says which pull request
		}
		return tea.BatchMsg{written(WrittenMessage{}), userinterface.Info(fmt.Sprintf("Added label \"%s\" to %s", terminaltext.Clean(label.Name), subject))}
	}
}
