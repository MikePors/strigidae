package network

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/MikePors/strigidae/internal/github"
)

const listCommitsQuery = `
query ListCommits($owner: String!, $name: String!, $number: Int!, $first: Int!, $after: String) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $number) {
      commits(first: $first, after: $after) {
        totalCount
        pageInfo { hasNextPage endCursor }
        nodes { commit { oid messageHeadline url } }
      }
    }
  }
}`

// ListCommits implements github.Client.
func (client *Client) ListCommits(ctx context.Context, repository github.Repository, number int, page github.PageRequest) (github.Page[github.Commit], error) {
	var response struct {
		Repository *struct {
			PullRequest *struct {
				Commits graphqlConnection[struct {
					Commit struct{ OID, MessageHeadline, URL string }
				}]
			}
		}
	}
	variables := map[string]any{"owner": repository.Owner, "name": repository.Name, "number": number, "first": page.Size(), "after": afterCursor(page)}
	if err := client.query(ctx, listCommitsQuery, variables, &response); err != nil {
		return github.Page[github.Commit]{}, fmt.Errorf("list commits of %s#%d: %w", repository, number, err)
	}
	if response.Repository == nil || response.Repository.PullRequest == nil {
		return github.Page[github.Commit]{}, fmt.Errorf("list commits of %s#%d: %w", repository, number, github.ErrNotFound)
	}
	connection := response.Repository.PullRequest.Commits
	commits := make([]github.Commit, 0, len(connection.Nodes))
	for _, node := range connection.Nodes {
		commits = append(commits, github.Commit{SHA: node.Commit.OID, Headline: node.Commit.MessageHeadline, URL: node.Commit.URL})
	}
	return github.Page[github.Commit]{Items: commits, Next: connection.PageInfo.next(), Total: connection.TotalCount}, nil
}

// CommitPatches implements github.Client. Only the commit endpoint supplies
// these files, even when the commit is a merge.
func (client *Client) CommitPatches(ctx context.Context, repository github.Repository, sha string) ([]github.FilePatch, error) {
	var patches []github.FilePatch
	for page := 1; page <= github.CommitFileLimit/filePageSize; page++ {
		path := fmt.Sprintf("repos/%s/%s/commits/%s?per_page=%d&page=%d", url.PathEscape(repository.Owner), url.PathEscape(repository.Name), url.PathEscape(sha), filePageSize, page)
		response, err := client.rest.RequestWithContext(ctx, "GET", path, nil)
		if err != nil {
			return nil, fmt.Errorf("load commit %s: %w", sha, client.mapError(err))
		}
		var result struct{ Files []restFile }
		err = json.NewDecoder(response.Body).Decode(&result)
		_ = response.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("read commit %s: %w", sha, err)
		}
		for _, file := range result.Files {
			patches = append(patches, file.patch())
		}
		if !strings.Contains(response.Header.Get("Link"), `rel="next"`) {
			break
		}
	}
	return patches, nil
}
