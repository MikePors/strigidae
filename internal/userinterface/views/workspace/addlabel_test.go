package workspace

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/github/fake"
	"github.com/MikePors/strigidae/internal/userinterface"
)

// labelledInliner has a pull request whose repository has the labels "bug"
// and "good first issue"; the pull request itself has enhancement and sync.
func labelledInliner(test *testing.T) *inliner {
	test.Helper()
	inliner := newInliner(test)
	inliner.client.SetLabels(testRepository, []github.Label{{Name: "enhancement"}, {Name: "sync"}, {Name: "bug", Color: "d73a4a"}, {Name: "good first issue"}})
	return inliner
}

// addLabelCommand runs :add-label with arguments and lets the messages through.
func (inliner *inliner) addLabelCommand(arguments string) {
	inliner.test.Helper()
	started, ok := inliner.view.Command("add-label", arguments)
	if !ok {
		inliner.test.Fatal("command add-label not handled")
	}
	inliner.run(started)
}

func TestAddLabelAsksThenAdds(test *testing.T) {
	tests := []struct {
		name      string
		arguments string
		question  string
		want      string
		notice    string
	}{
		{"one word", "bug", "Add the label bug to #7?", "bug", "added the label bug to #7"},
		{"spaces and case", "  Good First Issue ", "Add the label Good First Issue to #7?", "Good First Issue", "added the label Good First Issue to #7"},
	}
	for _, testCase := range tests {
		test.Run(testCase.name+" confirmed", func(test *testing.T) {
			inliner := labelledInliner(test)
			inliner.messages = nil
			inliner.addLabelCommand(testCase.arguments)
			confirmation, asked := inliner.lastConfirm()
			if !asked || confirmation.Text != testCase.question {
				test.Fatalf("question = %q (asked %v), want %q", confirmation.Text, asked, testCase.question)
			}
			if len(inliner.client.LabelAdditions()) != 0 {
				test.Fatal("written before the answer")
			}
			before := inliner.loads()
			inliner.messages = nil
			inliner.run(confirmation.OnYes)
			want := []fake.LabelAddition{{Repository: testRepository, Number: 7, PullRequestIdentifier: pullRequestNodeIdentifier, Name: testCase.want}}
			if diff := cmp.Diff(want, inliner.client.LabelAdditions()); diff != "" {
				test.Errorf("additions (-want +got):\n%s", diff)
			}
			if !contains(inliner.infoMessages(), testCase.notice) {
				test.Errorf("notices = %v, want %q", inliner.infoMessages(), testCase.notice)
			}
			if inliner.loads() <= before {
				test.Error("the pull request was not reloaded")
			}
			if inliner.view.writes != 0 {
				test.Errorf("writes in flight: %d", inliner.view.writes)
			}
			if len(inliner.view.detail.Labels) != 3 {
				test.Errorf("labels after the reload = %v, want the new one too", inliner.view.detail.Labels)
			}
		})
	}
	test.Run("declined", func(test *testing.T) {
		inliner := labelledInliner(test)
		inliner.messages = nil
		inliner.addLabelCommand("bug")
		if _, asked := inliner.lastConfirm(); !asked {
			test.Fatal("no question")
		}
		if len(inliner.client.LabelAdditions()) != 0 || inliner.view.writes != 0 {
			test.Error("something was written or is in flight")
		}
	})
}

func TestAddLabelNeedsAName(test *testing.T) {
	for _, arguments := range []string{"", "   "} {
		inliner := labelledInliner(test)
		inliner.messages = nil
		inliner.addLabelCommand(arguments)
		if err := inliner.lastErr(); err == nil || err.Error() != "usage: :add-label <name>" {
			test.Errorf("arguments %q: error = %v", arguments, err)
		}
		if _, asked := inliner.lastConfirm(); asked || len(inliner.methods(fake.MethodAddLabel)) != 0 {
			test.Errorf("arguments %q: asked or sent", arguments)
		}
	}
}

// The pull request has the label already, whatever the case: no question.
func TestAddLabelRefusesALabelThePullRequestHas(test *testing.T) {
	inliner := labelledInliner(test)
	inliner.messages = nil
	inliner.addLabelCommand("SYNC")
	if diff := cmp.Diff([]string{"#7 already has the label SYNC"}, inliner.infoMessages()); diff != "" {
		test.Errorf("notices (-want +got):\n%s", diff)
	}
	if _, asked := inliner.lastConfirm(); asked {
		test.Error("a question was asked")
	}
	if len(inliner.methods(fake.MethodAddLabel)) != 0 {
		test.Error("something was sent")
	}
}

// The screen lacks a label GitHub already has: the re-read catches it.
func TestAddLabelFreshCheckCatchesAStaleScreen(test *testing.T) {
	inliner := labelledInliner(test)
	detail := testDetail()
	detail.Identifier = pullRequestNodeIdentifier
	detail.Labels = append(detail.Labels, github.Label{Name: "bug"})
	inliner.client.SetPullRequest(detail)
	inliner.messages = nil
	inliner.addLabelCommand("bug")
	if diff := cmp.Diff([]string{"#7 already has the label bug"}, inliner.infoMessages()); diff != "" {
		test.Errorf("notices (-want +got):\n%s", diff)
	}
	if _, asked := inliner.lastConfirm(); asked {
		test.Error("a question was asked on a stale screen")
	}
	if len(inliner.view.detail.Labels) != 3 {
		test.Error("the screen was not refreshed")
	}
}

// Someone else adds the label while the question is open: the yes re-reads and
// sends nothing.
func TestAddLabelYesRereadsBeforeWriting(test *testing.T) {
	inliner := labelledInliner(test)
	inliner.messages = nil
	inliner.addLabelCommand("bug")
	confirmation, asked := inliner.lastConfirm()
	if !asked {
		test.Fatal("no question")
	}
	detail := testDetail()
	detail.Identifier = pullRequestNodeIdentifier
	detail.Labels = append(detail.Labels, github.Label{Name: "bug"})
	inliner.client.SetPullRequest(detail)
	inliner.messages = nil
	inliner.run(confirmation.OnYes)
	if len(inliner.methods(fake.MethodAddLabel)) != 0 {
		test.Fatal("a mutation was sent on a stale yes")
	}
	if diff := cmp.Diff([]string{"#7 already has the label bug"}, inliner.infoMessages()); diff != "" {
		test.Errorf("notices (-want +got):\n%s", diff)
	}
	if inliner.view.writes != 0 {
		test.Errorf("writes in flight: %d", inliner.view.writes)
	}
}

func TestAddLabelShowsFailures(test *testing.T) {
	tests := []struct {
		name      string
		arguments string
		err       error
		want      string
	}{
		{"a label the repository lacks", "nope", nil, "not found"},
		{"a refusal with escapes", "bug", errors.New("boom \x1b]0;pwned\x07"), "boom"},
	}
	for _, testCase := range tests {
		test.Run(testCase.name, func(test *testing.T) {
			inliner := labelledInliner(test)
			inliner.messages = nil
			inliner.addLabelCommand(testCase.arguments)
			confirmation, _ := inliner.lastConfirm()
			if testCase.err != nil {
				inliner.client.SetError(fake.MethodAddLabel, testCase.err)
			}
			inliner.messages = nil
			inliner.run(confirmation.OnYes)
			err := inliner.lastErr()
			if err == nil || !strings.Contains(err.Error(), testCase.want) || strings.Contains(err.Error(), "\x1b") {
				test.Errorf("error = %v, want %q without escapes", err, testCase.want)
			}
			if inliner.view.writes != 0 {
				test.Errorf("writes in flight: %d", inliner.view.writes)
			}
			if len(inliner.view.detail.Labels) != 2 {
				test.Error("the screen shows a change that was not made")
			}
		})
	}
}

func TestAddLabelTimeoutReloadsAndSaysItMayHaveGoneThrough(test *testing.T) {
	inliner := labelledInliner(test)
	inliner.view.client = blockingClient{Client: inliner.client}
	inliner.view.timeouts = shortTimeouts
	inliner.messages = nil
	inliner.addLabelCommand("bug")
	confirmation, _ := inliner.lastConfirm()
	before := inliner.loads()
	inliner.messages = nil
	inliner.run(confirmation.OnYes)
	err := inliner.lastErr()
	if !userinterface.IsWriteTimeout(err) || !strings.Contains(err.Error(), "it may have gone through") {
		test.Errorf("error = %v, want a write timeout that may have gone through", err)
	}
	if inliner.loads() <= before {
		test.Error("no reload after the timeout")
	}
	if inliner.view.writes != 0 {
		test.Errorf("writes in flight: %d", inliner.view.writes)
	}
}
