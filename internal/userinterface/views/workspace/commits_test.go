package workspace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/github/fake"
	"github.com/MikePors/strigidae/internal/golden"
	"github.com/MikePors/strigidae/internal/userinterface"
)

func TestCommitIsolation(test *testing.T) {
	parent := loaded(test, 100, 16)
	parent.press("}", "l", "j")
	before := parent.render()
	originalFiles := append([]github.ChangedFile(nil), parent.view.files()...)
	originalDiff := parent.view.diff.Raw
	for _, call := range parent.client.Calls() {
		if call.Method == fake.MethodListCommits || call.Method == fake.MethodCommitPatches {
			test.Fatal("PR load requested commit data")
		}
	}
	commits := []github.Commit{{SHA: "abc1234567", Headline: "Add feature"}, {SHA: "def0123456", Headline: "Merge main"}}
	parent.client.SetCommits(testRepository, 7, commits)
	parent.client.SetCommitPatches(testRepository, commits[1].SHA, []github.FilePatch{
		{Path: "base-only.txt", Change: github.FileAdded, Additions: 1, Patch: "@@ -0,0 +1 @@\n+from main"},
		{Path: "second.txt", Change: github.FileDeleted, Deletions: 1, Patch: "@@ -1 +0,0 @@\n-gone"},
	})
	parent.client.SetCommitPatches(testRepository, commits[0].SHA, []github.FilePatch{
		{Path: "feature.txt", Change: github.FileAdded, Additions: 1, Patch: "@@ -0,0 +1 @@\n+feature only"},
	})
	command, ok := parent.view.Command("commits", "")
	if !ok {
		test.Fatal("missing :commits")
	}
	parent.run(command)
	golden.Assert(test, "commits", parent.render(), false)
	parent.typeText("merge")
	_, choose := parent.view.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	push := choose().(userinterface.PushMessage)
	child := &harness{test: test, client: parent.client, view: push.View.(*View)}
	child.send(tea.WindowSizeMsg{Width: 100, Height: 16})
	load := child.view.Init()
	if !strings.Contains(child.render(), "Loading commit") {
		test.Fatal("missing loading state")
	}
	result := load()
	parent.send(result)
	child.send(result)
	golden.Assert(test, "commit_diff", child.render(), false)
	if child.view.diffHead != commits[1].SHA || !strings.Contains(ansi.Strip(child.render()), "from main") {
		test.Fatal(child.render())
	}
	child.press("}", "{", "h", "j")
	if child.view.selectedPath() != "second.txt" {
		test.Fatal("file navigation failed")
	}
	child.press("k", "l", "v", "m", "c", "V")
	if child.view.CapturesKeys() {
		test.Fatal("review action active on a commit")
	}
	for _, name := range []string{"approve", "merge", "comments", "note", "resolve"} {
		if _, handled := child.view.Command(name, ""); handled {
			test.Errorf("commit view accepted :%s", name)
		}
	}
	child.run(child.view.commitsCommand())
	child.typeText("feature")
	child.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	child.send(result)
	if child.view.selectedPath() != "feature.txt" || !strings.Contains(ansi.Strip(child.view.Render(54, 12)), "feature only") {
		test.Fatal(child.render())
	}
	if parent.render() != before {
		test.Fatal("commit browsing changed the full PR")
	}
	parent.press("R")
	if !slices.Equal(originalFiles, parent.view.files()) || parent.view.diff.Raw != originalDiff || parent.view.diff.Parsed.File("base-only.txt") != nil {
		test.Fatal("merge-only changes appeared in the full PR after refresh")
	}
	for _, call := range parent.client.Calls() {
		if call.Method == fake.MethodSetFileViewed {
			test.Fatal("commit view wrote a PR mark")
		}
	}
}

func TestCommitPickerPagesAndCancellation(test *testing.T) {
	parent := loaded(test, 100, 20)
	commits := make([]github.Commit, github.MaximumPageSize+1)
	for i := range commits {
		commits[i] = github.Commit{SHA: fmt.Sprintf("%08x", i), Headline: "subject"}
	}
	commits[len(commits)-1].Headline = strings.Repeat("word ", 20) + "last\x1b[31m\u202e"
	parent.client.SetCommits(testRepository, 7, commits)
	parent.run(parent.view.commitsCommand())
	parent.typeText("last")
	if parent.view.picker.Matches() != 1 || !strings.Contains(parent.render(), "00000064") || strings.Contains(ansi.Strip(parent.render()), "\u202e") {
		test.Fatal("missing or unsafe last commit")
	}
	parent.send(tea.KeyPressMsg{Code: tea.KeyEsc})
	if parent.view.CapturesKeys() {
		test.Fatal("esc did not release the picker")
	}
	late := parent.view.commitsCommand()
	parent.run(parent.view.Reload())
	parent.run(late)
	if !parent.view.CapturesKeys() || parent.view.Loading() || parent.view.picker.Matches() != len(commits) {
		test.Fatal("background refresh interrupted the picker")
	}
}

func TestCommitPickerRetainsInput(test *testing.T) {
	for _, scenario := range []string{"error", "empty", "reload"} {
		test.Run(scenario, func(test *testing.T) {
			parent := loaded(test, 100, 20)
			parent.press("}", "l")
			model := userinterface.New(parent.view, parent.view.theme, userinterface.Options{Tick: noTimers, ViewCommands: Commands()})
			want := "No commits."
			switch scenario {
			case "error":
				parent.client.SetError(fake.MethodListCommits, errors.New("load failed"))
				want = "load failed"
			case "reload":
				parent.client.SetCommits(testRepository, 7, []github.Commit{{SHA: "abc", Headline: "available"}})
				want = "available"
			}
			pending := parent.view.commitsCommand()
			model.Update(tea.KeyPressMsg{Code: 'a', Text: "a"})
			if scenario == "reload" {
				parent.run(parent.view.Reload())
			} else {
				parent.run(pending)
			}
			// The next letter must still go to the filter, never to toggleViewed.
			_, command := model.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
			if !parent.view.CapturesKeys() || parent.view.picker.Query() != "av" || parent.view.files()[0].Viewed == github.FileViewed {
				test.Fatalf("filter leaked into PR actions (command returned: %t)", command != nil)
			}
			if scenario == "reload" {
				parent.run(pending)
			}
			if parent.view.Loading() || !strings.Contains(parent.screen(), want) {
				test.Fatal(parent.screen())
			}
			if scenario != "reload" {
				model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
				if !parent.view.CapturesKeys() {
					test.Fatal("empty state was selectable")
				}
			}
			model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
			if parent.view.CapturesKeys() {
				test.Fatal("escape did not release input")
			}
		})
	}
}

func TestCommitErrorsAndEmpty(test *testing.T) {
	parent := loaded(test, 100, 20)
	failure := errors.New("load failed")
	push := parent.view.chooseCommit(commitList{list: []github.Commit{{SHA: "a"}}}, 0)().(userinterface.PushMessage)
	child := &harness{test: test, client: parent.client, view: push.View.(*View)}
	child.send(tea.WindowSizeMsg{Width: 100, Height: 20})
	child.client.SetError(fake.MethodCommitPatches, failure)
	child.run(child.view.Init())
	if !strings.Contains(child.render(), "load failed") {
		test.Fatal(child.render())
	}
	child.client.SetError(fake.MethodCommitPatches, nil)
	child.client.SetCommitPatches(testRepository, "a", nil)
	child.press("R")
	if !strings.Contains(child.render(), "No changed files") {
		test.Fatal(child.render())
	}
}

func TestCommitLoadingCapturesKeys(test *testing.T) {
	parent := loaded(test, 100, 20)
	parent.press("}", "l")
	parent.client.SetCommits(testRepository, 7, []github.Commit{{SHA: "abc", Headline: "version"}, {SHA: "def", Headline: "other"}})
	model := userinterface.New(parent.view, parent.view.theme, userinterface.Options{Tick: noTimers, ViewCommands: Commands()})
	pending, _ := parent.view.Command("commits", "")
	if !parent.view.Loading() || !parent.view.CapturesKeys() || !strings.Contains(parent.render(), "Loading…") {
		test.Fatal("picker must capture keys immediately")
	}
	model.Update(tea.KeyPressMsg{Code: 'v', Text: "v"})
	model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	parent.run(pending)
	if parent.view.picker == nil || parent.view.picker.Query() != "v" || parent.view.picker.Matches() != 1 {
		test.Fatal("filter typed during loading was lost")
	}
	for _, call := range parent.client.Calls() {
		if call.Method == fake.MethodSetFileViewed {
			test.Fatal("filter changed the PR viewed mark")
		}
	}
	model.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	if parent.view.CapturesKeys() {
		test.Fatal("picker kept keyboard after escape")
	}
}

func TestCommitPickerReplacement(test *testing.T) {
	parent := loaded(test, 100, 20)
	parent.client.SetCommits(testRepository, 7, []github.Commit{{SHA: "abc"}})
	stale := parent.view.commitsCommand()()
	parent.send(tea.KeyPressMsg{Code: tea.KeyEsc})
	if parent.view.CapturesKeys() || parent.view.Loading() {
		test.Fatal("cancelled picker still active")
	}
	current := parent.view.commitsCommand()
	parent.send(stale)
	if !parent.view.Loading() || parent.view.picker.Matches() != 0 {
		test.Fatal("late response filled a new picker")
	}
	parent.run(current)
	// A command already entered on the Overview can replace the commit picker.
	// Its second row is outside the single commit's list.
	parent.view.detail.Comments[0].Identifier = "issue-comment-1"
	command, _ := parent.view.Command("react", "")
	parent.run(command)
	parent.send(tea.KeyPressMsg{Code: tea.KeyDown})
	parent.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if parent.view.pickerReaction == nil || parent.view.pickerReaction.author != "bob" {
		test.Fatal("selection did not use the reaction target list")
	}
}

func TestCommitRefreshPreservesSelection(test *testing.T) {
	parent := loaded(test, 100, 20)
	patches := []github.FilePatch{{Path: "first"}, {Path: "second"}}
	parent.client.SetCommitPatches(testRepository, "abc", patches)
	push := parent.view.chooseCommit(commitList{list: []github.Commit{{SHA: "abc"}}}, 0)().(userinterface.PushMessage)
	child := &harness{test: test, client: parent.client, view: push.View.(*View)}
	child.send(tea.WindowSizeMsg{Width: 100, Height: 20})
	child.run(child.view.Init())
	child.press("h", "j", "R")
	if child.view.selectedPath() != "second" || child.view.focus != paneFiles {
		test.Fatal("refresh lost file or focus")
	}
	child.client.SetCommitPatches(testRepository, "abc", append([]github.FilePatch{{Path: "new"}}, patches...))
	child.press("R")
	if child.view.selectedPath() != "second" || child.view.cursorEntry() != 3 {
		test.Fatal("selection did not follow the path")
	}
	child.client.SetError(fake.MethodCommitPatches, errors.New("temporarily unavailable"))
	child.press("R")
	if child.lastErr() == nil || child.view.selectedPath() != "second" || child.view.Loading() {
		test.Fatal("failed refresh lost the selected file or error")
	}
}

func TestCommitSwitchResetsSamePath(test *testing.T) {
	parent := loaded(test, 100, 20)
	commits := []github.Commit{{SHA: "aaa"}, {SHA: "bbb"}}
	for _, commit := range commits {
		var patch strings.Builder
		patch.WriteString("@@ -0,0 +1,60 @@\n")
		for line := 1; line <= 60; line++ {
			fmt.Fprintf(&patch, "+%s line %d\n", commit.SHA, line)
		}
		parent.client.SetCommitPatches(testRepository, commit.SHA, []github.FilePatch{{Path: "same.txt", Change: github.FileAdded, Additions: 60, Patch: patch.String()}})
	}
	push := parent.view.chooseCommit(commitList{list: commits}, 0)().(userinterface.PushMessage)
	child := &harness{test: test, client: parent.client, view: push.View.(*View)}
	child.send(tea.WindowSizeMsg{Width: 100, Height: 12})
	child.run(child.view.Init())
	child.press("G", "R")
	if child.cursorText() != "aaa line 60" {
		test.Fatalf("refresh moved cursor: %s", child.screen())
	}
	child.run(child.view.commitsCommand())
	child.send(tea.KeyPressMsg{Code: tea.KeyDown})
	child.send(tea.KeyPressMsg{Code: tea.KeyEnter})
	if !strings.Contains(child.screen(), "bbb line 1") || strings.Contains(child.screen(), "bbb line 60") {
		test.Fatalf("switch retained scroll: %s", child.screen())
	}
}

func TestCommitFileLimitNotice(test *testing.T) {
	parent := loaded(test, 100, 20)
	scope := commitScope{commitList: commitList{list: []github.Commit{{SHA: "abc"}}}, files: make([]github.ChangedFile, github.CommitFileLimit)}
	if !strings.Contains(ansi.Strip(scope.header(parent.view, 100)[1]), "Some files may be missing") {
		test.Fatal("no warning at GitHub's limit")
	}
	scope.files = scope.files[:len(scope.files)-1]
	if strings.Contains(ansi.Strip(scope.header(parent.view, 100)[1]), "limit") {
		test.Fatal("warning below GitHub's limit")
	}
}

func TestCommitContextAndColourUseSelectedRevision(test *testing.T) {
	parent := loaded(test, 100, 20)
	parent.view.wholeFiles = NewWholeFiles(nil)
	text := bothSides().texts["2222222"]
	parent.client.SetBlobText(testRepository, "2222222", text)
	parent.client.SetFileText(testRepository, "earlier", "x.go", text)
	parent.client.SetCommitPatches(testRepository, "earlier", []github.FilePatch{{
		Path: "x.go", Change: github.FileModified, ObjectIdentifier: "2222222", Additions: 1, Deletions: 1,
		Patch: "@@ -4,3 +4,3 @@\n still comment\n closed */\n-var a = 1\n+var b = 2\n",
	}})
	push := parent.view.chooseCommit(commitList{list: []github.Commit{{SHA: "earlier"}}}, 0)().(userinterface.PushMessage)
	child := &harness{test: test, client: parent.client, view: push.View.(*View)}
	child.send(tea.WindowSizeMsg{Width: 100, Height: 20})
	child.run(child.view.Init())
	lines := child.view.wholeFiles.spans[wholeFileKey{repository: testRepository, path: "x.go", objectIdentifier: "2222222"}]
	if len(lines) < 5 || !allComment(lines[3]) {
		test.Fatal("commit blob did not supply whole-file comment colouring")
	}
	child.press("k", "enter")
	if !strings.Contains(child.screen(), "opened above") || fileTextCalls(child.client) != 1 {
		test.Fatalf("missing selected commit context: %s", child.screen())
	}
}

// GitHub can end pagination before all the commits it counts are accessible.
type limitedCommitClient struct {
	github.Client
	total int
}

func (client limitedCommitClient) ListCommits(ctx context.Context, repository github.Repository, number int, request github.PageRequest) (github.Page[github.Commit], error) {
	page, err := client.Client.ListCommits(ctx, repository, number, request)
	page.Total = client.total
	return page, err
}

func TestPartialCommitPickerRoundTrip(test *testing.T) {
	session := newPluginSession(test, nil)
	parent := session.inliner
	commits := make([]github.Commit, 250)
	for index := range commits {
		commits[index] = github.Commit{SHA: fmt.Sprintf("%08x", index), Headline: "change"}
	}
	commits[249].Headline = "unique title"
	parent.client.SetCommits(testRepository, 7, commits)
	parent.client.SetCommitPatches(testRepository, commits[249].SHA, []github.FilePatch{{Path: "only.txt", Change: github.FileAdded, Additions: 1, Patch: "@@ -0,0 +1 @@\n+only here"}})
	parent.view.client = limitedCommitClient{Client: parent.client, total: 2347}
	before := session.screen()
	session.line("commits")
	checkWarning := func() {
		test.Helper()
		screen := session.screen()
		if !strings.Contains(screen, "Commits (250 of 2347)") || !strings.Contains(screen, "GitHub omitted 2097 commits") {
			test.Fatalf("missing partial list warning:\n%s", screen)
		}
	}
	checkWarning()
	session.press("u", "n", "i", "q")
	session.pump(session.key("enter"))
	if !strings.Contains(session.screen(), "only here") {
		test.Fatal(session.screen())
	}
	session.line("commits")
	checkWarning()
	session.press("esc")
	session.line("q")
	if session.quit || session.screen() != before {
		test.Fatalf("did not return to original PR:\n%s", session.screen())
	}
}

func TestCommitMissingTextDiff(test *testing.T) {
	parent := loaded(test, 100, 20)
	parent.client.SetCommitPatches(testRepository, "abc", []github.FilePatch{
		{Path: "logo.png", Change: github.FileModified},
		{Path: "empty", Change: github.FileAdded},
		{Path: "script.sh", Change: github.FileChanged},
		{Path: "omitted.txt", Change: github.FileModified, Additions: 1000},
	})
	push := parent.view.chooseCommit(commitList{list: []github.Commit{{SHA: "abc"}}}, 0)().(userinterface.PushMessage)
	child := &harness{test: test, client: parent.client, view: push.View.(*View)}
	child.send(tea.WindowSizeMsg{Width: 100, Height: 20})
	child.run(child.view.Init())
	for _, file := range child.view.files() {
		screen := child.screen()
		if file.Path != child.view.selectedPath() || !strings.Contains(screen, "no text diff") || !strings.Contains(screen, "Open the commit") || strings.Contains(screen, "too large") {
			test.Fatalf("unexpected missing patch notice for %s:\n%s", file.Path, screen)
		}
		child.press("}")
	}
}

func TestCommitFilterCannotAnswerLateConfirmation(test *testing.T) {
	session := newPluginSession(test, nil)
	session.inliner.client.SetCommits(testRepository, 7, []github.Commit{{SHA: "abc", Headline: "yes"}})
	session.line("commits")
	answered := false
	session.pump(userinterface.Confirm("Approve?", func() tea.Msg { answered = true; return nil }))
	session.pump(session.key("y"))
	if answered || session.inliner.view.picker.Query() != "y" {
		test.Fatal("late confirmation intercepted filter input")
	}
	session.press("esc")
	session.pump(session.key("y"))
	if answered {
		test.Fatal("cancelled question survived the picker")
	}
}
