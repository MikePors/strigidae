package pullrequestlist

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/config"
	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/github/fake"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/theme"
)

var testLabels = []github.Label{
	{Identifier: "LA_bug", Name: "bug"},
	{Identifier: "LA_docs", Name: "documentation"},
}

// labelView is a loaded list of pull requests with identifiers, in a
// repository that has labels. The fake knows each pull request in full, which
// is what adding a label checks.
func labelView(test *testing.T, count int) (*View, *fake.Client) {
	test.Helper()
	pullRequests := makePullRequests(count)
	client := fakeWith(pullRequests)
	client.SetLabels(testRepository, testLabels)
	for i := range pullRequests {
		pullRequests[i].Identifier = "PR_" + string(rune('a'+pullRequests[i].Number))
		client.SetPullRequest(github.PullRequestDetail{PullRequest: pullRequests[i]})
	}
	client.SetPullRequests(testRepository, pullRequests)
	view := New(client, testRepository, config.Default().Tabs, theme.Default(), Options{Now: func() time.Time { return testNow }})
	view.Update(tea.WindowSizeMsg{Width: 80, Height: 20})
	deliver(test, view, view.Init())
	return view, client
}

// outcome is what running a command and everything it triggers showed.
type outcome struct {
	confirmation *userinterface.ConfirmMessage
	infos        []string
	errors       []error
}

// settle runs command, delivers the messages the view should hear, and
// collects the notices and the question.
func settle(view *View, command tea.Cmd) (result outcome) {
	var run func(command tea.Cmd)
	run = func(command tea.Cmd) {
		if command == nil {
			return
		}
		switch message := command().(type) {
		case nil:
		case tea.BatchMsg:
			for _, inner := range message {
				run(inner)
			}
		case userinterface.InfoMessage:
			result.infos = append(result.infos, message.Text)
		case userinterface.ErrorMessage:
			result.errors = append(result.errors, message.Err)
		case userinterface.ConfirmMessage:
			result.confirmation = &message
		default:
			_, next := view.Update(message)
			run(next)
		}
	}
	run(command)
	return result
}

func TestAddLabelByNameActsOnTheRowUnderTheCursor(test *testing.T) {
	view, client := labelView(test, 3)
	press(view, "j") // the second row: #2
	command, handled := view.Command("add-label", "BUG")
	if !handled {
		test.Fatal("the command is not handled")
	}
	if !view.Loading() {
		test.Error("the view does not show loading while the labels load")
	}
	result := settle(view, command)
	if result.confirmation == nil || result.confirmation.Text != `Add label "bug" to acme/widgets#2?` {
		test.Fatalf("confirmation = %+v", result.confirmation)
	}
	if len(client.LabelAdditions()) != 0 {
		test.Fatal("written before the answer")
	}
	written := settle(view, result.confirmation.OnYes)
	want := []fake.LabelAddition{{Repository: testRepository, Number: 2, PullRequestIdentifier: "PR_c", LabelIdentifiers: []string{"LA_bug"}}}
	if diff := cmp.Diff(want, client.LabelAdditions()); diff != "" {
		test.Errorf("additions (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{`Added label "bug" to acme/widgets#2`}, written.infos); diff != "" {
		test.Errorf("notices (-want +got):\n%s", diff)
	}
}

func TestAddLabelRefusesALabelThePullRequestHas(test *testing.T) {
	view, client := labelView(test, 3)
	press(view, "j") // #2
	pullRequest := makePullRequests(3)[1]
	pullRequest.Identifier = "PR_c"
	client.SetPullRequest(github.PullRequestDetail{PullRequest: pullRequest, Labels: []github.Label{{Name: "Bug"}}})
	command, _ := view.Command("add-label", "bug")
	result := settle(view, command)
	if result.confirmation != nil {
		test.Error("asked about a label the pull request has")
	}
	if diff := cmp.Diff([]string{`acme/widgets#2 already has the label "bug"`}, result.infos); diff != "" {
		test.Errorf("notices (-want +got):\n%s", diff)
	}
	if len(client.LabelAdditions()) != 0 || view.Loading() {
		test.Error("something was written, or the view still loads")
	}
}

func TestAddLabelPicker(test *testing.T) {
	view, client := labelView(test, 2)
	result := settle(view, mustCommand(test, view, ""))
	if result.confirmation != nil || !view.CapturesKeys() {
		test.Fatal("the picker did not open and take the keyboard")
	}
	if screen := ansi.Strip(view.Render(80, 20)); !strings.Contains(screen, "Add label") || !strings.Contains(screen, "documentation") {
		test.Errorf("the picker is not drawn:\n%s", screen)
	}
	view.Update(tea.KeyPressMsg{Code: 'd', Text: "d"})
	view.Update(tea.KeyPressMsg{Code: 'o', Text: "o"})
	view.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	_, choose := view.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if view.CapturesKeys() {
		test.Error("the picker is still open after a choice")
	}
	result = settle(view, choose)
	if result.confirmation == nil || result.confirmation.Text != `Add label "documentation" to acme/widgets#2?` {
		test.Fatalf("confirmation = %+v", result.confirmation)
	}
	settle(view, result.confirmation.OnYes)
	if got := client.LabelAdditions(); len(got) != 1 || got[0].LabelIdentifiers[0] != "LA_docs" {
		test.Errorf("additions = %+v", got)
	}
}

func TestAddLabelPickerReleasesTheKeyboardOnEscape(test *testing.T) {
	view, client := labelView(test, 2)
	settle(view, mustCommand(test, view, ""))
	_, command := view.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if view.CapturesKeys() {
		test.Error("the keyboard is still captured after esc")
	}
	if result := settle(view, command); result.confirmation != nil || len(client.LabelAdditions()) != 0 {
		test.Error("esc asked or wrote")
	}
	if strings.Contains(ansi.Strip(view.Render(80, 20)), "Add label") {
		test.Error("the picker is still drawn")
	}
}

func TestAddLabelWithoutAPullRequestOrALabel(test *testing.T) {
	test.Run("no row under the cursor", func(test *testing.T) {
		view, _ := labelView(test, 0)
		result := settle(view, mustCommand(test, view, "bug"))
		if diff := cmp.Diff([]string{"no pull request to label"}, result.infos); diff != "" {
			test.Errorf("notices (-want +got):\n%s", diff)
		}
	})
	test.Run("no such label", func(test *testing.T) {
		view, _ := labelView(test, 2)
		result := settle(view, mustCommand(test, view, "nope"))
		if len(result.errors) != 1 || result.errors[0].Error() != `no label named "nope" in acme/widgets` {
			test.Errorf("errors = %v", result.errors)
		}
		if result.confirmation != nil || view.CapturesKeys() {
			test.Error("a question or a picker opened")
		}
	})
}

func mustCommand(test *testing.T, view *View, arguments string) tea.Cmd {
	test.Helper()
	command, handled := view.Command("add-label", arguments)
	if !handled || command == nil {
		test.Fatalf("add-label handled=%v command=%v", handled, command)
	}
	return command
}

func TestTheLabelPickerIsDrawnWhereTheKeysGo(test *testing.T) {
	harness := newCreateHarness(test, "feat/b", "Title")
	harness.client.SetLabels(testRepository, testLabels)
	harness.command(test, "create") // the head picker is open
	settle(harness.view, labelCommand(test, harness.view, ""))
	if !harness.view.labelling.CapturesKeys() || harness.view.creating.picker == nil {
		test.Fatal("both pickers should be open")
	}
	if screen := ansi.Strip(harness.view.Render(80, 20)); !strings.Contains(screen, "Add label") {
		test.Errorf("the label picker takes the keys but is not drawn:\n%s", screen)
	}
	escape(harness.view)
	if harness.view.labelling.CapturesKeys() || harness.view.creating.picker == nil {
		test.Error("esc should close only the label picker")
	}
	if screen := ansi.Strip(harness.view.Render(80, 20)); strings.Contains(screen, "Add label") {
		test.Errorf("the closed label picker is still drawn:\n%s", screen)
	}
}

func labelCommand(test *testing.T, view *View, arguments string) tea.Cmd {
	test.Helper()
	command, handled := view.Command("add-label", arguments)
	if !handled || command == nil {
		test.Fatalf("add-label handled=%v command=%v", handled, command)
	}
	return command
}

func TestOpeningAPullRequestAbandonsALabelRunInFlight(test *testing.T) {
	view, client := labelView(test, 2)
	command := labelCommand(test, view, "")
	press(view, "enter") // opens the workspace, which covers the list
	result := settle(view, command)
	if result.confirmation != nil || view.CapturesKeys() || view.Loading() {
		test.Errorf("a run that finished under the workspace asked or opened a picker: %+v", result)
	}
	if len(client.LabelAdditions()) != 0 {
		test.Error("something was written")
	}
}
