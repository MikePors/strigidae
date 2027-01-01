package workspace

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/MikePors/strigidae/internal/github"
	"github.com/MikePors/strigidae/internal/mentions"
	"github.com/MikePors/strigidae/internal/userinterface"
	"github.com/MikePors/strigidae/internal/userinterface/terminaltext"
)

const (
	// maximumMentionablePages bounds how many pages of the repository's
	// mentionable users are read; with 100 to a page that is more than a
	// handle needs searching in.
	maximumMentionablePages = 10
	// maximumListedLogins is how many candidates an ambiguity names.
	maximumListedLogins = 5
)

// mentionableUsersMessage is the repository's mentionable users, read to
// settle handles the pull request's own people did not. It carries the
// compose sequence like an edit result, so a newer compose supersedes it.
type mentionableUsersMessage struct {
	origin   origin
	sequence int
	target   target
	body     string
	logins   []string
	// total is how many users the repository has; more than len(logins) when
	// the list was cut.
	total int
	err   error
}

// participants are the logins of the people on the pull request: its author,
// the reviewers asked, and everyone who commented or reviewed.
func (view *View) participants() []string {
	var logins []string
	add := func(login string) {
		if login != "" {
			logins = append(logins, login)
		}
	}
	if detail := view.detail; detail != nil {
		add(detail.Author)
		for _, reviewer := range detail.ReviewRequests {
			if !reviewer.IsTeam {
				add(reviewer.Name)
			}
		}
		for _, comment := range detail.Comments {
			add(comment.Author)
		}
		for _, review := range detail.Reviews {
			add(review.Author)
		}
	}
	for _, thread := range view.threads {
		for _, comment := range thread.Comments {
			add(comment.Author)
		}
	}
	return logins
}

// checkMentions settles the @handles of a body the editor returned before it
// goes on. The aliases of the config settle first, then the people on the pull
// request; the repository's mentionable users are read only when some handle
// is neither an alias nor a full login of someone on the pull request.
func (view *View) checkMentions(target target, body string) tea.Cmd {
	result := mentions.Resolve(body, view.mentionAliases, view.participants())
	if !result.NeedsMore() {
		return view.mentionsChecked(target, result, 0)
	}
	client, origin, sequence, timeouts := view.client, view.origin(), view.commentSequence, view.timeouts
	load := func() tea.Msg {
		ctx, cancel := timeouts.LoadContext()
		defer cancel()
		message := mentionableUsersMessage{origin: origin, sequence: sequence, target: target, body: body}
		request := github.PageRequest{Limit: github.MaximumPageSize}
		for range maximumMentionablePages {
			page, err := client.ListMentionableUsers(ctx, origin.repository, request)
			if err != nil {
				message.err = err
				return message
			}
			message.logins = append(message.logins, page.Items...)
			message.total = page.Total
			if !page.HasMore() {
				break
			}
			request.After = page.Next
		}
		return message
	}
	return tea.Batch(userinterface.Info("Checking mentions…"), load)
}

// mentionableUsersLoaded settles the handles again with the repository's users
// added as a second source.
func (view *View) mentionableUsersLoaded(message mentionableUsersMessage) tea.Cmd {
	if message.err != nil {
		return userinterface.Error(terminaltext.SafeError(fmt.Errorf("check mentions: %w (your text is kept)", message.err)))
	}
	result := mentions.Resolve(message.body, view.mentionAliases, view.participants(), message.logins)
	return view.mentionsChecked(message.target, result, message.total-len(message.logins))
}

// mentionsChecked sends the body with its handles written out, or refuses it
// and says which handles to fix. unsearched is how many repository users the
// search did not reach.
func (view *View) mentionsChecked(target target, result mentions.Result, unsearched int) tea.Cmd {
	if len(result.Problems) > 0 {
		return userinterface.Error(mentionProblems(view.repository, result.Problems, unsearched))
	}
	// The draft is what gets posted, so a successful post clears it.
	view.drafts[target.draftKey()] = result.Body
	return view.send(target, result.Body)
}

// mentionProblems is the text of the refusal: one clause per handle.
func mentionProblems(repository github.Repository, problems []mentions.Problem, unsearched int) error {
	clauses := make([]string, 0, len(problems))
	for _, problem := range problems {
		handle := "@" + terminaltext.Clean(problem.Handle)
		if len(problem.Candidates) == 0 {
			clauses = append(clauses, handle+" matches nobody on this pull request or in "+terminaltext.Clean(repository.String()))
			continue
		}
		clauses = append(clauses, handle+" could be "+listLogins(problem.Candidates))
	}
	text := "not sent: " + strings.Join(clauses, "; ")
	// Unread users could only settle a handle that matched nobody.
	if unsearched > 0 && slices.ContainsFunc(problems, func(problem mentions.Problem) bool { return len(problem.Candidates) == 0 }) {
		text += fmt.Sprintf(" (the search stopped %d repository users short)", unsearched)
	}
	return errors.New(text + " (your text is kept)")
}

// listLogins names the first few candidates.
func listLogins(logins []string) string {
	shown := logins[:min(len(logins), maximumListedLogins)]
	cleaned := make([]string, len(shown))
	for i, login := range shown {
		cleaned[i] = terminaltext.Clean(login)
	}
	text := strings.Join(cleaned, ", ")
	if more := len(logins) - len(shown); more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return text
}
