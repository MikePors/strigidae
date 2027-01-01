package mentions

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestResolve(test *testing.T) {
	participants := []string{"alice-example", "Bob-Example", "alan-example"}
	repository := []string{"carol-example", "carla-example", "alice-other"}
	testCases := []struct {
		name         string
		body         string
		stages       [][]string
		aliases      map[string]string
		want         string
		wantProblems []Problem
	}{
		{name: "no mentions", body: "plain text", stages: [][]string{participants}, want: "plain text"},
		{name: "exact login is kept as written", body: "hi @alice-example!", stages: [][]string{participants}, want: "hi @alice-example!"},
		{name: "exact match ignores case and keeps the writing", body: "hi @ALICE-EXAMPLE", stages: [][]string{participants}, want: "hi @ALICE-EXAMPLE"},
		{name: "unique prefix is expanded", body: "ping @bob please", stages: [][]string{participants}, want: "ping @Bob-Example please"},
		{name: "prefix match ignores case", body: "ping @BOB", stages: [][]string{participants}, want: "ping @Bob-Example"},
		{name: "exact beats a longer login", body: "@al", stages: [][]string{{"al", "alice"}}, want: "@al"},
		{
			name: "ambiguous prefix is a problem", body: "ping @al", stages: [][]string{participants}, want: "ping @al",
			wantProblems: []Problem{{Handle: "al", Candidates: []string{"alice-example", "alan-example"}}},
		},
		{
			name: "no match is a problem with no candidates", body: "ping @zed", stages: [][]string{participants}, want: "ping @zed",
			wantProblems: []Problem{{Handle: "zed", Candidates: []string{}}},
		},
		{name: "a later stage settles what the first matched nothing of", body: "@carol", stages: [][]string{participants, repository}, want: "@carol-example"},
		{
			name: "an ambiguous earlier stage is not rescued by a later one", body: "@al", stages: [][]string{participants, {"alvin-example"}}, want: "@al",
			wantProblems: []Problem{{Handle: "al", Candidates: []string{"alice-example", "alan-example"}}},
		},
		{
			name: "the later stage can be ambiguous too", body: "@car", stages: [][]string{participants, repository}, want: "@car",
			wantProblems: []Problem{{Handle: "car", Candidates: []string{"carol-example", "carla-example"}}},
		},
		{name: "a login in a later stage beats a prefix in an earlier one", body: "@bob", stages: [][]string{{"bob-smith"}, {"bob"}}, want: "@bob"},
		{name: "a login in a later stage beats an ambiguity in an earlier one", body: "@al", stages: [][]string{participants, {"al"}}, want: "@al"},
		{name: "a code span that opens a line is not a fence", body: "```x``` @bob\nmore @bob", stages: [][]string{participants}, want: "```x``` @Bob-Example\nmore @Bob-Example"},
		{name: "a participant wins over a repository user with the same prefix", body: "@alice", stages: [][]string{participants, repository}, want: "@alice-example"},
		{
			name: "several mentions", body: "@bob and @alice-example and @zed", stages: [][]string{participants},
			want: "@Bob-Example and @alice-example and @zed", wantProblems: []Problem{{Handle: "zed", Candidates: []string{}}},
		},
		{
			name: "a repeated bad handle is reported once", body: "@zed @ZED @zed", stages: [][]string{participants}, want: "@zed @ZED @zed",
			wantProblems: []Problem{{Handle: "zed", Candidates: []string{}}},
		},
		{name: "start and end of the body", body: "@bob", stages: [][]string{participants}, want: "@Bob-Example"},
		{name: "punctuation ends a handle", body: "(@bob), @bob. @bob: @bob?", stages: [][]string{participants}, want: "(@Bob-Example), @Bob-Example. @Bob-Example: @Bob-Example?"},
		{name: "a trailing hyphen is not part of the handle", body: "@bob- yes", stages: [][]string{participants}, want: "@Bob-Example- yes"},
		{name: "a handle on the next line", body: "hi\n@bob", stages: [][]string{participants}, want: "hi\n@Bob-Example"},
		{name: "an email address is left alone", body: "write to a@bob.example", stages: [][]string{participants}, want: "write to a@bob.example"},
		{name: "a code span is left alone", body: "run `git log @zed` now", stages: [][]string{participants}, want: "run `git log @zed` now"},
		{name: "a double backtick span is left alone", body: "``a ` @zed``", stages: [][]string{participants}, want: "``a ` @zed``"},
		{name: "an unclosed backtick does not hide the rest", body: "a ` @bob", stages: [][]string{participants}, want: "a ` @Bob-Example"},
		{name: "a fenced block is left alone", body: "text @bob\n```go\n@zed := 1\n```\nafter @bob", stages: [][]string{participants}, want: "text @Bob-Example\n```go\n@zed := 1\n```\nafter @Bob-Example"},
		{name: "a tilde fence is left alone", body: "~~~\n@zed\n~~~", stages: [][]string{participants}, want: "~~~\n@zed\n~~~"},
		{name: "an unclosed fence runs to the end", body: "@bob\n```\n@zed", stages: [][]string{participants}, want: "@Bob-Example\n```\n@zed"},
		{name: "a shorter fence does not close a longer one", body: "````\n```\n@zed\n````\n@bob", stages: [][]string{participants}, want: "````\n```\n@zed\n````\n@Bob-Example"},
		{name: "a link destination is left alone", body: "[home](https://example.com/@zed) @bob", stages: [][]string{participants}, want: "[home](https://example.com/@zed) @Bob-Example"},
		{name: "an autolink is left alone", body: "<https://example.com/@zed> <me@zed.example>", stages: [][]string{participants}, want: "<https://example.com/@zed> <me@zed.example>"},
		{name: "a bare URL is left alone", body: "see https://example.com/@zed", stages: [][]string{participants}, want: "see https://example.com/@zed"},
		{name: "an escaped at sign is left alone", body: `\@zed`, stages: [][]string{participants}, want: `\@zed`},
		{name: "a team mention is left alone", body: "@acme/reviewers please", stages: [][]string{participants}, want: "@acme/reviewers please"},
		{name: "a lone at sign is left alone", body: "meet @ noon, a @-sign", stages: [][]string{participants}, want: "meet @ noon, a @-sign"},
		{name: "a handle followed by a non-ASCII letter is not a login", body: "@bobé", stages: [][]string{participants}, want: "@bobé"},
		{name: "an alias replaces its handle", body: "ping @robert", aliases: map[string]string{"robert": "Bob-Example"}, stages: [][]string{participants}, want: "ping @Bob-Example"},
		{name: "an alias is found without regard to case", body: "ping @ROBERT", aliases: map[string]string{"robert": "bob-example"}, stages: [][]string{participants}, want: "ping @bob-example"},
		{name: "an alias beats an exact login", body: "@alice-example", aliases: map[string]string{"alice-example": "carol-example"}, stages: [][]string{participants}, want: "@carol-example"},
		{name: "an alias beats a unique prefix", body: "@bob", aliases: map[string]string{"bob": "alan-example"}, stages: [][]string{participants}, want: "@alan-example"},
		{name: "an alias settles what would be unmatched or ambiguous", body: "@al @zed", aliases: map[string]string{"al": "alice-example", "zed": "zed-example"}, stages: [][]string{participants}, want: "@alice-example @zed-example"},
		{name: "an alias is the whole handle, not a prefix", body: "@robertson", aliases: map[string]string{"robert": "bob-example"}, stages: [][]string{participants}, want: "@robertson", wantProblems: []Problem{{Handle: "robertson", Candidates: []string{}}}},
		{name: "without a matching alias the old rules apply", body: "@bob @ali", aliases: map[string]string{"robert": "carol-example"}, stages: [][]string{participants}, want: "@Bob-Example @alice-example"},
		{name: "an alias in code is left alone", body: "`@robert` @robert", aliases: map[string]string{"robert": "bob-example"}, stages: [][]string{participants}, want: "`@robert` @bob-example"},
		{name: "an alias for an app takes the suffix typed after the handle", body: "@renovate[bot] hi", aliases: map[string]string{"renovate": "renovate[bot]"}, stages: [][]string{participants}, want: "@renovate[bot] hi"},
		{name: "an alias for an app adds the suffix", body: "@renovate hi", aliases: map[string]string{"renovate": "renovate[bot]"}, stages: [][]string{participants}, want: "@renovate[bot] hi"},
		{name: "the suffix is read without regard to case", body: "@renovate[BOT]", aliases: map[string]string{"renovate": "renovate[bot]"}, stages: [][]string{participants}, want: "@renovate[bot]"},
		{name: "a suffix after an alias for a person stays", body: "@bobby[bot]", aliases: map[string]string{"bobby": "bob-example"}, stages: [][]string{participants}, want: "@bob-example[bot]"},
		{name: "the login of an alias is kept even when nobody has it", body: "@stranger", aliases: map[string]string{"bobby": "stranger"}, stages: [][]string{participants}, want: "@stranger"},
		{name: "the login of an alias is kept instead of expanded", body: "@al", aliases: map[string]string{"bobby": "al"}, stages: [][]string{participants}, want: "@al"},
		{name: "the login of an alias is kept in any case", body: "@STRANGER", aliases: map[string]string{"bobby": "Stranger"}, stages: [][]string{participants}, want: "@STRANGER"},
		{name: "the login of an alias is kept with a suffix typed after it", body: "@al[bot]", aliases: map[string]string{"bobby": "al"}, stages: [][]string{participants}, want: "@al[bot]"},
		{name: "the login of an alias is kept with a suffix in any case", body: "@stranger[BOT]", aliases: map[string]string{"bobby": "Stranger"}, stages: [][]string{participants}, want: "@stranger[BOT]"},
		{name: "the login of an app alias is kept however it is written", body: "@Dependabot[BOT]", aliases: map[string]string{"dep": "dependabot[bot]"}, stages: [][]string{participants}, want: "@Dependabot[BOT]"},
		{name: "an alias applies to the login a short handle expands to", body: "@ali", aliases: map[string]string{"alice-example": "zelda"}, stages: [][]string{participants}, want: "@zelda"},
		{name: "an alias applies to an expanded login, taking the suffix typed after the handle", body: "@reno[bot]", aliases: map[string]string{"renovate": "renovate[bot]"}, stages: [][]string{{"renovate"}}, want: "@renovate[bot]"},
		{name: "a mention right after a suffix taken by an alias", body: "@renovate[bot]@bobby", aliases: map[string]string{"renovate": "renovate[bot]", "bobby": "bob-example"}, stages: [][]string{participants}, want: "@renovate[bot]@bob-example"},
		{name: "no stages settles nothing", body: "@bob", want: "@bob", wantProblems: []Problem{{Handle: "bob", Candidates: []string{}}}},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			result := Resolve(testCase.body, testCase.aliases, testCase.stages...)
			if result.Body != testCase.want {
				test.Errorf("body = %q, want %q", result.Body, testCase.want)
			}
			if diff := cmp.Diff(testCase.wantProblems, result.Problems); diff != "" {
				test.Errorf("problems (-want +got):\n%s", diff)
			}
		})
	}
}

func TestNeedsMore(test *testing.T) {
	participants := []string{"alice-example", "alan-example"}
	testCases := []struct {
		name    string
		body    string
		aliases map[string]string
		want    bool
	}{
		{name: "exact login", body: "@alice-example", want: false},
		{name: "no mentions", body: "plain", want: false},
		{name: "expanded", body: "@alice", want: true},
		{name: "ambiguous only", body: "@al", want: true},
		{name: "unmatched", body: "@zed", want: true},
		{name: "ambiguous and unmatched", body: "@al @zed", want: true},
		{name: "an alias needs no more", body: "@zed", aliases: map[string]string{"zed": "zed-example"}, want: false},
		{name: "an alias and an unmatched handle", body: "@zed @yan", aliases: map[string]string{"zed": "zed-example"}, want: true},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			if got := Resolve(testCase.body, testCase.aliases, participants).NeedsMore(); got != testCase.want {
				test.Errorf("NeedsMore() = %v, want %v", got, testCase.want)
			}
		})
	}
}

// A body that was settled but not sent is kept as the draft and settled
// again, so settling settled text must change nothing.
func TestResolveIsStableOnItsOwnResult(test *testing.T) {
	participants := []string{"alice-example", "bob-example"}
	testCases := []struct {
		name    string
		body    string
		aliases map[string]string
		stage   []string
	}{
		{name: "a login nobody has", body: "cc @bobby", aliases: map[string]string{"bobby": "stranger"}},
		{name: "a login that starts another", body: "cc @bobby", aliases: map[string]string{"bobby": "al"}},
		{name: "an app, typed short", body: "cc @renovate", aliases: map[string]string{"renovate": "renovate[bot]"}},
		{name: "an app, typed in full", body: "cc @renovate[bot]", aliases: map[string]string{"renovate": "renovate[bot]"}},
		{name: "an app that is not a key", body: "cc @bobby", aliases: map[string]string{"bobby": "renovate[bot]"}},
		{name: "an alias for itself", body: "cc @bob", aliases: map[string]string{"bob": "bob"}},
		{name: "a person and an app", body: "@bobby and @dep and @alice", aliases: map[string]string{"bobby": "zed", "dep": "dependabot[bot]"}},
		{name: "a short handle that expands to an alias", body: "cc @ali", aliases: map[string]string{"alice-example": "zelda"}},
		{name: "a short handle that expands to an app alias", body: "cc @reno", aliases: map[string]string{"renovate": "renovate[bot]"}, stage: []string{"renovate"}},
		{name: "a suffix after an alias for someone nobody has", body: "cc @bobby[bot]", aliases: map[string]string{"bobby": "stranger"}},
		{name: "a suffix after an alias for a login that starts another", body: "cc @bobby[bot]", aliases: map[string]string{"bobby": "al"}},
		{name: "a suffix typed after the login of an alias", body: "cc @al[bot]", aliases: map[string]string{"bobby": "al"}},
		{name: "a login of mixed case", body: "cc @bobby @Stranger", aliases: map[string]string{"bobby": "Stranger"}},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			stage := participants
			if testCase.stage != nil {
				stage = testCase.stage
			}
			first := Resolve(testCase.body, testCase.aliases, stage)
			if len(first.Problems) > 0 {
				test.Fatalf("first pass problems: %v", first.Problems)
			}
			second := Resolve(first.Body, testCase.aliases, stage)
			if second.Body != first.Body || len(second.Problems) > 0 {
				test.Errorf("second pass = %q (problems %v), want %q again", second.Body, second.Problems, first.Body)
			}
		})
	}
}
