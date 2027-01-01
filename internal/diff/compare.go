package diff

import (
	"errors"
	"strings"
)

// maxCompareCells bounds the work Compare does: the product of the two line
// counts left after the lines they share at both ends are set aside.
const maxCompareCells = 4_000_000

// ErrCompareTooLarge is returned by Compare when the two texts differ in too
// many lines to compare quickly.
var ErrCompareTooLarge = errors.New("the two selections are too large to compare")

// Text is one side of a comparison: some lines and where they sit in their
// file.
type Text struct {
	// Path is the file the lines come from.
	Path string
	// FirstLine is the number the first of Lines has in that file, so the
	// comparison numbers its lines as the file does.
	FirstLine int
	Lines     []string
}

// Comparison is the difference between two pieces of text that are not the two
// sides of one file, such as a block of tests that moved from one file to
// another.
type Comparison struct {
	// File holds one hunk from the first text to the second. Lines the two have
	// in common are context, lines only the first has are deletions and lines
	// only the second has are additions. It has no hunk when both are empty.
	File *File
	// Identical is true when every line matches, so the hunk has context only.
	Identical bool
}

// Compare diffs the lines of before against the lines of after. With
// ignoreIndentation, lines that differ only in the white space at their start
// or end count as equal (and are shown as the line from after).
//
// The result is a File named after, so that language colours follow the second
// text, with status Added because nothing lies outside its hunk. Its old line
// numbers are before's lines in their file and its new ones after's. It is the
// longest-common-subsequence diff, with every line shown: a comparison has no
// unchanged lines to leave out.
func Compare(beforeText, afterText Text, ignoreIndentation bool) (Comparison, error) {
	before, after := beforeText.Lines, afterText.Lines
	keyOf := func(line string) string {
		if ignoreIndentation {
			return strings.TrimSpace(line)
		}
		return line
	}
	beforeKeys, afterKeys := keys(before, keyOf), keys(after, keyOf)

	start := 0
	for start < len(before) && start < len(after) && beforeKeys[start] == afterKeys[start] {
		start++
	}
	beforeEnd, afterEnd := len(before), len(after)
	for beforeEnd > start && afterEnd > start && beforeKeys[beforeEnd-1] == afterKeys[afterEnd-1] {
		beforeEnd--
		afterEnd--
	}
	if (beforeEnd-start+1)*(afterEnd-start+1) > maxCompareCells {
		return Comparison{}, ErrCompareTooLarge
	}

	var lines []Line
	oldNumber, newNumber := beforeText.FirstLine-1, afterText.FirstLine-1
	add := func(kind LineKind, text string) {
		line := Line{Kind: kind, Text: text}
		if kind != Add {
			oldNumber++
			line.Old = oldNumber
		}
		if kind != Delete {
			newNumber++
			line.New = newNumber
		}
		lines = append(lines, line)
	}
	for i := range start {
		add(Context, after[i])
	}
	identical := true
	walkCommon(beforeKeys[start:beforeEnd], afterKeys[start:afterEnd], func(step int, index int) {
		switch step {
		case stepSame:
			add(Context, after[start+index])
		case stepDelete:
			identical = false
			add(Delete, before[start+index])
		case stepAdd:
			identical = false
			add(Add, after[start+index])
		}
	})
	for i := beforeEnd; i < len(before); i++ {
		add(Context, after[afterEnd+i-beforeEnd])
	}

	// Added: like an added file's diff, the hunk holds all there is, so a
	// viewer has no unchanged lines outside it to offer.
	file := &File{OldPath: beforeText.Path, NewPath: afterText.Path, Status: Added}
	if len(lines) > 0 {
		file.Hunks = []Hunk{{
			OldStart: beforeText.FirstLine, OldLines: oldNumber - (beforeText.FirstLine - 1),
			NewStart: afterText.FirstLine, NewLines: newNumber - (afterText.FirstLine - 1),
			Lines: lines,
		}}
	}
	return Comparison{File: file, Identical: identical}, nil
}

func keys(lines []string, keyOf func(string) string) []string {
	keyed := make([]string, len(lines))
	for i, line := range lines {
		keyed[i] = keyOf(line)
	}
	return keyed
}

// The steps of a walk: the line is in both texts, only in the first (index into
// the first) or only in the second (index into the second); for stepSame the
// index is into the second text.
const (
	stepSame = iota
	stepDelete
	stepAdd
)

// walkCommon reports, in order, how to get from before to after.
func walkCommon(before, after []string, report func(step, index int)) {
	// lengths[i][j] is the length of the longest common subsequence of
	// before[i:] and after[j:].
	lengths := make([][]int32, len(before)+1)
	for i := range lengths {
		lengths[i] = make([]int32, len(after)+1)
	}
	for i := len(before) - 1; i >= 0; i-- {
		for j := len(after) - 1; j >= 0; j-- {
			if before[i] == after[j] {
				lengths[i][j] = lengths[i+1][j+1] + 1
			} else {
				lengths[i][j] = max(lengths[i+1][j], lengths[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(before) && j < len(after) {
		switch {
		case before[i] == after[j]:
			report(stepSame, j)
			i++
			j++
		case lengths[i+1][j] >= lengths[i][j+1]:
			report(stepDelete, i)
			i++
		default:
			report(stepAdd, j)
			j++
		}
	}
	for ; i < len(before); i++ {
		report(stepDelete, i)
	}
	for ; j < len(after); j++ {
		report(stepAdd, j)
	}
}
