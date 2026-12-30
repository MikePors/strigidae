package workspace

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/userinterface/keys"
)

// freshCheck says what an action re-reads before it asks or writes, so it
// never acts on a stale screen. The check itself runs in the command the
// action returns; the policy is declared here so the table shows it.
type freshCheck int

const (
	freshNone   freshCheck = iota // nothing to re-read
	freshTarget                   // re-read the target (the comment, the thread, the pending review, the pull request)
	freshHead                     // check that the head commit is still the one on screen
)

// invocation is how an entry was reached: by a key, which carries its count,
// or by a command, which carries its arguments. target is filled in by the
// dispatcher for the levels the resolver handles. A picker can supply a comment
// context; the dispatcher refreshes it by identifier before running the action.
type invocation struct {
	message   keys.Message
	arguments string
	target    resolvedTarget
}

// actionEntry is one workspace action: the generic part (name, keys, command) in
// keys.Action, and what only the workspace knows around it. Key dispatch and
// command dispatch both read the same entry, so a key and its command always
// do the same thing.
//
// The dispatcher (invoke) runs the steps in a fixed order: check the
// arguments, ready (the guard table), optionally ask for a missing comment
// context, the diff pane on screen for cursor contexts, the target, busy, then
// run. A context picker checks busy before opening and resumes this same pipeline.
type actionEntry struct {
	keys.Action
	// level is what the action works on. The resolver finds lines, threads and
	// comments; the others are for the table, and run finds its own.
	level level
	// commentPickerTitle lets an action ask for a missing Overview comment context.
	commentPickerTitle string
	// words finish the notices (see request.words); rule narrows a comment.
	words string
	rule  *commentRule
	// diffVisible: the diff pane must be on screen, focused or not. It is
	// per action, not per level.
	diffVisible bool
	// guard is the kind of write, checked by the one guard table, or writeNone.
	guard writeKind
	// overviewGuard is the readiness policy for description and top-level contexts.
	overviewGuard writeKind
	// fresh is the re-read policy; see freshCheck.
	fresh freshCheck
	// pluginsMayRun lets a plugin's command effect run the entry's command.
	// Setting it is a promise that the command never writes to GitHub,
	// directly or through anything it opens: a plugin may show and navigate,
	// never write. It is off unless set on purpose; no write guard is not
	// enough, since some actions without one write (`v` marks a file viewed).
	// The command must return its notices directly or in a tea.Batch: the
	// root ties those to the plugin's pull request and sees nothing deeper.
	pluginsMayRun bool
	// inCommit enables this action in the read-only single-commit view.
	inCommit bool
	// applies, if set, says whether a key reaches the entry in the view's
	// current state; otherwise the key falls through to what is behind it.
	applies func(*View) bool
	// check refuses bad arguments before anything else; nil accepts all.
	check func(arguments string) tea.Cmd
	// run does the action. It is nil for the keys that only mean something
	// while a line selection is open (see visualKey).
	run func(view *View, call invocation) tea.Cmd
}

// onOverview and inFile say where the section and selection keys apply.
func onOverview(view *View) bool { return view.selection() == 0 && view.mode != contentComments }

func inFile(view *View) bool { return view.selection() > 0 }

// laidOut wraps an action that changes what is on screen, so the panes are
// laid out again after it.
func laidOut(run func(view *View, call invocation)) func(*View, invocation) tea.Cmd {
	return func(view *View, call invocation) tea.Cmd {
		run(view, call)
		view.layout()
		return nil
	}
}

// entries is the registry: every workspace action, once. Movement keys come
// from keys.Global and the diff pane's from diffBindings. The order is the
// help order of the bindings, and the order keys are tried in.
func (workspaceBindings *bindings) entries() []actionEntry {
	editRule, deleteRule := commentRuleFor(changeEdit), commentRuleFor(changeDelete)
	return []actionEntry{
		{
			Action:   keys.Action{Name: "focus-files-pane", Binding: &workspaceBindings.PaneLeft},
			inCommit: true,
			run:      laidOut(func(view *View, _ invocation) { view.focus = paneFiles }),
		},
		{
			Action:   keys.Action{Name: "focus-right-pane", Binding: &workspaceBindings.PaneRight},
			inCommit: true,
			run:      laidOut(func(view *View, _ invocation) { view.focus = paneRight }),
		},
		{
			Action:   keys.Action{Name: "next-file", Binding: &workspaceBindings.NextFile},
			inCommit: true,
			run:      laidOut(func(view *View, call invocation) { view.stepFile(call.message.Repeat()) }),
		},
		{
			Action:   keys.Action{Name: "previous-file", Binding: &workspaceBindings.PreviousFile},
			inCommit: true,
			run:      laidOut(func(view *View, call invocation) { view.stepFile(-call.message.Repeat()) }),
		},
		{
			Action:   keys.Action{Name: "file-picker", Binding: &workspaceBindings.FilePicker},
			inCommit: true,
			run:      laidOut(func(view *View, _ invocation) { view.openPicker() }),
		},
		{
			Action: keys.Action{Name: "next-section", Binding: &workspaceBindings.NextSection}, applies: onOverview,
			run: laidOut(func(view *View, call invocation) {
				call.message.Each(view.overview.viewport.YOffset, func() { view.jumpSection(1) })
			}),
		},
		{
			Action: keys.Action{Name: "previous-section", Binding: &workspaceBindings.PreviousSection}, applies: onOverview,
			run: laidOut(func(view *View, call invocation) {
				call.message.Each(view.overview.viewport.YOffset, func() { view.jumpSection(-1) })
			}),
		},
		{
			Action: keys.Action{Name: "new-comment", Binding: &workspaceBindings.Comment},
			level:  levelLines, words: "comment on it", diffVisible: true, guard: writeComment, fresh: freshHead,
			run: func(view *View, call invocation) tea.Cmd { return view.inlineComment(call.target.lines) },
		},
		{
			Action: keys.Action{Name: "new-overview-comment", Binding: &workspaceBindings.OverviewComment},
			level:  levelPullRequest, guard: writeOverviewComment,
			run: func(view *View, _ invocation) tea.Cmd { return view.overviewComment() },
		},
		{
			Action: keys.Action{Name: "reply", Binding: &workspaceBindings.Reply},
			level:  levelThread, words: "reply", diffVisible: true, guard: writeComment,
			run: func(view *View, call invocation) tea.Cmd { return view.reply(call.target.thread) },
		},
		{
			Action: keys.Action{Name: "toggle-viewed", Binding: &workspaceBindings.Viewed},
			level:  levelFile,
			run:    func(view *View, _ invocation) tea.Cmd { return view.toggleViewed() },
		},
		{
			Action: keys.Action{Name: "toggle-hunk-reviewed", Binding: &workspaceBindings.ReviewHunk},
			level:  levelHunk, words: "mark the hunk", diffVisible: true,
			run: func(view *View, _ invocation) tea.Cmd { return view.toggleHunkReviewed() },
		},
		{
			Action: keys.Action{Name: "resolve-thread", Binding: &workspaceBindings.ResolveThread},
			level:  levelThread, words: "resolve it", diffVisible: true, guard: writeThread, fresh: freshTarget,
			run: func(view *View, call invocation) tea.Cmd {
				return view.resolveThread(resolveToggle, call.target.thread)
			},
		},
		{
			Action: keys.Action{Name: "start-visual-mode", Binding: &workspaceBindings.Visual}, applies: inFile,
			level: levelLines, words: "select lines", diffVisible: true, guard: writeComment,
			run: func(view *View, _ invocation) tea.Cmd { return view.startVisual() },
		},
		{
			Action: keys.Action{Name: "edit-comment", Binding: &workspaceBindings.EditComment, Command: "edit-comment"},
			level:  levelComment, words: "edit it", rule: editRule, diffVisible: true, guard: writeComment, fresh: freshTarget,
			run: func(view *View, call invocation) tea.Cmd { return view.editComment(call.target.comment) },
		},
		{
			Action: keys.Action{Name: "delete-comment", Binding: &workspaceBindings.DeleteComment, Command: "delete-comment"},
			level:  levelComment, words: "delete it", rule: deleteRule, diffVisible: true, guard: writeComment, fresh: freshTarget,
			run: func(view *View, call invocation) tea.Cmd { return view.deleteComment(call.target.comment) },
		},
		{Action: keys.Action{Name: "extend-selection-down", Binding: &workspaceBindings.VisualDown}},
		{Action: keys.Action{Name: "extend-selection-up", Binding: &workspaceBindings.VisualUp}},
		{Action: keys.Action{Name: "leave-visual-mode", Binding: &workspaceBindings.VisualExit}},
		{Action: keys.Action{Name: "mark-compare-side", Binding: &workspaceBindings.VisualMark}},

		// Commands without keys.
		{
			Action: keys.Action{Name: "compare-reset", Command: "compare-reset", Description: "forget side A kept with `M` in a line selection and close the comparison"},
			run:    func(view *View, _ invocation) tea.Cmd { return view.resetCompare() },
		},
		{
			Action: keys.Action{Name: "comments", Command: "comments", Arguments: "[all | unresolved]", Description: "focus the Comments pane; `all` or `unresolved` filters it to every conversation or only unresolved review threads"},
			check:  checkCommentsArguments,
			run:    func(view *View, call invocation) tea.Cmd { return view.openComments(call.arguments) },
		},
		{
			Action: keys.Action{Name: "resolve", Command: "resolve", Description: "resolve the selected review thread, after a y/N"},
			level:  levelThread, words: "resolve it", diffVisible: true, guard: writeThread, fresh: freshTarget,
			run: func(view *View, call invocation) tea.Cmd { return view.resolveThread(resolveOnly, call.target.thread) },
		},
		{
			Action: keys.Action{Name: "unresolve", Command: "unresolve", Description: "unresolve the selected review thread, after a y/N"},
			level:  levelThread, words: "resolve it", diffVisible: true, guard: writeThread, fresh: freshTarget,
			run: func(view *View, call invocation) tea.Cmd {
				return view.resolveThread(unresolveOnly, call.target.thread)
			},
		},
		{
			Action: keys.Action{Name: "react", Command: "react", Arguments: "[name]", Description: "react to the comment under the diff cursor (or pick a target on the Overview); `:react <name>` toggles the named reaction: +1, -1, laugh, hooray, confused, heart, rocket, eyes"},
			level:  levelComment, words: "react to it", diffVisible: true, guard: writeReaction, overviewGuard: writeOverviewReaction, commentPickerTitle: "React to",
			check: checkReaction,
			run: func(view *View, call invocation) tea.Cmd {
				return view.reactCommand(call.arguments, call.target.comment)
			},
		},
		{
			Action: keys.Action{Name: "approve", Command: "approve", Arguments: "[-m <message>]", Description: "submit an approving review, after a y/N; `-m <message>` gives the summary instead of opening $EDITOR (`-m \"\"` sends none)"},
			level:  levelPullRequest, guard: writeReview, fresh: freshHead,
			check: checkVerdictArguments,
			run: func(view *View, call invocation) tea.Cmd {
				return view.review.command(view.reviewEnvironment(), github.ReviewEventApprove, call.arguments)
			},
		},
		{
			Action: keys.Action{Name: "request-changes", Command: "request-changes", Arguments: "[-m <message>]", Description: "submit a review that requests changes, after a y/N; `-m <message>` gives the summary instead of opening $EDITOR"},
			level:  levelPullRequest, guard: writeReview, fresh: freshHead,
			check: checkVerdictArguments,
			run: func(view *View, call invocation) tea.Cmd {
				return view.review.command(view.reviewEnvironment(), github.ReviewEventRequestChanges, call.arguments)
			},
		},
		{
			Action: keys.Action{Name: "review", Command: "review", Arguments: "[approve | request-changes | comment [-m <message>]]", Description: "open the review chooser to submit a verdict; `:review approve`, `request-changes` or `comment` skips it, and `-m <message>` after the verdict skips $EDITOR"},
			level:  levelPullRequest, guard: writeReview, fresh: freshHead,
			check: checkReviewArguments,
			run: func(view *View, call invocation) tea.Cmd {
				return view.review.reviewCommand(view.reviewEnvironment(), call.arguments)
			},
		},
		{
			Action: keys.Action{Name: "merge", Command: "merge", Arguments: "[merge | squash | rebase]", Description: "merge the pull request after a y/N; `merge`, `squash` or `rebase` picks the method, otherwise the first the repository allows"},
			level:  levelPullRequest, guard: writeMerge, fresh: freshHead,
			check: checkMergeArguments,
			run: func(view *View, call invocation) tea.Cmd {
				return view.merge.command(call.arguments, view.reviewEnvironment())
			},
		},
		{
			Action: keys.Action{Name: "discard-review", Command: "discard-review", Description: "delete your pending review and its draft comments, after a y/N"},
			level:  levelPullRequest, guard: writeDiscard, fresh: freshTarget,
			run: func(view *View, _ invocation) tea.Cmd { return view.discardReview() },
		},
		{
			Action: keys.Action{Name: "edit-pull-request", Command: "edit-pull-request", Description: "edit the title and body in $EDITOR, then confirm with y/N"},
			level:  levelPullRequest, guard: writePullRequest, fresh: freshTarget,
			run: func(view *View, _ invocation) tea.Cmd { return view.editPullRequest() },
		},
		{
			Action: keys.Action{Name: "ready", Command: "ready", Description: "mark the pull request ready for review, after a y/N"},
			level:  levelPullRequest, guard: writeDraftState, fresh: freshTarget,
			run: func(view *View, _ invocation) tea.Cmd { return view.changeDraftState(false) },
		},
		{
			Action: keys.Action{Name: "draft", Command: "draft", Description: "convert the pull request back to a draft, after a y/N"},
			level:  levelPullRequest, guard: writeDraftState, fresh: freshTarget,
			run: func(view *View, _ invocation) tea.Cmd { return view.changeDraftState(true) },
		},
		{
			Action: keys.Action{Name: "add-label", Command: "add-label", Arguments: "[name]", Description: "add a label to the pull request, after a y/N: `:add-label <name>` names it, `:add-label` alone picks from the repository's labels"},
			level:  levelPullRequest, guard: writeLabel,
			run: func(view *View, call invocation) tea.Cmd { return view.addLabel(call.arguments) },
		},
		{
			Action: keys.Action{Name: "note", Command: "note", Description: "write a private note on this pull request in $EDITOR; it stays on this computer and is shown on the Overview"},
			level:  levelPullRequest, guard: useNote,
			run: func(view *View, _ invocation) tea.Cmd { return view.editNote() },
		},
		{
			Action: keys.Action{Name: "note-delete", Command: "note-delete", Description: "delete this pull request's private note, after a y/N"},
			level:  levelPullRequest, guard: useNote,
			run: func(view *View, _ invocation) tea.Cmd { return view.deleteNote() },
		},
		{
			Action:   keys.Action{Name: "commits", Command: "commits", Description: "filter pull request commits and open one read-only with enter. :q returns to the full pull request"},
			inCommit: true,
			level:    levelPullRequest,
			run:      func(view *View, _ invocation) tea.Cmd { return view.commitsCommand() },
		},
		{
			Action:        keys.Action{Name: "checks", Command: "checks", Description: "list the head commit's checks, failing first; enter opens the selected check in the browser"},
			level:         levelPullRequest,
			pluginsMayRun: true,
			run:           func(view *View, _ invocation) tea.Cmd { return view.checksCommand() },
		},
		{
			Action:        keys.Action{Name: "copy-filename", Command: "copy-filename", Description: "copy the selected file's path to the clipboard"},
			inCommit:      true,
			level:         levelFile,
			pluginsMayRun: true,
			run:           func(view *View, _ invocation) tea.Cmd { return view.copyFilename() },
		},
		{
			Action:        keys.Action{Name: "copy-url", Command: "copy-url", Description: "copy the pull request's URL to the clipboard"},
			level:         levelPullRequest,
			pluginsMayRun: true,
			run:           func(view *View, _ invocation) tea.Cmd { return view.copyURL() },
		},
	}
}

// actions lists the keys.Action of every entry, in the namespace of the
// global ones (keys.Global.Actions).
func (workspaceBindings *bindings) actions() []keys.Action {
	var actions []keys.Action
	for _, candidate := range workspaceBindings.entries() {
		actions = append(actions, candidate.Action)
	}
	return actions
}

// invoke runs an entry for a key or a command. The steps and their order are
// the ones every write used to repeat by hand; see actionEntry.
func (view *View) invoke(chosen actionEntry, call invocation) tea.Cmd {
	if chosen.check != nil {
		if refusal := chosen.check(call.arguments); refusal != nil {
			return refusal
		}
	}
	commentIdentifier := call.target.comment.identifier
	guard := chosen.guard
	if chosen.overviewGuard != writeNone && ((commentIdentifier == "" && onOverview(view)) || (commentIdentifier != "" && call.target.comment.kind != commentReview)) {
		guard = chosen.overviewGuard
	}
	if guard != writeNone {
		if notice := view.guardState().ready(guard); notice != nil {
			return notice
		}
	}
	if chosen.commentPickerTitle != "" && commentIdentifier == "" && onOverview(view) {
		if guard != writeNone {
			if notice := view.guardState().busy(guard); notice != nil {
				return notice
			}
		}
		view.openCommentTargetPicker(chosen, call)
		return nil
	}
	if chosen.diffVisible && commentIdentifier == "" {
		if hidden := view.diffHidden(chosen.words, chosen.level); hidden != nil {
			return hidden
		}
	}
	if chosen.level.resolved() {
		resolved, refusal := view.resolveTarget(request{level: chosen.level, words: chosen.words, rule: chosen.rule, commentIdentifier: commentIdentifier})
		if refusal != nil {
			return refusal
		}
		call.target = resolved
	}
	if guard != writeNone {
		if busy := view.guardState().busy(guard); busy != nil {
			return busy
		}
	}
	return chosen.run(view, call)
}

// entryNamed returns the entry with the given action name.
func (view *View) entryNamed(name string) actionEntry {
	for _, candidate := range view.entries() {
		if candidate.Name == name {
			return candidate
		}
	}
	panic("workspace: no action named " + name)
}

// keyEntry returns the entry a key press reaches, if any.
func (view *View) keyEntry(message keys.Message) (actionEntry, bool) {
	for _, candidate := range view.entries() {
		if candidate.run == nil || candidate.Binding == nil || !key.Matches(message, *candidate.Binding) {
			continue
		}
		if candidate.applies == nil || candidate.applies(view) {
			return candidate, true
		}
	}
	return actionEntry{}, false
}

// commandEntry returns the entry that has the command, if any.
func (view *View) commandEntry(name string) (actionEntry, bool) {
	if name == "" { // most entries have no command
		return actionEntry{}, false
	}
	for _, candidate := range view.entries() {
		if candidate.Command == name {
			return candidate, true
		}
	}
	return actionEntry{}, false
}

// CommandNames implements userinterface.CommandLister: the commands this view
// takes, its plugins' included, from the entries Command looks them up in.
func (view *View) CommandNames() []string {
	var names []string
	for _, candidate := range view.entries() {
		if candidate.Command != "" {
			names = append(names, candidate.Command)
		}
	}
	return names
}

// Commands lists the command names of the workspace, for the shell to tell a
// command another view owns from a word that is no command at all.
func Commands() []string {
	workspaceBindings := defaultBindings()
	var names []string
	for _, candidate := range workspaceBindings.entries() {
		if candidate.Command != "" {
			names = append(names, candidate.Command)
		}
	}
	return names
}
