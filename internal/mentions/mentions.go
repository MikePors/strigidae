// Package mentions turns the short @handles in a comment into GitHub logins.
// Comments are written in the user's editor, so nothing can complete a name
// while it is typed; instead the text is checked when the editor closes. A
// handle that is a login, or the start of exactly one login, is settled;
// anything else is reported, so the caller can refuse to post it. It is a
// non-UI package with no network access: the caller supplies the logins.
package mentions

import (
	"slices"
	"strings"
)

// Problem is a handle that could not be settled.
type Problem struct {
	// Handle is as written, without the "@".
	Handle string
	// Candidates are the logins the handle could mean; empty when it matches
	// none (and no stage was left to try), several when it is ambiguous.
	Candidates []string
}

// Result is a body with its settled handles written out in full.
type Result struct {
	// Body is the text with each settled short handle replaced by its login.
	// It is only fit to post when Problems is empty.
	Body string
	// Problems lists each handle that was not settled, once, in the order
	// they appear.
	Problems []Problem
}

// NeedsMore reports whether a later stage of logins could still settle a
// problem: some handle matched nothing so far.
func (result Result) NeedsMore() bool {
	return slices.ContainsFunc(result.Problems, func(problem Problem) bool { return len(problem.Candidates) == 0 })
}

// Resolve settles each @handle of body against the stages of logins, in
// order. A handle is settled by the first stage that has an exact match
// (without regard to case), which keeps it as written, or else exactly one
// login that starts with it, which replaces it. A stage with several logins
// that start with the handle makes it ambiguous and ends the search: a later
// stage is tried only when an earlier one matched nothing. Handles inside
// code, links and email addresses, and team mentions, are left alone.
func Resolve(body string, stages ...[]string) Result {
	var builder strings.Builder
	var problems []Problem
	last := 0
	for _, item := range scan(body) {
		handle := body[item.start:item.end]
		login, candidates := settle(handle, stages)
		builder.WriteString(body[last:item.start])
		last = item.end
		if candidates == nil {
			builder.WriteString(login)
			continue
		}
		builder.WriteString(handle)
		if !slices.ContainsFunc(problems, func(problem Problem) bool { return strings.EqualFold(problem.Handle, handle) }) {
			problems = append(problems, Problem{Handle: handle, Candidates: candidates})
		}
	}
	builder.WriteString(body[last:])
	return Result{Body: builder.String(), Problems: problems}
}

// settle returns the login for handle. When it cannot, it returns the
// candidates it found, which is a non-nil empty slice for none.
func settle(handle string, stages [][]string) (login string, candidates []string) {
	lowered := strings.ToLower(handle)
	for _, stage := range stages {
		var prefixed []string
		for _, candidate := range stage {
			loweredCandidate := strings.ToLower(candidate)
			switch {
			case loweredCandidate == lowered:
				return handle, nil
			case strings.HasPrefix(loweredCandidate, lowered) && !slices.ContainsFunc(prefixed, func(other string) bool { return strings.EqualFold(other, candidate) }):
				prefixed = append(prefixed, candidate)
			}
		}
		switch len(prefixed) {
		case 0:
			continue
		case 1:
			return prefixed[0], nil
		default:
			return "", prefixed
		}
	}
	return "", []string{}
}
