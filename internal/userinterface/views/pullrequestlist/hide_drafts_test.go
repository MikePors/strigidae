package pullrequestlist

import (
	"strings"
	"testing"

	"github.com/MikePors/strigidae/internal/config"
	"github.com/MikePors/strigidae/internal/github"
)

func toggleDrafts(test *testing.T, view *View) {
	test.Helper()
	command, handled := view.Command("hide-drafts", "")
	if !handled {
		test.Fatal("hide-drafts not handled")
	}
	settle(view, command)
}

func TestHideDraftsAuthorRefresh(test *testing.T) {
	rows := makePullRequests(30)
	for i := range rows {
		rows[i].Draft = i%2 == 0
	}
	client := fakeWith(makePullRequests(listCap + 1))
	client.SetSearchResults(aliceQuery, rows)
	view := tabbedWith(test, client, config.Tab{Name: "Alice", User: "alice"})
	settle(view, press(view, "l"))
	toggleDrafts(test, view)
	press(view, "G")
	deliver(test, view, view.reload(view.active))
	if got := selectedNumber(view); got != 1 {
		test.Fatalf("after refresh selected #%d, want #1", got)
	}
}

func TestHideDraftsSkipsDraftOnlyPage(test *testing.T) {
	rows := makePullRequests(listCap + github.DefaultPageSize + 1)
	for i := listCap; i < len(rows)-1; i++ {
		rows[i].Draft = true
	}
	view := loadedView(test, fakeWith(rows), nil)
	toggleDrafts(test, view)
	settle(view, press(view, "G"))
	numbers := drawnNumbers(view)
	if got := numbers[len(numbers)-1]; got != 1 {
		test.Fatalf("last visible PR #%d, want #1", got)
	}
}

func TestHideDraftsPerTabAndEmptyState(test *testing.T) {
	rows := makePullRequests(2)
	for i := range rows {
		rows[i].Draft = true
	}
	view := tabbedWith(test, fakeWith(rows), config.Tab{Name: "Alice", User: "alice"})
	toggleDrafts(test, view)
	if _, ok := view.current().selected(); ok || !strings.Contains(view.Render(100, 12), ":hide-drafts") {
		test.Fatal("expected empty list with instructions to restore drafts")
	}
	press(view, "l")
	if len(drawnNumbers(view)) != 2 {
		test.Fatal("author tab should still show both drafts")
	}
	press(view, "h")
	if len(drawnNumbers(view)) != 0 {
		test.Fatal("first tab should still hide drafts")
	}
	toggleDrafts(test, view)
	if len(drawnNumbers(view)) != 2 {
		test.Fatal("drafts were not restored")
	}
}

func TestHideDraftsUpdatesSearchMatches(test *testing.T) {
	rows := searchRows()
	rows[1].Draft = true
	view := loadedView(test, fakeWith(rows), nil)
	typeSearch(view, "fix")
	for _, want := range [][]bool{{false, false, true, false, true}, {false, true, false, true, false, true}} {
		toggleDrafts(test, view)
		for i, marked := range want {
			if view.current().search.Marked(i) != marked {
				test.Errorf("row %d (#%d) has wrong search mark, want %t", i, view.current().pullRequests[i].Number, marked)
			}
		}
	}
}

func TestHideDraftsSortedPaging(test *testing.T) {
	rows := makePullRequests(listCap + 2*github.DefaultPageSize + 1)
	for i := listCap; i < listCap+github.DefaultPageSize; i++ {
		rows[i].Draft = true
	}
	view := loadedView(test, fakeWith(rows), nil)
	toggleDrafts(test, view)
	sortBy(test, view, "number")
	if bar := view.tabBar(64); !strings.Contains(bar, "drafts hidden") {
		test.Errorf("missing filter in narrow bar %q", bar)
	}
	if bar := view.tabBar(120); !strings.Contains(bar, "drafts hidden") || !strings.Contains(bar, "number") {
		test.Errorf("missing filter or sort in wide bar %q", bar)
	}
	settle(view, press(view, "G"))
	// Skip the draft page, then stop when the next page lands above the cursor.
	if got := len(view.current().loaded); got != len(rows)-1 {
		test.Errorf("loaded %d rows, want %d", got, len(rows)-1)
	}
}
