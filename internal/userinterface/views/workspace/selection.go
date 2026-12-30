package workspace

import (
	"github.com/MikePors/strigidae/internal/github"
)

// files returns the changed files, or nil before the pull request loads.
func (view *View) files() []github.ChangedFile {
	if view.commit != nil {
		return view.commit.files
	}
	if view.detail == nil {
		return nil
	}
	return view.detail.Files
}

// selection returns a diff file index, or zero for either non-file mode.
// The sidebar cursor can differ when a hidden file was opened explicitly.
func (view *View) selection() int { return max(0, view.current) }

func (view *View) selectedPath() string {
	if selected := view.selection(); selected > 0 && selected <= len(view.files()) {
		return view.files()[selected-1].Path
	}
	return ""
}

func (view *View) selectionChanged() {
	selected := view.selection()
	view.mode = contentOverview
	if view.current == commentsEntry {
		view.mode = contentComments
	} else if selected > 0 {
		view.mode = contentFile
	}
	if selected == 0 || selected > len(view.files()) {
		// The one place a line selection ends when the file leaves the screen,
		// including when a reload drops the file. (Another file or a reloaded
		// diff ends it in the diff component.)
		view.filePane.VisualEnd()
		view.closeComparison()
		return
	}
	file := view.files()[selected-1]
	if file.Path != view.paneFile.Path {
		// The comparison stood in for the diff of the file that was shown. A
		// reload that keeps the same file keeps it.
		view.closeComparison()
	}
	if file != view.paneFile {
		view.paneFile = file
		view.filePane.SetFile(file)
	}
}

// selectEntry shows entry i and puts the cursor on its row, or the nearest
// one when the file is hidden.
func (view *View) selectEntry(i int) {
	previous := view.current
	view.current = i
	view.window.Restore(nearestRow(view.rows, i), view.window.Top(), 0)
	if view.current != previous {
		view.selectionChanged()
	}
	view.layout()
}
