package workspace

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/MikePors/strigidae/internal/diff"
	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/keys"
	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
)

// Comparing two parts of a pull request: `M` during a `V` selection keeps the
// selected lines as side A, and on the next selection as side B, which swaps
// the diff pane for the difference from A to B until esc. It answers "did this
// code change when it moved?" without leaving strig.

// compareSide is the lines kept as one side of a comparison.
type compareSide struct {
	path       string
	side       github.DiffSide
	start, end int
	lines      []string
}

// label names the side as path:first-last and the side its line numbers are
// on, for the status line and the title.
func (side compareSide) label() string { return side.labelFor(side.path) }

// labelFor is label with shownPath in place of the side's path.
func (side compareSide) labelFor(shownPath string) string {
	lines := fmt.Sprintf("%s:%d", terminaltext.Clean(shownPath), side.start)
	if side.start != side.end {
		lines += fmt.Sprintf("-%d", side.end)
	}
	if side.side == github.SideLeft {
		return lines + " (old)"
	}
	return lines + " (new)"
}

// comparison is the difference from one side to another, shown in place of the
// file's diff.
type comparison struct {
	pane     *diffPane
	from, to compareSide
}

// title names both sides in at most width cells when it can: with whole paths,
// else with as few of the paths' last elements as tell the two files apart, so
// B's label is not the part cut off.
func (comparison *comparison) title(width int) string {
	from, to := comparison.from, comparison.to
	full := "A " + from.label() + " → B " + to.label()
	if ansi.StringWidth(full) <= width {
		return full
	}
	fromPath, toPath := shortenedPaths(from.path, to.path)
	return "A " + from.labelFor(fromPath) + " → B " + to.labelFor(toPath)
}

// shortenedPaths cuts two paths to their last elements: one each when that
// tells them apart (or they are the same file), else as many as it takes.
func shortenedPaths(first, second string) (string, string) {
	if first == second {
		return path.Base(first), path.Base(second)
	}
	firstElements, secondElements := strings.Split(first, "/"), strings.Split(second, "/")
	for count := 1; count < max(len(firstElements), len(secondElements)); count++ {
		shortFirst, shortSecond := lastElements(firstElements, count), lastElements(secondElements, count)
		if shortFirst != shortSecond {
			return shortFirst, shortSecond
		}
	}
	return first, second
}

// lastElements joins the last count elements of a path.
func lastElements(elements []string, count int) string {
	return strings.Join(elements[max(0, len(elements)-count):], "/")
}

// keptSideMarker says, when a side A is kept and none is on screen, which one,
// or is empty.
func (view *View) keptSideMarker() string {
	if view.compareFrom == nil {
		return ""
	}
	return "A kept: " + view.compareFrom.labelFor(path.Base(view.compareFrom.path))
}

// markCompareSide keeps the selection as side A, or, with A already kept, as
// side B, and shows the comparison.
func (view *View) markCompareSide() tea.Cmd {
	selected, ok := view.filePane.SelectedText()
	if !ok {
		return userinterface.Info("can't compare these lines")
	}
	view.filePane.VisualEnd()
	side := compareSide{path: selected.Path, side: selected.Side, start: selected.Start, end: selected.End, lines: selected.Lines}
	if view.compareFrom == nil {
		view.compareFrom = &side
		return userinterface.Info("A: " + side.label() + ". Select the lines to compare it with and press M (:compare-reset forgets A)")
	}
	command, opened := view.openComparison(*view.compareFrom, side)
	if opened {
		view.compareFrom = nil
	}
	return command
}

// openComparison shows the difference from one side to another. A refused
// comparison leaves the kept side A alone, so a smaller B can be tried.
func (view *View) openComparison(from, to compareSide) (command tea.Cmd, opened bool) {
	// Moved code is often indented differently, so leading and trailing white
	// space does not count as a difference.
	result, err := diff.Compare(
		diff.Text{Path: from.path, FirstLine: from.start, Lines: from.lines},
		diff.Text{Path: to.path, FirstLine: to.start, Lines: to.lines},
		true,
	)
	if err != nil {
		if errors.Is(err, diff.ErrCompareTooLarge) {
			return userinterface.Info("can't compare: " + err.Error() + "; A is still kept, select fewer lines and press M"), false
		}
		return userinterface.Info("can't compare those lines"), false
	}
	pane := newDiffPane(view.theme, view.now, view.wrap)
	view.comparing = &comparison{pane: pane, from: from, to: to}
	view.configureComparison()
	pane.diffView.SetFile(result.File)
	pane.SetSize(view.paneWidth, view.paneHeight)
	view.focus = paneRight
	if result.Identical {
		return userinterface.Info("A and B are the same, ignoring white space at the start and end of lines (esc closes)"), true
	}
	return userinterface.Info("-- COMPARE -- A→B, white space at the start and end of lines ignored; esc closes"), true
}

// configureComparison gives an open comparison the workspace's theme, keys
// and options, when it opens and whenever they change.
func (view *View) configureComparison() {
	if view.comparing == nil {
		return
	}
	pane := view.comparing.pane
	pane.SetTheme(view.theme)
	pane.SetGlobalKeys(view.globalKeys)
	pane.SetWrap(view.wrap)
	pane.SetRelativeNumber(view.options.RelativeNumber())
	pane.SetJavaTextBlocks(view.options.JavaTextBlocks())
	pane.SetHighlightSearch(view.options.HighlightSearch())
}

// closeComparison shows the file's own diff again.
func (view *View) closeComparison() { view.comparing = nil }

// comparisonKey handles a key while a comparison is on screen. With focus on
// it, movement keys move through it; esc closes it from either pane (after
// clearing a Files search), and the hunk and thread keys reach it from either
// pane. Keys that change file or focus, refresh or
// open the browser are left to the workspace (handled is false); any other
// key with focus on the comparison does nothing, since the diff it would act
// on is out of sight, except the workspace's actions, which are left to the
// workspace, and searching, which is refused. An action that needs the diff is
// refused by diffHidden with a notice, whichever pane has focus.
func (view *View) comparisonKey(message keys.Message) (command tea.Cmd, handled bool) {
	switch {
	case view.diffNavigation(message):
		return view.comparing.pane.Update(message), true
	case key.Matches(message, view.globalKeys.Cancel) && (view.focus == paneRight || !view.search.Active()):
		// From the Files pane esc clears a search there first.
		view.closeComparison()
		return nil, true
	case view.focus != paneRight:
		return nil, false
	case key.Matches(message, view.bind.PaneLeft, view.bind.NextFile, view.bind.PreviousFile, view.bind.FilePicker, view.globalKeys.Refresh, view.globalKeys.Open):
		return nil, false
	case key.Matches(message, view.globalKeys.Search, view.globalKeys.NextMatch, view.globalKeys.PreviousMatch):
		// The search would look through the diff behind the comparison.
		return userinterface.Info("close the comparison (esc) to search the diff"), true
	}
	if _, isAction := view.keyEntry(message); isAction {
		return nil, false
	}
	return view.comparing.pane.Update(message), true
}

// compareHelp is what a comparison on screen reacts to.
func (view *View) compareHelp() [][]key.Binding {
	out := [][]key.Binding{{view.globalKeys.Cancel, view.bind.PaneLeft, view.bind.NextFile, view.bind.PreviousFile, view.bind.FilePicker, view.globalKeys.Refresh, view.globalKeys.Open}}
	return append(out, view.comparing.pane.FullHelp()...)
}

// resetCompare forgets side A and closes any comparison.
func (view *View) resetCompare() tea.Cmd {
	if view.compareFrom == nil && view.comparing == nil {
		return userinterface.Info("nothing to forget: no side A is kept")
	}
	view.compareFrom = nil
	view.closeComparison()
	return userinterface.Info("comparison cleared")
}
