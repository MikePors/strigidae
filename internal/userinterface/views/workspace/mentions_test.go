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

func TestMentionAliasBeatsTheNormalRulesAndNeedsNoRepositoryRead(test *testing.T) {
	composer := newComposer(test)
	composer.view.mentionAliases = map[string]string{"bobby": "bob", "alice": "zelda-example"}
	composer.body = "cc @Bobby and @alice and @carol"
	composer.press("l", "C")
	confirmation, ok := composer.lastConfirm()
	if !ok || confirmation.Text != `Post comment? "cc @bob and @zelda-example and @carol"` {
		test.Fatalf("confirmation = %q (%v)", confirmation.Text, ok)
	}
	if count := repositoryUsersRead(composer.client); count != 0 {
		test.Errorf("the repository's users were read %d times when aliases and participants settled every handle", count)
	}
}

func TestMentionWithoutAnAliasStillUsesTheExistingRules(test *testing.T) {
	composer := newComposer(test)
	composer.view.mentionAliases = map[string]string{"robert": "bob"}
	composer.body = "cc @ali"
	composer.press("l", "C")
	confirmation, ok := composer.lastConfirm()
	if !ok || confirmation.Text != `Post comment? "cc @alice"` {
		test.Fatalf("confirmation = %q (%v)", confirmation.Text, ok)
	}
}

func TestMentionAliasAndARepositoryHandleAreBothSettled(test *testing.T) {
	// The alias must still apply when a second handle sends the check on to the
	// repository's users, so the second Resolve gets the aliases too.
	composer := newComposer(test)
	composer.client.SetMentionableUsers(testRepository, []string{"zelda-example"})
	composer.view.mentionAliases = map[string]string{"bobby": "bob"}
	composer.body = "cc @bobby and @zel"
	composer.press("l", "C")
	confirmation, ok := composer.lastConfirm()
	if !ok || confirmation.Text != `Post comment? "cc @bob and @zelda-example"` {
		test.Fatalf("confirmation = %q (%v)", confirmation.Text, ok)
	}
	if count := repositoryUsersRead(composer.client); count != 1 {
		test.Errorf("repository users read %d times, want once", count)
	}
}

func TestMentionAliasForSomeoneUnknownSurvivesDecliningAndComposingAgain(test *testing.T) {
	// The settled text is kept as the draft when the question is declined, and
	// is settled again when the editor opens on it and is saved unchanged: it
	// must come out the same, and not be refused.
	composer := newComposer(test)
	composer.view.mentionAliases = map[string]string{"bobby": "stranger", "dep": "dependabot[bot]", "ali": "al"}
	composer.body = "cc @bobby[bot] and @dep and @ali[bot]"
	composer.press("l", "C")
	first, ok := composer.lastConfirm()
	const want = "cc @stranger[bot] and @dependabot[bot] and @al[bot]"
	if !ok || first.Text != `Post comment? "`+want+`"` {
		test.Fatalf("first confirmation = %q (%v)", first.Text, ok)
	}
	if got := composer.view.drafts[topLevelDraft]; got != want {
		test.Fatalf("draft = %q, want %q", got, want)
	}
	// Declining is the shell dropping OnYes. The editor now answers with what it
	// was opened on, as when the text is saved without a change.
	composer.view.edit = func(initial string, done func(string, error) tea.Msg) tea.Cmd {
		composer.openedOn = append(composer.openedOn, initial)
		return func() tea.Msg { return done(initial, nil) }
	}
	composer.press("C")
	if got := composer.openedOn[len(composer.openedOn)-1]; got != want {
		test.Fatalf("the editor opened on %q, want the draft %q", got, want)
	}
	second, ok := composer.lastConfirm()
	if !ok || second.Text != first.Text {
		test.Fatalf("second confirmation = %q (%v), want %q", second.Text, ok, first.Text)
	}
}

func TestEditedCommentIsSettledWithTheAliases(test *testing.T) {
	// An alias for a real login changes that login in a comment being edited,
	// and one for someone unknown is written as it is.
	inliner := newInliner(test)
	inliner.view.mentionAliases = map[string]string{"alice": "zelda-example", "bobby": "stranger"}
	inliner.seed(inliner.mine(true, true))
	inliner.toCommentOf(mineIdentifier, 0)
	inliner.messages, inliner.body = nil, "published, cc @alice and @bobby"
	inliner.press("e")
	confirmation, ok := inliner.lastConfirm()
	if !ok {
		test.Fatal("no confirmation asked")
	}
	inliner.run(confirmation.OnYes)
	if got, want := inliner.serverBody("c-mine"), "published, cc @zelda-example and @stranger"; got != want {
		test.Errorf("body = %q, want %q", got, want)
	}
}
