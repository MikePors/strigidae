package fake

import (
	"context"
	"slices"

	"github.com/MikePors/strigidae/internal/github"
)

type commitKey struct {
	repository github.Repository
	sha        string
}

// SetCommits seeds the commits belonging to a pull request.
func (client *Client) SetCommits(repository github.Repository, number int, commits []github.Commit) {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	client.commits[pullRequestKey{repository, number}] = slices.Clone(commits)
}

// SetCommitPatches seeds the file list of a single commit.
func (client *Client) SetCommitPatches(repository github.Repository, sha string, patches []github.FilePatch) {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	client.commitPatches[commitKey{repository, sha}] = slices.Clone(patches)
}

// ListCommits implements github.Client.
func (client *Client) ListCommits(ctx context.Context, repository github.Repository, number int, page github.PageRequest) (github.Page[github.Commit], error) {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	if err := client.begin(ctx, Call{Method: MethodListCommits, Repository: repository, Number: number, Page: page}); err != nil {
		return github.Page[github.Commit]{}, err
	}
	return paginate(client.commits[pullRequestKey{repository, number}], page)
}

// CommitPatches implements github.Client.
func (client *Client) CommitPatches(ctx context.Context, repository github.Repository, sha string) ([]github.FilePatch, error) {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	if err := client.begin(ctx, Call{Method: MethodCommitPatches, Repository: repository, CommitObjectIdentifier: sha}); err != nil {
		return nil, err
	}
	patches, ok := client.commitPatches[commitKey{repository, sha}]
	if !ok {
		return nil, github.ErrNotFound
	}
	return slices.Clone(patches), nil
}
