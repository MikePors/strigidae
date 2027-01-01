package config

import (
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// botSuffix ends the login of an app.
const botSuffix = "[bot]"

// aliasLogin is what an alias may name: a GitHub login, which for an
// enterprise's managed users may also hold underscores (name_company), or the
// login of an app.
var aliasLogin = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9_-]*[A-Za-z0-9])?(?:\[bot\])?$`)

// mentionAliases reads the mapping of handles to the logins they stand for.
// The logins are not checked against GitHub: an alias is the user's word.
func (parser *parser) mentionAliases(node *yaml.Node, config *Config) {
	if node.Kind != yaml.MappingNode || len(node.Content) == 0 {
		parser.fail(node, "mention-aliases must be a mapping of handles to GitHub logins")
		return
	}
	aliases := map[string]string{}
	for i := 0; i+1 < len(node.Content); i += 2 {
		handleNode, loginNode := node.Content[i], node.Content[i+1]
		if handleNode.Kind != yaml.ScalarNode {
			parser.fail(handleNode, "a handle in mention-aliases must be plain text")
			return
		}
		if !handle.MatchString(handleNode.Value) {
			parser.fail(handleNode, "mention alias %q is not a handle: use letters, digits, hyphens and underscores, with no hyphen at either end and no @", handleNode.Value)
			return
		}
		lowered := strings.ToLower(handleNode.Value)
		if _, duplicate := aliases[lowered]; duplicate {
			parser.fail(handleNode, "duplicate mention alias %q (handles ignore case)", handleNode.Value)
			return
		}
		target := parser.stringValue(loginNode, fmt.Sprintf("the login of mention alias %q", handleNode.Value))
		if parser.err != nil {
			return
		}
		if !aliasLogin.MatchString(target) {
			parser.fail(loginNode, "mention alias %q: %q is not a GitHub login (letters, digits, hyphens and underscores, starting and ending with a letter or digit; an app ends in [bot])", handleNode.Value, target)
			return
		}
		aliases[lowered] = target
	}
	// A second pass over settled text must change nothing, so a login may not
	// be the handle of another alias. What the mention scanner reads as the
	// handle of a login ending in [bot] is the part before the suffix.
	for i := 0; i+1 < len(node.Content); i += 2 {
		handleNode, loginNode := node.Content[i], node.Content[i+1]
		target := aliases[strings.ToLower(handleNode.Value)]
		named := strings.TrimSuffix(target, botSuffix)
		other, isAlias := aliases[strings.ToLower(named)]
		if isAlias && !strings.EqualFold(other, target) {
			parser.fail(loginNode, "mention alias %q: %q is itself an alias; an alias must name a login, not another alias", handleNode.Value, named)
			return
		}
	}
	config.MentionAliases = aliases
}
