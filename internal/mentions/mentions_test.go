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
		{name: "no stages settles nothing", body: "@bob", want: "@bob", wantProblems: []Problem{{Handle: "bob", Candidates: []string{}}}},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			result := Resolve(testCase.body, testCase.stages...)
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
		name string
		body string
		want bool
	}{
		{name: "exact login", body: "@alice-example", want: false},
		{name: "no mentions", body: "plain", want: false},
		{name: "expanded", body: "@alice", want: true},
		{name: "ambiguous only", body: "@al", want: true},
		{name: "unmatched", body: "@zed", want: true},
		{name: "ambiguous and unmatched", body: "@al @zed", want: true},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			if got := Resolve(testCase.body, participants).NeedsMore(); got != testCase.want {
				test.Errorf("NeedsMore() = %v, want %v", got, testCase.want)
			}
		})
	}
}
