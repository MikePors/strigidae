package fake

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/MikePors/strigidae/internal/github"
)

// Method names of the label calls, recorded in Call.Method and accepted by
// SetError.
const (
	MethodListLabels = "ListLabels"
	MethodAddLabels  = "AddLabels"
)

// LabelAddition is a recorded successful AddLabels call.
type LabelAddition struct {
	Repository            github.Repository
	Number                int
	PullRequestIdentifier string
	LabelIdentifiers      []string
}

// SetLabels sets the labels ListLabels returns for the repository, in the
// given order. A repository with none set answers an empty list when the fake
// knows the repository (see knowsRepository), and ErrNotFound otherwise.
func (client *Client) SetLabels(repository github.Repository, labels []github.Label) {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	client.labels[repository] = slices.Clone(labels)
}

// LabelAdditions returns the successful AddLabels calls, in order.
func (client *Client) LabelAdditions() []LabelAddition {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	return slices.Clone(client.labelAdditions)
}

// ListLabels implements github.Client.
func (client *Client) ListLabels(ctx context.Context, repository github.Repository, pageRequest github.PageRequest) (github.Page[github.Label], error) {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	if err := client.begin(ctx, Call{Method: MethodListLabels, Repository: repository, Page: pageRequest}); err != nil {
		return github.Page[github.Label]{}, err
	}
	labels, ok := client.labels[repository]
	if !ok && !client.knowsRepository(repository) {
		return github.Page[github.Label]{}, fmt.Errorf("list labels of %s: %w", repository, github.ErrNotFound)
	}
	return paginate(labels, pageRequest) // a repository without labels has an empty list
}

// AddLabels implements github.Client. Like GitHub it refuses a wrong pull
// request ID and a label that does not exist, and adding one the pull request
// has changes nothing. The labels show on later reads of the pull request.
func (client *Client) AddLabels(ctx context.Context, in github.AddLabelsInput) error {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	call := Call{Method: MethodAddLabels, Repository: in.Repository, Number: in.Number, PullRequestIdentifier: in.PullRequestIdentifier}
	if err := client.begin(ctx, call); err != nil {
		return err
	}
	key := pullRequestKey{in.Repository, in.Number}
	detail, ok := client.details[key]
	switch {
	case !ok:
		return fmt.Errorf("add labels to %s#%d: %w", in.Repository, in.Number, github.ErrNotFound)
	case in.PullRequestIdentifier == "" || in.PullRequestIdentifier != detail.Identifier:
		return fmt.Errorf("add labels to %s#%d: unknown pull request ID %q", in.Repository, in.Number, in.PullRequestIdentifier)
	}
	detail.Labels = slices.Clone(detail.Labels)
	for _, identifier := range in.LabelIdentifiers {
		index := slices.IndexFunc(client.labels[in.Repository], func(label github.Label) bool { return label.Identifier == identifier })
		if index < 0 {
			return fmt.Errorf("add labels to %s#%d: unknown label ID %q", in.Repository, in.Number, identifier)
		}
		label := client.labels[in.Repository][index]
		if !slices.ContainsFunc(detail.Labels, func(existing github.Label) bool { return strings.EqualFold(existing.Name, label.Name) }) {
			detail.Labels = append(detail.Labels, github.Label{Name: label.Name, Color: label.Color})
		}
	}
	client.details[key] = detail
	client.labelAdditions = append(client.labelAdditions, LabelAddition{
		Repository: in.Repository, Number: in.Number, PullRequestIdentifier: in.PullRequestIdentifier,
		LabelIdentifiers: slices.Clone(in.LabelIdentifiers),
	})
	return nil
}

// knowsRepository reports whether the fake has anything for the repository: a
// list or search result of its pull requests, a pull request's detail, diff,
// files, threads or pending review, file or blob texts, its branches or its
// merge settings. GitHub answers an empty label list for a repository that
// exists and has no labels.
func (client *Client) knowsRepository(repository github.Repository) bool {
	if _, ok := client.lists[repository]; ok {
		return true
	}
	for key := range client.details {
		if key.repository == repository {
			return true
		}
	}
	for key := range client.diffs {
		if key.repository == repository {
			return true
		}
	}
	for key := range client.filePatches {
		if key.repository == repository {
			return true
		}
	}
	for key := range client.threads {
		if key.repository == repository {
			return true
		}
	}
	for _, pullRequests := range client.search {
		if slices.ContainsFunc(pullRequests, func(pullRequest github.PullRequest) bool { return pullRequest.Repository == repository }) {
			return true
		}
	}
	for key := range client.pending {
		if key.repository == repository {
			return true
		}
	}
	for key := range client.fileTexts {
		if key.repository == repository {
			return true
		}
	}
	for key := range client.blobTexts {
		if key.repository == repository {
			return true
		}
	}
	_, hasBranches := client.branches[repository]
	_, hasMerge := client.merge[repository]
	return hasBranches || hasMerge
}
