package workspace

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/google/go-cmp/cmp"

	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/options"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/keys"
	"github.com/MikePors/strigidae/internal/userinterface/theme"
)

// markSide selects count lines from line 14 on side and keeps them as a side
// of a comparison: old 14 is a deleted line and new 14 an added one.
func (inliner *inliner) markSide(side github.DiffSide, count int) {
	inliner.test.Helper()
	inliner.moveTo(side, 14)
	inliner.press("V")
	if count > 1 {
		inliner.typeText(strings.Repeat("j", count-1))
	}
	inliner.press("M")
}

func TestMarkingTwoSidesShowsTheirComparison(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 2)
	if inliner.view.CapturesKeys() {
		test.Error("the selection stayed open after M")
	}
	if inliner.view.compareFrom == nil || inliner.view.comparing != nil {
		test.Fatal("the first M should keep side A and show nothing")
	}
	if info := inliner.infoMessages(); len(info) == 0 || !strings.HasPrefix(info[len(info)-1], "A: "+clientPath+":14-15 (old)") {
		test.Errorf("info = %q", info)
	}

	inliner.markSide(github.SideRight, 3)
	if inliner.view.comparing == nil || inliner.view.compareFrom != nil {
		test.Fatal("the second M should open the comparison and forget A")
	}
	out := ansi.Strip(inliner.render())
	if want := "A " + clientPath + ":14-15 (old) → B " + clientPath + ":14-16 (new)"; inliner.view.comparing.title(1000) != want {
		test.Errorf("title = %q, want %q", inliner.view.comparing.title(1000), want)
	}
	for _, want := range []string{"A client.go:14-15 (old) → B client.go:14-16 (new)", "Retry(ctx, 5"} {
		if !strings.Contains(out, want) {
			test.Errorf("render lacks %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, "retryForever") {
		test.Errorf("render lacks the deleted line of A:\n%s", out)
	}

	inliner.press("esc")
	if inliner.view.comparing != nil {
		test.Error("esc did not close the comparison")
	}
	if out := ansi.Strip(inliner.render()); strings.Contains(out, "→ B") {
		test.Errorf("the comparison title is still shown:\n%s", out)
	}
}

func TestIdenticalSidesSaySo(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideRight, 1)
	inliner.messages = nil
	inliner.markSide(github.SideRight, 1)
	info := inliner.infoMessages()
	if diff := cmp.Diff("A and B are the same, ignoring white space at the start and end of lines (esc closes)", info[len(info)-1]); diff != "" {
		test.Errorf("info (-want +got):\n%s", diff)
	}
}

func TestComparisonIgnoresKeysThatWouldChangeTheHiddenDiff(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 1)
	inliner.markSide(github.SideRight, 1)
	inliner.press("V")
	if inliner.view.CapturesKeys() || inliner.view.filePane.VisualActive() {
		test.Error("V reached the diff behind the comparison")
	}
	if inliner.view.comparing == nil {
		test.Error("an ignored key closed the comparison")
	}
}

func TestDiffActionsFromTheFilesPaneAreRefusedWhileComparing(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 1)
	inliner.markSide(github.SideRight, 1)
	inliner.press("h")
	for _, testCase := range []struct{ key, notice string }{
		{"V", "close the comparison (esc) to select lines"},
		{"c", "close the comparison (esc) to comment on it"},
		{"m", "close the comparison (esc) to mark the hunk"},
	} {
		inliner.messages = nil
		inliner.press(testCase.key)
		if diff := cmp.Diff([]string{testCase.notice}, inliner.infoMessages()); diff != "" {
			test.Errorf("%s: info (-want +got):\n%s", testCase.key, diff)
		}
	}
	if inliner.view.filePane.VisualActive() || len(inliner.client.AddedThreads()) != 0 {
		test.Error("an action reached the diff behind the comparison")
	}
	command, handled := inliner.view.Command("resolve", "")
	if !handled {
		test.Fatal(":resolve is not handled")
	}
	inliner.messages = nil
	inliner.run(command)
	if diff := cmp.Diff([]string{"close the comparison (esc) to resolve it"}, inliner.infoMessages()); diff != "" {
		test.Errorf(":resolve info (-want +got):\n%s", diff)
	}
}

func TestHunkKeysFromTheFilesPaneLeaveTheHiddenDiff(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 1)
	inliner.markSide(github.SideRight, 1)
	before, _ := inliner.diffView().Cursor()
	inliner.press("h", "]") // the comparison has one hunk, so it stays too
	if after, _ := inliner.diffView().Cursor(); after != before {
		test.Errorf("the hidden diff's cursor moved from %+v to %+v", before, after)
	}
}

func TestComparisonHasNoHiddenLinesRow(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 2)
	inliner.markSide(github.SideRight, 3)
	if out := ansi.Strip(inliner.render()); strings.Contains(out, "⋯") {
		test.Errorf("the comparison offers lines outside it:\n%s", out)
	}
}

func TestRefreshWorksWhileComparing(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 1)
	inliner.markSide(github.SideRight, 1)
	calls := len(inliner.client.Calls())
	inliner.press("R")
	if len(inliner.client.Calls()) == calls {
		test.Error("R loaded nothing while comparing")
	}
	if inliner.view.comparing == nil {
		test.Error("the reload of the same file closed the comparison")
	}
}

func TestOptionsReachTheComparison(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 2)
	inliner.markSide(github.SideRight, 3)
	before := ansi.Strip(inliner.render())
	inliner.send(userinterface.OptionsMessage{Values: options.Values{}.With(options.RelativeNumber, true)})
	if ansi.Strip(inliner.render()) == before {
		test.Error("relativenumber did not change the comparison")
	}
	pane := func() string { return inliner.view.comparing.pane.Render(60, 10) }
	dark := pane()
	inliner.send(userinterface.ThemeMessage{Theme: theme.New(false)})
	if pane() == dark {
		test.Error("the theme did not change the comparison")
	}
}

func TestChangingFileClosesTheComparison(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 1)
	inliner.markSide(github.SideRight, 1)
	inliner.press("}")
	if inliner.view.comparing != nil {
		test.Error("the comparison stayed after another file was selected")
	}
}

func TestCompareResetForgetsSideA(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 1)
	command, handled := inliner.view.Command("compare-reset", "")
	if !handled {
		test.Fatal("compare-reset is not handled")
	}
	inliner.run(command)
	if inliner.view.compareFrom != nil {
		test.Error("side A was kept")
	}
}

func TestOnlyMInASelectionKeepsASide(test *testing.T) {
	inliner := newInliner(test)
	inliner.moveTo(github.SideRight, 14)
	inliner.press("M") // M means nothing outside a selection
	inliner.press("V")
	inliner.press("m") // m is the hunk-reviewed toggle, not a compare key
	if inliner.view.compareFrom != nil {
		test.Error("a key other than M in a selection kept a side")
	}
}

func TestRemappedKeysReachTheComparison(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 2)
	inliner.markSide(github.SideRight, 3)
	global := keys.DefaultGlobal()
	if err := global.Override("down", []string{"w"}); err != nil {
		test.Fatal(err)
	}
	inliner.send(userinterface.KeysMessage{Global: global})
	before, _ := inliner.view.comparing.pane.diffView.Cursor()
	inliner.press("w")
	if after, _ := inliner.view.comparing.pane.diffView.Cursor(); after == before {
		test.Error("the remapped down key did not move through the comparison")
	}
}

func TestEscFromTheFilesPaneClosesTheComparisonAfterItsSearch(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 1)
	inliner.markSide(github.SideRight, 1)
	inliner.press("h")
	inliner.press("/")
	inliner.searchFor("client", userinterface.PromptSubmitted) // the file already shown
	if !inliner.view.search.Active() || inliner.view.comparing == nil {
		test.Fatal("no Files search to clear, or the search changed file")
	}
	inliner.press("esc")
	if inliner.view.search.Active() || inliner.view.comparing == nil {
		test.Fatalf("the first esc should clear the Files search and keep the comparison: search %v, comparing %v", inliner.view.search.Active(), inliner.view.comparing != nil)
	}
	inliner.press("esc")
	if inliner.view.comparing != nil {
		test.Error("esc from the Files pane did not close the comparison")
	}
}

func TestTitleShortensPathsToKeepBothSides(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 2)
	inliner.markSide(github.SideRight, 3)
	if got, want := inliner.view.comparing.title(50), "A client.go:14-15 (old) → B client.go:14-16 (new)"; got != want {
		test.Errorf("title = %q, want %q", got, want)
	}
}

func TestTooLargeComparisonKeepsSideA(test *testing.T) {
	inliner := newInliner(test)
	// A side so long that comparing it with even three lines is refused.
	tooLong := make([]string, 1_100_000)
	for i := range tooLong {
		tooLong[i] = "x"
	}
	inliner.view.compareFrom = &compareSide{path: "long.go", side: github.SideRight, start: 1, end: len(tooLong), lines: tooLong}
	inliner.markSide(github.SideRight, 3)
	if inliner.view.comparing != nil {
		test.Fatal("a comparison that is too large was shown")
	}
	if inliner.view.compareFrom == nil {
		test.Fatal("the refused comparison forgot side A")
	}
	info := inliner.infoMessages()
	if last := info[len(info)-1]; !strings.Contains(last, "too large") || !strings.Contains(last, "A is still kept") {
		test.Errorf("info = %q", last)
	}
}

func TestComparisonNumbersItsLinesAsTheFilesDo(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 2)
	inliner.markSide(github.SideRight, 3)
	out := ansi.Strip(inliner.render())
	for _, want := range []string{"@@ -14,2 +14,3 @@", "14  14"} {
		if !strings.Contains(out, want) {
			test.Errorf("render lacks %q:\n%s", want, out)
		}
	}
}

func TestKeptSideAIsShownUntilItIsUsedOrForgotten(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 2)
	want := "A kept: " + "client.go:14-15 (old)"
	if title := inliner.view.rightTitle(200); !strings.HasSuffix(title, "  ·  "+want) {
		test.Errorf("title = %q, want it to end with the kept side", title)
	}
	if title := inliner.view.rightTitle(10); strings.Contains(title, "A kept") {
		test.Errorf("title = %q: the marker must be left out where it does not fit", title)
	}

	inliner.messages = nil
	inliner.moveTo(github.SideRight, 14)
	inliner.press("V")
	if info := inliner.infoMessages(); len(info) == 0 || !strings.Contains(info[len(info)-1], "M compare with B ("+want+")") {
		test.Errorf("the selection hint does not name A: %q", info)
	}
	inliner.press("esc")

	inliner.press("M") // not in a selection: does nothing
	inliner.markSide(github.SideRight, 3)
	if title := inliner.view.rightTitle(200); strings.Contains(title, "A kept") {
		test.Errorf("title = %q after A was used", title)
	}

	inliner.markSide(github.SideLeft, 1)
	inliner.press("esc")
	command, _ := inliner.view.Command("compare-reset", "")
	inliner.run(command)
	if title := inliner.view.rightTitle(200); strings.Contains(title, "A kept") {
		test.Errorf("title = %q after :compare-reset", title)
	}
}

func TestActionKeysWithFocusOnTheComparisonSayWhyTheyDoNothing(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 1)
	inliner.markSide(github.SideRight, 1)
	for _, testCase := range []struct{ key, notice string }{
		{"V", "close the comparison (esc) to select lines"},
		{"c", "close the comparison (esc) to comment on it"},
		{"m", "close the comparison (esc) to mark the hunk"},
		{"/", "close the comparison (esc) to search the diff"},
		{"n", "close the comparison (esc) to search the diff"},
		{"N", "close the comparison (esc) to search the diff"},
	} {
		inliner.messages = nil
		inliner.press(testCase.key)
		if diff := cmp.Diff([]string{testCase.notice}, inliner.infoMessages()); diff != "" {
			test.Errorf("%s: info (-want +got):\n%s", testCase.key, diff)
		}
	}
	if inliner.view.comparing == nil || inliner.view.filePane.VisualActive() || inliner.view.search.Active() {
		test.Error("a key reached what the comparison covers")
	}
}

func TestSelectingUpwardsKeepsTheSameText(test *testing.T) {
	inliner := newInliner(test)
	inliner.moveTo(github.SideRight, 16)
	inliner.press("V")
	inliner.typeText("kk")
	inliner.press("M")
	upward := inliner.view.compareFrom
	if upward == nil {
		test.Fatal("no side A after an upward selection")
	}
	inliner.moveTo(github.SideRight, 14)
	inliner.press("V")
	inliner.typeText("jj")
	inliner.press("M")
	if diff := cmp.Diff(upward.lines, inliner.view.comparing.to.lines); diff != "" {
		test.Errorf("the upward and downward selections of the same lines differ (-up +down):\n%s", diff)
	}
}

func TestResizeReachesTheComparison(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 2)
	inliner.markSide(github.SideRight, 3)
	_, before := inliner.view.comparing.pane.diffView.Size()
	inliner.send(tea.WindowSizeMsg{Width: 100, Height: 12})
	if _, after := inliner.view.comparing.pane.diffView.Size(); after == before || after > 12 {
		test.Errorf("the comparison's height was %d and is %d after a resize to 12 rows", before, after)
	}
}

func TestResetClosesAnOpenComparison(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 1)
	inliner.markSide(github.SideRight, 1)
	command, _ := inliner.view.Command("compare-reset", "")
	inliner.messages = nil
	inliner.run(command)
	if inliner.view.comparing != nil {
		test.Error(":compare-reset left the comparison open")
	}
	if diff := cmp.Diff([]string{"comparison cleared"}, inliner.infoMessages()); diff != "" {
		test.Errorf("info (-want +got):\n%s", diff)
	}
	command, _ = inliner.view.Command("compare-reset", "")
	inliner.messages = nil
	inliner.run(command)
	if diff := cmp.Diff([]string{"nothing to forget: no side A is kept"}, inliner.infoMessages()); diff != "" {
		test.Errorf("info with nothing kept (-want +got):\n%s", diff)
	}
}

func TestShowingOverviewClosesTheComparison(test *testing.T) {
	inliner := newInliner(test)
	inliner.markSide(github.SideLeft, 1)
	inliner.markSide(github.SideRight, 1)
	inliner.press("h", "g g")
	if inliner.view.comparing != nil {
		test.Error("the comparison stayed over the Overview")
	}
	if out := ansi.Strip(inliner.render()); strings.Contains(out, "→ B") {
		test.Errorf("the comparison is still drawn:\n%s", out)
	}
}

func TestShortenedTitlesTellSameNamedFilesApart(test *testing.T) {
	for _, testCase := range []struct{ from, to, wantFrom, wantTo string }{
		{"internal/a/client_test.go", "internal/b/client_test.go", "a/client_test.go", "b/client_test.go"},
		{"a.go", "b.go", "a.go", "b.go"},
		{"x/client.go", "x/client.go", "client.go", "client.go"},
		{"one/server.go", "two/client.go", "server.go", "client.go"},
		{"a/x/z.go", "b/x/z.go", "a/x/z.go", "b/x/z.go"},
	} {
		gotFrom, gotTo := shortenedPaths(testCase.from, testCase.to)
		if gotFrom != testCase.wantFrom || gotTo != testCase.wantTo {
			test.Errorf("shortenedPaths(%q, %q) = %q, %q; want %q, %q", testCase.from, testCase.to, gotFrom, gotTo, testCase.wantFrom, testCase.wantTo)
		}
	}
}
