# Human tasks

Checks only the maintainer can do, such as live verification against real GitHub. Each item is removed once it's done.

## Live checks

- [ ] **`:commits` in a real terminal against GitHub**. Use a PR that merged its target branch, ideally with two commits touching the same long file.
  1. Compare the full file list with GitHub’s Files changed tab. Note the current file, line and viewed marks. Run `:commits`, type a filter while it loads and check that `esc` returns you to the same place with the same marks.
  2. Open the merge commit. Compare its files and hunks with the commit on GitHub. Press `:q` and verify that files brought in only from the target branch stay out of the full PR, including after `R`.
  3. In a long file, press `G` and refresh with `R`. Check that the cursor stays put. Switch to another commit with the same file via `:commits` and check that the first hunk is visible. Expand hidden lines with `enter` and compare the text and syntax colours with the selected revision.
  4. Try a fork PR and a PR after a force push. Refresh the full PR before reopening `:commits`. Report any missing commits, unexpected files, cursor jumps or API errors with the PR, commit SHA and a screenshot.

- [ ] **`@mentions` in comments, against real GitHub** (#349). The tests use the in-memory client, not GitHub's `mentionableUsers` list or its notifications.
  1. Open a pull request in a repository where other people have commented. Press `C` and write `thanks @` plus the first letters of one commenter's login: strig says `Checking mentions…`, the confirmation shows the full login, and after `y` the comment on github.com mentions that person (a link, not plain text).
  2. Press `C` and mention someone who is in the repository but not on this pull request (a collaborator, by a few letters of the login): strig says `Checking mentions…`, then the confirmation shows the full login. On a large public repository, report how long the check took.
  3. Mention a handle nobody matches (`@zzzzqq`), and a short prefix several people share: nothing is posted, the status bar names the handle (and the candidates), and `C` opens the editor on your text again. Fix it and post.
  4. Mention a real GitHub user who is *not* in the repository: it is refused (`matches nobody on this pull request or in owner/name`). Check that is what you want for the people you mention.
  5. Try a comment with a mention inside `code`, a fenced block and an email address: no check, and it posts as written. Try a reply (`r`) and a new inline comment (`c`) with the same handles.
  6. Report what worked, anything GitHub refused to list, and a screenshot of the refusal.

- [ ] **`mention-aliases` in comments, against real GitHub.** The tests use the in-memory client; the login of an alias is never checked, so only GitHub says what happens to a mention of a person outside the repository.
  1. In the config add `mention-aliases:` with `me2: <your own login>` and `outsider: <the login of a real GitHub user who is not in the repository>`. Open a pull request, press `C` and write `hi @me2 and @outsider`: no `Checking mentions…` for them, and the confirmation shows both full logins. After `y`, check on github.com that both are links, and say whether the outsider is notified or the repository shows any warning.
  2. Press `C`, write `@outsider`, answer `n`, press `C` again and save unchanged: the same question again with the same login, not a refusal. Try the same with an app (`renovate: renovate[bot]`, then `@renovate`): the comment says `@renovate[bot]` both times.
  3. Set `alice: <someone else>` where `alice` is a real participant, and write `@alice`: the other person is mentioned. Remove the alias: `@alice` is kept as before.
  4. On a diff line press `c`, write `@outsider` and publish it by submitting the review (`:review comment -m "test"`, then `y`). Put the cursor on that comment and press `e`: the editor opens on the text as stored, with the full login. Change a word and save: unchanged text only says `comment unchanged`. Answer `y` to the question: the edit goes through, with the same login and no refusal.
  5. Report what GitHub did in each case, with a screenshot of the comment as posted.

- [ ] **Author tabs in the repository list pick from the repository's list, against real GitHub** (#341). The tests use the in-memory client and an injected login, not gh's config or GitHub's search index.
  1. Signed in with `gh auth login` (no `GH_TOKEN` or `GITHUB_TOKEN` set), run `strig -R owner/repo` on a repository where you have an open pull request. Press `l`: the **Me** tab lists your open pull requests with no `from GitHub search` line under the tab bar. Open a new pull request on github.com, press `R`: it shows on **Me** at once (search can take a while to index it).
  2. Quit, run `GH_TOKEN=$(gh auth token) strig -R owner/repo` and press `l`: **Me** says `from GitHub search: recently opened pull requests may be missing` under the tab bar and lists your pull requests from search.
  3. On a repository with more than 500 open pull requests (for example a large public one), add a tab with `user:` set to an active author: All shows its first 100 rows at once and keeps loading; the author tab then shows the warning and its rows come from search; scrolling to the end of All loads more rows.
  4. Report whether the tabs filled as described, how long the 500-row load took, and a screenshot of the warning.

- [ ] **`:add-label` against real GitHub.** The tests use the in-memory client, not GitHub's label mutation or its label list.
  1. In a repository where you have triage access or more, open a pull request and run `:add-label`: a picker lists the repository's labels (the same names as on github.com, in name order). Type to filter, `enter`: `Add label "…" to owner/name#N?`. `n` writes nothing; `:add-label` again and `y` says `Added label …` and the Overview shows the label in its header. Check github.com shows it too. Run `:add-label <name>` with the name in a different case, and with a name that has spaces: same question. A name that does not exist says `no label named …`.
  2. In the dashboard and in the repository pull request list, move the cursor to a pull request (in the dashboard, one from another repository than the checkout) and run `:add-label`: the picker lists *that* pull request's repository's labels, and the label lands on the pull request under the cursor, not the first row.
  3. Try a repository where you only have read access: the status bar shows GitHub's refusal and nothing changes. Try a repository with more than 100 labels: the picker lists them all (up to 1000) and filtering finds one past the first page.
  4. Run `:add-label <name>` for a label the pull request already has (in the pull request, the dashboard and the list; try another case): no question, and `… already has the label …`. In a pull request, add the same label on github.com while the `y/N` is open, then press `y`: nothing is written, the notice says the same, and the Overview shows the label.
  5. Report what worked, what GitHub said in case 3, and any label shown wrongly (colour is not drawn), with a screenshot.

- [ ] **Expanding the unchanged lines between hunks, against real GitHub** (`enter` on a `⋯ N hidden lines` row). The tests use the in-memory client, not GitHub's file contents.
  1. Open a pull request with a modified file that has two hunks far apart, and a first hunk below line 1. The file shows `⋯ N hidden lines` above the first hunk, between the hunks and `⋯ more lines` at the bottom. Put the cursor on one and press `enter`: the lines open after a short wait, 20 at a time (the whole gap when 20 or fewer remain), the cursor stays on the row while lines remain, and the counts are right (compare the line numbers with the file on github.com).
  2. Press `enter` on the bottom row: it becomes `N hidden lines` or goes if the hunk ends the file. Check the old and new numbers of a shown line against the diff on github.com when lines were added or deleted above it.
  3. Press `c` and `V` on a shown line: the status bar says the line is not part of the diff. Press `R`: the gaps close again.
  4. Try a renamed file, a file over 1 MiB and a pull request from a fork. A file GitHub gives no text for says `can't show more lines`, and the gap stays closed. Report which cases worked, how long the wait was, and any wrong count or line, with a screenshot.

- [ ] **A stray `"` in a Java diff colours only its own line, in a real terminal** (#328). The tests check token types, not the colours on screen.
  1. Run `strig -R owner/repo` and open a pull request that changes a Java file inside a Javadoc whose text holds a lone `"` (for example ` * Returns the "name of the user.`), so that the hunk shows that line but not the `/**` that opens the comment (with the opener in the hunk, both this build and `main` colour the line as a comment). The colours from the whole file replace the hunk's within a moment, so a file over 1 MiB is the reliable way to see the hunk's own colours. The lines after the `*/` keep their code colours; only the rest of the comment line is coloured as a string. On `main` they are all one string colour.
  2. Open a change whose hunk starts in the body of a text block (`"""`): the closing `""";` colours only its own line. Open a complete text block too, including one whose opening `"""` has a trailing space: the whole block is one string colour, as before.
  3. Open a change whose hunk starts in the body of a text block whose closing `"""` is the last thing on its line (the next line starts with `.formatted(...)`, say): the lines below it keep their code colours. Run `:set nojavatextblocks`: they turn into one string colour. `:set javatextblocks` puts the code colours back. Both settings need a hunk drawn from its own colours (a file over 1 MiB, or before the whole file arrives).
  4. Report the file, a before/after screenshot (the "before" is a build of `main`), and any line coloured as a string that is not one.

- [ ] **Remapped global keys in a real terminal** (#104). The tests send key messages, not what your terminal sends.
  1. Add a `keys:` section to your config, for example `down: [w, down]`, `help: f5` and `top: t t` (see `docs/config.md`). Run `strig`: `w` and the arrow move down, `f5` opens help, `t t` jumps to the top, and the old keys (`j`, `?`, `g g`) do nothing.
  2. Open a pull request, then a file: the remapped keys still work in the workspace, and the help overlay and the status bar hint (`f5 help`) show your keys.
  3. Try a key your terminal may send differently (`ctrl+h`, `alt+x`, `f1`) and report which work. Then set `keys: {help: g g}`: strig refuses to start with a message naming the config line.
  4. Report the terminal, the keys that did not arrive, and anything that looks wrong in the help overlay.

- [ ] **Private notes in a real terminal** (`:note`). The tests stub the editor and the file.
  1. Open a pull request, run `:note`: your `$EDITOR` opens on an empty file. Write two lines of Markdown and quit the editor. The status bar says `Saved the note on #N` and the Overview shows `Private note (only on this computer)` above the Description.
  2. Quit strig and open the same pull request again: the note is still there. `:note` opens the editor on it; change a word and the Overview updates. Check `~/.local/state/strig/pull-request-notes.json` (or `$XDG_STATE_HOME`) holds it with mode 0600.
  3. Paste a right-to-left mark (U+200F) into the note and save: an error says your text is kept, and `:note` opens on that text again, not on the saved note. Make the editor fail or empty the file: nothing is lost (an error, the note stays). Write a note and `:qa` at once, then reopen strig: the note is there. `:note-delete` asks `y/N`; `n` keeps it, `y` removes it, and the section disappears.
  4. Open another pull request: it has no note. Report anything that looks wrong, with a screenshot of the Overview.

- [ ] **A reply to a review thread does not move the new-commits `+`, against real GitHub** (#295). The tests use a recorded fixture, not what GitHub returns for `viewerLatestReview` after your own thread reply or while you have a pending review. strig takes the commit of your latest submitted review, and a thread reply outside a pending review may be recorded as a review of its own.
  1. In a pull request you have reviewed (a submitted review), have the author push a commit (or push one yourself from a second account's branch). Press `R` in the list: the row shows `+` after the decision glyph.
  2. Reply to one of your old review threads in strig (`r`), without submitting a new review, then go back to the list and press `R`. The `+` should stay, because the new head was never reviewed. If it vanishes, or a `+` appears on a pull request you reviewed at its head, GitHub records the reply as a review; report which.
  3. Start a pending review on a pull request that already has an older submitted review of yours (add a draft comment, don't submit), and push a commit. The row should still show `+`; if it shows nothing, `viewerLatestReview` returns the pending review.
  4. Report the repository, each case's result, and the glyph you saw.

- [ ] **`:sort` against real GitHub** (#312). In a checkout of a repository with more than 100 open pull requests (or with `-R`), run `strig`, then `:sort created`: the tab bar should say `↑ created (100 loaded)`. Hold `j` (or `G`) to page in more rows: they should sort in, the count should grow, and the cursor should stay on its pull request. Press `R`: the sort and the cursor stay. Try `:sort review desc` and `:sort checks`, and in the dashboard `:sort updated` with marks on, then `g t` to a tab that keeps its own order. Report any row that is out of place, a stack drawn apart from its parent, or a cursor that jumps, with a screenshot.

- [ ] **Dashboard mark sections in a real terminal** (#294). Run `strig` outside a checkout with dashboard tabs configured. Mark two rows `:mark later`, then rename one `:mark ahead`; check that the cursor stays in the original section when it has another row. Try `:unmark`, `2]`, `/`, `n` and `N`, then `R` and a teammate tab. Report unexpected cursor movement or missing rows and attach a terminal screenshot. The committed PNGs render the deterministic golden fixtures, not a live GitHub session.

- [ ] **A hunk that starts inside a comment is coloured from the whole file, in a real terminal** (#262). The tests use an in-memory blob reader and check token types, not the colours on screen or a real checkout.
  1. In a checkout of a repository (no `-R`), run `strig` and open a pull request that modifies a file inside a long block comment or docstring, so the hunk starts below the line that opens it. Open the file: the hunk's comment lines may flash code colours, then turn the comment colour without a pause or a message. Take a before/after screenshot (the "before" is a build of `main` from before #268, with `-R`, which keeps per-hunk colours).
  2. Use a pull request from a fork, or whose head you have never fetched: the colours should still change after a moment (strig fetches `refs/pull/<number>/head` once). Afterwards `git status`, `git branch -a` and `.git/FETCH_HEAD` look as before.
  3. Open a modified file over 1 MiB, and one in a pull request while offline: both keep per-hunk colours, and `strig --log-path`'s file says why.
  4. Report the language, whether the colours changed, how long it took, and any pause or message.

- [ ] **Whole-file colours come from the GitHub API when the checkout can't supply them, against real GitHub** (#268). The tests use the in-memory client and fixtures, not real GitHub's `object(expression:)` aliases or REST `sha`.
  1. Run `strig -R owner/repo` and open a pull request that modifies a file inside a long block comment or docstring, so the hunk starts below the line that opens it. Open the file: the hunk's comment lines turn the comment colour after a moment, with no message. Repeat from the dashboard (`strig` outside a checkout).
  2. Open a pull request with more than 300 files (diffed file by file, "large pull request" in the status bar) and a modified file in it: the new side gets whole-file colours (deleted lines, on the old side, stay per-hunk).
  3. Use a pull request from a fork: the colours still change.
  4. Go offline (or revoke the token) and open another file: it keeps per-hunk colours, no message appears, and `strig --log-path`'s file says why (blob id, source `api`, error; no path or text).
  5. Report the repository, which cases worked, how long the colours took, and any pause or message.

- [ ] **An extensionless script is coloured by its shebang, in a real terminal** (#261). The tests check token types, not the colours on screen.
  1. Run `strig -R owner/repo` and open a pull request that changes (or adds) an extensionless script with a `#!/usr/bin/env python3` or `#!/bin/sh` first line, such as `bin/release`. Open the file: the diff should be coloured as Python (or shell), the shebang line included.
  2. Open a file with no extension and no shebang (a `NOTES` file, or a Go file called `main`): it stays one plain colour. In a script whose diff has several hunks, a hunk that starts further down than line 1 is coloured like the first one, whichever you scroll to first, and also when the first hunk is marked reviewed and hidden.
  3. Open a change that swaps the shebang (`#!/bin/sh` for `#!/usr/bin/env python3`): the deleted lines are coloured as shell and the added lines as Python.
  4. Report the file, the language colours you saw, and any extensionless file coloured as the wrong language.

- [ ] **A multi-line comment or string is coloured whole in a hunk, in a real terminal** (#259). The tests check token types, not the colours on screen.
  1. Run `strig -R owner/repo` and open a pull request whose diff has a block comment over several lines (`/* … */`, a Python docstring or a raw string) that opens and closes inside one hunk, as added lines. Every line of it should have the comment (or string) colour, not the code colours.
  2. Open a hunk where a comment opens on a deleted line and closes on a context line: the deleted line is a comment, the context line is not. Scroll a file of several thousand lines: drawing its first screen should not pause noticeably.
  3. Report the language, the colours you saw and any pause.

- [ ] **Fetching a pull request's head never prompts, over HTTPS and SSH** (#267). Only local repositories stand in for the remote in the tests. Reachable from strig once #262 lands; until then, check what strig will run: `git fetch --no-write-fetch-head --refmap= --no-tags --no-auto-maintenance --no-recurse-submodules --quiet -- <remote> refs/pull/<number>/head` with stdin closed, `GIT_TERMINAL_PROMPT=0` and `GIT_SSH_COMMAND='ssh -o BatchMode=yes'`.
  1. Once #262 is merged: in a checkout of a repository you can reach over HTTPS with no stored credentials (`git credential reject`, or a private repository), open a pull request whose blobs are not local and open a modified file. strig must not stop, ask for a username, or draw anything over the TUI; the file just keeps its per-hunk colours.
  2. Repeat with an SSH remote, a passphrase-protected key and no agent (`env -u SSH_AUTH_SOCK strig`). It must not ask for the passphrase or a host key, and must not hang.
  3. With a working login (HTTPS credential helper, or SSH key in an agent), open the same file: the whole-file colours should appear. Afterwards `git status`, `git branch -a`, `git for-each-ref` and `.git/FETCH_HEAD` must look exactly as before.
  4. Report the transport, whether anything prompted or hung, and any ref or `FETCH_HEAD` change.

- [ ] **`o` opens the browser without the token variables, on macOS and Windows** (#145). Only a fake command runner is tested. Linux passed (2026-11-11).
  1. With no `GH_BROWSER`, no `BROWSER` and no gh config `browser` set, open a pull request in strig and press `o`. The default browser should open the pull request and nothing should be printed over the TUI. Do this on macOS and on Windows (Windows now runs `rundll32 url.dll,FileProtocolHandler` as a child process instead of an in-process call).
  2. On macOS, run `GH_TOKEN="$(gh auth token)" GH_BROWSER='sh -c "env > /tmp/env.txt" --' strig` (a real token, since strig logs in with it), press `o` on a pull request, then check `/tmp/env.txt` without printing it whole: `grep -cE '^(GH_TOKEN|GITHUB_TOKEN|GH_ENTERPRISE_TOKEN|GITHUB_ENTERPRISE_TOKEN)=' /tmp/env.txt` must print `0`, and `grep -E '^(PATH|HOME)=' /tmp/env.txt | cut -d= -f1` should list `PATH` and `HOME`. No browser opens in this step. Delete `/tmp/env.txt` afterwards.
  3. Report the platform, whether the browser opened, anything drawn over the TUI, and any token variable found in `/tmp/env.txt`.

- [ ] **Comments pane in a real terminal** (#233).
  1. Run `strig -R owner/repo`, open a test PR containing PR comments, review summaries, resolved and outdated threads, and drafts. Select Comments below Overview, then try `:comments unresolved` and `:comments all`.
  2. Search for text in a reply with `/`, move with `n` / `N`, and confirm the matching conversation expands. Read a long conversation with `ctrl+d` / `ctrl+u`; resize below 80 columns and use `h` / `l` to switch focus.
  3. Press `enter` on a current thread, including a deleted-side thread and a hidden resolved thread. Check the exact code/thread is selected. Run `:comments` to return. An outdated thread must stay in Comments with a notice; `o` must open its permalink. Check a review summary's permalink too.
  4. Reply to and resolve a test review thread from Comments, checking the confirmation and the result on GitHub. Repeat with local plugin results: writes and browser opening must be refused. Report any wrong target, missing content, or terminal overflow.

- [ ] **Local threads survive restarting strig** (#202). Only files in a temporary directory are tested.
  1. Configure a `lines` plugin with `show: thread` (for example `docs/plugins.md`'s `ask`), open a pull request, move onto a diff line and run `:ask why?`. Wait for the answer, then quit (`:qa`) and start `strig` again on the same pull request. The question and the answer should be back on the same lines.
  2. Run `:ask` with a plugin that takes a while, quit while the thread says `waiting for an answer…`, start `strig` again and open the pull request. The thread should say `no answer: strig was closed`.
  3. Check `~/.local/state/strig/local-threads/<host>/<owner>/<name>/<number>.json` exists, is readable only by you, and that deleting the directory removes the saved answers. Report anything on screen that looks different after the restart.

- [ ] **`Tab` completes on the command line in a real terminal** (#208). Only synthetic key events are tested; terminals differ in what they send for `shift+tab`.
  1. In a pull request list, press `:` then `Tab`. The first command fills in and a one-line list of every command appears just above the command line, the current one highlighted. `Tab` and `shift+tab` should move through it and wrap.
  2. Type `:set no` then `Tab`, and `:theme ` then `Tab`. Option and theme names should cycle. Type a character: the list closes and the match stays.
  3. Open a pull request: `:` `Tab` should now offer its commands (`:approve`, `:merge`, …) and not `:create`. Shrink the terminal to under 30 columns and check the list scrolls with `…` and never wraps.
  4. Report any terminal where `shift+tab` does nothing or types a character.

- [ ] **`:create` and `:create-draft` create pull requests on GitHub** (#173). The `createPullRequest` mutation and the branch listing have only been tested against the fake client and fixtures.
  1. In a test repository, push a branch with at least one commit that differs from `main`. Run `strig` in the checkout and open the pull request list.
  2. Run `:create`. The head picker should open with your current branch under the cursor; `enter`. The base picker should not list that branch and should have the default branch under the cursor; `enter`. The editor opens empty: write a title, a blank line and a body, close it, answer `y`. The new pull request should open in strig and appear in the list; check title, body, head, base and that it is not a draft on github.com.
  3. Push a second branch and run `:create-draft`. No `y/N` should be asked; check on github.com that it is a draft.
  4. Run `strig -R <owner>/<repo>` from outside the checkout (or with `-R`) and run `:create`: no head should be preselected.
  5. `esc` in each picker should cancel quietly; an empty title in the editor should show an error and create nothing.
  6. **Error case:** run `:create` again with the same head as step 2 (a pull request is already open) and, separately, a head branch that has no commits beyond the base (create one with `git branch no-commits main` and push it). The status bar should show GitHub's message. Report the wording.

- [ ] **`:edit-pull-request` edits a pull request's title and body on GitHub** (#174). The `updatePullRequest` mutation and the `viewerCanUpdate` field have only been tested against the fake client and fixtures.
  1. Open a test PR you may edit in strig and run `:edit-pull-request`. The editor should open with the title, a blank line, then the body.
  2. Change both, close the editor, and answer `y`. strig should say `Pull request updated` and the Overview should show the new title and description; check both on github.com.
  3. Run it again and close the editor without changes. It should say `no changes`.
  4. Delete the title line's text and close. It should show an error and send nothing.
  5. Open a pull request you can't edit (someone else's, in a repo where you only have read access) and run the command. It should say `you can't edit this pull request` before opening an editor.

- [ ] **`:copy-filename` and `:copy-url` reach the system clipboard** (#172, #171). Only the fake copier is tested.
  1. On macOS, inside tmux with no `set-clipboard` setting in your tmux config, open a pull request, select a file and run `:copy-filename` and `:copy-url`, then paste elsewhere. Report whether it pasted.
  2. On Linux (Wayland with `wl-copy`, and X11 with `xclip` or `xsel` if you can), do the same inside and outside tmux. Report which tool was used and whether it pasted.
  3. Check nothing was printed on the screen, and `strig --log-path` shows no clipboard error.

- [ ] **`:copy-url` in the dashboard and the repository pull request list reaches the system clipboard** (#296). Only the fake copier is tested.
  1. Run `strig` with no arguments (dashboard). Move the cursor onto a row in a section other than the first (`]`), run `:copy-url`, and paste elsewhere. Report whether the pasted URL is that row's pull request.
  2. Run `strig` in a checkout (or `-R owner/name`) to get the repository list. Move the cursor with `j`, run `:copy-url`, paste, and report whether it is the row's pull request URL. Try it on another tab (`l`) too.
  3. Do both inside and outside tmux, on the platforms from the entry above. Check nothing was printed on the screen and `strig --log-path` shows no clipboard error.

- [ ] **`:discard-review` deletes a pending review on GitHub** (#139, merged in #143). The delete call (GraphQL `deletePullRequestReview`) has only been tested against the fake client.
  1. On a test PR, add two or three inline draft comments, so you have a pending review.
  2. Run `:discard-review`. The question should name the number of drafts. Answer `y`.
  3. strig should say `Pending review discarded`, the drafts should disappear from strig, and the pending review should be gone on github.com.
  4. Run `:discard-review` again. It should say `no pending review`.
  5. **Submitted elsewhere:** start a pending review again, run `:discard-review`, and leave the `y/N` open. Submit the review on github.com, then answer `y` in strig. strig re-reads before deleting, so it should say `no pending review` and delete nothing.
  6. **GitHub's answer for a submitted review** (outside strig). The code assumes deleting a review that is no longer pending gives an error other than not-found. Take the node ID of the review you just submitted (`gh api graphql -f query='{repository(owner:"<owner>",name:"<repo>"){pullRequest(number:<N>){reviews(last:1){nodes{id state}}}}}'`), then run `gh api graphql -f query='mutation{deletePullRequestReview(input:{pullRequestReviewId:"<id>"}){clientMutationId}}'`. Report the error GitHub returns.

- [ ] **`:react` adds and removes a reaction on GitHub** (#156). The `addReaction` / `removeReaction` calls have only been tested against the fake client.
  1. On a test PR with a review comment in a thread, open it in strig and move the diff cursor onto the comment's text (not the thread's first line).
  2. Run `:react`. The picker should be titled with the comment's author and list the 8 reactions with their counts. Choose `+1` with `enter`.
  3. strig should say `reacted 👍`, and the comment should show 👍 with a count in strig and on github.com.
  4. Run `:react +1` on the same comment. strig should say `removed 👍`, and the reaction should be gone on github.com.
  5. Run `:react` with the cursor on a diff line. It should say `move onto a comment to react to it`.

- [ ] **`:react` on Overview targets the description and top-level comments** (#158). The `addReaction` / `removeReaction` calls have only been tested against the fake client.
  1. Open a test PR that has a description, top-level comments, a review summary and a review thread.
  2. In Overview run `:react`. The first picker should list Description, then top-level comments with author and a short body snippet; it must omit review summaries and review threads. Choose the description, then choose `+1` in the 8-reaction picker.
  3. strig should say `reacted 👍`, and the comment should show 👍 with a count in strig and on github.com.
  4. Run `:react +1` on the same comment. strig should say `removed 👍`, and the reaction should be gone on github.com.
  5. On Overview run `:react heart`, choose a top-level comment, and verify the reaction toggles without a second picker. Escape at either picker stage in separate attempts and verify GitHub is unchanged. Run `:react bogus` and verify it reports the valid names without opening a picker.
  6. Repeat with the diff unavailable and verify Overview reactions still work. While a write is busy, invoke `:react` and verify no picker opens. If GitHub times out after a write may have landed, verify the appropriate Overview or review-thread content reloads.

- [ ] **Plugin commands in a real terminal** (#200). The runs, the selection and the quit are tested with fake programs and key events, never in a real terminal.
  1. Put a small plugin in your config, for example a program `~/bin/strig-echo` (`chmod +x`) that starts with `#!/bin/sh` and holds `cat > /tmp/strig-request.json; echo '{"name":"notice","data":{"text":"got it"}}'`, and `plugins: [{command: echo, on_run: ["~/bin/strig-echo"], target: lines}]`. Open a pull request, select a file, move onto a diff line and run `:echo hello there`. The status bar should show a spinner briefly and then `got it`. `/tmp/strig-request.json` should have `"arguments":"hello there"`, your repository (with the right `host`), the pull request number and head, the file path, `side`, `line`, `startLine` and an `excerpt` of the line with three lines either side, each starting with `+`, `-` or a space.
  2. Press `V`, `j` twice, then `:` and run `:echo`. The command line should open over the selection; `esc` should close it and leave the selection (try that first). The request should hold `startLine` and `line` of the selection, and the selection should end after the run. Report anything odd about how the selection looks while the command line is open.
  3. Add a second plugin with `target: pull-request` that is a `#!/bin/sh` script ending in `exec sleep 30` (the `exec` matters: strig kills only the plugin process, so a plain `sleep 30` child would outlive it and keep running after you quit); it prints its notice before the `exec`. Run it from the Files pane and the Overview: the spinner should run for the whole time. Run it a second time while the first is still going: it waits its turn (the spinner stays on until both are done). Close the pull request with `:q` meanwhile: nothing should be shown when it finishes, and the plugin process should keep running until it ends (`pgrep -f` the program).
  4. Start the slow plugin and quit with `:qa` during the run: strig should exit at once (well under two seconds) and the plugin process should be gone (`pgrep`). Start two runs (one waiting) and quit: the second must never start.
  5. Make a plugin that runs `cat /dev/tty` (and one that prints `hi` to `/dev/tty`). Run it: it should fail at once (no such device or address), type nothing into strig, and nothing should be drawn over the screen. Report the status bar text.
  6. Make a plugin that prints `{"name":"notice","data":{"text":"\u001b[2J\u001b]0;pwned\u0007x"}}`: the status bar should show harmless text, the screen must not clear and the terminal title must not change.

- [ ] **Plugin answers as local threads in a real terminal** (#201). The thread, its states and its refusals are tested with fake runners and key events, never in a real terminal.
  1. Put a plugin in your config, for example `plugins: [{command: ask, on_run: ["~/bin/strig-ask"], target: lines, show: thread}]`, where `~/bin/strig-ask` is a `#!/bin/sh` script that runs `cat >/dev/null; sleep 3; echo '{"name":"answer","data":{"text":"It is **bounded** by `Retry`."}}'`. Open a pull request, move onto a diff line and run `:ask why does this retry?`. A thread should appear under the line at once: `you` with your question, then `answer (local, not on GitHub)` with `waiting for an answer…` in a muted colour. After three seconds the answer replaces the waiting line, drawn as Markdown. Report how it looks next to a real thread.
  2. Make the script print `{"name":"error","data":{"text":"no model"}}` instead: the second comment should read `no answer: no model` in the error colour. Run with `timeout: 1s` and the sleep: it should read `no answer:` followed by the timeout text.
  3. With the cursor on the thread (header, then each comment), try `r`, `x`, `e`, `D`, `:react +1`, `:resolve`: each says `this answer is local to strig, not on GitHub: nothing to <action>`, asks nothing and opens no editor. On a real thread in the same file, `x` still asks `y/N`.
  4. Run `:ask` while the sleep is running, then `:q` before it ends, and open the same pull request again from the list: the thread should be there and, once the run ends, answered. Quit strig: the answer is gone on the next start (it is kept in memory only).
  5. Push a new commit to the pull request's branch (or use another pull request head), press `R`: the thread should show `[outdated]`, muted, after the last row of its file. Report whether that reads clearly.
  6. Make the script print an answer with terminal escapes (`\u001b[2J\u001b]0;pwned\u0007x`): the screen must not clear and the terminal title must not change.

## #293 — pull request marks

- [ ] **Marks survive a restart, in a real terminal** (#293). The tests write to a temporary directory and render to text.
  1. Run `strig` (dashboard, or in a checkout the list), move onto a row, and run `:mark waiting on author`. The status bar says `Marked #N: waiting on author` and a MARK column appears after the title. `:mark` with no text says `:mark needs a name`. `:mark w` then `Tab` completes to the mark in use.
  2. `:unmark` on a row with no mark says `#N has no mark`; on the marked row it says `Unmarked #N` and the column goes when no row is marked.
  3. Mark two rows, quit with `:qa`, start `strig` again: the marks are still there. Find the file with `strig --log-path` (same directory, `pull-request-marks.json`).
  4. Narrow the terminal: the MARK column should go before any other column. Report the width where it went and whether it looked right in your theme.
  5. Quit, replace the file's content with `not json`, start `strig`: the status bar shows the read error once. `:mark x` says it was not saved; quit and check the file still holds `not json`. Restore or delete the file afterwards.

## #92 — cached list startup

- With `gh` logged in (no token environment override), run `strig -R OWNER/REPO`,
  wait for the list, and exit with `:q`. Start it again with a slow or disconnected
  network: cached rows should show `(stale)` immediately and remain on transient
  failure. Press `R` after reconnecting; fresh rows should replace them and the
  label should disappear.
- Repeat with `strig` outside a checkout for dashboard sections, and switch tabs
  with `g t`. Report any cursor jumps or labels clipped at your terminal size.
- Switch `gh` accounts on the same host and restart: the previous account's rows
  must not appear. Repeat with a token environment override: no cache is reused.
- Stop strig, delete its cache directory (see README), and restart: normal live
  loading should work. Report OS, terminal size, and any unexpected behavior.

- [ ] **`FileText` reads a file's text at a commit from real GitHub** (#260). The GraphQL `object(expression: "<commit>:<path>")` query has only been tested against hand-written fixtures. Nothing calls it now (the whole-file colours use `BlobTexts`, #268), so this needs a throwaway `main` that calls `network.New(...).FileText`; keep the entry until `FileText` is used or removed.
  1. Against a real pull request's head commit (the full 40-character SHA), read a small text file the pull request touches. The returned text should match `git show <sha>:<path>` exactly, including line endings and a missing final newline.
  2. Read a binary file (for example a PNG) and a text file over about 1 MB. Each should fail with `ErrNoFileText`, not `ErrNotFound`. Report the size at which a text file starts to come back as truncated, if it does.
  3. Read a path that does not exist at that commit, a path that was added by a later commit, and a directory path. Each should fail with `ErrNotFound`.
  4. Report any case where the text came back wrong or the error was not the one above.

## #36 — image rendering prototype

- Run `go run ./cmd/imageprobe -protocol kitty` in Ghostty and
  `go run ./cmd/imageprobe -protocol iterm2` in WezTerm. Press `r` once the
  screen appears. Report terminal version and whether the gradient appears.
- Scroll with `j`/`k` until the image is partially and fully outside the pane.
  Toggle the covering overlay with `h`, resize, and press `r` again. Report
  missing images, stale pixels, overlap with text, or literal placeholder glyphs.
- Quit with `q`; check that the shell has no remaining image or altered cursor.
  This checks visible artifacts only: the queued Kitty delete may flush after
  the alternate screen has been left, so it does not prove image-store cleanup.
  The iTerm2 path is a diagnostic for repaint ordering, not a completed fallback.
  See `docs/design/36-inline-images.md` for the implementation gate.
- Attach screenshots or recordings and terminal versions. Record TERM,
  COLORTERM and any multiplexer. Run directly in each terminal first: truecolor
  is needed for the Kitty identifier, and the probe does not wrap tmux APC
  passthrough. Also run the Kitty probe in WezTerm to check its installed version.

- [ ] **`-m <message>` on `:approve`, `:request-changes` and `:review`, against real GitHub** (#332). The tests use the in-memory client.
  1. On a pull request someone else wrote (GitHub refuses approvals and change requests on your own), run `:approve -m "Looks good"`: no editor opens, the question reads `Approve #N in owner/repo?`, and after `y` the review on github.com is an approval with the summary `Looks good`. Try `:approve -m ""`: an approval with no summary. On a pull request with a pending review that already has a summary, `:approve -m ""` and `:approve -m x` show what happens to that summary on github.com, and report it.
  2. Run `:request-changes -m Please fix the tests` and `:review comment -m A thought`, answering `y`: each shows on github.com with its summary. Add a draft comment first, then `:request-changes -m ""`: it sends the review with the draft comment and no summary. With no drafts, `:request-changes -m ""` says `empty review` and sends nothing.
  3. Run `:approve -m` (no text), `:approve --empty` and `:review -m hi`: each gives an error and starts nothing. Bare `:review` still opens the chooser, and `:review approve` skips it and opens the editor.
  4. Report anything that looks wrong, such as quotes kept in the summary or text lost from the end.
