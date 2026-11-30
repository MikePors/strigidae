package fake

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/MikePors/strigidae/internal/github"
)

// LabelAddition is a recorded successful AddLabel.
type LabelAddition struct {
	Repository            github.Repository
	Number                int
	PullRequestIdentifier string
	// Name is the label as the caller spelled it.
	Name string
}

// SetLabels sets the labels the repository has, which AddLabel chooses from.
func (client *Client) SetLabels(repository github.Repository, labels []github.Label) {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	client.labels[repository] = slices.Clone(labels)
}

// LabelAdditions returns the successful AddLabel calls, in order.
func (client *Client) LabelAdditions() []LabelAddition {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	return slices.Clone(client.labelAdditions)
}

// AddLabel implements github.Client. Like GitHub it refuses a wrong pull
// request ID, and a label the repository does not have (matching names without
// regard to case) with ErrNotFound; a label the pull request already has
// changes nothing.
func (client *Client) AddLabel(ctx context.Context, in github.AddLabelInput) error {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	if err := client.begin(ctx, Call{Method: MethodAddLabel, Repository: in.Repository, Number: in.Number, PullRequestIdentifier: in.PullRequestIdentifier, Label: in.Name}); err != nil {
		return err
	}
	key := pullRequestKey{in.Repository, in.Number}
	detail, ok := client.details[key]
	switch {
	case !ok:
		return fmt.Errorf("%s %s#%d: %w", MethodAddLabel, in.Repository, in.Number, github.ErrNotFound)
	case in.PullRequestIdentifier == "" || in.PullRequestIdentifier != detail.Identifier:
		return fmt.Errorf("%s %s#%d: unknown pull request ID %q", MethodAddLabel, in.Repository, in.Number, in.PullRequestIdentifier)
	}
	index := slices.IndexFunc(client.labels[in.Repository], func(label github.Label) bool {
		return strings.EqualFold(label.Name, in.Name)
	})
	if index < 0 {
		return fmt.Errorf("%s %s#%d: label %q: %w", MethodAddLabel, in.Repository, in.Number, in.Name, github.ErrNotFound)
	}
	label := client.labels[in.Repository][index]
	if !slices.ContainsFunc(detail.Labels, func(have github.Label) bool { return have.Name == label.Name }) {
		detail.Labels = append(detail.Labels, label)
		client.details[key] = detail
	}
	client.labelAdditions = append(client.labelAdditions, LabelAddition{Repository: in.Repository, Number: in.Number, PullRequestIdentifier: in.PullRequestIdentifier, Name: in.Name})
	return nil
}
