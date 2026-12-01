package network

import (
	"context"
	"fmt"

	"github.com/MikePors/strigidae/internal/github"
)

// The operation names double as the fixture keys in tests.
const (
	operationListLabels = "ListLabels"
	operationAddLabels  = "AddLabels"
)

const listLabelsQuery = `
query ` + operationListLabels + `($owner: String!, $name: String!, $first: Int!, $after: String) {
  repository(owner: $owner, name: $name) {
    labels(first: $first, after: $after, orderBy: {field: NAME, direction: ASC}) {
      totalCount
      pageInfo { hasNextPage endCursor }
      nodes { id name color }
    }
  }
}`

const addLabelsMutation = `
mutation ` + operationAddLabels + `($labelableId: ID!, $labelIds: [ID!]!) {
  addLabelsToLabelable(input: {labelableId: $labelableId, labelIds: $labelIds}) {
    labelable { __typename }
  }
}`

// ListLabels implements github.Client.
func (client *Client) ListLabels(ctx context.Context, repository github.Repository, pageRequest github.PageRequest) (github.Page[github.Label], error) {
	var response struct {
		Repository *struct {
			Labels graphqlConnection[struct{ ID, Name, Color string }]
		}
	}
	variables := map[string]any{"owner": repository.Owner, "name": repository.Name, "first": pageRequest.Size(), "after": afterCursor(pageRequest)}
	if err := client.query(ctx, listLabelsQuery, variables, &response); err != nil {
		return github.Page[github.Label]{}, fmt.Errorf("list labels of %s: %w", repository, err)
	}
	if response.Repository == nil {
		return github.Page[github.Label]{}, fmt.Errorf("list labels of %s: %w", repository, github.ErrNotFound)
	}
	connection := response.Repository.Labels
	items := make([]github.Label, 0, len(connection.Nodes))
	for _, node := range connection.Nodes {
		items = append(items, github.Label{Identifier: node.ID, Name: node.Name, Color: node.Color})
	}
	return github.Page[github.Label]{Items: items, Next: connection.PageInfo.next(), Total: connection.TotalCount}, nil
}

// AddLabels implements github.Client.
func (client *Client) AddLabels(ctx context.Context, in github.AddLabelsInput) error {
	var response map[string]any
	variables := map[string]any{"labelableId": in.PullRequestIdentifier, "labelIds": in.LabelIdentifiers}
	if err := client.query(ctx, addLabelsMutation, variables, &response); err != nil {
		return fmt.Errorf("add labels to %s#%d: %w", in.Repository, in.Number, err)
	}
	return nil
}
