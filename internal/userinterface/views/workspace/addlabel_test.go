package workspace

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/github/fake"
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
		if err := inliner.lastErr(); err == nil || !strings.Contains(err.Error(), "list labels") {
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
		if inliner.loads() != before {
			test.Error("a refused write reloaded the pull request")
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
