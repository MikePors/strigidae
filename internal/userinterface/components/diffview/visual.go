package diffview

import (
	"errors"
	"slices"

	"github.com/MikePors/strigidae/internal/diff"
	"github.com/MikePors/strigidae/internal/github"
)

// markSelected is the gutter mark of a selected row that is not the cursor row.
const markSelected = "▎"

// Range is the lines of one file a comment is written on. Start and End are
// line numbers on Side (the old file for github.SideLeft, the new file for
// github.SideRight), and are equal for a single line.
type Range struct {
	Path       string
	Side       github.DiffSide
	Start, End int
}

// Why a selection cannot grow: one comment covers one hunk and one side.
var (
	// ErrCrossesHunk is returned when a range would cross into another hunk.
	ErrCrossesHunk = errors.New("a range must stay within one hunk")
	// ErrMixesSides is returned when a range would mix added and deleted lines.
	ErrMixesSides = errors.New("a range must stay on one side: it cannot mix added and deleted lines")

	errNoLines = errors.New("a range needs at least one diff line")
)

// VisualActive reports whether a line selection is in progress.
func (model *Model) VisualActive() bool { return model.visual }

// VisualStart begins a line selection at the cursor line. It reports false
// (and starts nothing) when the cursor is not on a diff line.
func (model *Model) VisualStart() bool {
	if _, ok := model.Cursor(); !ok {
		return false
	}
	model.visual, model.visualBaseIndex = true, model.rows[model.window.Cursor()].baseIndex
	return true
}

// VisualEnd leaves the line selection.
func (model *Model) VisualEnd() { model.visual = false }

// VisualMove moves the selection's free end by delta diff lines (negative is
// up), skipping thread rows. It stops before a line that would leave the hunk
// or mix added and deleted lines. When it cannot move at all, it returns why;
// a move that got part of the way is not an error.
func (model *Model) VisualMove(delta int) error {
	if !model.visual {
		return nil
	}
	from := model.window.Cursor()
	row, err := model.furthest(from, delta)
	if row == from {
		return err
	}
	model.window.GotoRow(row)
	return nil
}

// furthest walks up to |delta| diff lines from row in delta's direction and
// returns the last row whose selection from the anchor is valid, with the
// error that stopped the walk (nil when it ran out of lines or got all the
// way).
func (model *Model) furthest(from, delta int) (row int, err error) {
	step := 1
	if delta < 0 {
		step = -1
	}
	row = from
	for range absolute(delta) {
		next := model.nextLineRow(row, step)
		if next < 0 {
			return row, nil
		}
		if _, err := model.rangeOf(model.visualBaseIndex, model.rows[next].baseIndex); err != nil {
			return row, err
		}
		row = next
	}
	return row, nil
}

// nextLineRow returns the closest row after (step 1) or before (step -1) row
// i that is a diff line, or -1.
func (model *Model) nextLineRow(i, step int) int {
	for j := i + step; j >= 0 && j < len(model.rows); j += step {
		if model.rows[j].isLine() {
			return j
		}
	}
	return -1
}

// selection is the range between the selection's anchor and the cursor.
func (model *Model) selection() (Range, bool) {
	baseIndex, ok := model.cursorBase()
	if !ok {
		return Range{}, false
	}
	lineRange, err := model.rangeOf(model.visualBaseIndex, baseIndex)
	return lineRange, err == nil
}

// cursorBase returns the base row the cursor is on, or the one it follows when
// it is on a thread row. ok is false when there are no rows.
func (model *Model) cursorBase() (baseIndex int, ok bool) {
	cursor := model.window.Cursor()
	if cursor >= len(model.rows) {
		return 0, false
	}
	return model.rows[cursor].baseIndex, true
}

// rangeOf is the range between two base rows, or why there is none.
func (model *Model) rangeOf(first, second int) (Range, error) {
	low, high := min(first, second), max(first, second)
	lines, err := model.linesIn(low, high)
	if err != nil {
		return Range{}, err
	}
	return rangeFor(model.file.Path(), lines)
}

// linesIn collects the diff lines of base rows low to high, which must all be in
// one hunk.
func (model *Model) linesIn(low, high int) ([]*diff.Line, error) {
	hunk := model.base[low].hunk
	var lines []*diff.Line
	for _, row := range model.base[low : high+1] {
		if row.hunk != hunk {
			return nil, ErrCrossesHunk
		}
		if row.isLine() {
			lines = append(lines, row.line)
		}
	}
	return lines, nil
}

// rangeFor is the range covering lines (all of one hunk). A range containing a
// deleted line is on the old side, any other on the new side (context lines
// exist on both); added and deleted lines together are on no side.
func rangeFor(path string, lines []*diff.Line) (Range, error) {
	if len(lines) == 0 {
		return Range{}, errNoLines
	}
	isKind := func(kind diff.LineKind) func(*diff.Line) bool {
		return func(line *diff.Line) bool { return line.Kind == kind }
	}
	hasDeletion, hasAdd := slices.ContainsFunc(lines, isKind(diff.Delete)), slices.ContainsFunc(lines, isKind(diff.Add))
	if hasDeletion && hasAdd {
		return Range{}, ErrMixesSides
	}
	first, last := lines[0], lines[len(lines)-1]
	if hasDeletion {
		return Range{Path: path, Side: github.SideLeft, Start: first.Old, End: last.Old}, nil
	}
	return Range{Path: path, Side: github.SideRight, Start: first.New, End: last.New}, nil
}

// Selected is a line selection with the text of its lines.
type Selected struct {
	Range
	// Lines is the text of each selected line, without the diff's leading
	// "+" or "-".
	Lines []string
}

// SelectedText returns the selected lines and their text. ok is false when no
// selection is in progress or it covers no valid range.
func (model *Model) SelectedText() (selected Selected, ok bool) {
	if !model.visual {
		return Selected{}, false
	}
	cursor, ok := model.cursorBase()
	if !ok {
		return Selected{}, false
	}
	low, high := min(model.visualBaseIndex, cursor), max(model.visualBaseIndex, cursor)
	lines, err := model.linesIn(low, high)
	if err != nil {
		return Selected{}, false
	}
	lineRange, err := rangeFor(model.file.Path(), lines)
	if err != nil {
		return Selected{}, false
	}
	selected.Range = lineRange
	for _, line := range lines {
		selected.Lines = append(selected.Lines, line.Text)
	}
	return selected, true
}

// selected reports whether base row baseIndex is inside the selection.
func (model *Model) selected(baseIndex int) bool {
	cursor, ok := model.cursorBase()
	return model.visual && ok && baseIndex >= min(model.visualBaseIndex, cursor) && baseIndex <= max(model.visualBaseIndex, cursor)
}
