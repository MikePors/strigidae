package workspace

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/github/fake"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/components/addlabel"
	"github.com/MikePors/strigidae/internal/userinterface/theme"
)

// seedLabels gives the repository its labels on the fake.
func (inliner *inliner) seedLabels(labels ...github.Label) {
	inliner.test.Helper()
	inliner.client.SetLabels(testRepository, labels)
}

var repositoryLabels = []github.Label{
	{Identifier: "LA_bug", Name: "bug", Color: "d73a4a"},
	{Identifier: "LA_docs", Name: "documentation", Color: "0075ca"},
	{Identifier: "LA_help", Name: "help wanted", Color: "008672"},
}

func TestAddLabelByNameAsksThenAdds(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(repositoryLabels...)
	inliner.messages = nil
	inliner.commandWith("add-label", "  HELP Wanted ") // case and the spaces around do not matter
	confirmation, asked := inliner.lastConfirm()
	if !asked || confirmation.Text != `Add label "help wanted" to acme/widgets#7?` {
		test.Fatalf("question = %q (asked %v)", confirmation.Text, asked)
	}
	if len(inliner.client.LabelAdditions()) != 0 {
		test.Fatal("written before the answer")
	}
	before := inliner.loads()
	inliner.messages = nil
	inliner.run(confirmation.OnYes)
	want := []fake.LabelAddition{{Repository: testRepository, Number: 7, PullRequestIdentifier: inliner.view.detail.Identifier, LabelIdentifiers: []string{"LA_help"}}}
	if diff := cmp.Diff(want, inliner.client.LabelAdditions()); diff != "" {
		test.Errorf("additions (-want +got):\n%s", diff)
	}
	if !contains(inliner.infoMessages(), `Added label "help wanted" to acme/widgets#7`) {
		test.Errorf("notices = %v", inliner.infoMessages())
	}
	if inliner.loads() <= before {
		test.Error("the pull request was not reloaded")
	}
	if inliner.view.writes != 0 {
		test.Errorf("writes in flight: %d", inliner.view.writes)
	}
	var names []string
	for _, label := range inliner.view.detail.Labels {
		names = append(names, label.Name)
	}
	if diff := cmp.Diff([]string{"enhancement", "sync", "help wanted"}, names); diff != "" {
		test.Errorf("labels after the reload (-want +got):\n%s", diff)
	}
}

func TestAddLabelDeclinedWritesNothing(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(repositoryLabels...)
	inliner.commandWith("add-label", "bug")
	if _, asked := inliner.lastConfirm(); !asked {
		test.Fatal("no question")
	}
	if len(inliner.client.LabelAdditions()) != 0 || inliner.view.writes != 0 {
		test.Error("something was written without a yes")
	}
}

func TestAddLabelPicker(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(repositoryLabels...)
	inliner.commandWith("add-label", "")
	if !inliner.view.CapturesKeys() {
		test.Fatal("the picker does not own the keyboard")
	}
	if shown := ansi.Strip(inliner.render()); !strings.Contains(shown, "Add label") || !strings.Contains(shown, "documentation") {
		test.Errorf("the picker is not drawn:\n%s", shown)
	}
	inliner.typeText("docu")
	inliner.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if inliner.view.CapturesKeys() {
		test.Error("the picker is still open after a choice")
	}
	confirmation, asked := inliner.lastConfirm()
	if !asked || confirmation.Text != `Add label "documentation" to acme/widgets#7?` {
		test.Fatalf("question = %q (asked %v)", confirmation.Text, asked)
	}
	inliner.run(confirmation.OnYes)
	if got := inliner.client.LabelAdditions(); len(got) != 1 || got[0].LabelIdentifiers[0] != "LA_docs" {
		test.Errorf("additions = %+v", got)
	}
}

func TestAddLabelPickerReleasesTheKeyboardOnEscape(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(repositoryLabels...)
	inliner.commandWith("add-label", "")
	inliner.send(tea.KeyPressMsg{Code: tea.KeyEscape})
	if inliner.view.CapturesKeys() {
		test.Error("the keyboard is still captured after esc")
	}
	if _, asked := inliner.lastConfirm(); asked || len(inliner.client.LabelAdditions()) != 0 {
		test.Error("esc asked or wrote")
	}
	if strings.Contains(ansi.Strip(inliner.render()), "Add label") {
		test.Error("the picker is still drawn")
	}
}

func TestAddLabelRefusals(test *testing.T) {
	tests := []struct {
		name      string
		arguments string
		labels    []github.Label
		want      string
	}{
		{"no such label", "nope", repositoryLabels, `no label named "nope" in acme/widgets`},
		{"no labels at all", "", nil, "no labels in acme/widgets"},
	}
	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			inliner := newInliner(test)
			inliner.seedLabels(testCase.labels...)
			inliner.messages = nil
			inliner.commandWith("add-label", testCase.arguments)
			shown := ""
			if err := inliner.lastErr(); err != nil {
				shown = err.Error()
			} else if infos := inliner.infoMessages(); len(infos) > 0 {
				shown = infos[len(infos)-1]
			}
			if shown != testCase.want {
				test.Errorf("shown = %q, want %q", shown, testCase.want)
			}
			if _, asked := inliner.lastConfirm(); asked || inliner.view.CapturesKeys() {
				test.Error("a question or a picker opened")
			}
		})
	}
}

func TestAddLabelShowsErrors(test *testing.T) {
	test.Run("the label list", func(test *testing.T) {
		inliner := newInliner(test)
		inliner.client.SetError(fake.MethodListLabels, errors.New("boom"))
		inliner.messages = nil
		inliner.commandWith("add-label", "")
		if err := inliner.lastErr(); err == nil || !strings.Contains(err.Error(), "boom") {
			test.Errorf("error = %v", err)
		}
	})
	test.Run("the write", func(test *testing.T) {
		inliner := newInliner(test)
		inliner.seedLabels(repositoryLabels...)
		inliner.commandWith("add-label", "bug")
		confirmation, _ := inliner.lastConfirm()
		inliner.client.SetError(fake.MethodAddLabels, github.ErrForbidden)
		before := inliner.loads()
		inliner.messages = nil
		inliner.run(confirmation.OnYes)
		if err := inliner.lastErr(); err == nil || !errors.Is(err, github.ErrForbidden) {
			test.Errorf("error = %v, want one wrapping ErrForbidden", err)
		}
		if inliner.view.writes != 0 {
			test.Errorf("writes in flight: %d", inliner.view.writes)
		}
		if inliner.loads() != before+1 { // the read before the write, and no reload
			test.Error("a refused write reloaded the pull request")
		}
	})
}

func TestAddLabelRefusesALabelThePullRequestHas(test *testing.T) {
	test.Run("before asking", func(test *testing.T) {
		inliner := newInliner(test)
		inliner.seedLabels(append([]github.Label{{Identifier: "LA_enhancement", Name: "enhancement"}}, repositoryLabels...)...)
		inliner.messages = nil
		before := inliner.loads()
		inliner.commandWith("add-label", "ENHANCEMENT") // the pull request has it, with another case
		if _, asked := inliner.lastConfirm(); asked {
			test.Error("asked about a label the pull request has")
		}
		if !contains(inliner.infoMessages(), `acme/widgets#7 already has the label "enhancement"`) {
			test.Errorf("notices = %v", inliner.infoMessages())
		}
		if len(inliner.client.LabelAdditions()) != 0 || inliner.view.writes != 0 {
			test.Error("something was written")
		}
		if inliner.loads() != before+2 { // the read before asking, and the reload of the stale screen
			test.Errorf("loads = %d, want %d", inliner.loads(), before+2)
		}
	})
	test.Run("after the yes", func(test *testing.T) {
		inliner := newInliner(test)
		inliner.seedLabels(repositoryLabels...)
		inliner.commandWith("add-label", "bug")
		confirmation, asked := inliner.lastConfirm()
		if !asked {
			test.Fatal("no question")
		}
		// Someone else adds it while the question is open.
		detail := testDetail()
		detail.Identifier = pullRequestNodeIdentifier
		detail.Labels = append(detail.Labels, repositoryLabels[0])
		inliner.client.SetPullRequest(detail)
		inliner.messages = nil
		inliner.run(confirmation.OnYes)
		if !contains(inliner.infoMessages(), `acme/widgets#7 already has the label "bug"`) {
			test.Errorf("notices = %v", inliner.infoMessages())
		}
		if len(inliner.client.LabelAdditions()) != 0 {
			test.Errorf("additions = %+v, want none", inliner.client.LabelAdditions())
		}
		if inliner.view.writes != 0 {
			test.Errorf("writes in flight: %d", inliner.view.writes)
		}
	})
}

func TestAddLabelIgnoresTheResultOfAnEarlierRun(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(repositoryLabels...)
	first, _ := inliner.view.Command("add-label", "bug")
	staleLoad := first() // the labels for the first run
	inliner.commandWith("add-label", "")
	inliner.messages = nil
	inliner.send(staleLoad)
	if _, asked := inliner.lastConfirm(); asked {
		test.Error("a replaced run asked a question")
	}
}

func TestAddLabelHostileLabelNameIsCleaned(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(github.Label{Identifier: "LA_evil", Name: "evil \x1b]0;pwned\x07 \u202e label"})
	inliner.commandWith("add-label", "")
	if shown := inliner.render(); strings.Contains(shown, "\x1b]0;") || strings.Contains(shown, "\u202e") {
		test.Errorf("a control sequence reached the picker: %q", shown)
	}
	inliner.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	confirmation, asked := inliner.lastConfirm()
	if !asked || strings.ContainsAny(confirmation.Text, "\x1b\x07\u202e") {
		test.Errorf("question = %q", confirmation.Text)
	}
}

func TestAddLabelNeedsTheLoadedPullRequest(test *testing.T) {
	harness := newHarness(test, 100, 30) // Init has not run
	command, _ := harness.view.Command("add-label", "bug")
	harness.run(command)
	if infos := harness.messages; len(infos) != 1 {
		test.Fatalf("messages = %v", infos)
	}
}

func TestTheLabelPickerTakesTheKeysOverTheReviewChooser(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(repositoryLabels...)
	command, _ := inliner.view.Command("add-label", "")
	chooserCommand, _ := inliner.view.Command("review", "")
	inliner.run(chooserCommand) // the chooser opens before the labels arrive
	inliner.run(command)
	if inliner.view.review.chooser == nil || !inliner.view.labelling.CapturesKeys() {
		test.Fatal("both the chooser and the label picker should be open")
	}
	if shown := ansi.Strip(inliner.render()); !strings.Contains(shown, "Add label") {
		test.Fatalf("the label picker takes the keys but is not drawn:\n%s", shown)
	}
	inliner.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if confirmation, asked := inliner.lastConfirm(); !asked || !strings.HasPrefix(confirmation.Text, "Add label") {
		test.Errorf("enter did not choose a label: %+v", confirmation)
	}
	if inliner.view.review.chooser == nil {
		test.Error("the key reached the review chooser")
	}
}

func TestAddLabelIsRefusedBeforeTheQuestionWhileAMergeRuns(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(repositoryLabels...)
	command, _ := inliner.view.Command("add-label", "bug")
	inliner.view.merge.merging = true // started after the command, before the read came back
	inliner.messages = nil
	inliner.run(command)
	if _, asked := inliner.lastConfirm(); asked {
		test.Error("asked a question that cannot go through")
	}
	if !contains(inliner.infoMessages(), "a merge is in progress") {
		test.Errorf("notices = %v", inliner.infoMessages())
	}
}

// TestTheLabelPickerTakesTheKeysOverASelectionThroughTheRoot goes through the
// shell, which turns keys into matched ones while a selection is open.
func TestTheLabelPickerTakesTheKeysOverASelectionThroughTheRoot(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(repositoryLabels...)
	noTick := func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	model := userinterface.New(inliner.view, theme.New(true), userinterface.Options{Tick: noTick, ViewCommands: Commands()})
	step := func(message tea.Msg) { _, _ = model.Update(message) }
	step(tea.WindowSizeMsg{Width: 110, Height: 41})
	inliner.moveTo(github.SideRight, 10)
	command, _ := inliner.view.Command("add-label", "") // the labels are still on their way
	step(tea.KeyPressMsg{Code: 'V', Text: "V"})
	if !inliner.view.visualActive() {
		test.Fatal("V did not start a selection")
	}
	inliner.run(command)
	if !inliner.view.labelling.CapturesKeys() {
		test.Fatal("the label picker did not open")
	}
	step(tea.KeyPressMsg{Code: 'd', Text: "d"})
	step(tea.KeyPressMsg{Code: 'o', Text: "o"})
	if !strings.Contains(ansi.Strip(inliner.render()), "documentation") || strings.Contains(ansi.Strip(inliner.render()), "help wanted") {
		test.Errorf("typed letters did not filter the picker:\n%s", ansi.Strip(inliner.render()))
	}
	step(tea.KeyPressMsg{Code: tea.KeyEscape})
	if inliner.view.labelling.CapturesKeys() {
		test.Error("esc did not close the label picker")
	}
	if !inliner.view.visualActive() {
		test.Error("esc ended the selection under the picker")
	}
}

func TestTheLabelPickerTakesTheKeysOverTheFilePicker(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(repositoryLabels...)
	command, _ := inliner.view.Command("add-label", "") // the labels are still on their way
	inliner.press("f")
	if inliner.view.picker == nil {
		test.Fatal("f did not open the file picker")
	}
	inliner.run(command)
	if shown := ansi.Strip(inliner.render()); !strings.Contains(shown, "Add label") {
		test.Fatalf("the label picker takes the keys but is not drawn:\n%s", shown)
	}
	inliner.typeText("docu")
	if inliner.view.picker.Query() != "" {
		test.Errorf("typing reached the file picker: %q", inliner.view.picker.Query())
	}
	inliner.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if confirmation, asked := inliner.lastConfirm(); !asked || confirmation.Text != `Add label "documentation" to acme/widgets#7?` {
		test.Errorf("enter did not choose the filtered label: %+v", confirmation)
	}
	if inliner.view.picker == nil {
		test.Error("the file picker closed under the label picker")
	}
}

func TestALoadFinishingUnderTheLabelPickerKeepsItOpen(test *testing.T) {
	inliner := newInliner(test)
	inliner.seedLabels(repositoryLabels...)
	inliner.commandWith("add-label", "")
	inliner.typeText("doc")
	inliner.send(inliner.view.reloadPullRequest()())
	if !inliner.view.labelling.CapturesKeys() {
		test.Fatal("a reload closed the label picker")
	}
	inliner.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if confirmation, asked := inliner.lastConfirm(); !asked || confirmation.Text != `Add label "documentation" to acme/widgets#7?` {
		test.Errorf("the typed filter was lost: %+v", confirmation)
	}
}

func TestAddLabelResultsOfAnotherViewAreIgnored(test *testing.T) {
	inliner := newInliner(test)
	inliner.view.writeStarted()
	before, loads := inliner.view.writes, inliner.loads()
	inliner.send(addlabel.StaleMessage{Owner: "another view"})
	inliner.send(addlabel.WrittenMessage{Owner: "another view"})
	if inliner.view.writes != before || inliner.loads() != loads {
		test.Errorf("writes %d -> %d, loads %d -> %d", before, inliner.view.writes, loads, inliner.loads())
	}
}
