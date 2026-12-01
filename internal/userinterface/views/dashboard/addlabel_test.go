package dashboard

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/github/fake"
	"github.com/MikePors/strigidae/internal/userinterface"
)

// labelledView is the dashboard with the first section's rows known in full,
// in two repositories that have labels.
func labelledView(test *testing.T) (*View, *fake.Client) {
	test.Helper()
	tabs := testTabs(test)
	client := fake.New()
	seed(test, client, tabs)
	review := pullRequest("acme/widgets", 12, "Cache the parsed diff", time.Hour)
	other := pullRequest("acme/gadgets", 7, "Another repository", 3*time.Hour)
	review.Identifier, other.Identifier = "PR_12", "PR_7"
	client.SetSearchResults(searchQuery(tabs[0].Sections[0]), []github.PullRequest{review, other})
	for _, row := range []github.PullRequest{review, other} {
		client.SetPullRequest(github.PullRequestDetail{PullRequest: row})
		client.SetLabels(row.Repository, []github.Label{{Identifier: "LA_" + row.Repository.Name + "_bug", Name: "bug"}, {Identifier: "LA_" + row.Repository.Name + "_docs", Name: "documentation"}})
	}
	view := newView(client, tabs, nil)
	settle(view, view.Init())
	return view, client
}

// outcome is what running a command and everything it triggers showed.
type outcome struct {
	confirmation *userinterface.ConfirmMessage
	infos        []string
	errors       []error
}

// run executes command, delivers the messages the view should hear, and
// collects the notices and the question.
func run(view *View, command tea.Cmd) (result outcome) {
	var step func(command tea.Cmd)
	step = func(command tea.Cmd) {
		if command == nil {
			return
		}
		switch message := command().(type) {
		case nil:
		case tea.BatchMsg:
			for _, inner := range message {
				step(inner)
			}
		case userinterface.InfoMessage:
			result.infos = append(result.infos, message.Text)
		case userinterface.ErrorMessage:
			result.errors = append(result.errors, message.Err)
		case userinterface.ConfirmMessage:
			result.confirmation = &message
		default:
			_, next := view.Update(message)
			step(next)
		}
	}
	step(command)
	return result
}

func addLabelCommand(test *testing.T, view *View, arguments string) tea.Cmd {
	test.Helper()
	command, handled := view.Command("add-label", arguments)
	if !handled || command == nil {
		test.Fatalf("add-label handled=%v command=%v", handled, command)
	}
	return command
}

func TestAddLabelActsOnTheRowUnderTheCursorInItsOwnRepository(test *testing.T) {
	tests := []struct {
		name       string
		keys       []string
		question   string
		wantNumber int
		wantLabel  string
		wantID     string
	}{
		{"first row", nil, `Add label "bug" to acme/widgets#12?`, 12, "LA_widgets_bug", "PR_12"},
		{"second row, another repository", []string{"j"}, `Add label "bug" to acme/gadgets#7?`, 7, "LA_gadgets_bug", "PR_7"},
	}
	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			view, client := labelledView(test)
			for _, sequence := range testCase.keys {
				press(view, sequence)
			}
			result := run(view, addLabelCommand(test, view, "bug"))
			if result.confirmation == nil || result.confirmation.Text != testCase.question {
				test.Fatalf("confirmation = %+v", result.confirmation)
			}
			if len(client.LabelAdditions()) != 0 {
				test.Fatal("written before the answer")
			}
			written := run(view, result.confirmation.OnYes)
			additions := client.LabelAdditions()
			if len(additions) != 1 || additions[0].Number != testCase.wantNumber || additions[0].PullRequestIdentifier != testCase.wantID ||
				diffStrings(additions[0].LabelIdentifiers, []string{testCase.wantLabel}) != "" {
				test.Errorf("additions = %+v", additions)
			}
			if len(written.infos) != 1 || !strings.HasPrefix(written.infos[0], "Added label") {
				test.Errorf("notices = %v", written.infos)
			}
		})
	}
}

func diffStrings(got, want []string) string { return cmp.Diff(want, got) }

func TestAddLabelRefusesALabelThePullRequestHas(test *testing.T) {
	view, client := labelledView(test)
	press(view, "j") // acme/gadgets#7
	other := pullRequest("acme/gadgets", 7, "Another repository", 3*time.Hour)
	other.Identifier = "PR_7"
	client.SetPullRequest(github.PullRequestDetail{PullRequest: other, Labels: []github.Label{{Name: "Bug"}}})
	result := run(view, addLabelCommand(test, view, "bug"))
	if result.confirmation != nil {
		test.Error("asked about a label the pull request has")
	}
	if diff := cmp.Diff([]string{`acme/gadgets#7 already has the label "bug"`}, result.infos); diff != "" {
		test.Errorf("notices (-want +got):\n%s", diff)
	}
	if len(client.LabelAdditions()) != 0 || view.Loading() {
		test.Error("something was written, or the view still loads")
	}
}

func TestAddLabelPicker(test *testing.T) {
	view, client := labelledView(test)
	command := addLabelCommand(test, view, "")
	if view.CapturesKeys() {
		test.Fatal("the keyboard is captured before the labels have loaded")
	}
	if !view.Loading() {
		test.Error("the view does not show loading while the labels load")
	}
	if result := run(view, command); result.confirmation != nil {
		test.Fatal("asked before a label was picked")
	}
	if !view.CapturesKeys() {
		test.Fatal("the picker did not take the keyboard")
	}
	if screen := ansi.Strip(view.Render(80, 16)); !strings.Contains(screen, "Add label") || !strings.Contains(screen, "documentation") {
		test.Errorf("the picker is not drawn:\n%s", screen)
	}
	for _, character := range "docu" {
		view.Update(tea.KeyPressMsg{Code: character, Text: string(character)})
	}
	_, choose := view.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if view.CapturesKeys() {
		test.Error("the picker is still open after a choice")
	}
	result := run(view, choose)
	if result.confirmation == nil || result.confirmation.Text != `Add label "documentation" to acme/widgets#12?` {
		test.Fatalf("confirmation = %+v", result.confirmation)
	}
	run(view, result.confirmation.OnYes)
	if got := client.LabelAdditions(); len(got) != 1 {
		test.Errorf("additions = %+v", got)
	}
}

func TestAddLabelPickerReleasesTheKeyboardOnEscape(test *testing.T) {
	view, client := labelledView(test)
	run(view, addLabelCommand(test, view, ""))
	_, command := view.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if view.CapturesKeys() {
		test.Error("the keyboard is still captured after esc")
	}
	if result := run(view, command); result.confirmation != nil || len(client.LabelAdditions()) != 0 {
		test.Error("esc asked or wrote")
	}
	if strings.Contains(ansi.Strip(view.Render(80, 16)), "Add label") {
		test.Error("the picker is still drawn")
	}
}

func TestAddLabelRefusals(test *testing.T) {
	test.Run("no pull request under the cursor", func(test *testing.T) {
		view, _ := loadedViewWithoutRows(test)
		result := run(view, addLabelCommand(test, view, "bug"))
		if diff := cmp.Diff([]string{"no pull request to label"}, result.infos); diff != "" {
			test.Errorf("notices (-want +got):\n%s", diff)
		}
	})
	test.Run("no such label", func(test *testing.T) {
		view, _ := labelledView(test)
		result := run(view, addLabelCommand(test, view, "nope"))
		if len(result.errors) != 1 || result.errors[0].Error() != `no label named "nope" in acme/widgets` {
			test.Errorf("errors = %v", result.errors)
		}
		if result.confirmation != nil || view.CapturesKeys() {
			test.Error("a question or a picker opened")
		}
	})
}

// loadedViewWithoutRows is a dashboard whose sections found nothing.
func loadedViewWithoutRows(test *testing.T) (*View, *fake.Client) {
	test.Helper()
	tabs := testTabs(test)
	client := fake.New()
	view := newView(client, tabs, nil)
	settle(view, view.Init())
	return view, client
}

func TestOpeningAPullRequestAbandonsALabelRunInFlight(test *testing.T) {
	view, client := labelledView(test)
	command := addLabelCommand(test, view, "")
	press(view, "enter") // opens the workspace, which covers the dashboard
	result := run(view, command)
	if result.confirmation != nil || view.CapturesKeys() || view.Loading() {
		test.Errorf("a run that finished under the workspace asked or opened a picker: %+v", result)
	}
	if len(client.LabelAdditions()) != 0 {
		test.Error("something was written")
	}
}
