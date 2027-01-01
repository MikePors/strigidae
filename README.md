# strigidae

A terminal UI for reviewing GitHub pull requests, with vim keybindings.

The binary is called `strig`.

> **Status:** pre-alpha. See the [milestones](https://github.com/MikePors/strigidae/milestones) for what is planned, and [CONTRIBUTING.md](CONTRIBUTING.md) to help.

## Building from source

Requires Go (any recent version; the `go` command fetches the exact toolchain pinned in `go.mod`).

```sh
make build        # builds ./bin/strig
./bin/strig --version
make test         # go test -race ./...
make check        # everything CI runs: fmt, lint, test, tidy, govulncheck, actionlint
make lint         # golangci-lint (tools are pinned in tools/<name>/go.mod)
```

Or install directly:

```sh
go install github.com/MikePors/strigidae/cmd/strig@latest
```

## Dashboard

Run `strig` outside a git checkout, or in one with no GitHub remote (and without `-R`), to see the dashboard: one tab per entry in the config (by default a single "Me" tab), each tab showing its sections stacked, with pull requests from any repository. `g t` / `g T` switch tabs, `]` / `[` jump between sections, `enter` opens the pull request, `o` opens it in the browser and `R` refreshes the tab, and `/` searches the rows: type to jump to the first match, `enter` keeps the search (matching rows get a marker), `n` / `N` move to the next / previous match and `esc` clears it. The repository's pull request list and the Files pane of a pull request search the same way. In a pull request, `/` searches whichever pane has focus: the Files pane's paths, or the shown file's diff lines and comment threads (only what is drawn; the cursor row shows `>` instead of the marker); each pane keeps its own query, and showing another file clears the diff's. Inside a checkout with a GitHub remote, or with `-R owner/repo`, strig shows that repository's pull requests instead. That list has tabs too: **All** (every open pull request), then one per entry in the config's `tabs:` (by default **Me**) with the repository's open pull requests by that tab's `user`; the tabs' sections are not used there. strig loads the repository's open pull requests once, 100 at a time up to 500 (the first 100 show at once, the rest load in the background), and each author tab picks its user's pull requests from that list, so a pull request GitHub's search hasn't indexed yet still shows; an author tab shows its loading state until the whole list is in. An author tab uses GitHub search instead when the repository has more than 500 open pull requests, or when it is `@me` and gh's config doesn't record your login (for example when only `GH_TOKEN` is set); it then says `from GitHub search: recently opened pull requests may be missing` under the tab bar. `l` / `h` (or `g t` / `g T`) switch to the next / previous tab; each tab keeps its own cursor and search, and `R` on any tab reloads the list once for every tab that uses it, plus the search of each tab that searches and has been shown. Stacked pull requests (one whose base branch is another open pull request's head branch in the same repository) are drawn under their parent in that list, with the title indented two spaces per level. A checkout whose remote is on a host strig doesn't know (another forge, or a GitHub Enterprise host you are not signed in to) still exits with an error; pass `-R owner/repo` there.

Opening a pull request focuses the right pane with its Overview selected, so
`ctrl+d` immediately scrolls the description. Press `h` to focus the Files pane
and `l` to return to the overview or diff.

On Overview, `:react` opens a target picker for the description and top-level
comments, followed by the reaction picker. `:react <name>` opens the same target
picker and toggles the named reaction. Escape cancels either stage without
writing; review summaries and inline review threads are not Overview targets.

In the dashboard and the repository pull request list, the `RV` column shows the review decision (`✓` approved, `✗` changes requested, `?` review required) and, after it, a `+` when you have reviewed the pull request and its head commit has moved since your latest submitted review, so re-review work stands out. Only your own submitted reviews count (a dismissed one still does, a pending one doesn't), and comments or reviews from other people don't. The `+` comes from GitHub, so it works across machines and for reviews submitted on the web. On the selected row, which is drawn in one colour, the `+` is told apart by its shape.

The `CF` column shows `!` for a pull request whose branch conflicts with its base, so it can't merge until the conflicts are resolved. On a wide terminal the column is headed `CONFLICTS` and spells the word out, as long as that leaves the title at least 40 columns; otherwise it stays `CF` and `!`. GitHub works this out lazily, so a pull request it hasn't checked yet shows nothing until a later refresh.

## List cache

Dashboard sections and repository PR lists start with their last successful
results, marked `stale`, while a fresh request runs. The repository list caches
its whole list of open pull requests (up to 500) once every page is in, and the
author tabs that pick from it show their part of the snapshot too; a tab that
uses GitHub search caches its first page. After a restart, All shows the
snapshot until the first live page arrives, then fills in the rest as the other
pages load; author tabs keep their part of the snapshot until the whole list is
in. A snapshot of 500 may mean the list reached the cap, so author tabs search
until the live list shows it fits. Past 500 the All tab loads further rows as
you scroll. A successful
refresh replaces them (including an empty result) and removes the label. A
network failure keeps the cached rows; an authentication or access failure clears
them. Opening a PR still loads its details and diff from GitHub.

Snapshots are accepted for up to 24 hours at startup. This cutoff does not remove
rows already displayed during a long session. The cache uses the platform cache
directory: `$XDG_CACHE_HOME/strig` or `~/.cache/strig` on Linux,
`~/Library/Caches/strig` on macOS, and `%LocalAppData%/strig` on Windows. Stop strig
and delete that directory to clear it; expired files are ignored, not automatically
deleted.

Entries are separated by GitHub host, active `gh` account, repository, and query.
Caching is disabled when the account cannot be established locally, including
when an environment token overrides `gh` authentication. Only list summaries are
stored, never tokens, headers, PR details, or diffs. Summaries can contain private
repository information; files are created with owner-only permissions on Unix.
Missing, corrupt, or unwritable caches do not stop live loading.

## Inspect a single commit

In a pull request, run `:commits`. Type part of a short SHA or commit title to
filter the list, use the arrow keys to move, and press `enter` to open a commit
or `esc` to cancel. You can start typing while the list loads. If the request
fails or returns no commits, press `esc` to close the picker.
Use `{` and `}` to move between files, or `f` to pick one.

GitHub can return only the latest 250 commits on a large PR. When the list is
incomplete, the picker shows how many commits loaded out of the total. Filtering
searches only those commits. If GitHub supplies no text diff for a file, use
`o` to open the commit in the browser.

The commit view is read-only. Use `:commits` again to switch commits or `:q`
to return to your place in the full PR. The full view always uses GitHub's PR
file list and diff against the target branch. Files brought in by a merge can
appear in that commit without being added to the full PR view.
GitHub returns at most 3,000 files per commit. Strig warns when the list
reaches that limit because additional files may be missing.

## Syntax colours in a diff

Code in a diff is coloured by language, picked from the file name or else from a
`#!` first line. Each hunk is coloured on its own at first. A modified,
renamed or copied file is then read whole, so a hunk that starts inside a
comment or string opened above it is coloured right. When strig runs in a
checkout of the pull request's repository (not with `-R`), it reads the file
from the checkout by the blob ids on the diff's `index` line; if the checkout
lacks them, strig fetches the pull request's head once
(`refs/pull/<number>/head`, writing no ref and never prompting). Whatever the
checkout can't supply (with `-R`, on the dashboard, outside a checkout, or
after a failed fetch) is read from the GitHub API, both sides of a file in one
request. For a large pull request loaded file by file only the new side has a
blob id, so the old side keeps the per-hunk colours. Files over 1 MiB a side,
binary files, and anything that can't be read or takes more than 5 seconds to
colour keep the per-hunk colours; the reason goes to the log.

## Comments across a pull request

Select **Comments** below Overview in the Files pane, or run `:comments`, to
browse conversations across every file. `j` / `k` select a conversation and
expand its replies; `ctrl+d` / `ctrl+u` scroll long conversations. `/` searches
authors, paths, states, and full comment bodies, including collapsed replies;
`n` / `N` move between matching conversations and `esc` clears the search.

`enter` jumps to the selected review thread in the diff; `:comments` returns to
the same conversation. Outdated threads without a current location stay in the
pane. `o` opens a conversation's GitHub permalink, `r` replies to a review
thread, `x` resolves or unresolves it after confirmation, and `C` composes a
PR comment. `:comments unresolved` shows only unresolved review threads;
`:comments all` restores every conversation. Drafts and local plugin results
are labelled separately. Files and resolved threads hidden in the diff still
appear in Comments. `R` refreshes; failed sources retain their prior content
with a visible notice.

## Mentions in comments

Comments are written in your editor, so strig cannot complete a name while you type. Instead it checks every `@handle` when the editor closes (comments, replies, new inline comments and edits of your comments; not review summaries). A handle that is a login is kept as you wrote it, wherever that login is found, so `@bob` is never turned into `@bob-smith` when `bob` is a user. A handle that is the start of exactly one login is replaced by that login, so `@ali` becomes `@alice` (case does not matter). Logins are looked for among the people on the pull request (its author, the reviewers asked, and everyone who commented or reviewed) and the repository's mentionable users (the people GitHub lets you mention in it, at most the first 1000). The repository's users are read from GitHub only when a handle is not already a full login of someone on the pull request; for a short handle the people on the pull request win over the repository's. It never looks across all of GitHub, so a typo cannot reach a stranger. A handle nobody matches, or one that starts several logins, stops the comment: nothing is sent, the status bar names the handle and its candidates (`not sent: @al could be alice, alan`), and your text is kept, so the same key opens the editor on it again. If the repository's users cannot be read, the comment stops too. Handles inside code (`` `code` `` and fenced blocks), links and email addresses, escaped ones (`\@name`) and team mentions (`@organization/team`) are left alone. Someone who is not on the pull request and not among the repository's mentionable users cannot be mentioned yet.

## Checks, merge state and reviewers

In a pull request, the Overview lists the head commit's checks (failing first) in a "Checks (N)" section, reached with `]` / `[`. `:checks` opens the same list as a picker; `enter` opens the selected check in the browser. A check is not shown once a later run of the same job (same workflow, event and job name) has replaced it; a run from another event is a separate check. The header's "checks passing / failing / running" is worked out from the checks listed: failing if any failed or was cancelled, else running if any is pending, else passing. GitHub's own state is used only when not every check could be listed (for example, more than 100). The header shows conflicts, "behind base" or "blocked" when one stands in the way of merging, and each reviewer with a mark: `✓` approved, `✗` changes requested, `•` commented, `?` requested and not yet reviewed.

## Editing the title and body

`:edit-pull-request` (in a pull request, whatever pane has focus) opens `$VISUAL` / `$EDITOR` on the pull request's current title and body: the title on the first line, then the body (one blank line after the title is optional). When you close the editor it asks `y/N`, then updates both on GitHub. If the title or body changed on GitHub while you were editing, it asks again instead of overwriting. An empty title is an error, unchanged text says `no changes`, and GitHub must allow you to edit the pull request (`you can't edit this pull request` otherwise).

`:ready` and `:draft` (in a pull request, whatever pane has focus) take it out of draft and put it back. Each asks `y/N` (`Mark #N ready for review?`, `Convert #N to a draft?`), then reloads so the header shows the new state. They refuse with a notice when the pull request is already in that state (`this pull request is not a draft`, `this pull request is already a draft`) or is closed or merged, and while a review, merge or comment is being saved. GitHub's refusals (no permission, a plan without drafts) show in the status bar.

## Creating a pull request

In a repository's pull request list (any tab; not the dashboard), `:create` and `:create-draft` open a pull request from one of the repository's branches into another. First a picker lists the repository's branches (from GitHub) for the head, with the checkout's current branch preselected when strig runs in a checkout (with `-R` nothing is preselected); then a second picker lists the same branches without the head for the base, with the default branch preselected. `esc` in either picker cancels. Then `$VISUAL` / `$EDITOR` opens on an empty file: the title on the first line, then the body (one blank line after the title is optional); an empty title is an error and nothing is created. `:create` asks `y/N` before publishing; `:create-draft` creates a draft at once. On success the list refreshes and the new pull request opens. GitHub's refusals (no commits between the branches, a pull request already open for the head, ...) show in the status bar. The head branch must already be pushed to the repository; strig does not push, and heads from forks are not supported.

## Labels

`:add-label [name]` adds a label to a pull request, after a `y/N` (`Add label "bug" to acme/widgets#12?`). It works in a pull request (whatever pane has focus), where it reloads afterwards so the Overview shows the label, and in the dashboard and a repository's pull request list, on the pull request under the cursor (`no pull request to label` when there is none). `:add-label bug` names the label (case does not matter; the rest of the line is the name, so `good first issue` needs no quotes); `:add-label` alone opens a picker of the repository's labels (type to filter, `enter` chooses, `esc` cancels). A name that is not a label of the repository is an error (`no label named "x" in acme/widgets`); strig does not create labels. In a pull request it is refused while a review, merge or comment is being saved. GitHub decides who may label (triage access or more) and its refusals show in the status bar. The pull request is read before the question and again after the `y`, so a label it already has is refused (`acme/widgets#12 already has the label "bug"`) instead of asked about, and in a pull request the screen then reloads. It has no key.

## Clipboard

`:copy-url` copies the open pull request's URL, and `:copy-filename` the selected file's path, in two ways. In the dashboard and in a repository's pull request list, `:copy-url` copies the URL of the pull request under the cursor (in whichever section it is); with no row there it says `no pull request URL to copy`. It has no key. It sends the OSC 52 terminal escape, which also works over SSH, and it pipes the text to the first clipboard tool found on `PATH`: `pbcopy` on macOS; on Linux `wl-copy` (when `WAYLAND_DISPLAY` is set), then, when `DISPLAY` is set, `xclip -selection clipboard`, then `xsel --clipboard --input`. With no tool (or no display), only OSC 52 is used; a terminal that ignores OSC 52 then copies nothing. Over SSH the remote machine's tool fills the remote clipboard, so OSC 52 is what reaches your local one: inside tmux add `set -g set-clipboard on` to `~/.tmux.conf`, and allow OSC 52 in your terminal.

## Pull request marks

`:mark <text>` gives the pull request under the cursor a private mark such as `waiting on author`, and `:unmark` removes it. They work in the dashboard (in whichever section) and in a repository's pull request list, and have no key. A mark is at most 40 characters, with no control characters; marking again replaces it. The status bar says `Marked #12: waiting on author` or `Unmarked #12`. A MARK column after the title shows the mark (cut at 16 columns) in both lists, but only while some row has one, and it is the first column to go on a narrow terminal. On each dashboard tab, marked pull requests move out of the configured sections into sections named after their marks, sorted by mark name (case-sensitive) and then most recently updated first (or in the tab's `:sort`). Each appears once, and only if one of that tab's configured sections returned it within its limit. Marking keeps the cursor in its section rather than following the pull request. After `:mark ` `Tab` offers the marks already in use. Marks are kept only on your machine, never sent to GitHub, and are filed by host, repository and number, in `pull-request-marks.json` next to the log file (`strig --log-path` prints the directory). If that file can't be read, strig says so at start, still lets you mark for that session, and never overwrites the file.

## Pull request notes

`:note` in a pull request opens your `$EDITOR` on a private note about it, so you can keep longer, multi-line thoughts (what you've checked, what to ask, what's left) without any risk of posting them. It works from any pane and has no key. Save and quit the editor and the status bar says `Saved the note on #12`; the note is then shown at the top of the Overview under `Private note (only on this computer)`, drawn as Markdown. `:note` again edits it. Text that is unchanged says `no changes`, and an empty file is an error and not a deletion, so a failed editor can't lose a note, and text strig can't save (a character it refuses, say) is kept, so the next `:note` opens on it instead of on the saved note; `:note-delete` removes it after a `y/N`. A note has no length limit worth knowing about (1 MiB), may hold newlines and tabs but no other control characters, and is never sent to GitHub. Notes are filed by host, repository and number, in `pull-request-notes.json` next to the log file (`strig --log-path` prints the directory), so they are there the next time you open the pull request. If that file can't be read, strig says so at start, still lets you write notes for that session, and never overwrites the file. For a short label that shows in the lists, use [marks](#pull-request-marks).

## Sorting lists

`:sort <key> [asc|desc]` reorders the rows of the current tab in the dashboard or a repository's pull request list, in strig: it never runs a new search. The keys are `number`, `title`, `author` (both A to Z, ignoring case), `created`, `updated` (oldest first), `review` (approved, changes requested, review required, then none), `checks` (failing, running, passing, then none), `comments` (fewest first) and `draft` (ready ones first); `desc` reverses the order, and with no direction it is `asc`. `:sort default` goes back to GitHub's order. Each tab keeps its own sort until you change it, through refreshes; on the dashboard every section of the tab, and every mark section, is sorted on its own. Rows that sort equal are ordered by number, so they don't move on refresh, and the cursor stays on the same pull request. In the repository list stacked pull requests stay under their parent: the top-level rows are sorted, and each one's stacked rows are sorted beneath it. The right end of the tab bar shows the sort, such as `↑ created`; while more pull requests exist than are loaded (the list is still loading, it has more than 500, or a tab that searches has more pages) it adds how many rows the sort covers (`↑ created (100 loaded)`), and rows from later pages sort in as they arrive. It has no key, and after `:sort ` `Tab` offers the keys.

## Command line

Every action, its default keys and its `:command` are listed in [docs/keys.md](docs/keys.md), a page generated from the code (`make keys-docs` regenerates it).

`:` opens the command line. `Tab` completes the command name you are typing, and after `:set ` an option name (with its `no` form), after `:help ` a help topic or command, after `:theme ` a theme name, after `:mark ` the marks in use and after `:sort ` the sort keys. `:help` lists the topics: `:help keys` is the key help (the same as `?`) and `:help config` lists every option with its value, default and meaning. `:help <command>` describes any built-in or configured plugin command, including its usage, keys and supported views, even from another view. Topics take precedence: `:help config` shows options; `:help :config` describes a plugin named `config`. In any help overlay `/` searches the rows (matching rows are marked while `hlsearch` is on), `n` / `N` move between matches, the first `esc` clears the search and the next closes the overlay. When completing the command name itself, only commands that work in the current view are offered. The first `Tab` fills in the first match and lists all matches just above the command line; `Tab` moves to the next match and `shift+tab` to the previous one, both wrapping. Typing a character keeps the match shown and closes the list, `enter` runs the line as shown, and `esc` cancels it.

In a diff, `V` starts a line selection for a comment. Use `j`/`k` or counts such as `5j` (the starting line plus five more lines), and `gg`/`G` to extend toward the top/bottom. Selections stop at hunk boundaries and cannot mix added and deleted lines. Press `c` to comment or `esc` to cancel.

To check that code kept its content when it moved (tests from one file to another, say), select the lines it had before with `V` and press `M` to keep them as side A, then select the lines it has now (in another hunk or file) and press `M` again. While A is kept, the right pane's title ends with `A kept: …` (when it fits), and `V` says so. The diff pane then shows the difference from A to B, with white space at the start and end of lines ignored, so a re-indented but otherwise unchanged block shows no changes. Its line numbers are the files' own: A's on the left, B's on the right. The title names each side's lines and whether they are old (deleted) or new. `esc` closes it, from either pane, and so does choosing another file; while it is open, comments, searching and other actions on the diff are refused with a notice until you do. `:compare-reset` forgets a side A you no longer want. A keeps the text it had when you selected it, even if the pull request gets new commits meanwhile. Each side is one selection: it stays in one hunk and does not mix added and deleted lines. Two selections too large to compare (a few thousand lines each) are refused and leave A kept, so you can select fewer lines for B. `V` is not available in the read-only view of a single commit (`:commits`), so lines there cannot be compared.

In a diff, a `⋯ N hidden lines` row stands for unchanged lines the diff leaves out: above the first hunk, between two hunks, and below the last (shown as `⋯ more lines` until the file has been read). `enter` on it shows up to 20 more of them, reading the file from GitHub the first time; a gap of 20 lines or fewer opens whole. Lines shown this way are plain context: GitHub takes comments only on lines of the diff, so `c` and `V` on them say so. A refresh closes the gaps again.

## Configuration

strig reads an optional YAML config (tabs and the search queries behind their sections) from `$XDG_CONFIG_HOME/strig/config.yml` (default `~/.config/strig/config.yml`); `--config <path>` overrides it and `strig --config-path` prints the location in use. See [docs/config.md](docs/config.md) and [docs/config.example.yml](docs/config.example.yml). The yes/no options (`wrapscan`, `hlsearch`, `wrap` for long diff lines, `hideviewed` for the Files pane, `hidereviewed` for reviewed hunks, `autoviewed` to mark a file viewed once all its hunks are reviewed, `hideresolved` to leave resolved comment threads out of the diff, `skipresolved` so `)` / `(` jump over resolved threads, `relativenumber` to number diff rows by distance from the cursor, and `javatextblocks` to read a line of only `"""` in a Java hunk as the end of a text block) can be set there or with `:set` while strig runs (`:set` alone lists the ones changed from their defaults, `:set all` lists every one). The `keys` key changes the keys of the shared bindings (movement, paging, search, help and the command line); the action names are in [docs/keys.md](docs/keys.md). The `timeouts` key sets how long strig waits for GitHub: `request` (default 10s) for small calls and writes, `load` (default 30s) for diffs, details, threads and PR lists. Colour themes (bundled ones, or any Base16/Base24 scheme file; `strig --list-themes`; `:theme <name or file>` switches while strig runs) are described in [docs/themes.md](docs/themes.md). The `plugins` key adds commands to the pull request workspace that run a program of your own (see [docs/plugins.md](docs/plugins.md)).

## License

[MIT](LICENSE)
