// Package pullrequestlist is the screen that lists a repository's open pull requests.
package pullrequestlist

import (
	"fmt"
	"log/slog"
	"slices"
	"time"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/clipboard"
	"github.com/MikePors/strigidae/internal/config"
	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/listcache"
	"github.com/MikePors/strigidae/internal/options"
	"github.com/MikePors/strigidae/internal/pullrequestmarks"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/components/addlabel"
	"github.com/MikePors/strigidae/internal/userinterface/components/pullrequestrows"
	"github.com/MikePors/strigidae/internal/userinterface/components/scroll"
	"github.com/MikePors/strigidae/internal/userinterface/components/search"
	"github.com/MikePors/strigidae/internal/userinterface/keys"
	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
	"github.com/MikePors/strigidae/internal/userinterface/theme"
	"github.com/MikePors/strigidae/internal/userinterface/views/workspace"
)

const (
	// loadMoreMargin is how close to the end of the loaded rows the selection
	// gets before the next page is requested.
	loadMoreMargin = 5

	// listCap is how many of the repository's open pull requests the shared
	// list loads, in pages of github.MaximumPageSize, before the author tabs
	// give up on it and search instead.
	listCap = 500

	// searchWarning is the line an author tab shows when its rows come from
	// GitHub search, whose index lags behind the repository's own list.
	searchWarning = "from GitHub search: recently opened pull requests may be missing"
)

// pullRequestsLoadedMessage is the result of a ListPullRequests or search call.
// The repository, tab and sequence identify the request: every view receives
// every command result, and a refresh supersedes any page still in flight.
type pullRequestsLoadedMessage struct {
	cached     bool
	repository github.Repository
	tab        int
	sequence   int
	// more is true for a next-page fetch that is appended to the list, false
	// for a first-page fetch that replaces it.
	more bool
	// chain is true for a page of the shared list's load up to listCap, which
	// asks for the next page when it arrives.
	chain bool
	page  github.Page[github.PullRequest]
	err   error
}

// Options configures New. Zero values select the real behaviour.
type Options struct {
	// Cache supplies account-scoped startup snapshots; nil disables persistence.
	Cache *listcache.Store
	// Now supplies the current time for relative ages and cache timestamps.
	Now func() time.Time
	// Open opens a URL in the browser; it runs inside a tea.Cmd.
	Open func(url string) error
	// Timeouts are the deadlines of the GitHub calls; zero fields select the defaults.
	Timeouts userinterface.Timeouts
	// MentionAliases are handed to the workspaces this view opens.
	MentionAliases map[string]string
	// Clipboard is the system clipboard tool the workspaces copy with besides
	// OSC 52; nil means OSC 52 only.
	Clipboard clipboard.Copier
	// CurrentBranch is the checkout's branch, preselected as the head of a new
	// pull request; empty when there is none.
	CurrentBranch string
	// Edit opens $EDITOR for the text of a new pull request; nil selects the
	// real editor.
	Edit workspace.EditFunction
	// Blobs reads the files of the repository's pull requests from the local
	// checkout; nil reads them from the GitHub API only. Either way the
	// workspaces colour a file from its whole text.
	Blobs workspace.BlobReader
	// Login is the signed-in viewer's login on the repository's host, which an
	// @me tab filters the shared list by; empty when it is unknown, and an @me
	// tab then searches.
	Login string
}

// tab is one list of the repository's open pull requests with its own rows,
// cursor and search. The first tab is every author's: the shared list, which
// the view loads up to listCap. The others hold one author's pull requests,
// filtered from the shared list, or found by a search query when they can't
// be (see View.searches).
type tab struct {
	name      string
	query     string // empty for the repository's own list
	author    string // who the tab is about, empty for the first tab
	login     string // the login the tab filters the shared list by; empty when it can only search
	requested bool   // the rows were asked for at least once

	// loaded holds the rows as the API returned them; pullRequests holds the
	// visible rows in the order drawn (sorted by order, then stacks under their
	// parents, see stackOrder), with the indent depth of each in depths.
	// Everything the user sees or selects goes through pullRequests.
	stale        bool
	loaded       []github.PullRequest
	pullRequests []github.PullRequest
	depths       []int
	next         string // cursor of the next page, empty when all are loaded
	sequence     int    // latest request; older results are ignored
	loading      bool   // a first-page (re)load is in flight
	loadingMore  bool   // a next-page load is in flight
	err          error  // the last failed load, cleared by the next success
	moreFailed   bool   // the last next-page load failed; no auto-retry until R

	window     scroll.Window // cursor and top row over pullRequests
	search     search.State
	hideDrafts bool
	order      pullrequestrows.Sort // the `:sort` of this tab; zero keeps GitHub's order
}

// View lists one repository's open pull requests.
type View struct {
	cache          *listcache.Store
	client         github.Client
	repository     github.Repository
	theme          theme.Theme
	globalKeys     keys.Global
	now            func() time.Time
	open           func(url string) error
	timeouts       userinterface.Timeouts
	mentionAliases map[string]string
	clipboard      clipboard.Copier
	// hunkMarks keeps the hunks marked reviewed in every workspace opened
	// from here, so they survive closing and reopening a pull request.
	hunkMarks *workspace.HunkMarks
	// wholeFiles keeps the files read whole for every workspace opened from
	// the list.
	wholeFiles *workspace.WholeFiles
	bindings   bindings

	currentBranch  string
	edit           workspace.EditFunction
	createSequence int            // numbers every :create flow and is never reused
	creating       *createFlow    // the :create or :create-draft in progress, if any
	labelling      *addlabel.Flow // the :add-label in progress or last run, if any

	tabs   []tab
	active int
	// filling is set while the shared list (the first tab) loads its pages up
	// to listCap; tabs that filter it show as loading meanwhile.
	filling bool
	// capped is set when the last full load of the shared list stopped at
	// listCap with more left, so author tabs search instead.
	capped bool
	// holding is set while a refresh of the shared list collects its pages in
	// incoming: rows already shown stay, and keep their selection, until the
	// last page is in.
	holding  bool
	incoming []github.PullRequest

	options       options.Values         // the `:set` options, sent by the root
	marks         pullrequestmarks.Marks // sent by the root; the mark column is derived from them
	width, height int
}

type bindings struct {
	nextTab, previousTab key.Binding
}

// actions names the list's own bindings, in the namespace of the global ones
// (keys.Global.Actions).
func (listBindings *bindings) actions() []keys.Action {
	return []keys.Action{
		{Name: "next-tab", Binding: &listBindings.nextTab},
		{Name: "previous-tab", Binding: &listBindings.previousTab},
		{Name: commandCreate, Command: commandCreate, Description: "create a pull request: pick the head and base branches, write the title and body in $EDITOR, then confirm with y/N"},
		{Name: commandCreateDraft, Command: commandCreateDraft, Description: "create a draft pull request the same way, without the y/N"},
		{Name: commandCopyURL, Command: commandCopyURL, Description: "copy the URL of the pull request under the cursor to the clipboard"},
		{Name: commandAddLabel, Command: commandAddLabel, Arguments: "[name]", Description: "add a label to the pull request under the cursor, after a y/N: `:add-label <name>` names it, `:add-label` alone picks from the repository's labels"},
		{Name: commandMark, Command: commandMark, Arguments: "<text>", Description: "give the pull request under the cursor a private mark: `:mark <text>` replaces any existing mark"},
		{Name: commandUnmark, Command: commandUnmark, Description: "remove the private mark from the pull request under the cursor"},
		{Name: commandHideDrafts, Command: commandHideDrafts, Description: "toggle hiding draft pull requests in the current tab"},
		{Name: commandSort, Command: commandSort, Arguments: pullrequestrows.SortArguments, Description: pullrequestrows.SortDescription},
	}
}

// defaultBindings returns the list's own bindings.
func defaultBindings() bindings {
	return bindings{
		nextTab:     key.NewBinding(key.WithKeys("l", "g t"), key.WithHelp("l/gt", "next tab")),
		previousTab: key.NewBinding(key.WithKeys("h", "g T"), key.WithHelp("h/gT", "previous tab")),
	}
}

// Actions lists the list's own actions with their default keys, for the
// generated key reference.
func Actions() []keys.Action {
	listBindings := defaultBindings()
	return listBindings.actions()
}

// ActionNames lists the action names of the pull request list, for the check
// that views don't reuse each other's names by accident.
func ActionNames() []string {
	listBindings := View{}.bindings
	var names []string
	for _, action := range listBindings.actions() {
		names = append(names, action.Name)
	}
	return names
}

var (
	_ userinterface.View              = (*View)(nil)
	_ userinterface.Loader            = (*View)(nil)
	_ userinterface.Prompter          = (*View)(nil)
	_ userinterface.Commander         = (*View)(nil)
	_ userinterface.ArgumentCompleter = (*View)(nil)
	_ userinterface.KeyCapturer       = (*View)(nil)
)

// New returns the PR list for repository. It starts loading when pushed (Init).
// The tabs are "All", then one per configured tab showing that tab's user's
// pull requests in this repository; the tabs' sections are not used here.
func New(client github.Client, repository github.Repository, configured []config.Tab, activeTheme theme.Theme, options Options) *View {
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.Open == nil {
		options.Open = workspace.UnavailableBrowser
	}
	if options.Edit == nil {
		options.Edit = workspace.ExecEditor
	}
	tabs := []tab{{name: "All"}}
	for _, current := range configured {
		// The config only allows a GitHub login or @me, so Clean changes nothing
		// there; it guards tabs built some other way.
		author := terminaltext.Clean(current.User)
		if author == "" {
			author = config.Me
		}
		login := author
		if author == config.Me {
			login = options.Login
		}
		tabs = append(tabs, tab{name: current.Name, author: author, login: login, query: authorQuery(repository, author)})
	}
	return &View{
		cache:          options.Cache,
		client:         client,
		repository:     repository,
		theme:          activeTheme,
		globalKeys:     keys.DefaultGlobal(),
		bindings:       defaultBindings(),
		now:            options.Now,
		open:           options.Open,
		timeouts:       options.Timeouts,
		mentionAliases: options.MentionAliases,
		clipboard:      options.Clipboard,
		currentBranch:  options.CurrentBranch,
		edit:           options.Edit,
		hunkMarks:      workspace.NewHunkMarks(),
		wholeFiles:     workspace.NewWholeFiles(options.Blobs),
		tabs:           tabs,
	}
}

// authorQuery finds the open pull requests of one author in the repository,
// newest update first like the All tab. The sort is a qualifier, as in the
// dashboard's sections.
func authorQuery(repository github.Repository, author string) string {
	return fmt.Sprintf("is:pr is:open repo:%s author:%s sort:%s-%s", repository, author, config.SortUpdated, config.OrderDescending)
}

// current is the tab being shown.
func (view *View) current() *tab { return &view.tabs[view.active] }

// Loading implements userinterface.Loader.
func (view *View) Loading() bool {
	current := view.current()
	return view.tabLoading(current) || current.loadingMore || (view.creating != nil && view.creating.loading) || view.labelling.Loading()
}

// Title implements userinterface.View.
func (view *View) Title() string { return view.repositoryName() }

// repositoryName is the repository name made safe to draw (it can come from -R).
func (view *View) repositoryName() string { return terminaltext.Clean(view.repository.String()) }

// ShortHelp implements userinterface.View.
func (view *View) ShortHelp() []key.Binding {
	return []key.Binding{view.globalKeys.Select, view.globalKeys.Open, view.globalKeys.Refresh, view.bindings.nextTab}
}

// FullHelp implements userinterface.View. The search keys are global ones that
// only views with a list to search list.
func (view *View) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{view.bindings.nextTab, view.bindings.previousTab},
		{view.globalKeys.Search, view.globalKeys.NextMatch, view.globalKeys.PreviousMatch},
	}
}

// Init implements userinterface.View.
func (view *View) Init() tea.Cmd { return view.show(view.active) }

// show loads the tab's rows the first time it is shown: the shared list for
// the first tab and the tabs that filter it, the tab's own search otherwise.
func (view *View) show(index int) tea.Cmd {
	current := &view.tabs[index]
	if !view.searches(current) {
		current = &view.tabs[0]
		index = 0
	}
	if current.requested {
		return nil
	}
	return view.reload(index)
}

// reload requests a tab's first page: for the first tab, the start of the
// shared list's load up to listCap. Rows already shown stay until the new
// ones arrive.
func (view *View) reload(index int) tea.Cmd {
	current := &view.tabs[index]
	current.requested = true
	current.sequence++
	current.loading, current.loadingMore, current.moreFailed = true, false, false
	if index == 0 {
		view.filling = true
		view.holding, view.incoming = len(current.loaded) > 0 && !current.stale, nil
		return view.fetch(index, pageFetch{pageRequest: github.PageRequest{Limit: github.MaximumPageSize}, chain: true})
	}
	// Intentional limit: the API caps a page at 100 rows, so past row 100 the
	// refreshed list is shorter than the old one and the selection falls back
	// to the same row index, which may be a different PR. The rest pages in
	// lazily as before.
	// Ask for as many rows as are loaded (up to the API maximum) so the rows
	// the user has paged through survive; zero means the default size.
	return view.fetch(index, pageFetch{pageRequest: github.PageRequest{Limit: min(len(current.loaded), github.MaximumPageSize)}})
}

// pageFetch says which page fetch asks for and what its result does.
type pageFetch struct {
	pageRequest github.PageRequest
	// more appends the page to the rows rather than replacing them.
	more bool
	// chain marks a page of the shared list's load up to listCap.
	chain bool
	// previous holds the shared rows loaded before this chain page, so the
	// page that ends the chain can save the whole list to the cache.
	previous []github.PullRequest
}

// fetch loads one page of a tab: the repository's list for the first tab, a
// search for the others. The closure captures copies, so it shares no state
// with the view.
func (view *View) fetch(index int, request pageFetch) tea.Cmd {
	client, repository, timeouts := view.client, view.repository, view.timeouts
	query, sequence := view.tabs[index].query, view.tabs[index].sequence
	cache := view.cache
	key := listcache.Key{Kind: "repository", Repository: repository, Query: query, Limit: github.DefaultPageSize}
	started := view.now()
	request.previous = slices.Clone(request.previous) // the closure must not share the view's rows
	fresh := func() tea.Msg {
		ctx, cancel := timeouts.LoadContext()
		defer cancel()
		var page github.Page[github.PullRequest]
		var err error
		if query == "" {
			page, err = client.ListPullRequests(ctx, repository, request.pageRequest)
		} else {
			page, err = client.SearchPullRequests(ctx, query, request.pageRequest)
		}
		if snapshot, save := request.snapshot(query, page); err == nil && save {
			if saveError := cache.Save(key, snapshot, started); saveError != nil {
				slog.Debug("save list cache", "err", saveError)
			}
		} else if listcache.Denied(err) {
			if removeError := cache.Remove(key); removeError != nil {
				slog.Debug("remove list cache", "err", removeError)
			}
		}
		return pullRequestsLoadedMessage{repository: repository, tab: index, sequence: sequence, more: request.more, chain: request.chain, page: page, err: err}
	}
	if cache == nil || request.more || sequence != 1 {
		return fresh
	}
	return tea.Sequence(func() tea.Msg {
		items, ok := cache.Load(key)
		if !ok {
			return nil
		}
		return pullRequestsLoadedMessage{repository: repository, tab: index, sequence: sequence, cached: true, page: github.Page[github.PullRequest]{Items: items}}
	}, fresh)
}

// snapshot is what a fetched page saves to the cache, if anything: a
// search's first page, or the whole shared list once its last page is in.
// Pages loaded lazily past the cap are never saved.
func (request pageFetch) snapshot(query string, page github.Page[github.PullRequest]) ([]github.PullRequest, bool) {
	if query != "" {
		return page.Items, !request.more
	}
	if !request.chain {
		return nil, false
	}
	rows := slices.Concat(request.previous, page.Items)
	return rows, page.Next == "" || len(rows) >= listCap
}

// Update implements userinterface.View.
func (view *View) Update(message tea.Msg) (userinterface.View, tea.Cmd) {
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		view.width, view.height = message.Width, message.Height
		view.current().window.SetSize(view.listHeight())
		return view, nil
	case userinterface.KeysMessage:
		view.globalKeys = message.Global
	case userinterface.OptionsMessage:
		view.options = message.Values
	case userinterface.MarksMessage:
		view.marks = message.Marks
	case userinterface.ThemeMessage:
		view.theme = message.Theme
	case pullRequestsLoadedMessage:
		return view, view.loaded(message)
	case branchesLoadedMessage:
		return view, view.branchesLoaded(message)
	case createTextMessage:
		return view, view.createEdited(message)
	case pullRequestCreatedMessage:
		return view, view.pullRequestCreated(message)
	case addlabel.LoadedMessage:
		return view, view.labelling.Loaded(message)
	case addlabel.CheckedMessage:
		return view, view.labelling.Checked(message)
	case tea.KeyPressMsg:
		if view.labelling.CapturesKeys() {
			return view, view.labelling.Key(message)
		}
		if view.CapturesKeys() {
			return view, view.createKey(message)
		}
	case userinterface.PromptResultMessage:
		return view, view.current().search.Prompt(message, view.searchList())
	case keys.Message:
		return view, view.handleKey(message)
	}
	return view, nil
}

func (view *View) loaded(message pullRequestsLoadedMessage) tea.Cmd {
	if message.repository != view.repository || message.tab >= len(view.tabs) {
		return nil // meant for another view
	}
	current := &view.tabs[message.tab]
	if message.sequence != current.sequence {
		return nil // superseded by a refresh
	}
	if message.cached {
		if !current.loading {
			return nil
		}
		current.stale = true
		current.setLoaded(message.page.Items)
		current.search.Refresh(view.searchListOf(current))
		if message.tab == 0 {
			// A snapshot at the cap may mean the list reached it, so author
			// tabs search until the live list says otherwise. The shown tab
			// may have been switched to before the snapshot came, as a tab
			// that filters, so it loads its search now.
			view.capped = len(message.page.Items) >= listCap
			view.filterTabs(true)
			return view.show(view.active)
		}
		return nil
	}
	if message.more {
		current.loadingMore = false
	} else {
		current.loading = false
	}
	if message.err != nil {
		current.err = message.err
		if listcache.Denied(message.err) {
			current.setLoaded(nil)
			current.next = ""
			current.stale = false
			current.search.Refresh(view.searchListOf(current))
		}
		current.moreFailed = message.more // stop auto-paging until R
		if message.chain {
			view.listFailed(message.err)
		}

		failure := fmt.Errorf("load pull requests in %s: %w", view.repository, message.err)
		if message.tab != view.active {
			failure = fmt.Errorf("%s: %w", terminaltext.Clean(current.name), failure)
		}
		return userinterface.Error(terminaltext.SafeError(failure))
	}
	current.err = nil
	if message.chain && view.holding {
		view.hold(message)
		return view.continueList(message.page.Next)
	}
	current.stale = false
	current.next = message.page.Next
	below := current.rowsBelowSelection()
	visibleBefore := len(current.pullRequests)
	if message.more {
		current.setLoaded(append(current.loaded, message.page.Items...))
	} else {
		current.setLoaded(message.page.Items)
	}
	current.window.SetRows(len(current.pullRequests))
	current.search.Refresh(view.searchListOf(current))
	if message.chain {
		return view.continueList(current.next)
	}
	if message.tab != view.active {
		return nil // paging resumes when it is shown
	}
	// Keep paging past draft-only pages, which add no visible rows.
	if message.more && len(current.pullRequests) > visibleBefore && current.rowsBelowSelection() <= below {
		// A sorted tab can put the whole page above the selection, which stays
		// near the end; asking again would pull in every page from one key.
		return nil
	}
	return view.maybeLoadMore()
}

// rowsBelowSelection counts the rows drawn after the selected one.
func (current *tab) rowsBelowSelection() int {
	return max(len(current.pullRequests)-1-current.window.Cursor(), 0)
}

// setLoaded swaps in the loaded rows and arranges them for drawing, keeping
// the selection on the same pull request when it is still listed.
func (current *tab) setLoaded(items []github.PullRequest) {
	var selected int
	if pullRequest, ok := current.selected(); ok {
		selected = pullRequest.Number
	}
	current.loaded = items
	if current.hideDrafts {
		items = slices.DeleteFunc(slices.Clone(items), func(pr github.PullRequest) bool { return pr.Draft })
	}
	current.pullRequests, current.depths = stackOrder(items, current.order)
	// If the selected PR is gone, stay on the same row (the window clamps it).
	current.window.SetRows(len(current.pullRequests))
	for i, pullRequest := range current.pullRequests {
		if selected != 0 && pullRequest.Number == selected {
			current.window.Restore(i, current.window.Top(), 0)
			break
		}
	}
}

func (current *tab) selected() (github.PullRequest, bool) {
	if current.window.Cursor() >= len(current.pullRequests) {
		return github.PullRequest{}, false
	}
	return current.pullRequests[current.window.Cursor()], true
}

func (view *View) handleKey(message keys.Message) tea.Cmd {
	current := view.current()
	switch {
	case key.Matches(message, view.bindings.nextTab):
		return view.switchTab(1)
	case key.Matches(message, view.bindings.previousTab):
		return view.switchTab(-1)
	case key.Matches(message, view.globalKeys.Down):
		current.window.Down(message.Repeat())
	case key.Matches(message, view.globalKeys.Up):
		current.window.Up(message.Repeat())
	case key.Matches(message, view.globalKeys.Top):
		current.window.GotoTop()
	case key.Matches(message, view.globalKeys.Bottom):
		if message.Count > 0 {
			current.window.GotoRow(message.Count - 1)
		} else {
			current.window.GotoBottom()
		}
	case key.Matches(message, view.globalKeys.HalfDown):
		message.Each(current.window.Cursor, current.window.HalfPageDown)
	case key.Matches(message, view.globalKeys.HalfUp):
		message.Each(current.window.Cursor, current.window.HalfPageUp)
	case key.Matches(message, view.globalKeys.PageDown):
		message.Each(current.window.Cursor, current.window.PageDown)
	case key.Matches(message, view.globalKeys.PageUp):
		message.Each(current.window.Cursor, current.window.PageUp)
	case key.Matches(message, view.globalKeys.ScrollCursorTop):
		current.window.ScrollCursorTop()
	case key.Matches(message, view.globalKeys.ScrollCursorMiddle):
		current.window.ScrollCursorMiddle()
	case key.Matches(message, view.globalKeys.ScrollCursorBottom):
		current.window.ScrollCursorBottom()
	case key.Matches(message, view.globalKeys.Search):
		return current.search.Start(view.searchList())
	case key.Matches(message, view.globalKeys.NextMatch):
		return current.search.Step(message, true, view.searchList(), view.options.WrapScan())
	case key.Matches(message, view.globalKeys.PreviousMatch):
		return current.search.Step(message, false, view.searchList(), view.options.WrapScan())
	case key.Matches(message, view.globalKeys.Cancel):
		current.search.Clear()
	case key.Matches(message, view.globalKeys.Select):
		return view.openSelected()
	case key.Matches(message, view.globalKeys.Open):
		return view.browseSelected()
	case key.Matches(message, view.globalKeys.Refresh):
		return view.refresh()
	default:
		return nil
	}
	return view.maybeLoadMore()
}

// switchTab moves to the next (or previous) tab, wrapping around.
func (view *View) switchTab(step int) tea.Cmd {
	view.active = (view.active + step + len(view.tabs)) % len(view.tabs)
	view.current().window.SetSize(view.listHeight())
	if command := view.show(view.active); command != nil {
		return command
	}
	return view.maybeLoadMore()
}

// maybeLoadMore requests the next page when the selection is near the end of
// what is loaded.
func (view *View) maybeLoadMore() tea.Cmd {
	current := view.current()
	if current.next == "" || current.loading || current.moreFailed || current.loadingMore || current.window.Cursor() < len(current.pullRequests)-1-loadMoreMargin {
		return nil
	}
	current.loadingMore = true
	return view.fetch(view.active, pageFetch{pageRequest: github.PageRequest{After: current.next}, more: true})
}

// openSelected pushes the PR workspace for the selected pull request. It
// hands over the list's theme, clock and browser opener so the workspace looks
// and behaves like its parent (and tests stay deterministic).
func (view *View) openSelected() tea.Cmd {
	pullRequest, ok := view.current().selected()
	if !ok {
		return nil
	}
	return view.openPullRequest(pullRequest.Number)
}

// openPullRequest pushes the workspace for one pull request.
func (view *View) openPullRequest(number int) tea.Cmd {
	view.labelling = nil // a run that finishes under the pull request would ask over it
	return userinterface.Push(workspace.New(view.client, view.repository, number,
		workspace.WithTheme(view.theme),
		workspace.WithClock(view.now),
		workspace.WithOpener(view.open),
		workspace.WithHunkMarks(view.hunkMarks),
		workspace.WithWrap(view.options.Wrap()),
		workspace.WithTimeouts(view.timeouts),
		workspace.WithMentionAliases(view.mentionAliases),
		workspace.WithClipboard(view.clipboard),
		workspace.WithWholeFiles(view.wholeFiles),
	))
}

func (view *View) browseSelected() tea.Cmd {
	pullRequest, ok := view.current().selected()
	if !ok {
		return nil
	}
	open, url := view.open, pullRequest.URL
	return func() tea.Msg {
		if url == "" {
			return userinterface.ErrorMessage{Err: fmt.Errorf("pull request #%d has no URL", pullRequest.Number)}
		}
		if err := open(url); err != nil {
			return userinterface.ErrorMessage{Err: terminaltext.SafeError(fmt.Errorf("open #%d in browser: %w", pullRequest.Number, err))}
		}
		return userinterface.InfoMessage{Text: fmt.Sprintf("opened #%d in browser", pullRequest.Number)}
	}
}

// listHeight is the number of rows under the tab bar, the header row and the
// shown tab's search warning, if any.
func (view *View) listHeight() int {
	height := view.height - 2
	if view.searches(view.current()) {
		height--
	}
	return max(0, height)
}
