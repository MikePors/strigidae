package addlabel

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/github/fake"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/theme"
)

var repository = github.Repository{Owner: "acme", Name: "widgets"}

func newClient() *fake.Client {
	client := fake.New()
	client.SetLabels(repository, []github.Label{{Identifier: "LA_1", Name: "bug"}, {Identifier: "LA_2", Name: "Good First Issue"}})
	client.SetPullRequest(github.PullRequestDetail{PullRequest: github.PullRequest{Identifier: "PR_1", Repository: repository, Number: 5}})
	return client
}

func start(client github.Client, owner any, argument string) (*Flow, LoadedMessage) {
	flow, load := Start(
		Options{Owner: owner, Client: client, Theme: theme.Default()},
		Target{Repository: repository, Number: 5, PullRequestIdentifier: "PR_1"},
		argument,
	)
	return flow, load().(LoadedMessage)
}

// confirmation is the question the command asks: the command reads the pull
// request first, and the flow asks once it has.
func confirmation(test *testing.T, flow *Flow, command tea.Cmd) userinterface.ConfirmMessage {
	test.Helper()
	if command == nil {
		test.Fatal("no command")
	}
	checked, ok := command().(CheckedMessage)
	if !ok {
		test.Fatalf("command produced %T, want the pull request read", command())
	}
	if !flow.Loading() {
		test.Error("the flow is not loading while the pull request is read")
	}
	next := flow.Checked(checked)
	if next == nil {
		test.Fatal("no question after the pull request was read")
	}
	message, ok := next().(userinterface.ConfirmMessage)
	if !ok {
		test.Fatalf("command produced %T, want a question", next())
	}
	if flow.Loading() {
		test.Error("the flow is still loading after the question")
	}
	return message
}

func TestNameMatchesWithoutRegardToCaseOrOuterSpace(test *testing.T) {
	flow, loaded := start(newClient(), "owner", "  good first ISSUE ")
	question := confirmation(test, flow, flow.Loaded(loaded))
	if want := `Add label "Good First Issue" to acme/widgets#5?`; question.Text != want {
		test.Errorf("question = %q, want %q", question.Text, want)
	}
	if flow.CapturesKeys() {
		test.Error("a named label opened the picker")
	}
}

func TestAYesAddsTheLabelAndReportsIt(test *testing.T) {
	client := newClient()
	owner := new(int)
	flow, loaded := start(client, owner, "bug")
	question := confirmation(test, flow, flow.Loaded(loaded))
	if len(client.LabelAdditions()) != 0 {
		test.Fatal("written before the yes")
	}
	batch, ok := question.OnYes().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		test.Fatalf("the write produced %T", question.OnYes)
	}
	written, ok := batch[0]().(WrittenMessage)
	if !ok || written.Owner != owner || written.Err != nil || !written.MayHaveChanged() {
		test.Errorf("written = %+v", written)
	}
	if notice, ok := batch[1]().(userinterface.InfoMessage); !ok || notice.Text != `Added label "bug" to acme/widgets#5` {
		test.Errorf("notice = %+v", batch[1]())
	}
}

// asked starts a run for "bug" and gets as far as the question.
func asked(test *testing.T, client github.Client, owner any) userinterface.ConfirmMessage {
	test.Helper()
	flow, loaded := start(client, owner, "bug")
	return confirmation(test, flow, flow.Loaded(loaded))
}

func TestALabelThePullRequestHasIsNotAskedAbout(test *testing.T) {
	client := newClient()
	owner := new(int)
	if err := client.AddLabels(context.Background(), github.AddLabelsInput{Repository: repository, Number: 5, PullRequestIdentifier: "PR_1", LabelIdentifiers: []string{"LA_1"}}); err != nil {
		test.Fatal(err)
	}
	flow, loaded := start(client, owner, "BUG")
	command := flow.Loaded(loaded)
	checked := command().(CheckedMessage)
	batch, ok := flow.Checked(checked)().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		test.Fatalf("the refusal produced %T", batch)
	}
	if notice, ok := batch[0]().(userinterface.InfoMessage); !ok || notice.Text != `acme/widgets#5 already has the label "bug"` {
		test.Errorf("notice = %+v", batch[0]())
	}
	if stale, ok := batch[1]().(StaleMessage); !ok || stale.Owner != owner {
		test.Errorf("stale = %+v", batch[1]())
	}
	if flow.Loading() {
		test.Error("the flow is still loading after the refusal")
	}
	if len(client.LabelAdditions()) != 1 {
		test.Errorf("additions = %d, want only the one made before", len(client.LabelAdditions()))
	}
}

func TestAYesAfterTheLabelWasAddedElsewhereWritesNothing(test *testing.T) {
	client := newClient()
	owner := new(int)
	question := asked(test, client, owner)
	if err := client.AddLabels(context.Background(), github.AddLabelsInput{Repository: repository, Number: 5, PullRequestIdentifier: "PR_1", LabelIdentifiers: []string{"LA_1"}}); err != nil {
		test.Fatal(err)
	}
	batch := question.OnYes().(tea.BatchMsg)
	written, ok := batch[0]().(WrittenMessage)
	if !ok || written.Owner != owner || written.Err != nil || !written.Stale || !written.MayHaveChanged() {
		test.Errorf("written = %+v", written)
	}
	if notice, ok := batch[1]().(userinterface.InfoMessage); !ok || notice.Text != `acme/widgets#5 already has the label "bug"` {
		test.Errorf("notice = %+v", batch[1]())
	}
	if len(client.LabelAdditions()) != 1 {
		test.Errorf("additions = %d, want only the one made before the yes", len(client.LabelAdditions()))
	}
}

func TestTheWriteUsesTheIdentifierReadAfterTheYes(test *testing.T) {
	client := newClient()
	question := asked(test, client, nil)
	client.SetPullRequest(github.PullRequestDetail{PullRequest: github.PullRequest{Identifier: "PR_2", Repository: repository, Number: 5}})
	if batch := question.OnYes().(tea.BatchMsg); batch[0]().(WrittenMessage).Err != nil || len(client.LabelAdditions()) != 1 {
		test.Fatalf("the write did not go through: additions = %d", len(client.LabelAdditions()))
	}
	if got := client.LabelAdditions()[0].PullRequestIdentifier; got != "PR_2" {
		test.Errorf("written to %q, want the identifier read after the yes", got)
	}
}

func TestReadFailures(test *testing.T) {
	test.Run("before the question", func(test *testing.T) {
		client := newClient()
		flow, loaded := start(client, nil, "bug")
		command := flow.Loaded(loaded)
		client.SetError(fake.MethodGetPullRequest, errors.New("boom"))
		shown, ok := flow.Checked(command().(CheckedMessage))().(userinterface.ErrorMessage)
		if !ok || !strings.Contains(shown.Err.Error(), "boom") {
			test.Errorf("shown = %+v", shown)
		}
		if flow.Loading() {
			test.Error("the flow is still loading after the failure")
		}
	})
	test.Run("after the yes", func(test *testing.T) {
		client := newClient()
		question := asked(test, client, nil)
		client.SetError(fake.MethodGetPullRequest, errors.New("boom"))
		batch := question.OnYes().(tea.BatchMsg)
		written := batch[0]().(WrittenMessage)
		shown, ok := batch[1]().(userinterface.ErrorMessage)
		if written.Err == nil || written.MayHaveChanged() || !ok || !strings.Contains(shown.Err.Error(), "boom") {
			test.Errorf("written = %+v, shown = %+v", written, batch[1]())
		}
		if len(client.LabelAdditions()) != 0 {
			test.Error("written after a failed read")
		}
	})
}

func TestAReplacedRunIgnoresTheReadOfAnother(test *testing.T) {
	client := newClient()
	first, firstLoaded := start(client, nil, "bug")
	checked := first.Loaded(firstLoaded)().(CheckedMessage)
	second, secondLoaded := start(client, nil, "bug")
	second.Loaded(secondLoaded)
	if command := second.Checked(checked); command != nil {
		test.Error("a run took another run's read")
	}
	if command := first.Checked(checked); command == nil {
		test.Error("a run ignored its own read")
	}
	if command := first.Checked(checked); command != nil {
		test.Error("a run took its read twice")
	}
}

func TestTheYesIsHandedToTheViewFirst(test *testing.T) {
	handed := 0
	flow, load := Start(
		Options{Client: newClient(), Theme: theme.Default(), Agreed: func(_ tea.Cmd) tea.Cmd {
			handed++
			return func() tea.Msg { return "the view saw the yes first" }
		}},
		Target{Repository: repository, Number: 5, PullRequestIdentifier: "PR_1"}, "bug",
	)
	question := confirmation(test, flow, flow.Loaded(load().(LoadedMessage)))
	if message := question.OnYes(); handed != 1 || message != "the view saw the yes first" {
		test.Errorf("handed = %d, message = %v", handed, message)
	}
}

func TestWriteFailures(test *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantChanged bool
	}{
		{"refused", github.ErrForbidden, false},
		{"timed out", context.DeadlineExceeded, true},
	}
	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			client := newClient()
			flow, loaded := start(client, nil, "bug")
			question := confirmation(test, flow, flow.Loaded(loaded))
			client.SetError(fake.MethodAddLabels, testCase.err)
			batch := question.OnYes().(tea.BatchMsg)
			written := batch[0]().(WrittenMessage)
			if !errors.Is(written.Err, testCase.err) || written.MayHaveChanged() != testCase.wantChanged {
				test.Errorf("written = %+v", written)
			}
			shown, ok := batch[1]().(userinterface.ErrorMessage)
			if !ok || !errors.Is(shown.Err, testCase.err) {
				test.Errorf("shown = %+v", batch[1]())
			}
		})
	}
}

func TestListingFailuresAndEmptyRepositories(test *testing.T) {
	test.Run("the list fails", func(test *testing.T) {
		client := newClient()
		client.SetError(fake.MethodListLabels, errors.New("boom"))
		flow, loaded := start(client, nil, "")
		shown, ok := flow.Loaded(loaded)().(userinterface.ErrorMessage)
		if !ok || shown.Err.Error() != "boom" {
			test.Errorf("shown = %+v", shown)
		}
		if flow.Loading() || flow.CapturesKeys() {
			test.Error("the flow is still busy after the failure")
		}
	})
	test.Run("no labels", func(test *testing.T) {
		client := newClient()
		client.SetLabels(repository, nil)
		flow, loaded := start(client, nil, "")
		if notice, ok := flow.Loaded(loaded)().(userinterface.InfoMessage); !ok || notice.Text != "no labels in acme/widgets" {
			test.Errorf("notice = %+v", notice)
		}
	})
}

func TestLongListsAreCutAndSaySo(test *testing.T) {
	client := newClient()
	var labels []github.Label
	for i := range maximumPages*github.MaximumPageSize + 1 {
		labels = append(labels, github.Label{Identifier: fmt.Sprintf("LA_%d", i), Name: fmt.Sprintf("label %04d", i)})
	}
	client.SetLabels(repository, labels)
	flow, loaded := start(client, nil, "label 1000")
	if !loaded.truncated || len(loaded.labels) != maximumPages*github.MaximumPageSize {
		test.Fatalf("truncated = %v with %d labels", loaded.truncated, len(loaded.labels))
	}
	shown, ok := flow.Loaded(loaded)().(userinterface.ErrorMessage)
	if !ok || !strings.Contains(shown.Err.Error(), "searched the first 1000 labels") {
		test.Errorf("shown = %+v", shown)
	}
}

func TestAReplacedRunIgnoresAndIsIgnored(test *testing.T) {
	client := newClient()
	first, firstLoaded := start(client, nil, "bug")
	second, secondLoaded := start(client, nil, "")
	if command := second.Loaded(firstLoaded); command != nil || !second.Loading() {
		test.Error("a run took another run's labels")
	}
	if command := first.Loaded(secondLoaded); command != nil {
		test.Error("a run took another run's labels")
	}
	if command := first.Loaded(firstLoaded); command == nil {
		test.Error("a run ignored its own labels")
	}
	if command := first.Loaded(firstLoaded); command != nil {
		test.Error("a run took its labels twice")
	}
}

func TestPickerKeys(test *testing.T) {
	flow, loaded := start(newClient(), nil, "")
	flow.Loaded(loaded)
	if !flow.CapturesKeys() || flow.Render(80, 20) == "" {
		test.Fatal("the picker is not open")
	}
	if command := flow.Key(tea.KeyPressMsg{Code: tea.KeyEscape}); command != nil || flow.CapturesKeys() || flow.Render(80, 20) != "" {
		test.Error("esc did not close the picker quietly")
	}
	if command := flow.Key(tea.KeyPressMsg{Code: tea.KeyEnter}); command != nil {
		test.Error("a key reached a closed picker")
	}
}

func TestANilFlowDoesNothing(test *testing.T) {
	var flow *Flow
	if flow.Loading() || flow.CapturesKeys() || flow.Render(80, 20) != "" {
		test.Error("a nil flow is busy")
	}
	if flow.Loaded(LoadedMessage{}) != nil || flow.Checked(CheckedMessage{}) != nil || flow.Key(tea.KeyPressMsg{Code: 'a', Text: "a"}) != nil {
		test.Error("a nil flow produced a command")
	}
}

func TestPickerNamesAreCleaned(test *testing.T) {
	client := newClient()
	client.SetLabels(repository, []github.Label{{Identifier: "LA_evil", Name: "evil \x1b]0;x\x07 \u202e"}})
	flow, loaded := start(client, nil, "")
	flow.Loaded(loaded)
	if shown := flow.Render(80, 20); strings.ContainsAny(shown, "\x07\u202e") || strings.Contains(shown, "\x1b]0;") {
		test.Errorf("a control sequence reached the picker: %q", shown)
	}
	question := confirmation(test, flow, flow.Key(tea.KeyPressMsg{Code: tea.KeyEnter}))
	if strings.ContainsAny(question.Text, "\x1b\x07\u202e") {
		test.Errorf("the question has control characters: %q", question.Text)
	}
}

func TestABusyViewRefusesBeforeTheQuestion(test *testing.T) {
	flow, load := Start(
		Options{Client: newClient(), Theme: theme.Default(), Busy: func() tea.Cmd { return userinterface.Info("a merge is in progress") }},
		Target{Repository: repository, Number: 5, PullRequestIdentifier: "PR_1"}, "bug",
	)
	command := flow.Loaded(load().(LoadedMessage))
	notice, ok := flow.Checked(command().(CheckedMessage))().(userinterface.InfoMessage)
	if !ok || notice.Text != "a merge is in progress" {
		test.Errorf("notice = %+v, want the busy notice instead of a question", notice)
	}
	if flow.Loading() {
		test.Error("the flow is still loading after the refusal")
	}
}
