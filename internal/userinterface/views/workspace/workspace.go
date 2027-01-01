// Package workspace is the PR workspace: one screen per pull request made of
// tiled panes. The Files sidebar lists Overview, Comments, and changed files.
// The right pane shows the overview, the conversation index, or a file diff.
package workspace

import (
	"fmt"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/clipboard"
	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/options"
	"github.com/MikePors/strigidae/internal/pullrequestnotes"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/components/addlabel"
	"github.com/MikePors/strigidae/internal/userinterface/components/markdown"
	"github.com/MikePors/strigidae/internal/userinterface/components/scroll"
	"github.com/MikePors/strigidae/internal/userinterface/components/search"
	"github.com/MikePors/strigidae/internal/userinterface/keys"
	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
	"github.com/MikePors/strigidae/internal/userinterface/theme"
)

// contentMode identifies the content shown in the right pane.
type contentMode int

const (
	contentOverview contentMode = iota
	contentComments
	contentFile
)

// commentsEntry identifies a sidebar destination, never a diff file index.
const commentsEntry = -1

// pane identifies which pane has focus.
type pane int

const (
	paneFiles pane = iota
	paneRight
)

// Option configures a View.
type Option func(*View)

// WithClock injects the clock used for relative times.
func WithClock(now func() time.Time) Option { return func(view *View) { view.now = now } }

// WithTheme sets the initial theme. Without it the default dark theme is used
// until the root sends a userinterface.ThemeMessage; a view that pushes a workspace should
// pass its own current theme.
func WithTheme(activeTheme theme.Theme) Option { return func(view *View) { view.theme = activeTheme } }

// WithOpener replaces how `o` opens the pull request URL, which strig's
// startup supplies (the user's browser).
func WithOpener(open func(url string) error) Option { return func(view *View) { view.open = open } }

// WithTimeouts sets the deadlines of the GitHub calls; zero fields select the defaults.
func WithTimeouts(timeouts userinterface.Timeouts) Option {
	return func(view *View) { view.timeouts = timeouts }
}

// WithMentionAliases sets the handles that comments settle to a login before
// any other rule applies (keys lower case; see config.Config.MentionAliases).
func WithMentionAliases(aliases map[string]string) Option {
	return func(view *View) { view.mentionAliases = aliases }
}

// MentionAliases returns the aliases the view settles @handles with, for
// tests of the views that open it.
func (view *View) MentionAliases() map[string]string { return view.mentionAliases }

// WithClipboard sets the system clipboard tool that copy commands use besides
// OSC 52. Without it only OSC 52 is sent.
func WithClipboard(copier clipboard.Copier) Option {
	return func(view *View) { view.clipboard = copier }
}

// Clipboard returns the clipboard tool the view copies with, nil for OSC 52 only.
func (view *View) Clipboard() clipboard.Copier { return view.clipboard }

// WithWrap makes the diff pane wrap long lines instead of cutting them off.
func WithWrap(wrap bool) Option { return func(view *View) { view.wrap = wrap } }

// Wrap reports whether the diff pane wraps long lines.
func (view *View) Wrap() bool { return view.wrap }

// WithTick replaces how the fade of a viewed file is timed, which by default
// is tea.Tick.
func WithTick(tick userinterface.TickFunction) Option { return func(view *View) { view.tick = tick } }

// WithFilePane replaces the right pane's content for a selected file; this is
// the hook for the diff component.
func WithFilePane(pane FilePane) Option { return func(view *View) { view.filePane = pane } }

// View is the PR workspace screen.
type View struct {
	client   github.Client
	timeouts userinterface.Timeouts
	// mentionAliases map a lower-case handle to the login it stands for.
	mentionAliases map[string]string
	repository     github.Repository
	number         int

	now              func() time.Time
	tick             userinterface.TickFunction
	open             func(url string) error
	theme            theme.Theme
	globalKeys       keys.Global
	bind             bindings
	navigationBind   diffBindings // hunk/thread keys, routed to the file pane from either focus
	markdownRenderer *markdown.Renderer
	filePane         FilePane
	edit             EditFunction
	clipboard        clipboard.Copier // nil: OSC 52 only

	sequence           int // latest load request; older results are stale
	pullRequestPending bool
	diffPending        bool
	threadPending      bool
	detailStartsDiff   bool                  // pending detail must start the full refresh
	detailGeneration   int                   // latest detail load; older detail loads are stale
	threadGeneration   int                   // latest thread load or in-place change; older thread loads are stale
	threadLoaded       bool                  // a thread load has succeeded
	threadErr          error                 // why the last thread load failed; cleared when a load starts
	threads            []github.ReviewThread // sorted by file and line
	detail             *github.PullRequestDetail
	diff               DiffState
	diffHead           string // head SHA the diff on screen was loaded for; "" if unknown
	err                error  // load failure while there is nothing to show
	notFound           bool

	commentSequence int // latest compose request; older results are stale
	// writes counts the comment writes in flight, from the start of a write
	// until its result (or its question) arrives; reviews and merges wait for
	// it, and no second write starts meanwhile.
	writes int
	drafts map[string]string // unposted bodies, by thread ID or topLevelDraft

	viewedState map[string]*viewedToggle // by path; see viewedToggle

	wrap             bool             // the diff pane wraps long lines
	hunkMarks        *HunkMarks       // hunks marked reviewed; shared with other workspaces by WithHunkMarks
	hunkFingerprints fingerprintCache // fingerprints of the last file asked about

	wholeFiles       *WholeFiles           // nil: files are coloured hunk by hunk; see wholefile.go
	wholeFilePending map[wholeFileKey]bool // sides being read for this view
	wholeFileRetried map[wholeFileKey]bool // sides read again after running out of time
	wholeFileFailed  map[wholeFileKey]bool // sides that failed in a way that may pass; not asked again by this view

	fileTextPending map[fileTextKey]bool // the texts being read to open gaps of unchanged lines, one per file; see gaptext.go

	window  scroll.Window  // Files pane: over rows
	rows    []int          // the entry each Files pane row shows; see hideviewed.go
	current int            // the entry the right pane shows
	fades   fader          // viewed files about to leave the Files pane
	search  search.State   // over the same rows; Overview never matches
	options options.Values // the `:set` options, sent by the root
	focus   pane
	// pluginCommands are the configured plugins' commands, sent by the root.
	pluginCommands []userinterface.PluginCommand
	// localThreads are every local thread of the program, sent by the root;
	// the ones of this pull request are drawn with the GitHub threads.
	localThreads []userinterface.LocalThread
	// notes are every private note, sent by the root; this pull request's is
	// drawn at the top of the Overview.
	notes pullrequestnotes.Notes
	// noteDraft is the text of the last `:note` that could not be kept; the
	// next one opens on it, so what the user wrote is not lost.
	noteDraft string
	// searchPane is the pane the search being typed belongs to; the prompt's
	// results go to it.
	searchPane     pane
	mode           contentMode
	comments       commentsPane
	searchComments bool
	detailErr      error
	overview       overview
	pickerState
	// labelling is the :add-label in progress or last run, if any; it has its
	// own picker, which owns the keyboard while it is open.
	labelling *addlabel.Flow
	review    reviewFlow // submitting a review (see review.go)
	merge     mergeFlow  // merging the pull request (see merge.go)
	commit    *commitScope

	paneFile   github.ChangedFile // last value given to filePane.SetFile
	paneWidth  int                // size last given to filePane.SetSize
	paneHeight int

	width, height int
}

var (
	_ userinterface.View        = (*View)(nil)
	_ userinterface.Loader      = (*View)(nil)
	_ userinterface.KeyCapturer = (*View)(nil)
	_ userinterface.Commander   = (*View)(nil)
	_ userinterface.Prompter    = (*View)(nil)

	_ userinterface.PluginHost        = (*View)(nil)
	_ userinterface.CommandLineKeeper = (*View)(nil)
)

// New returns the workspace for pull request number in repository.
func New(client github.Client, repository github.Repository, number int, options ...Option) *View {
	view := &View{
		client:         client,
		repository:     repository,
		number:         number,
		focus:          paneRight,
		now:            time.Now,
		tick:           tea.Tick,
		rows:           []int{0, commentsEntry},
		open:           UnavailableBrowser,
		theme:          theme.Default(),
		globalKeys:     keys.DefaultGlobal(),
		bind:           defaultBindings(),
		navigationBind: defaultDiffBindings(),
		edit:           ExecEditor,
		drafts:         map[string]string{},
		viewedState:    map[string]*viewedToggle{},
	}
	for _, option := range options {
		option(view)
	}
	if view.hunkMarks == nil {
		view.hunkMarks = NewHunkMarks()
	}
	view.markdownRenderer = markdown.New(view.theme)
	view.overview = newOverview()
	view.comments.viewport = viewport.New()
	if view.filePane == nil {
		view.filePane = newDiffPane(view.theme, func() time.Time { return view.now() }, view.wrap)
	}
	view.filePane.SetTheme(view.theme)
	view.filePane.SetHighlightSearch(view.options.HighlightSearch())
	view.filePane.SetHunkReviewed(view.hunkReviewed)
	view.filePane.SetHunkHiding(view.hunkHidden, view.hunkFade)
	view.filePane.SetThreadFade(view.threadFade)
	return view
}

// Title implements userinterface.View.
func (view *View) Title() string {
	if view.commit != nil {
		return terminaltext.Clean(fmt.Sprintf("%.8s", view.commit.list[view.commit.selected].SHA))
	}
	return fmt.Sprintf("#%d", view.number)
}

// Loading implements userinterface.Loader.
func (view *View) Loading() bool {
	return view.picker.Loading() || view.pullRequestPending || view.diffPending || view.threadPending || view.review.submitting || view.merge.merging || view.labelling.Loading()
}

// CapturesKeys implements userinterface.KeyCapturer: the file picker, the verdict
// chooser, the label picker and a visual-line selection own the keyboard while
// they are open.
func (view *View) CapturesKeys() bool {
	return view.picker != nil || view.review.chooser != nil || view.labelling.CapturesKeys() || view.visualActive()
}

// visualActive reports whether a line selection is open.
func (view *View) visualActive() bool { return view.filePane.VisualActive() }

// Init implements userinterface.View.
func (view *View) Init() tea.Cmd { return view.load() }

// Resumed implements userinterface.Resumer. Nothing to do yet: the workspace refreshes
// only on R.
func (view *View) Resumed() tea.Cmd { return nil }

// ShortHelp implements userinterface.View.
func (view *View) ShortHelp() []key.Binding {
	if view.mode == contentComments {
		selectKey := view.globalKeys.Select
		selectKey.SetHelp(selectKey.Help().Key, "jump to code")
		return []key.Binding{view.bind.PaneLeft, selectKey, view.bind.Reply, view.bind.ResolveThread, view.globalKeys.Search}
	}
	return []key.Binding{view.bind.PaneLeft, view.bind.PaneRight, view.bind.FilePicker, view.globalKeys.Open}
}

// FullHelp implements userinterface.View. It also registers every multi-key sequence the
// workspace and its file pane react to.
func (view *View) FullHelp() [][]key.Binding {
	if view.commit != nil {
		return view.commitHelp()
	}
	if view.visualActive() && !view.labelling.CapturesKeys() {
		return [][]key.Binding{view.CapturedBindings()}
	}
	if view.mode == contentComments {
		return [][]key.Binding{
			{view.bind.PaneLeft, view.bind.PaneRight, view.bind.NextFile, view.bind.PreviousFile, view.bind.FilePicker},
			{view.bind.OverviewComment, view.bind.Reply, view.bind.ResolveThread},
			view.searchHelp(),
		}
	}
	out := [][]key.Binding{
		{view.bind.PaneLeft, view.bind.PaneRight, view.bind.NextFile, view.bind.PreviousFile, view.bind.FilePicker},
		{view.bind.NextSection, view.bind.PreviousSection, view.bind.Comment, view.bind.OverviewComment, view.bind.Reply, view.bind.Viewed, view.bind.ReviewHunk},
		{view.bind.Visual, view.bind.EditComment, view.bind.DeleteComment, view.bind.ResolveThread},
		view.searchHelp(),
	}
	return append(out, view.filePane.FullHelp()...)
}

// Update implements userinterface.View.
func (view *View) Update(message tea.Msg) (userinterface.View, tea.Cmd) {
	next, command := view.update(message)
	// Whatever the message, the shown file may have changed.
	return next, tea.Batch(command, view.wholeFileSides())
}

func (view *View) update(message tea.Msg) (userinterface.View, tea.Cmd) {
	if command, ok := view.review.update(message, view.reviewEnvironment()); ok {
		return view, command
	}
	if command, ok := view.merge.update(message, view.reviewEnvironment()); ok {
		return view, command
	}
	switch message := message.(type) {
	case tea.WindowSizeMsg:
		view.width, view.height = message.Width, message.Height
		view.layout()
	case userinterface.OptionsMessage:
		hideReviewedChanged := view.options.HideReviewed() != message.Values.HideReviewed()
		view.options = message.Values
		view.wrap = message.Values.Wrap()
		view.filePane.SetWrap(view.wrap)
		if hideReviewedChanged {
			view.filePane.SetHunkHiding(view.hunkHidden, view.hunkFade)
		}
		view.filePane.SetHideResolved(message.Values.HideResolved())
		view.filePane.SetSkipResolved(message.Values.SkipResolved())
		view.filePane.SetRelativeNumber(message.Values.RelativeNumber())
		view.filePane.SetJavaTextBlocks(message.Values.JavaTextBlocks())
		view.filePane.SetHighlightSearch(message.Values.HighlightSearch())
		view.optionsChanged()
	case userinterface.KeysMessage:
		view.globalKeys = message.Global
		view.filePane.SetGlobalKeys(message.Global)
	case userinterface.PluginsMessage:
		view.pluginCommands = message.Commands
	case userinterface.NotesMessage:
		view.notes = message.Notes
		view.overview.invalidate()
	case noteTextMessage:
		if !view.owns(message.origin) {
			return view, nil
		}
		return view, view.noteEdited(message)
	case userinterface.LocalThreadsMessage:
		if view.commit != nil {
			return view, nil
		}
		view.localThreads = message.Threads
		view.setPaneThreads()
		view.layout()
	case userinterface.ThemeMessage:
		view.theme = message.Theme
		view.markdownRenderer = markdown.New(view.theme)
		view.overview.invalidate()
		view.filePane.SetTheme(view.theme)
		view.layout()
	case commitsLoadedMessage:
		return view, view.commitsLoaded(message)
	case commitDiffMessage:
		return view, view.commitLoaded(message)
	case pullRequestLoadedMessage:
		if !view.mine(message.owner, message.repository, message.number, message.sequence) || message.generation != view.detailGeneration {
			return view, nil
		}
		command := view.pullRequestLoaded(message)
		if message.thenDiff {
			command = tea.Batch(command, view.fetchDiff(message))
		}
		return view, command
	case diffLoadedMessage:
		if !view.mine(message.owner, message.repository, message.number, message.sequence) {
			return view, nil
		}
		return view, view.diffLoaded(message)
	case threadsLoadedMessage:
		if !view.mine(message.owner, message.repository, message.number, message.sequence) || message.generation != view.threadGeneration {
			return view, nil
		}
		return view, view.threadsLoaded(message)
	case fadeMessage:
		if message.owner == view {
			return view, view.fadeTicked(message)
		}
	case wholeFileMessage:
		if message.owner == view {
			view.wholeFileRead(message)
		}
	case fileTextWantedMessage:
		if message.pane == view.filePane {
			return view, view.fileTextWanted(message)
		}
	case fileTextMessage:
		if message.owner == view {
			return view, view.fileTextRead(message)
		}
	case viewedMessage:
		if view.viewedMine(message) {
			return view, view.viewedDone(message)
		}
	case editedMessage:
		if !view.composeMine(origin{message.owner, message.repository, message.number}, message.sequence) {
			return view, nil
		}
		return view, view.edited(message)
	case mentionableUsersMessage:
		if !view.composeMine(message.origin, message.sequence) {
			return view, nil
		}
		return view, view.mentionableUsersLoaded(message)
	case postedMessage:
		// A post is never superseded by a later compose, so it is identified
		// by owner, repo and number only.
		if !view.owns(message.origin) {
			return view, nil
		}
		return view, view.posted(message)
	case commentDeletedMessage:
		if !view.owns(message.origin) {
			return view, nil
		}
		return view, view.commentDeleted(message)
	case threadResolvedMessage:
		if !view.owns(message.origin) {
			return view, nil
		}
		return view, view.threadResolved(message)
	case reactionToggledMessage:
		if !view.owns(message.origin) {
			return view, nil
		}
		return view, view.reactionToggled(message)
	case reviewDiscardedMessage:
		if !view.owns(message.origin) {
			return view, nil
		}
		return view, view.reviewDiscarded(message)
	case pullRequestReadMessage:
		if !view.composeMine(message.origin, message.sequence) {
			return view, nil
		}
		return view, view.pullRequestRead(message)
	case pullRequestTextMessage:
		if !view.composeMine(message.origin, message.sequence) {
			return view, nil
		}
		return view, view.pullRequestEdited(message)
	case pullRequestUpdatedMessage:
		if !view.owns(message.origin) {
			return view, nil
		}
		return view, view.pullRequestUpdated(message)
	case draftReadMessage:
		if !view.composeMine(message.origin, message.sequence) {
			return view, nil
		}
		return view, view.draftRead(message)
	case draftChangedMessage:
		if !view.owns(message.origin) {
			return view, nil
		}
		return view, view.draftChanged(message)
	case addlabel.LoadedMessage:
		return view, view.labelling.Loaded(message)
	case addlabel.CheckedMessage:
		return view, view.labelling.Checked(message)
	case addlabel.StaleMessage:
		if message.Owner != view {
			return view, nil
		}
		return view, view.reloadPullRequest() // the label is already on it
	case addlabel.WrittenMessage:
		if message.Owner != view {
			return view, nil
		}
		return view, view.labelWritten(message)
	case commentCheckedMessage:
		if !view.owns(message.origin) {
			return view, nil
		}
		view.writeDone() // the write waits for the answer
		return view, userinterface.Confirm(message.question, message.onYes)
	case commentAgreedMessage:
		if !view.owns(message.origin) {
			return view, nil
		}
		return view, view.commentAgreed(message)
	case commentReadMessage:
		if !view.owns(message.origin) || message.sequence != view.commentSequence { // another editor started meanwhile
			return view, nil
		}
		return view, view.commentRead(message)
	case userinterface.PromptResultMessage:
		if view.searchComments {
			view.syncComments()
			return view, view.comments.search.Prompt(message, view.commentsSearchList())
		}
		if view.searchPane == paneRight {
			return view, view.filePane.SearchPrompt(message)
		}
		return view, view.search.Prompt(message, view.searchList())
	case keys.Message:
		if view.picker != nil {
			return view, nil
		} // the picker accepts raw keys only
		if view.visualActive() {
			return view, view.visualKey(message)
		}
		return view, view.handleKey(message)
	case tea.KeyPressMsg:
		// The label picker is drawn over everything else, so it takes the keys
		// first.
		if view.labelling.CapturesKeys() {
			return view, view.labelling.Key(message)
		}
		if view.visualActive() {
			return view, view.visualKey(keys.Message{Sequence: message.String()})
		}
		if view.review.chooser != nil {
			return view, view.review.chooserKey(message, view.reviewEnvironment())
		}
		if view.picker != nil {
			return view, view.pickerKey(message)
		}
	}
	return view, nil
}
