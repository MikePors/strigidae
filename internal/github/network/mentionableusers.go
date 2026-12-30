package network

import (
	"context"
	"fmt"

	"github.com/MikePors/strigidae/internal/github"
)

// operationListMentionableUsers doubles as the fixture key in tests.
const operationListMentionableUsers = "ListMentionableUsers"

const listMentionableUsersQuery = `
query ` + operationListMentionableUsers + `($owner: String!, $name: String!, $first: Int!, $after: String) {
  repository(owner: $owner, name: $name) {
    mentionableUsers(first: $first, after: $after) {
      totalCount
      pageInfo { hasNextPage endCursor }
      nodes { login }
    }
  }
}`

// ListMentionableUsers implements github.Client.
func (client *Client) ListMentionableUsers(ctx context.Context, repository github.Repository, pageRequest github.PageRequest) (github.Page[string], error) {
	var response struct {
		Repository *struct {
			MentionableUsers graphqlConnection[struct{ Login string }]
		}
	}
	variables := map[string]any{"owner": repository.Owner, "name": repository.Name, "first": pageRequest.Size(), "after": afterCursor(pageRequest)}
	if err := client.query(ctx, listMentionableUsersQuery, variables, &response); err != nil {
		return github.Page[string]{}, fmt.Errorf("list mentionable users of %s: %w", repository, err)
	}
	if response.Repository == nil {
		return github.Page[string]{}, fmt.Errorf("list mentionable users of %s: %w", repository, github.ErrNotFound)
	}
	connection := response.Repository.MentionableUsers
	logins := make([]string, 0, len(connection.Nodes))
	for _, node := range connection.Nodes {
		logins = append(logins, node.Login)
	}
	return github.Page[string]{Items: logins, Next: connection.PageInfo.next(), Total: connection.TotalCount}, nil
}
