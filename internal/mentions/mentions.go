// Package mentions turns the short @handles in a comment into GitHub logins.
// Comments are written in the user's editor, so nothing can complete a name
// while it is typed; instead the text is checked when the editor closes. A
// handle the user gave an alias is replaced by the login it names; any other
// handle that is a login, or the start of exactly one login, is settled, and
// anything else is reported, so the caller can refuse to post it. It is a
// non-UI package with no network access: the caller supplies the aliases and
// the logins.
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

	// inexact is set when some handle was neither an alias, a login an alias
	// names, nor an exact login in any stage.
	inexact bool
}

// NeedsMore reports whether a later stage of logins could still change the
// outcome: some handle was neither an alias, a login an alias names, nor an
// exact login, so it was expanded, ambiguous or unmatched, and a later stage
// may hold the login as typed.
func (result Result) NeedsMore() bool {
	return result.inexact
}

// Resolve settles each @handle of body.
//
// Aliases come first. Their keys are lower case handles and their values the
// logins they stand for; a handle that is a key (without regard to case) is
// replaced by its login, without looking at the stages and even when it is a
// login of its own. A login that is the value of an alias is already settled,
// and so is kept as written, and so is a value with a typed "[bot]" after it:
// that makes a second pass over settled text change nothing, which matters
// because text that was settled but not sent is kept as the draft and settled
// again. A value ending in "[bot]" is matched with that suffix, which the
// scanner does not count as part of a handle. The caller must see to it that
// no value, without its "[bot]", is also a key of another alias.
//
// Any other handle is settled against the stages of logins, in order. A
// handle that is a login in any stage (without regard to case) is kept as
// written, so a login typed in full is never changed into another. Otherwise
// the first stage with a match decides: exactly one login that starts with
// the handle replaces it, and several make it ambiguous and end the search; a
// later stage is tried only when an earlier one matched nothing. When that
// login is the key of an alias, the alias applies to it, as it would have to
// the login typed in full. Handles inside code, links and email addresses, and
// team mentions, are left alone.
//
// The one text this does not keep stable is two mentions with nothing between
// them, such as "@renovate@ali": once the first is written out as
// "renovate[bot]", the scanner counts the second as a mention of its own.
func Resolve(body string, aliases map[string]string, stages ...[]string) Result {
	var builder strings.Builder
	var problems []Problem
	inexact := false
	last := 0
	settled := settledLogins(aliases)
	for _, item := range scan(body) {
		handle := body[item.start:item.end]
		if login, end, ok := fromAliases(body, item, aliases, settled); ok {
			builder.WriteString(body[last:item.start])
			builder.WriteString(login)
			last = end
			continue
		}
		login, candidates, exact := settle(handle, stages)
		inexact = inexact || !exact
		builder.WriteString(body[last:item.start])
		last = item.end
		if candidates == nil {
			if target, found := aliases[strings.ToLower(login)]; found {
				login, last = spell(body, item, target)
			}
			builder.WriteString(login)
			continue
		}
		builder.WriteString(handle)
		if !slices.ContainsFunc(problems, func(problem Problem) bool { return strings.EqualFold(problem.Handle, handle) }) {
			problems = append(problems, Problem{Handle: handle, Candidates: candidates})
		}
	}
	builder.WriteString(body[last:])
	return Result{Body: builder.String(), Problems: problems, inexact: inexact}
}

// botSuffix ends the logins of apps. The scanner stops a handle before it, as
// "[" cannot be part of a handle.
const botSuffix = "[bot]"

// settledLogins is the set of the lower case values of aliases: the logins
// the aliases produce, which a second pass must leave as they are.
func settledLogins(aliases map[string]string) map[string]bool {
	settled := make(map[string]bool, len(aliases))
	for _, login := range aliases {
		settled[strings.ToLower(login)] = true
	}
	return settled
}

// hasBotSuffix reports whether body has "[bot]" at index, in any case.
func hasBotSuffix(body string, index int) bool {
	return len(body)-index >= len(botSuffix) && strings.EqualFold(body[index:index+len(botSuffix)], botSuffix)
}

// spell returns login as the text for the mention and the index of the body
// it continues from. A "[bot]" typed after the handle is the one the login
// ends with, and is not written twice; after any other login it stays where
// it is.
func spell(body string, item mention, login string) (text string, end int) {
	end = item.end
	if hasBotSuffix(body, end) && strings.HasSuffix(strings.ToLower(login), botSuffix) {
		end += len(botSuffix)
	}
	return login, end
}

// fromAliases settles the mention by the aliases alone. It returns the text
// to write in place of the mention and the index of the body it continues
// from (after a "[bot]" that belongs to the mention); ok is false when the
// aliases have nothing to say, and the stages decide.
func fromAliases(body string, item mention, aliases map[string]string, settled map[string]bool) (replacement string, end int, ok bool) {
	handle := body[item.start:item.end]
	if login, found := aliases[strings.ToLower(handle)]; found {
		replacement, end = spell(body, item, login)
		return replacement, end, true
	}
	if hasBotSuffix(body, item.end) {
		withSuffix := body[item.start : item.end+len(botSuffix)]
		if settled[strings.ToLower(withSuffix)] {
			return withSuffix, item.end + len(botSuffix), true
		}
	}
	if settled[strings.ToLower(handle)] {
		return handle, item.end, true
	}
	return "", 0, false
}

// settle returns the login for handle, and whether handle already was a
// login in one of the stages. When it cannot settle, it returns the
// candidates it found, which is a non-nil empty slice for none.
func settle(handle string, stages [][]string) (login string, candidates []string, exact bool) {
	for _, stage := range stages {
		if slices.ContainsFunc(stage, func(candidate string) bool { return strings.EqualFold(candidate, handle) }) {
			return handle, nil, true
		}
	}
	lowered := strings.ToLower(handle)
	for _, stage := range stages {
		var prefixed []string
		for _, candidate := range stage {
			if strings.HasPrefix(strings.ToLower(candidate), lowered) && !slices.ContainsFunc(prefixed, func(other string) bool { return strings.EqualFold(other, candidate) }) {
				prefixed = append(prefixed, candidate)
			}
		}
		switch len(prefixed) {
		case 0:
			continue
		case 1:
			return prefixed[0], nil, false
		default:
			return "", prefixed, false
		}
	}
	return "", []string{}, false
}
