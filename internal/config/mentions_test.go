package config

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParseMentionAliases(test *testing.T) {
	testCases := []struct {
		name string
		yaml string
		want map[string]string
	}{
		{"none", "wrap: true\n", nil},
		{"one", "mention-aliases:\n  bobby: bob-smith\n", map[string]string{"bobby": "bob-smith"}},
		{"handles are lower-cased and logins kept", "mention-aliases:\n  Bobby: Bob-Smith\n  al_x: dependabot[bot]\n", map[string]string{"bobby": "Bob-Smith", "al_x": "dependabot[bot]"}},
		{"a managed user's login may hold an underscore", "mention-aliases:\n  bob: bob_acme\n", map[string]string{"bob": "bob_acme"}},
		{"an alias for itself", "mention-aliases:\n  bob: bob\n", map[string]string{"bob": "bob"}},
		{"an alias for itself in another case", "mention-aliases:\n  bob: Bob\n", map[string]string{"bob": "Bob"}},
		{"an app under its own name", "mention-aliases:\n  renovate: renovate[bot]\n", map[string]string{"renovate": "renovate[bot]"}},
		{"words YAML types specially are handles", "mention-aliases:\n  yes: a\n  123: b\n  null: c\n", map[string]string{"yes": "a", "123": "b", "null": "c"}},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			configuration, err := Parse("config.yml", []byte(testCase.yaml))
			if err != nil {
				test.Fatal(err)
			}
			if diff := cmp.Diff(testCase.want, configuration.MentionAliases); diff != "" {
				test.Errorf("MentionAliases (-want +got):\n%s", diff)
			}
		})
	}
}

func TestParseMentionAliasesErrors(test *testing.T) {
	testCases := []struct {
		name string
		yaml string
		want string
	}{
		{"not a mapping", "mention-aliases: [a]\n", "config.yml:1: mention-aliases must be a mapping of handles to GitHub logins"},
		{"empty", "mention-aliases: {}\n", "config.yml:1: mention-aliases must be a mapping of handles to GitHub logins"},
		{"nothing after the key", "mention-aliases:\n", "config.yml:1: mention-aliases must be a mapping of handles to GitHub logins"},
		{"bad handle", "mention-aliases:\n  'a b': bob\n", `config.yml:2: mention alias "a b" is not a handle: use letters, digits, hyphens and underscores, with no hyphen at either end and no @`},
		{"handle with an at sign", "mention-aliases:\n  '@bob': bob\n", `config.yml:2: mention alias "@bob" is not a handle: use letters, digits, hyphens and underscores, with no hyphen at either end and no @`},
		{"handle with a leading hyphen", "mention-aliases:\n  -a: bob\n", `config.yml:2: mention alias "-a" is not a handle: use letters, digits, hyphens and underscores, with no hyphen at either end and no @`},
		{"handle with a trailing hyphen", "mention-aliases:\n  a-: bob\n", `config.yml:2: mention alias "a-" is not a handle: use letters, digits, hyphens and underscores, with no hyphen at either end and no @`},
		{"handle that is a list", "mention-aliases:\n  [a, b]: bob\n", "config.yml:2: a handle in mention-aliases must be plain text"},
		{"duplicate ignoring case", "mention-aliases:\n  Bob: x\n  bOB: y\n", `config.yml:3: duplicate mention alias "bOB" (handles ignore case)`},
		{"empty login", "mention-aliases:\n  bob:\n", `config.yml:2: the login of mention alias "bob" must be a non-empty text value`},
		{"login that is a list", "mention-aliases:\n  bob: [a]\n", `config.yml:2: the login of mention alias "bob" must be a non-empty text value`},
		{"bad login", "mention-aliases:\n  bob: not a login\n", `config.yml:2: mention alias "bob": "not a login" is not a GitHub login (letters, digits, hyphens and underscores, starting and ending with a letter or digit; an app ends in [bot])`},
		{"login with an at sign", "mention-aliases:\n  bob: '@bob'\n", `config.yml:2: mention alias "bob": "@bob" is not a GitHub login (letters, digits, hyphens and underscores, starting and ending with a letter or digit; an app ends in [bot])`},
		{"login with a trailing hyphen", "mention-aliases:\n  bob: bob-\n", `config.yml:2: mention alias "bob": "bob-" is not a GitHub login (letters, digits, hyphens and underscores, starting and ending with a letter or digit; an app ends in [bot])`},
		{"login with a trailing underscore", "mention-aliases:\n  bob: bob_\n", `config.yml:2: mention alias "bob": "bob_" is not a GitHub login (letters, digits, hyphens and underscores, starting and ending with a letter or digit; an app ends in [bot])`},
		{"login that is another alias in another case", "mention-aliases:\n  bob: Carol\n  carol: dave\n", `config.yml:2: mention alias "bob": "Carol" is itself an alias; an alias must name a login, not another alias`},
		{"login that is another alias", "mention-aliases:\n  bob: carol\n  carol: dave\n", `config.yml:2: mention alias "bob": "carol" is itself an alias; an alias must name a login, not another alias`},
		{"two aliases for each other", "mention-aliases:\n  a: b\n  b: a\n", `config.yml:2: mention alias "a": "b" is itself an alias; an alias must name a login, not another alias`},
		{"app that is another alias", "mention-aliases:\n  bob: dep[bot]\n  dep: other\n", `config.yml:2: mention alias "bob": "dep" is itself an alias; an alias must name a login, not another alias`},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			_, err := Parse("config.yml", []byte(testCase.yaml))
			if err == nil || err.Error() != testCase.want {
				test.Errorf("error = %v, want %q", err, testCase.want)
			}
		})
	}
}
