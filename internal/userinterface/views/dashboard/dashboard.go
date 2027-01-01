// Package dashboard is the default screen when there is no repository to list
// (outside a checkout, or in one with no GitHub remote): tabs of
// sections, each a list of pull requests found by a search query, across
// repositories.
package dashboard

import (
	"fmt"
	"log/slog"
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

// sectionLoadedMessage is the result of one section's search. The tab,
// section and sequence identify the request: every view receives every
// command result, and a refresh supersedes a search still in flight.
type sectionLoadedMessage struct {
	cached                 bool
	tab, section, sequence int
	page                   github.Page[github.PullRequest]
	err                    error
}

// Options configures New. Zero values select the real behaviour.
type Options struct {
	// Cache supplies account-scoped startup snapshots; nil disables persistence.
	Cache *listcache.Store
	// Now supplies the current time for relative ages and cache timestamps.
	Now func() time.Time
	// Open opens a URL in the browser; it runs inside a tea.Cmd.
	Open func(url string) error
	// Notice, if set, is shown in the status bar when the view starts, for
	// example why the dashboard is showing.
	Notice string
	// Timeouts are the deadlines of the GitHub calls; zero fields select the defaults.
	Timeouts userinterface.Timeouts
	// MentionAliases are handed to the workspaces this view opens.
	MentionAliases map[string]string
	// Clipboard is the system clipboard tool the workspaces copy with besides
	// OSC 52; nil means OSC 52 only.
	Clipboard clipboard.Copier
}

// section is one search and what it found.
type section struct {
	mark     string
	grouped  bool
	name     string
	query    string // as shown
	search   string // as sent: query plus the sort qualifier
	limit    int
	sequence int // latest request; older results are ignored

	stale        bool
	pullRequests []github.PullRequest
	loading      bool
	err          error
}

// tab is a named group of sections with its own cursor.
type tab struct {
	name      string
	sections  []section
	marks     pullrequestmarks.Marks
	host      string
	requested bool // the sections were asked for at least once

	order  pullrequestrows.Sort // the `:sort` of this tab; zero keeps GitHub's order
	anchor *anchor              // nil until the user moves the cursor
	window scroll.Window
	search search.State // each tab keeps its own search
}

// View shows the tabs.
type View struct {
	cache          *listcache.Store
	client         github.Client
	theme          theme.Theme
	options        options.Values         // the `:set` options, sent by the root
	marks          pullrequestmarks.Marks // sent by the root; the mark column is derived from them
	globalKeys     keys.Global
	bindings       bindings
	now            func() time.Time
	open           func(url string) error
	timeouts       userinterface.Timeouts
	mentionAliases map[string]string
	clipboard      clipboard.Copier
	// hunkMarks keeps the hunks marked reviewed in every workspace opened
	// from here, so they survive closing and reopening a pull request.
	hunkMarks *workspace.HunkMarks
	// wholeFiles keeps the files read whole, from the GitHub API (there is no
	// checkout on the dashboard), for every workspace opened from here.
	wholeFiles *workspace.WholeFiles

	notice string // shown once as an info message when the view starts

	tabs   []tab
	active int
	// labelling is the :add-label in progress or last run, if any.
	labelling *addlabel.Flow
	// height is the space Render was last given; it is the only source of the
	// list height that paging uses.
	height int
}

type bindings struct {
	nextTab, previousTab         key.Binding
	nextSection, previousSection key.Binding
}

// actions names the dashboard's own bindings, in the namespace of the global
// ones (keys.Global.Actions).
func (dashboardBindings *bindings) actions() []keys.Action {
	return []keys.Action{
		{Name: "next-tab", Binding: &dashboardBindings.nextTab},
		{Name: "previous-tab", Binding: &dashboardBindings.previousTab},
		{Name: "next-section", Binding: &dashboardBindings.nextSection},
		{Name: "previous-section", Binding: &dashboardBindings.previousSection},
		{Name: commandCopyURL, Command: commandCopyURL, Description: "copy the URL of the pull request under the cursor to the clipboard"},
		{Name: commandAddLabel, Command: commandAddLabel, Arguments: "[name]", Description: "add a label to the pull request under the cursor, after a y/N: `:add-label <name>` names it, `:add-label` alone picks from the repository's labels"},
		{Name: commandMark, Command: commandMark, Arguments: "<text>", Description: "give the pull request under the cursor a private mark: `:mark <text>` replaces any existing mark"},
		{Name: commandUnmark, Command: commandUnmark, Description: "remove the private mark from the pull request under the cursor"},
		{Name: commandSort, Command: commandSort, Arguments: pullrequestrows.SortArguments, Description: pullrequestrows.SortDescription},
	}
}

// defaultBindings returns the dashboard's own bindings.
func defaultBindings() bindings {
	return bindings{
		nextTab:         key.NewBinding(key.WithKeys("g t"), key.WithHelp("gt", "next tab")),
		previousTab:     key.NewBinding(key.WithKeys("g T"), key.WithHelp("gT", "previous tab")),
		nextSection:     key.NewBinding(key.WithKeys("]"), key.WithHelp("]", "next section")),
		previousSection: key.NewBinding(key.WithKeys("["), key.WithHelp("[", "previous section")),
	}
}

// Actions lists the dashboard's own actions with their default keys, for the
// generated key reference.
func Actions() []keys.Action {
	dashboardBindings := defaultBindings()
	return dashboardBindings.actions()
}

var (
	_ userinterface.View              = (*View)(nil)
	_ userinterface.Loader            = (*View)(nil)
	_ userinterface.Prompter          = (*View)(nil)
	_ userinterface.Commander         = (*View)(nil)
	_ userinterface.CommandLister     = (*View)(nil)
	_ userinterface.ArgumentCompleter = (*View)(nil)
)

// New returns a dashboard of tabs. It loads the first tab when pushed (Init).
func New(client github.Client, tabs []config.Tab, activeTheme theme.Theme, options Options) *View {
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.Open == nil {
		options.Open = workspace.UnavailableBrowser
	}
	view := &View{
		cache:          options.Cache,
		client:         client,
		theme:          activeTheme,
		globalKeys:     keys.DefaultGlobal(),
		bindings:       defaultBindings(),
		now:            options.Now,
		open:           options.Open,
		notice:         options.Notice,
		timeouts:       options.Timeouts,
		mentionAliases: options.MentionAliases,
		clipboard:      options.Clipboard,
		hunkMarks:      workspace.NewHunkMarks(),
		wholeFiles:     workspace.NewWholeFiles(nil),
	}
	for _, configured := range tabs {
		current := tab{name: configured.Name}
		for _, configuredSection := range configured.Sections {
			current.sections = append(current.sections, section{
				name:   configuredSection.Name,
				query:  configuredSection.Query,
				search: searchQuery(configuredSection),
				limit:  configuredSection.Limit,
			})
		}
		view.tabs = append(view.tabs, current)
	}
	return view
}

// searchQuery adds the section's sort to its query. The config rejects sort:
// in queries, so this never duplicates one.
func searchQuery(configured config.Section) string {
	return configured.Query + " sort:" + string(configured.Sort) + "-" + string(configured.Order)
}

// CapturesKeys implements userinterface.KeyCapturer: an open label picker owns
// the keyboard.
func (view *View) CapturesKeys() bool { return view.labelling.CapturesKeys() }

// Loading implements userinterface.Loader.
func (view *View) Loading() bool {
	if view.labelling.Loading() {
		return true
	}
	if len(view.tabs) == 0 {
		return false
	}
	for _, current := range view.tabs[view.active].sections {
		if current.loading {
			return true
		}
	}
	return false
}

// Title implements userinterface.View.
func (view *View) Title() string { return "Dashboard" }

// PromptRequest implements userinterface.Prompter.
func (view *View) PromptRequest() (prefix string, ok bool) {
	if len(view.tabs) == 0 {
		return "", false
	}
	return search.Prefix, view.tabs[view.active].search.TakeRequest()
}

// ShortHelp implements userinterface.View.
func (view *View) ShortHelp() []key.Binding {
	return []key.Binding{view.globalKeys.Select, view.globalKeys.Open, view.globalKeys.Refresh, view.bindings.nextTab}
}

// FullHelp implements userinterface.View. The movement and selection keys are
// global ones the root already lists.
func (view *View) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{view.bindings.nextTab, view.bindings.previousTab, view.bindings.nextSection, view.bindings.previousSection},
		{view.globalKeys.Search, view.globalKeys.NextMatch, view.globalKeys.PreviousMatch},
	}
}

// Init implements userinterface.View.
func (view *View) Init() tea.Cmd {
	if view.notice == "" {
		return view.show(view.active)
	}
	return tea.Batch(view.show(view.active), userinterface.Info(view.notice))
}

// show loads the tab's sections the first time it is shown.
func (view *View) show(index int) tea.Cmd {
	if index >= len(view.tabs) || view.tabs[index].requested {
		return nil
	}
	return view.load(index)
}

// load (re)requests every section of a tab. Rows already shown stay until the
// new ones arrive.
func (view *View) load(index int) tea.Cmd {
	current := &view.tabs[index]
	current.requested = true
	commands := make([]tea.Cmd, len(current.sections))
	for sectionIndex := range current.sections {
		target := &current.sections[sectionIndex]
		target.sequence++
		target.loading = true
		commands[sectionIndex] = view.search(index, sectionIndex, *target)
	}
	return tea.Batch(commands...)
}

// search runs one query. The closure captures copies, so it shares no state
// with the view.
func (view *View) search(tabIndex, sectionIndex int, target section) tea.Cmd {
	client, timeouts, cache := view.client, view.timeouts, view.cache
	key := listcache.Key{Kind: "search", Query: target.search, Limit: github.PageRequest{Limit: target.limit}.Size()}
	started := view.now()
	fresh := func() tea.Msg {
		ctx, cancel := timeouts.LoadContext()
		defer cancel()
		page, err := client.SearchPullRequests(ctx, target.search, github.PageRequest{Limit: target.limit})
		if err == nil {
			if saveError := cache.Save(key, page.Items, started); saveError != nil {
				slog.Debug("save list cache", "err", saveError)
			}
		} else if listcache.Denied(err) {
			if removeError := cache.Remove(key); removeError != nil {
				slog.Debug("remove list cache", "err", removeError)
			}
		}
		return sectionLoadedMessage{tab: tabIndex, section: sectionIndex, sequence: target.sequence, page: page, err: err}
	}
	if cache == nil || target.sequence != 1 {
		return fresh
	}
	return tea.Sequence(func() tea.Msg {
		items, ok := cache.Load(key)
		if !ok {
			return nil
		}
		return sectionLoadedMessage{tab: tabIndex, section: sectionIndex, sequence: target.sequence, cached: true, page: github.Page[github.PullRequest]{Items: items}}
	}, fresh)
}

// Update implements userinterface.View.
func (view *View) Update(message tea.Msg) (userinterface.View, tea.Cmd) {
	switch message := message.(type) {
	case userinterface.KeysMessage:
		view.globalKeys = message.Global
	case userinterface.OptionsMessage:
		view.options = message.Values
	case userinterface.MarksMessage:
		view.marks = message.Marks
		for i := range view.tabs {
			current := &view.tabs[i]
			current.marks = message.Marks
			current.host = userinterface.ClientHost(view.client)
			if current.anchor != nil {
				current.selectIndex(current.selectedIndex())
			}
			current.search.Refresh(current.searchList())
		}
	case userinterface.ThemeMessage:
		view.theme = message.Theme
	case sectionLoadedMessage:
		view.loaded(message)
	case addlabel.LoadedMessage:
		return view, view.labelling.Loaded(message)
	case addlabel.CheckedMessage:
		return view, view.labelling.Checked(message)
	case tea.KeyPressMsg:
		return view, view.labelling.Key(message)
	case userinterface.PromptResultMessage:
		if len(view.tabs) > 0 {
			current := &view.tabs[view.active]
			return view, current.search.Prompt(message, current.searchList())
		}
	case keys.Message:
		return view, view.handleKey(message)
	}
	return view, nil
}

func (view *View) loaded(message sectionLoadedMessage) {
	if message.tab >= len(view.tabs) || message.section >= len(view.tabs[message.tab].sections) {
		return
	}
	current := &view.tabs[message.tab]
	target := &current.sections[message.section]
	if message.sequence != target.sequence {
		return // superseded by a refresh
	}
	if message.cached {
		if !target.loading {
			return
		}
		target.stale = true
		target.pullRequests = message.page.Items
		if current.anchor != nil {
			current.selectIndex(current.selectedIndex())
		}
		current.search.Refresh(current.searchList())
		return
	}
	target.loading = false
	target.err = message.err
	if message.err != nil && !listcache.Denied(message.err) {
		return // keep the rows from the last good load
	}
	target.stale = false
	if message.err != nil {
		target.pullRequests = nil
	} else {
		target.pullRequests = message.page.Items
	}
	current.search.Refresh(current.searchList())
	if current.total() == 0 {
		current.anchor = nil // start from the top when rows come back
	}
	if current.anchor != nil {
		current.selectIndex(current.selectedIndex())
	}
}

func (view *View) handleKey(message keys.Message) tea.Cmd {
	if len(view.tabs) == 0 {
		return nil
	}
	stored := &view.tabs[view.active]
	displayed := *stored
	displayed.sections = stored.displaySections()
	displayed.marks = pullrequestmarks.Marks{}
	displayed.order = pullrequestrows.Sort{}
	current := &displayed
	defer func() {
		stored.anchor = current.anchor
		stored.window = current.window
		stored.search = current.search
	}()
	switch {
	case key.Matches(message, view.bindings.nextTab):
		return view.switchTab(1)
	case key.Matches(message, view.bindings.previousTab):
		return view.switchTab(-1)
	case key.Matches(message, view.bindings.nextSection):
		message.Each(current.selectedIndex, func() { current.moveSection(1) })
	case key.Matches(message, view.bindings.previousSection):
		message.Each(current.selectedIndex, func() { current.moveSection(-1) })
	case key.Matches(message, view.globalKeys.Down):
		current.move(message.Repeat())
	case key.Matches(message, view.globalKeys.Up):
		current.move(-message.Repeat())
	case key.Matches(message, view.globalKeys.Top):
		current.selectIndex(0)
	case key.Matches(message, view.globalKeys.Bottom):
		if message.Count > 0 {
			current.selectIndex(message.Count - 1)
		} else {
			current.selectIndex(current.total() - 1)
		}
	case key.Matches(message, view.globalKeys.HalfDown):
		current.page(message.Repeat()*max(view.listHeight()/2, 1), view.listHeight())
	case key.Matches(message, view.globalKeys.HalfUp):
		current.page(-message.Repeat()*max(view.listHeight()/2, 1), view.listHeight())
	case key.Matches(message, view.globalKeys.PageDown):
		current.page(message.Repeat()*max(view.listHeight(), 1), view.listHeight())
	case key.Matches(message, view.globalKeys.PageUp):
		current.page(-message.Repeat()*max(view.listHeight(), 1), view.listHeight())
	case key.Matches(message, view.globalKeys.ScrollCursorTop):
		current.scrollCursor((*scroll.Window).ScrollCursorTop, view.listHeight())
	case key.Matches(message, view.globalKeys.ScrollCursorMiddle):
		current.scrollCursor((*scroll.Window).ScrollCursorMiddle, view.listHeight())
	case key.Matches(message, view.globalKeys.ScrollCursorBottom):
		current.scrollCursor((*scroll.Window).ScrollCursorBottom, view.listHeight())
	case key.Matches(message, view.globalKeys.Search):
		return current.search.Start(current.searchList())
	case key.Matches(message, view.globalKeys.NextMatch):
		return current.search.Step(message, true, current.searchList(), view.options.WrapScan())
	case key.Matches(message, view.globalKeys.PreviousMatch):
		return current.search.Step(message, false, current.searchList(), view.options.WrapScan())
	case key.Matches(message, view.globalKeys.Cancel):
		current.search.Clear()
	case key.Matches(message, view.globalKeys.Select):
		return view.openSelected()
	case key.Matches(message, view.globalKeys.Open):
		return view.browseSelected()
	case key.Matches(message, view.globalKeys.Refresh):
		return view.load(view.active)
	default:
		return nil
	}
	return nil
}

// switchTab moves to the next (or previous) tab, wrapping around.
func (view *View) switchTab(step int) tea.Cmd {
	view.active = (view.active + step + len(view.tabs)) % len(view.tabs)
	return view.show(view.active)
}

// listHeight is the rows left for sections under the tab bar and column header.
func (view *View) listHeight() int { return max(0, view.height-2) }

func (view *View) selected() (github.PullRequest, bool) {
	if len(view.tabs) == 0 {
		return github.PullRequest{}, false
	}
	return view.tabs[view.active].selectedPullRequest()
}

// openSelected pushes the PR workspace for the selected pull request, which
// can belong to any repository.
func (view *View) openSelected() tea.Cmd {
	pullRequest, ok := view.selected()
	if !ok {
		return nil
	}
	view.labelling = nil // a run that finishes under the pull request would ask over it
	return userinterface.Push(workspace.New(view.client, pullRequest.Repository, pullRequest.Number,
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
	pullRequest, ok := view.selected()
	if !ok {
		return nil
	}
	open, url := view.open, pullRequest.URL
	return func() tea.Msg {
		if url == "" {
			return userinterface.ErrorMessage{Err: terminaltext.SafeError(fmt.Errorf("pull request %s#%d has no URL", pullRequest.Repository, pullRequest.Number))}
		}
		if err := open(url); err != nil {
			return userinterface.ErrorMessage{Err: terminaltext.SafeError(fmt.Errorf("open %s#%d in browser: %w", pullRequest.Repository, pullRequest.Number, err))}
		}
		return userinterface.InfoMessage{Text: fmt.Sprintf("opened %s#%d in browser", terminaltext.Clean(pullRequest.Repository.String()), pullRequest.Number)}
	}
}

// ActionNames lists the action names of the dashboard, for the check that
// views don't reuse each other's names by accident.
func ActionNames() []string {
	dashboardBindings := View{}.bindings
	var names []string
	for _, action := range dashboardBindings.actions() {
		names = append(names, action.Name)
	}
	return names
}
