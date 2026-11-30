package network

import (
	"context"
	"fmt"

	"github.com/MikePors/strigidae/internal/github"
)

// The operation names double as the fixture keys in tests.
const (
	operationRepositoryLabel = "RepositoryLabel"
	operationAddLabel        = "AddLabel"
)

const repositoryLabelQuery = `
query ` + operationRepositoryLabel + `($owner: String!, $name: String!, $label: String!) {
  repository(owner: $owner, name: $name) {
    label(name: $label) { id name }
  }
}`

const addLabelMutation = `
mutation ` + operationAddLabel + `($labelableId: ID!, $labelIds: [ID!]!) {
  addLabelsToLabelable(input: {labelableId: $labelableId, labelIds: $labelIds}) {
    labelable { __typename }
  }
}`

// AddLabel implements github.Client. GitHub's mutation takes label node IDs,
// so the name is looked up first.
func (client *Client) AddLabel(ctx context.Context, in github.AddLabelInput) error {
	var found struct {
		Repository *struct {
			Label *struct {
				Identifier string `json:"id"`
			} `json:"label"`
		} `json:"repository"`
	}
	lookup := map[string]any{"owner": in.Repository.Owner, "name": in.Repository.Name, "label": in.Name}
	if err := client.query(ctx, repositoryLabelQuery, lookup, &found); err != nil {
		return fmt.Errorf("look up label %q in %s: %w", in.Name, in.Repository, err)
	}
	if found.Repository == nil || found.Repository.Label == nil {
		return fmt.Errorf("label %q in %s: %w", in.Name, in.Repository, github.ErrNotFound)
	}
	var response map[string]any
	variables := map[string]any{"labelableId": in.PullRequestIdentifier, "labelIds": []string{found.Repository.Label.Identifier}}
	if err := client.query(ctx, addLabelMutation, variables, &response); err != nil {
		return fmt.Errorf("add label %q to %s#%d: %w", in.Name, in.Repository, in.Number, err)
	}
	return nil
}
