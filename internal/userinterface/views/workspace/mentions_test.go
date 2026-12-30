package workspace

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/github/fake"
	"github.com/MikePors/strigidae/internal/golden"
	"github.com/MikePors/strigidae/internal/mentions"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
	"github.com/MikePors/strigidae/internal/userinterface/theme"
)

// repositoryUsersRead counts the reads of the repository's mentionable users.
func repositoryUsersRead(client *fake.Client) int {
	count := 0
	for _, call := range client.Calls() {
		if call.Method == fake.MethodListMentionableUsers {
			count++
		}
	}
	return count
}

// The pull request's people in the test data are alice, bob, carol, dave, erin
// and me.

func TestFullLoginsOfParticipantsAreKeptWithoutReadingTheRepository(test *testing.T) {
	composer := newComposer(test)
	composer.body = "thanks @alice, and @BOB\n"
	composer.press("l", "C")
	confirmation, ok := composer.lastConfirm()
	if !ok || confirmation.Text != `Post comment? "thanks @alice, and @BOB"` {
		test.Fatalf("confirmation = %q (%v)", confirmation.Text, ok)
	}
	composer.run(confirmation.OnYes)
	want := []fake.Comment{{Repository: testRepository, Number: 7, Body: "thanks @alice, and @BOB"}}
	if diff := cmp.Diff(want, composer.client.Comments()); diff != "" {
		test.Errorf("comments (-want +got):\n%s", diff)
	}
	if count := repositoryUsersRead(composer.client); count != 0 {
		test.Errorf("the repository's users were read %d times for handles the pull request settled", count)
	}
	if len(composer.view.drafts) != 0 {
		test.Errorf("draft kept after the post: %v", composer.view.drafts)
	}
}

func TestFullLoginOfARepositoryUserBeatsAParticipantsLongerLogin(test *testing.T) {
	composer := newComposer(test)
	composer.client.SetMentionableUsers(testRepository, []string{"ali"})
	composer.body = "@ali"
	composer.press("l", "C")
	confirmation, ok := composer.lastConfirm()
	if !ok || confirmation.Text != `Post comment? "@ali"` {
		test.Fatalf("confirmation = %q (%v)", confirmation.Text, ok)
	}
	if count := repositoryUsersRead(composer.client); count != 1 {
		test.Errorf("repository users read %d times, want once", count)
	}
}

func TestMentionOfARepositoryUserIsSettledByReadingTheRepository(test *testing.T) {
	composer := newComposer(test)
	composer.client.SetMentionableUsers(testRepository, []string{"zelda-example", "yuri-example"})
	composer.body = "cc @zel and @ali"
	composer.press("l", "C")
	confirmation, ok := composer.lastConfirm()
	if !ok || confirmation.Text != `Post comment? "cc @zelda-example and @alice"` {
		test.Fatalf("confirmation = %q (%v)", confirmation.Text, ok)
	}
	composer.run(confirmation.OnYes)
	if got := composer.client.Comments(); len(got) != 1 || got[0].Body != "cc @zelda-example and @alice" {
		test.Errorf("comments = %+v", got)
	}
	if count := repositoryUsersRead(composer.client); count != 1 {
		test.Errorf("repository users read %d times, want once", count)
	}
}

func TestMentionsInCodeAreNotChecked(test *testing.T) {
	composer := newComposer(test)
	composer.body = "run `blame @nobody`\n```\n@nobody\n```\nmail me@nobody.example"
	composer.press("l", "C")
	if _, ok := composer.lastConfirm(); !ok {
		test.Fatalf("code and email were checked: %v", composer.lastErr())
	}
	if count := repositoryUsersRead(composer.client); count != 0 {
		test.Errorf("repository users read %d times", count)
	}
}

func TestUnknownMentionBlocksAndKeepsTheText(test *testing.T) {
	composer := newComposer(test)
	composer.client.SetMentionableUsers(testRepository, []string{"zelda-example"})
	composer.body = "ping @nobody about this"
	composer.press("l", "C")
	if _, ok := composer.lastConfirm(); ok {
		test.Fatal("a body with an unknown mention asked for confirmation")
	}
	want := "not sent: @nobody matches nobody on this pull request or in acme/widgets (your text is kept)"
	if err := composer.lastErr(); err == nil || err.Error() != want {
		test.Errorf("error = %v, want %q", err, want)
	}
	if len(composer.client.Comments()) != 0 {
		test.Error("something was posted")
	}
	if got := composer.view.drafts[topLevelDraft]; got != "ping @nobody about this" {
		test.Errorf("draft = %q, want the text as typed", got)
	}
	composer.body = "ping @zel about this"
	composer.press("C")
	if diff := cmp.Diff([]string{"", "ping @nobody about this"}, composer.openedOn); diff != "" {
		test.Errorf("second editor not pre-filled with the blocked text (-want +got):\n%s", diff)
	}
	if confirmation, ok := composer.lastConfirm(); !ok || confirmation.Text != `Post comment? "ping @zelda-example about this"` {
		test.Errorf("the fixed text was not accepted: %q (%v)", confirmation.Text, ok)
	}
}

func TestAmbiguousMentionBlocksAndNamesTheCandidates(test *testing.T) {
	composer := newComposer(test)
	composer.client.SetMentionableUsers(testRepository, []string{"frank-one", "frank-two", "frank-three"})
	composer.body = "ask @fra, @nobody"
	composer.press("l", "C")
	if _, ok := composer.lastConfirm(); ok {
		test.Fatal("asked for confirmation")
	}
	want := "not sent: @fra could be frank-one, frank-two, frank-three; @nobody matches nobody on this pull request or in acme/widgets (your text is kept)"
	if err := composer.lastErr(); err == nil || err.Error() != want {
		test.Errorf("error = %v, want %q", err, want)
	}
}

func TestAmbiguityAmongParticipantsIsNotRescuedByTheRepository(test *testing.T) {
	composer := newComposer(test)
	detail := testDetail()
	detail.Comments = append(detail.Comments, github.IssueComment{Author: "alan"})
	composer.client.SetPullRequest(detail)
	composer.client.SetMentionableUsers(testRepository, []string{"alvin"})
	composer.press("R")
	composer.body = "@al"
	composer.press("l", "C")
	want := "not sent: @al could be alice, alan (your text is kept)"
	if err := composer.lastErr(); err == nil || err.Error() != want {
		test.Errorf("error = %v, want %q", err, want)
	}
}

func TestUnreadableRepositoryUsersBlock(test *testing.T) {
	composer := newComposer(test)
	composer.client.SetError(fake.MethodListMentionableUsers, errors.New("boom"))
	composer.body = "ping @zed"
	composer.press("l", "C")
	if _, ok := composer.lastConfirm(); ok {
		test.Fatal("asked for confirmation although the handle could not be checked")
	}
	if err := composer.lastErr(); err == nil || !strings.Contains(err.Error(), "check mentions") || !strings.HasSuffix(err.Error(), "(your text is kept)") {
		test.Errorf("error = %v", err)
	}
	if composer.view.drafts[topLevelDraft] != "ping @zed" {
		test.Errorf("draft = %q", composer.view.drafts[topLevelDraft])
	}
}

func TestMentionsAreCheckedBeforeAPendingInlineCommentIsSent(test *testing.T) {
	inliner := newInliner(test)
	inliner.client.SetMentionableUsers(testRepository, []string{"zelda-example"})
	inliner.moveTo(github.SideRight, 14)

	inliner.body = "rename, @nobody?"
	inliner.press("c")
	if len(inliner.client.AddedThreads()) != 0 || len(inliner.client.StartedReviews()) != 0 {
		test.Fatal("a comment with an unknown mention was sent")
	}
	if inliner.lastErr() == nil {
		test.Fatal("no error shown")
	}

	inliner.body = "rename, @zel?"
	inliner.press("c")
	added := inliner.client.AddedThreads()
	if len(added) != 1 || added[0].Body != "rename, @zelda-example?" {
		test.Errorf("added = %+v", added)
	}
}

func TestMentionCheckResultOfAnOlderComposeIsIgnored(test *testing.T) {
	composer := newComposer(test)
	composer.client.SetMentionableUsers(testRepository, []string{"zelda-example"})
	// The editor result starts a read of the repository's users...
	var loaded mentionableUsersMessage
	for _, message := range messages(composer.view.checkMentions(target{}, "cc @zel")) {
		if value, ok := message.(mentionableUsersMessage); ok {
			loaded = value
		}
	}
	if loaded.body == "" {
		test.Fatal("no read of the repository's users was started")
	}
	// ...and the user starts another comment before its answer arrives.
	composer.view.commentSequence++
	composer.messages = nil
	composer.send(loaded)
	if _, ok := composer.lastConfirm(); ok || len(composer.client.Comments()) != 0 {
		test.Error("the answer of an older compose was used")
	}
}

func TestMentionProblemsAreCleanedAndShort(test *testing.T) {
	problems := []mentions.Problem{
		{Handle: "al", Candidates: []string{"\x1b[31mred", "b", "c", "d", "e", "f", "g"}},
		{Handle: "zed", Candidates: []string{}},
	}
	err := mentionProblems(github.Repository{Owner: "acme", Name: "widgets"}, problems, 40)
	text := err.Error()
	for _, bad := range []string{"\x1b", "\a"} {
		if strings.Contains(text, bad) {
			test.Errorf("control character %q in %q", bad, text)
		}
	}
	want := "not sent: @al could be " + terminaltext.Clean("\x1b[31mred") + ", b, c, d, e and 2 more; @zed matches nobody on this pull request or in acme/widgets (the search stopped 40 repository users short) (your text is kept)"
	if text != want {
		test.Errorf("text = %q, want %q", text, want)
	}
	ambiguousOnly := mentionProblems(github.Repository{Owner: "acme", Name: "widgets"}, problems[:1], 40).Error()
	if strings.Contains(ambiguousOnly, "stopped") {
		test.Errorf("unread users blamed for an ambiguity: %q", ambiguousOnly)
	}
}

func TestParticipantsAreThePullRequestsPeople(test *testing.T) {
	composer := newComposer(test)
	got := composer.view.participants()
	for _, login := range []string{"alice", "bob", "carol", "dave", "erin"} {
		if !slices.Contains(got, login) {
			test.Errorf("%s missing from %v", login, got)
		}
	}
	if slices.Contains(got, "") {
		test.Errorf("empty login in %v", got)
	}
}

// TestRefusedMentionGolden shows the refusal in the status bar of the real
// shell, over the workspace the comment was written in.
func TestRefusedMentionGolden(test *testing.T) {
	composer := newComposer(test)
	detail := testDetail()
	detail.Comments = append(detail.Comments, github.IssueComment{Author: "alan"})
	composer.client.SetPullRequest(detail)
	composer.press("R")
	composer.body = "ping @zed and @al"
	composer.press("l", "C")
	refusal := composer.lastErr()
	if refusal == nil {
		test.Fatal("the comment was not refused")
	}
	noTick := func(time.Duration, func(time.Time) tea.Msg) tea.Cmd { return nil }
	model := userinterface.New(composer.view, theme.New(true), userinterface.Options{Tick: noTick, ViewCommands: Commands()})
	model.Update(tea.WindowSizeMsg{Width: 150, Height: 40})
	model.Update(userinterface.ErrorMessage{Err: refusal})
	golden.Assert(test, "mention_refused", model.View().Content, false)
}
