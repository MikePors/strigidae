package fake

import (
	"context"
	"fmt"
	"slices"

	"github.com/MikePors/strigidae/internal/github"
)

// MethodListMentionableUsers is recorded in Call.Method and accepted by
// SetError.
const MethodListMentionableUsers = "ListMentionableUsers"

// SetMentionableUsers sets the logins ListMentionableUsers returns for the
// repository, in the given order. A repository with none set answers an empty
// list when the fake knows the repository (see knowsRepository), and
// ErrNotFound otherwise.
func (client *Client) SetMentionableUsers(repository github.Repository, logins []string) {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	client.mentionable[repository] = slices.Clone(logins)
}

// ListMentionableUsers implements github.Client.
func (client *Client) ListMentionableUsers(ctx context.Context, repository github.Repository, pageRequest github.PageRequest) (github.Page[string], error) {
	client.mutex.Lock()
	defer client.mutex.Unlock()
	if err := client.begin(ctx, Call{Method: MethodListMentionableUsers, Repository: repository, Page: pageRequest}); err != nil {
		return github.Page[string]{}, err
	}
	logins, ok := client.mentionable[repository]
	if !ok && !client.knowsRepository(repository) {
		return github.Page[string]{}, fmt.Errorf("list mentionable users of %s: %w", repository, github.ErrNotFound)
	}
	return paginate(logins, pageRequest)
}
