package pullrequestlist

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/listcache"
)

// The first tab's rows are the shared list: the repository's open pull
// requests, loaded in pages of github.MaximumPageSize one after another up to
// listCap. Author tabs filter it by login and make no request of their own,
// unless they can't: the list stopped at the cap, or the tab is @me and the
// viewer's login is unknown. Those tabs search, as each tab did before.

// searches reports whether an author tab gets its rows from its own search
// rather than from the shared list. The first tab never does.
func (view *View) searches(current *tab) bool {
	return current.author != "" && (current.login == "" || view.capped)
}

// filters reports whether a tab shows the shared list filtered by its login.
func (view *View) filters(current *tab) bool {
	return current.author != "" && !view.searches(current)
}

// tabLoading reports whether a tab's rows are being loaded. A tab that
// filters the shared list loads until the whole list is in, so it never
// shows part of it as if it were all.
func (view *View) tabLoading(current *tab) bool {
	if view.filters(current) {
		return view.filling
	}
	return current.loading
}

// refresh reloads the shared list once for every tab that uses it, and the
// search of each tab that searches and was shown.
func (view *View) refresh() tea.Cmd {
	commands := []tea.Cmd{view.reload(0)}
	for i := 1; i < len(view.tabs); i++ {
		if current := &view.tabs[i]; view.searches(current) && current.requested {
			commands = append(commands, view.reload(i))
		}
	}
	return tea.Batch(commands...)
}

// hold collects a page of a refresh of the shared list.
func (view *View) hold(message pullRequestsLoadedMessage) {
	if message.more {
		view.incoming = append(view.incoming, message.page.Items...)
	} else {
		view.incoming = message.page.Items
	}
}

// continueList asks for the shared list's next page after one arrives, or,
// when the list ended (next is empty) or reached the cap, shows a refresh
// that was held and hands the list to the author tabs.
func (view *View) continueList(next string) tea.Cmd {
	all := &view.tabs[0]
	rows := all.loaded
	if view.holding {
		rows = view.incoming
	}
	if next != "" && len(rows) < listCap {
		all.loadingMore = true
		return view.fetch(0, pageFetch{pageRequest: github.PageRequest{After: next, Limit: github.MaximumPageSize}, more: true, chain: true, previous: rows})
	}
	view.filling = false
	if view.holding {
		view.holding, view.incoming = false, nil
		all.stale, all.next = false, next
		all.setLoaded(rows)
		all.search.Refresh(view.searchListOf(all))
	}
	wasCapped := view.capped
	view.capped = next != ""
	var commands []tea.Cmd
	if view.capped && !wasCapped {
		// Tabs that filtered the list search now; the shown one at once, the
		// others when they are shown. Their rows stay until the search answers.
		for i := 1; i < len(view.tabs); i++ {
			if current := &view.tabs[i]; current.login != "" {
				current.requested = false
				if i == view.active {
					commands = append(commands, view.reload(i))
				}
			}
		}
	}
	view.filterTabs(false)
	if view.active == 0 {
		commands = append(commands, view.maybeLoadMore())
	}
	return tea.Batch(commands...)
}

// filterTabs gives every tab that filters the shared list its rows from it.
// stale marks rows from the cache, which a full load replaces.
func (view *View) filterTabs(stale bool) {
	for i := 1; i < len(view.tabs); i++ {
		current := &view.tabs[i]
		if !view.filters(current) {
			continue
		}
		current.sequence++ // drops a search that answers after the tab stopped searching
		current.stale, current.err = stale, nil
		current.next = ""
		current.loading, current.loadingMore, current.moreFailed = false, false, false
		current.setLoaded(byLogin(view.tabs[0].loaded, current.login))
		current.search.Refresh(view.searchListOf(current))
	}
}

// listFailed ends a load of the shared list that failed, showing the error on
// the tabs that filter it. Rows from the cache stay unless access was denied,
// as on the first tab.
func (view *View) listFailed(err error) {
	view.filling = false
	view.holding, view.incoming = false, nil
	for i := 1; i < len(view.tabs); i++ {
		current := &view.tabs[i]
		if !view.filters(current) {
			continue
		}
		current.err = err
		if listcache.Denied(err) {
			current.stale = false
			current.setLoaded(nil)
			current.search.Refresh(view.searchListOf(current))
		}
	}
}

// byLogin is the pull requests whose author is login, ignoring case, in the
// order given.
func byLogin(pullRequests []github.PullRequest, login string) []github.PullRequest {
	var matching []github.PullRequest
	for _, pullRequest := range pullRequests {
		if strings.EqualFold(pullRequest.Author, login) {
			matching = append(matching, pullRequest)
		}
	}
	return matching
}
