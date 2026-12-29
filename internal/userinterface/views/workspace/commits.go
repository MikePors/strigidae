package workspace

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/components/picker"
	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
)

// GitHub can end pagination while totalCount still exceeds the returned list.
type commitList struct {
	list  []github.Commit
	total int
}

// A commit lives on its own stack frame. It never borrows the pull
// request's detail, diff, threads, review marks or cursor.
type commitScope struct {
	commitList
	selected int
	files    []github.ChangedFile
}

type commitsLoadedMessage struct {
	picker  *picker.Model // identity only, never accessed by the command
	commits commitList
	err     error
}

type commitDiffMessage struct {
	owner    *View
	sequence int
	files    []github.ChangedFile
	state    DiffState
}

func (view *View) commitsCommand() tea.Cmd {
	if view.CapturesKeys() {
		return nil
	}
	if view.commit == nil && view.detail == nil {
		return userinterface.Info("pull request not loaded yet")
	}
	pending := picker.NewLoading(view.theme, "Commits")
	view.pickerState = pickerState{picker: pending}
	if view.commit != nil {
		view.showCommits(view.commit.commitList, view.commit.selected)
		return nil
	}
	client, repository, number, timeouts := view.client, view.repository, view.number, view.timeouts
	return func() tea.Msg {
		ctx, cancel := timeouts.LoadContext()
		defer cancel()
		result := commitsLoadedMessage{picker: pending}
		request := github.PageRequest{Limit: github.MaximumPageSize}
		for range 100 {
			page, err := client.ListCommits(ctx, repository, number, request)
			if err != nil {
				result.err = err
				return result
			}
			result.commits.list = append(result.commits.list, page.Items...)
			result.commits.total = max(result.commits.total, page.Total)
			if page.Next == "" {
				return result
			}
			request.After = page.Next
		}
		result.err = fmt.Errorf("more than 100 pages of commits")
		return result
	}
}

func (view *View) commitsLoaded(message commitsLoadedMessage) tea.Cmd {
	if message.picker != view.picker || !view.picker.Loading() {
		return nil
	}
	// Keep capturing the filter until the user dismisses the picker. Releasing
	// it asynchronously could turn the next letter into a PR action.
	if message.err != nil {
		err := terminaltext.SafeError(message.err)
		view.picker.SetEmpty("Esc to close · " + terminaltext.Clean(err.Error()))
		return userinterface.Error(err)
	}
	if len(message.commits.list) == 0 {
		if message.commits.total > 0 {
			view.picker.SetEmpty(fmt.Sprintf("GitHub returned 0 of %d commits. Esc to close.", message.commits.total))
		} else {
			view.picker.SetEmpty("No commits. Esc to close.")
		}
		return nil
	}
	view.showCommits(message.commits, 0)
	return nil
}

func commitLabel(commit github.Commit) string {
	return terminaltext.Clean(fmt.Sprintf("%.8s  %s", commit.SHA, commit.Headline))
}

func (view *View) showCommits(commits commitList, selected int) {
	loaded := len(commits.list)
	labels := make([]string, loaded)
	for i, commit := range commits.list {
		labels[i] = commitLabel(commit)
	}
	view.pickerCommits = commits
	title := fmt.Sprintf("Commits (%d)", loaded)
	if commits.total > loaded {
		title = fmt.Sprintf("Commits (%d of %d)", loaded, commits.total)
		view.picker.SetNote(fmt.Sprintf("GitHub omitted %d commits. Search covers only the loaded commits.", commits.total-loaded))
	}
	view.picker.SetItems(title, labels)
	view.picker.KeepStart()
	view.picker.Select(selected)
}

func (view *View) chooseCommit(commits commitList, index int) tea.Cmd {
	scope := &commitScope{commitList: commits, selected: index}
	if view.commit == nil {
		child := New(view.client, view.repository, view.number,
			WithTheme(view.theme), WithTimeouts(view.timeouts), WithOpener(view.open),
			WithClipboard(view.clipboard), WithWholeFiles(view.wholeFiles),
		)
		child.commit = scope
		child.rows = nil
		return userinterface.Push(child)
	}
	if index != view.commit.selected {
		view.commit = scope
	}
	return view.loadCommit()
}

func (view *View) loadCommit() tea.Cmd {
	view.sequence++
	view.diffPending = true
	// Keep the current file visible during a refresh of the same commit.
	sha := view.commit.list[view.commit.selected].SHA
	if sha != view.diffHead || view.diff.Parsed == nil {
		view.rows = nil
		view.window.Reset()
		view.search.Clear()
		view.filePane.ClearSearch()
		view.current = 0
		view.selectionChanged()
		view.focus = paneRight
		view.diffHead = sha
		view.diff = DiffState{}
	}
	view.diff.Loading = true
	view.filePane.SetDiff(view.diff)
	client, repository, sequence, timeouts := view.client, view.repository, view.sequence, view.timeouts
	return func() tea.Msg {
		ctx, cancel := timeouts.LoadContext()
		defer cancel()
		patches, err := client.CommitPatches(ctx, repository, sha)
		result := commitDiffMessage{owner: view, sequence: sequence, state: DiffState{SingleCommit: true}}
		if err != nil {
			result.state.Err = err
			return result
		}
		for _, patch := range patches {
			result.files = append(result.files, github.ChangedFile{Path: patch.Path, Change: patch.Change, Additions: patch.Additions, Deletions: patch.Deletions})
		}
		result.state.Raw, result.state.Parsed, result.state.ParseError = perFileDiff(patches)
		return result
	}
}

func (view *View) commitLoaded(message commitDiffMessage) tea.Cmd {
	if message.owner != view || message.sequence != view.sequence || !view.diffPending {
		return nil
	}
	view.diffPending = false
	if message.state.Err != nil && view.diff.Parsed != nil {
		view.diff.Loading = false
		view.filePane.SetDiff(view.diff)
		return userinterface.Error(terminaltext.SafeError(message.state.Err))
	}
	previous := view.selectedPath()
	view.commit.files = message.files
	view.diff = message.state
	view.filePane.SetDiff(view.diff)
	view.current = 0
	for i, file := range message.files {
		if i == 0 || file.Path == previous {
			view.current = i + 1
		}
	}
	view.place(view.current)
	view.selectionChanged()
	view.search.Refresh(view.searchList())
	view.layout()
	if view.diff.ParseError != nil {
		return userinterface.Error(terminaltext.SafeError(view.diff.ParseError))
	}
	return nil
}

func (scope *commitScope) header(view *View, width int) []string {
	title := view.theme.Title.Render("Commit " + commitLabel(scope.list[scope.selected]))
	hint := view.theme.Muted.Render("Read only · :q full PR · :commits switch")
	if len(scope.files) >= github.CommitFileLimit {
		hint = view.theme.ErrorText.Render(fmt.Sprintf("GitHub limit of %d files reached. Some files may be missing.", github.CommitFileLimit)) + " · " + hint
	}
	return []string{ansi.Truncate(title, width, "…"), ansi.Truncate(hint, width, "…")}
}

func (view *View) commitHelp() [][]key.Binding {
	workspaceBindings := view.bind
	diffBindings := view.navigationBind
	return [][]key.Binding{
		{workspaceBindings.PaneLeft, workspaceBindings.PaneRight, workspaceBindings.NextFile, workspaceBindings.PreviousFile, workspaceBindings.FilePicker},
		{diffBindings.NextHunk, diffBindings.PreviousHunk, diffBindings.ScrollLeft, diffBindings.ScrollRight, diffBindings.HalfScrollLeft, diffBindings.HalfScrollRight},
		view.searchHelp(),
	}
}
