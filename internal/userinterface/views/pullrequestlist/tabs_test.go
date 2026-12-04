package pullrequestlist

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/config"
	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/github/fake"
	"github.com/MikePors/strigidae/internal/golden"
	"github.com/MikePors/strigidae/internal/listcache"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/theme"
)

func authored(author string, numbers ...int) []github.PullRequest {
	var pullRequests []github.PullRequest
	for i, number := range numbers {
		pullRequests = append(pullRequests, github.PullRequest{
			Repository: testRepository,
			Number:     number,
			Title:      "By " + author,
			Author:     author,
			State:      github.PullRequestStateOpen,
			URL:        "https://example.test/" + author,
			UpdatedAt:  testNow.Add(-time.Duration(i) * time.Hour),
		})
	}
	return pullRequests
}

func tabbedView(configured ...config.Tab) *View {
	view := New(fake.New(), testRepository, configured, theme.Default(), Options{Now: func() time.Time { return testNow }})
	view.Update(tea.WindowSizeMsg{Width: 80, Height: 13})
	return view
}

func tabbedWith(test *testing.T, client github.Client, configured ...config.Tab) *View {
	test.Helper()
	view := New(client, testRepository, configured, theme.Default(), Options{Now: func() time.Time { return testNow }})
	view.Update(tea.WindowSizeMsg{Width: 80, Height: 13})
	finishList(test, view, view.Init())
	return view
}

func tabNames(view *View) []string {
	var names []string
	for _, current := range view.tabs {
		names = append(names, current.name)
	}
	return names
}

func TestTabsFromConfig(test *testing.T) {
	for _, testCase := range []struct {
		name       string
		configured []config.Tab
		wantNames  []string
		wantQuery  []string
	}{
		{"no tabs", nil, []string{"All"}, []string{""}},
		{"default config", config.Default().Tabs, []string{"All", "Me"}, []string{"", "is:pr is:open repo:acme/widgets author:@me sort:updated-desc"}},
		{
			"configured order and users",
			[]config.Tab{{Name: "Alice", User: "alice"}, {Name: "Bob", User: "bob-b"}, {Name: "No user"}},
			[]string{"All", "Alice", "Bob", "No user"},
			[]string{
				"",
				"is:pr is:open repo:acme/widgets author:alice sort:updated-desc",
				"is:pr is:open repo:acme/widgets author:bob-b sort:updated-desc",
				"is:pr is:open repo:acme/widgets author:@me sort:updated-desc",
			},
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			view := tabbedView(testCase.configured...)
			if diff := cmp.Diff(testCase.wantNames, tabNames(view)); diff != "" {
				test.Errorf("names (-want +got):\n%s", diff)
			}
			var queries []string
			for _, current := range view.tabs {
				queries = append(queries, current.query)
			}
			if diff := cmp.Diff(testCase.wantQuery, queries); diff != "" {
				test.Errorf("queries (-want +got):\n%s", diff)
			}
		})
	}
}

func TestSwitchingTabsWraps(test *testing.T) {
	view := tabbedView(config.Tab{Name: "Alice", User: "alice"}, config.Tab{Name: "Bob", User: "bob"})
	for _, step := range []struct {
		key  string
		want int
	}{{"g t", 1}, {"g t", 2}, {"g t", 0}, {"g T", 2}, {"g T", 1}, {"h", 0}, {"h", 2}, {"l", 0}, {"l", 1}} {
		press(view, step.key)
		if view.active != step.want {
			test.Fatalf("after %q: active = %d, want %d", step.key, view.active, step.want)
		}
	}
}

// Search queries of the tabs used in these tests.
const (
	aliceQuery = "is:pr is:open repo:acme/widgets author:alice sort:updated-desc"
	bobQuery   = "is:pr is:open repo:acme/widgets author:bob sort:updated-desc"
	meQuery    = "is:pr is:open repo:acme/widgets author:@me sort:updated-desc"
)

// searchedQueries lists the searches the client was asked for, in order.
func searchedQueries(calls []fake.Call) []string {
	var queries []string
	for _, call := range calls {
		if call.Method == fake.MethodSearchPullRequests {
			queries = append(queries, call.Query)
		}
	}
	return queries
}

// listCalls counts the client's ListPullRequests calls.
func listCalls(calls []fake.Call) int {
	count := 0
	for _, call := range calls {
		if call.Method == fake.MethodListPullRequests {
			count++
		}
	}
	return count
}

// mixedAuthors is count pull requests, #count down to #1: the even ones by
// bob, the odd ones by alice.
func mixedAuthors(count int) []github.PullRequest {
	pullRequests := makePullRequests(count)
	for i := range pullRequests {
		if pullRequests[i].Number%2 == 0 {
			pullRequests[i].Author = "bob"
		}
	}
	return pullRequests
}

func TestAuthorTabFiltersTheSharedList(test *testing.T) {
	// #3 is in the repository's list but not (yet) in GitHub's search index;
	// its author's login differs in case from the tab's user.
	client := fakeWith(append(authored("bob", 1, 2), authored("Alice", 3)...))
	client.SetSearchResults(aliceQuery, nil)
	view := tabbedWith(test, client, config.Tab{Name: "Alice", User: "alice"}, config.Tab{Name: "Bob", User: "bob"})
	if command := press(view, "g t"); command != nil {
		test.Error("a tab that filters the shared list makes no request of its own")
	}
	if diff := cmp.Diff([]int{3}, drawnNumbers(view)); diff != "" {
		test.Errorf("alice rows (-want +got):\n%s", diff)
	}
	press(view, "g t")
	if diff := cmp.Diff([]int{1, 2}, drawnNumbers(view)); diff != "" {
		test.Errorf("bob rows, in the list's order (-want +got):\n%s", diff)
	}
	if queries := searchedQueries(client.Calls()); len(queries) != 0 {
		test.Errorf("searched %q, want no search", queries)
	}
	if count := listCalls(client.Calls()); count != 1 {
		test.Errorf("listed %d times, want once", count)
	}
	if out := ansi.Strip(view.Render(80, 13)); strings.Contains(out, searchWarning) {
		test.Errorf("a filtered tab shows the search warning:\n%s", out)
	}
}

func TestAuthorTabLoadsUntilTheWholeListIsIn(test *testing.T) {
	client := fakeWith(mixedAuthors(250))
	view := tabbedView(config.Tab{Name: "Alice", User: "alice"})
	view.client = client
	second := deliver(test, view, view.Init())
	if len(view.tabs[0].pullRequests) != github.MaximumPageSize {
		test.Fatalf("All shows %d rows after the first page, want %d", len(view.tabs[0].pullRequests), github.MaximumPageSize)
	}
	if out := ansi.Strip(view.Render(80, 13)); !strings.Contains(out, "#250") {
		test.Errorf("the first page is not drawn while the rest loads:\n%s", out)
	}
	press(view, "g t")
	for _, page := range []tea.Cmd{second, nil} {
		if !view.Loading() || len(view.current().pullRequests) != 0 {
			test.Fatalf("the alice tab shows %d rows before the whole list is in", len(view.current().pullRequests))
		}
		if out := ansi.Strip(view.Render(80, 13)); !strings.Contains(out, "Loading pull requests in acme/widgets...") {
			test.Errorf("loading text missing:\n%s", out)
		}
		if page != nil {
			second = deliver(test, view, page)
		}
	}
	deliver(test, view, second)
	if view.Loading() || len(view.current().pullRequests) != 125 {
		test.Errorf("after the last page: loading %v, %d rows; want 125 loaded", view.Loading(), len(view.current().pullRequests))
	}
	if queries := searchedQueries(client.Calls()); len(queries) != 0 {
		test.Errorf("searched %q, want no search", queries)
	}
}

func TestCappedListMakesAuthorTabsSearch(test *testing.T) {
	client := fakeWith(makePullRequests(listCap + 1))
	client.SetSearchResults(aliceQuery, authored("alice", 21, 22, 23))
	client.SetSearchResults(bobQuery, authored("bob", 31))
	view := tabbedWith(test, client, config.Tab{Name: "Alice", User: "alice"}, config.Tab{Name: "Bob", User: "bob"})
	if count := listCalls(client.Calls()); count != listCap/github.MaximumPageSize {
		test.Errorf("listed %d pages, want %d", count, listCap/github.MaximumPageSize)
	}
	if queries := searchedQueries(client.Calls()); len(queries) != 0 {
		test.Fatalf("searched %q before a tab that searches was shown", queries)
	}

	command := press(view, "g t")
	if command == nil || !view.Loading() {
		test.Fatal("a tab that searches loads when first shown")
	}
	deliver(test, view, command)
	if diff := cmp.Diff([]int{21, 22, 23}, drawnNumbers(view)); diff != "" {
		test.Errorf("alice rows (-want +got):\n%s", diff)
	}
	if out := ansi.Strip(view.Render(80, 13)); !strings.Contains(out, searchWarning) {
		test.Errorf("the search warning is missing:\n%s", out)
	}
	press(view, "g T")
	if out := ansi.Strip(view.Render(80, 13)); strings.Contains(out, searchWarning) {
		test.Errorf("the All tab shows the search warning:\n%s", out)
	}
	if command := press(view, "g t"); command != nil {
		test.Error("switching to a loaded tab must not load")
	}

	// R reloads the shared list once and the search of the tab that was shown,
	// not the one that never was.
	before := len(client.Calls())
	settle(view, press(view, "R"))
	calls := client.Calls()[before:]
	if count := listCalls(calls); count != listCap/github.MaximumPageSize {
		test.Errorf("refresh listed %d pages, want %d", count, listCap/github.MaximumPageSize)
	}
	if diff := cmp.Diff([]string{aliceQuery}, searchedQueries(calls)); diff != "" {
		test.Errorf("refresh searches (-want +got):\n%s", diff)
	}
}

func TestRefreshPastTheCapMakesFilteringTabsSearch(test *testing.T) {
	// Both tabs search once (capped), then filter (the list fits), then the list
	// grows past the cap again.
	client := fakeWith(makePullRequests(listCap + 1))
	client.SetSearchResults(aliceQuery, authored("alice", 21, 22, 23))
	client.SetSearchResults(bobQuery, authored("bob", 31))
	view := tabbedWith(test, client, config.Tab{Name: "Alice", User: "alice"}, config.Tab{Name: "Bob", User: "bob"})
	settle(view, press(view, "g t"))
	settle(view, press(view, "g t"))
	press(view, "g T")
	client.SetPullRequests(testRepository, mixedAuthors(10))
	settle(view, press(view, "R"))
	if diff := cmp.Diff([]int{9, 7, 5, 3, 1}, drawnNumbers(view)); diff != "" {
		test.Fatalf("alice rows once the list fits (-want +got):\n%s", diff)
	}
	client.SetPullRequests(testRepository, makePullRequests(listCap+1))
	before := len(client.Calls())

	settle(view, press(view, "R"))
	if diff := cmp.Diff([]int{21, 22, 23}, drawnNumbers(view)); diff != "" {
		test.Errorf("shown tab's rows after the refresh (-want +got):\n%s", diff)
	}
	if out := ansi.Strip(view.Render(80, 13)); !strings.Contains(out, searchWarning) {
		test.Errorf("the search warning is missing:\n%s", out)
	}
	if diff := cmp.Diff([]string{aliceQuery}, searchedQueries(client.Calls()[before:])); diff != "" {
		test.Errorf("searches after the refresh (-want +got):\n%s", diff)
	}

	command := press(view, "g t")
	if command == nil {
		test.Fatal("a hidden tab that searches again must reload when shown")
	}
	settle(view, command)
	if diff := cmp.Diff([]int{31}, drawnNumbers(view)); diff != "" {
		test.Errorf("bob rows (-want +got):\n%s", diff)
	}
}

func TestMeTab(test *testing.T) {
	for _, testCase := range []struct {
		name       string
		login      string
		wantSearch bool
	}{
		{"unknown login searches", "", true},
		{"known login filters, ignoring case", "ALICE", false},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			client := fakeWith(append(authored("bob", 1), authored("alice", 2)...))
			client.SetSearchResults(meQuery, authored("alice", 2))
			view := New(client, testRepository, config.Default().Tabs, theme.Default(), Options{Now: func() time.Time { return testNow }, Login: testCase.login})
			view.Update(tea.WindowSizeMsg{Width: 80, Height: 13})
			settle(view, view.Init())
			settle(view, press(view, "g t"))
			if diff := cmp.Diff([]int{2}, drawnNumbers(view)); diff != "" {
				test.Errorf("rows (-want +got):\n%s", diff)
			}
			var wantQueries []string
			if testCase.wantSearch {
				wantQueries = []string{meQuery}
			}
			if diff := cmp.Diff(wantQueries, searchedQueries(client.Calls())); diff != "" {
				test.Errorf("searches (-want +got):\n%s", diff)
			}
			if warned := strings.Contains(ansi.Strip(view.Render(80, 13)), searchWarning); warned != testCase.wantSearch {
				test.Errorf("warning shown = %v, want %v", warned, testCase.wantSearch)
			}
		})
	}
}

func TestRefreshLoadsTheSharedListOnce(test *testing.T) {
	client := fakeWith(mixedAuthors(150))
	view := tabbedWith(test, client, config.Tab{Name: "Alice", User: "alice"}, config.Tab{Name: "Bob", User: "bob"})
	press(view, "g t")
	press(view, "j")
	selected := selectedNumber(view)
	before := len(client.Calls())
	settle(view, press(view, "R"))
	calls := client.Calls()[before:]
	if count := listCalls(calls); count != 2 || len(calls) != 2 {
		test.Errorf("refresh made calls %+v, want the list's two pages only", calls)
	}
	if got := selectedNumber(view); got != selected || len(view.current().pullRequests) != 75 {
		test.Errorf("after refresh: %d rows, cursor on #%d; want 75 and #%d", len(view.current().pullRequests), got, selected)
	}
}

func TestSupersededListPagesAreIgnored(test *testing.T) {
	client := fakeWith(mixedAuthors(150))
	view := tabbedWith(test, client, config.Tab{Name: "Alice", User: "alice"})
	first := press(view, "R")
	oldPage := deliver(test, view, first) // asks for page 2 of the first refresh
	if oldPage == nil {
		test.Fatal("the first page should ask for the next")
	}
	second := press(view, "R")
	client.SetPullRequests(testRepository, mixedAuthors(4))
	if next := deliver(test, view, oldPage); next != nil {
		test.Error("a superseded page asked for another")
	}
	if !view.filling {
		test.Error("a superseded page ended the refresh that replaced it")
	}
	settle(view, second)
	if view.filling || len(view.tabs[0].pullRequests) != 4 || len(view.tabs[1].pullRequests) != 2 {
		test.Errorf("after the refresh: filling %v, rows All=%d Alice=%d; want 4 and 2", view.filling, len(view.tabs[0].pullRequests), len(view.tabs[1].pullRequests))
	}
}

func TestCapFallbackEndsWhenTheListFits(test *testing.T) {
	client := fakeWith(makePullRequests(listCap + 1))
	client.SetSearchResults(aliceQuery, authored("alice", 21))
	view := tabbedWith(test, client, config.Tab{Name: "Alice", User: "alice"})
	lateSearch := press(view, "g t")
	client.SetPullRequests(testRepository, mixedAuthors(5))
	settle(view, press(view, "R")) // the refresh's own search answers after the list
	view.Update(lateSearch())
	if diff := cmp.Diff([]int{5, 3, 1}, drawnNumbers(view)); diff != "" {
		test.Errorf("alice rows (-want +got):\n%s", diff)
	}
	if out := ansi.Strip(view.Render(80, 13)); strings.Contains(out, searchWarning) {
		test.Errorf("a filtered tab shows the search warning:\n%s", out)
	}
}

func TestCachedSharedListFillsAuthorTabs(test *testing.T) {
	cache := listcache.New(test.TempDir(), "example.test", "alice", func() time.Time { return testNow })
	key := listcache.Key{Kind: "repository", Repository: testRepository, Limit: github.DefaultPageSize}
	if err := cache.Save(key, append(authored("bob", 1), authored("alice", 2)...), testNow); err != nil {
		test.Fatal(err)
	}
	client := fakeWith(authored("alice", 3))
	view := tabbedView(config.Tab{Name: "Alice", User: "alice"})
	view.client, view.cache = client, cache
	cached, fresh := startupCommands(test, view.Init())
	deliver(test, view, cached)
	if len(view.tabs[0].pullRequests) != 2 {
		test.Errorf("All shows %d cached rows, want 2", len(view.tabs[0].pullRequests))
	}
	press(view, "g t")
	if diff := cmp.Diff([]int{2}, drawnNumbers(view)); diff != "" {
		test.Errorf("cached alice rows (-want +got):\n%s", diff)
	}
	if out := ansi.Strip(view.Render(80, 13)); !strings.Contains(out, "Alice (stale)") {
		test.Errorf("cached rows are not marked stale:\n%s", out)
	}
	if len(client.Calls()) != 0 {
		test.Error("cached rows needed a request")
	}
	deliver(test, view, fresh)
	if diff := cmp.Diff([]int{3}, drawnNumbers(view)); diff != "" || view.current().stale {
		test.Errorf("fresh alice rows, stale %v (-want +got):\n%s", view.current().stale, diff)
	}
}

func TestCachedListAtTheCapMakesAuthorTabsSearch(test *testing.T) {
	cache := listcache.New(test.TempDir(), "example.test", "alice", func() time.Time { return testNow })
	key := listcache.Key{Kind: "repository", Repository: testRepository, Limit: github.DefaultPageSize}
	if err := cache.Save(key, makePullRequests(listCap), testNow); err != nil {
		test.Fatal(err)
	}
	client := fakeWith(mixedAuthors(5))
	client.SetSearchResults(aliceQuery, authored("alice", 21))
	view := tabbedView(config.Tab{Name: "Alice", User: "alice"})
	view.client, view.cache = client, cache
	cached, fresh := startupCommands(test, view.Init())
	deliver(test, view, cached)

	_, search := startupCommands(test, press(view, "g t")) // no cached search for the tab
	deliver(test, view, search)
	if diff := cmp.Diff([]int{21}, drawnNumbers(view)); diff != "" {
		test.Errorf("alice rows from search (-want +got):\n%s", diff)
	}
	if out := ansi.Strip(view.Render(80, 13)); !strings.Contains(out, searchWarning) {
		test.Errorf("the search warning is missing:\n%s", out)
	}

	// The live list fits, so the tab filters it again.
	settle(view, fresh)
	if diff := cmp.Diff([]int{5, 3, 1}, drawnNumbers(view)); diff != "" {
		test.Errorf("alice rows from the live list (-want +got):\n%s", diff)
	}
	if out := ansi.Strip(view.Render(80, 13)); strings.Contains(out, searchWarning) {
		test.Errorf("a filtered tab shows the search warning:\n%s", out)
	}
}

func TestSwitchingBeforeACappedSnapshotStillSearches(test *testing.T) {
	cache := listcache.New(test.TempDir(), "example.test", "alice", func() time.Time { return testNow })
	key := listcache.Key{Kind: "repository", Repository: testRepository, Limit: github.DefaultPageSize}
	if err := cache.Save(key, makePullRequests(listCap), testNow); err != nil {
		test.Fatal(err)
	}
	client := fakeWith(makePullRequests(listCap + 1))
	client.SetSearchResults(aliceQuery, authored("alice", 21))
	view := tabbedView(config.Tab{Name: "Alice", User: "alice"})
	view.client, view.cache = client, cache
	cached, fresh := startupCommands(test, view.Init())
	press(view, "g t") // before the snapshot arrives, so the tab still filters

	search := deliver(test, view, cached)
	if search == nil {
		test.Fatal("the shown tab must load its search once the snapshot says the list is capped")
	}
	_, live := startupCommands(test, search) // no cached search for the tab
	deliver(test, view, live)
	settle(view, fresh)
	if diff := cmp.Diff([]int{21}, drawnNumbers(view)); diff != "" {
		test.Errorf("alice rows (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{aliceQuery}, searchedQueries(client.Calls())); diff != "" {
		test.Errorf("searches (-want +got):\n%s", diff)
	}
}

func TestEachTabKeepsItsCursorAndSearch(test *testing.T) {
	client := fakeWith(makePullRequests(5))
	view := tabbedWith(test, client, config.Tab{Name: "Alice", User: "alice"})

	press(view, "j")
	press(view, "j")
	press(view, "/")
	typeSearch(view, "Change number 1")
	finishSearch(view, "Change number 1", userinterface.PromptSubmitted)
	allCursor := view.current().window.Cursor()
	allQuery := view.current().search.Query()

	press(view, "g t")
	if view.current().window.Cursor() != 0 || view.current().search.Query() != "" {
		test.Errorf("alice tab: cursor %d, search %q; want a fresh tab", view.current().window.Cursor(), view.current().search.Query())
	}
	press(view, "j")
	press(view, "j")
	press(view, "j")
	if view.current().window.Cursor() != 3 {
		test.Fatalf("alice cursor = %d, want 3", view.current().window.Cursor())
	}

	press(view, "g T")
	if view.current().window.Cursor() != allCursor || view.current().search.Query() != allQuery {
		test.Errorf("All tab lost its state: cursor %d, search %q", view.current().window.Cursor(), view.current().search.Query())
	}
	press(view, "g t")
	if view.current().window.Cursor() != 3 {
		test.Errorf("alice cursor = %d after returning, want 3", view.current().window.Cursor())
	}
}

func TestEnterAndOpenUseTheShownTab(test *testing.T) {
	client := fakeWith(append(authored("bob", 1, 2), authored("alice", 21, 22)...))
	var opened []string
	view := tabbedWith(test, client, config.Tab{Name: "Alice", User: "alice"})
	view.open = func(url string) error {
		opened = append(opened, url)
		return nil
	}
	press(view, "g t")
	press(view, "j")
	if command := press(view, "enter"); command == nil {
		test.Error("enter on an author tab opens the pull request")
	}
	command := press(view, "o")
	if command == nil {
		test.Fatal("o should open the browser")
	}
	command()
	if diff := cmp.Diff([]string{"https://example.test/alice"}, opened); diff != "" {
		test.Errorf("opened (-want +got):\n%s", diff)
	}
}

func TestTabStates(test *testing.T) {
	configured := config.Tab{Name: "Alice", User: "alice"}
	me := config.Tab{Name: "Me", User: config.Me} // no login is known, so it searches

	test.Run("loading", func(test *testing.T) {
		view := tabbedView(configured)
		view.Init()
		press(view, "g t")
		if out := ansi.Strip(view.Render(80, 13)); !strings.Contains(out, "Loading pull requests in acme/widgets...") {
			test.Errorf("loading text missing:\n%s", out)
		}
	})

	test.Run("empty", func(test *testing.T) {
		view := tabbedWith(test, fakeWith(authored("bob", 1, 2)), configured)
		press(view, "g t")
		if out := ansi.Strip(view.Render(80, 13)); !strings.Contains(out, "no open pull requests by alice in acme/widgets") {
			test.Errorf("empty text missing:\n%s", out)
		}
	})

	test.Run("list error shows on the tabs that filter it", func(test *testing.T) {
		client := fakeWith(makePullRequests(2))
		client.SetError(fake.MethodListPullRequests, errors.New("list broke"))
		view := tabbedWith(test, client, configured)
		press(view, "g t")
		out := ansi.Strip(view.Render(80, 13))
		if !strings.Contains(out, "Could not load pull requests") || !strings.Contains(out, "list broke") {
			test.Errorf("error text missing:\n%s", out)
		}
	})

	test.Run("search error stays on its tab", func(test *testing.T) {
		client := fakeWith(makePullRequests(2))
		client.SetError(fake.MethodSearchPullRequests, errors.New("search broke"))
		view := tabbedWith(test, client, me)
		deliver(test, view, press(view, "g t"))
		out := ansi.Strip(view.Render(80, 13))
		if !strings.Contains(out, "Could not load pull requests") || !strings.Contains(out, "search broke") {
			test.Errorf("error text missing:\n%s", out)
		}
		press(view, "g T")
		if out := ansi.Strip(view.Render(80, 13)); strings.Contains(out, "search broke") {
			test.Errorf("the All tab shows the other tab's error:\n%s", out)
		}
	})

	test.Run("late result lands in its own tab", func(test *testing.T) {
		client := fakeWith(makePullRequests(2))
		client.SetSearchResults(meQuery, authored("alice", 21))
		view := tabbedWith(test, client, me)
		command := press(view, "g t")
		press(view, "g T") // leave before the answer arrives
		deliver(test, view, command)
		if len(view.tabs[0].pullRequests) != 2 || len(view.tabs[1].pullRequests) != 1 {
			test.Errorf("rows All=%d Me=%d, want 2 and 1", len(view.tabs[0].pullRequests), len(view.tabs[1].pullRequests))
		}
	})
}

func TestHostileTabNameAndUser(test *testing.T) {
	view := tabbedView(config.Tab{Name: "Al\x1b]52;c;aGk=\x07ice", User: "al\x1b[2Jice"})
	// Colour codes are the theme's own; any other escape or BEL is hostile.
	raw := regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(view.Render(80, 13), "")
	if strings.ContainsAny(raw, "\x1b\x07") {
		test.Errorf("control characters reached the screen: %q", raw)
	}
	if strings.ContainsAny(view.tabs[1].query, "\x1b\x07") {
		test.Errorf("query carries control characters: %q", view.tabs[1].query)
	}
}

func TestSearchMarksFollowRowsThatArriveInAHiddenTab(test *testing.T) {
	client := fakeWith(makePullRequests(5)) // #5 ... #1
	view := tabbedWith(test, client, config.Tab{Name: "Alice", User: "alice"})
	press(view, "/")
	typeSearch(view, "number 2")
	finishSearch(view, "number 2", userinterface.PromptSubmitted)
	if !view.current().search.Marked(3) {
		test.Fatal("setup: #2 should be marked on row 3")
	}

	refresh := press(view, "R")
	press(view, "g t") // leave before the answer arrives
	reversed := makePullRequests(5)
	slices.Reverse(reversed)
	for i := range reversed {
		reversed[i].UpdatedAt = testNow.Add(-time.Duration(i) * time.Hour) // the fake lists newest first
	}
	client.SetPullRequests(testRepository, reversed) // #1 ... #5, newest first
	deliver(test, view, refresh)
	press(view, "g T")

	if !view.current().search.Marked(1) || view.current().search.Marked(3) {
		test.Errorf("marks: row 1 %v, row 3 %v; want #2 (now row 1) marked and row 3 not", view.current().search.Marked(1), view.current().search.Marked(3))
	}
}

func TestHiddenTabErrorNamesTheTab(test *testing.T) {
	client := fakeWith(makePullRequests(2))
	client.SetError(fake.MethodSearchPullRequests, errors.New("search broke"))
	view := tabbedWith(test, client, config.Tab{Name: "Al\x1b[2Jice", User: config.Me})
	command := press(view, "g t")
	press(view, "g T")
	_, next := view.Update(command())
	status := next().(userinterface.ErrorMessage).Err.Error()
	if want := "Al [2Jice: load pull requests in acme/widgets: search broke"; status != want {
		test.Errorf("status = %q, want %q", status, want)
	}

	// The shown tab's own error does not repeat its name.
	press(view, "g t")
	_, next = view.Update(pullRequestsLoadedMessage{repository: testRepository, tab: 1, sequence: view.tabs[1].sequence, err: errors.New("again")})
	if status := next().(userinterface.ErrorMessage).Err.Error(); strings.HasPrefix(status, "Al") {
		test.Errorf("status = %q, want no tab name on the shown tab", status)
	}
}

func TestTabGoldens(test *testing.T) {
	configured := []config.Tab{{Name: "Alice", User: "alice"}, {Name: "Bob", User: "bob"}}
	test.Run("second_tab", func(test *testing.T) {
		view := tabbedWith(test, fakeWith(append(authored("bob", 1, 2, 3), authored("alice", 21, 22)...)), configured...)
		press(view, "g t")
		golden.Assert(test, "second_tab", view.Render(60, 8), false)
	})
	test.Run("tab_empty", func(test *testing.T) {
		view := tabbedWith(test, fakeWith(authored("bob", 1, 2, 3)), configured...)
		press(view, "g t")
		golden.Assert(test, "tab_empty", view.Render(60, 6), false)
	})
	test.Run("tab_error", func(test *testing.T) {
		client := fakeWith(makePullRequests(3))
		client.SetError(fake.MethodListPullRequests, errors.New("list broke"))
		view := tabbedWith(test, client, configured...)
		press(view, "g t")
		golden.Assert(test, "tab_error", view.Render(60, 8), false)
	})
	test.Run("tab_loading", func(test *testing.T) {
		// The first page is in; the alice tab waits for the rest.
		view := tabbedView(configured...)
		view.client = fakeWith(mixedAuthors(250))
		deliver(test, view, view.Init())
		press(view, "g t")
		golden.Assert(test, "tab_loading", view.Render(60, 6), false)
	})
	test.Run("tab_search", func(test *testing.T) {
		client := fakeWith(makePullRequests(listCap + 1))
		client.SetSearchResults(aliceQuery, authored("alice", 21, 22))
		view := tabbedWith(test, client, configured...)
		deliver(test, view, press(view, "g t"))
		golden.Assert(test, "tab_search", view.Render(70, 8), false)
		golden.Assert(test, "tab_search_narrow", view.Render(30, 6), false)
	})
	test.Run("tab_search_error", func(test *testing.T) {
		client := fakeWith(makePullRequests(3))
		client.SetError(fake.MethodSearchPullRequests, errors.New("search broke"))
		view := tabbedWith(test, client, config.Tab{Name: "Me", User: config.Me})
		deliver(test, view, press(view, "g t"))
		golden.Assert(test, "tab_search_error", view.Render(70, 8), false)
	})
}
