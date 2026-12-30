package fake

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
)

func TestListMentionableUsersPages(test *testing.T) {
	repository := github.Repository{Owner: "acme", Name: "widgets"}
	client := New()
	client.SetMentionableUsers(repository, []string{"alice", "bob", "carol"})
	first, err := client.ListMentionableUsers(context.Background(), repository, github.PageRequest{Limit: 2})
	if err != nil {
		test.Fatal(err)
	}
	if diff := cmp.Diff([]string{"alice", "bob"}, first.Items); diff != "" || !first.HasMore() {
		test.Fatalf("first page = %+v (-want +got):\n%s", first, diff)
	}
	second, err := client.ListMentionableUsers(context.Background(), repository, github.PageRequest{After: first.Next, Limit: 2})
	if err != nil {
		test.Fatal(err)
	}
	if diff := cmp.Diff([]string{"carol"}, second.Items); diff != "" || second.HasMore() {
		test.Errorf("second page = %+v (-want +got):\n%s", second, diff)
	}
}

func TestListMentionableUsersOfAnUnknownRepositoryIsNotFound(test *testing.T) {
	_, err := New().ListMentionableUsers(context.Background(), github.Repository{Owner: "acme", Name: "none"}, github.PageRequest{})
	if !errors.Is(err, github.ErrNotFound) {
		test.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestListMentionableUsersRecordsTheCallAndReturnsInjectedErrors(test *testing.T) {
	repository := github.Repository{Owner: "acme", Name: "widgets"}
	client := New()
	client.SetMentionableUsers(repository, nil)
	client.SetError(MethodListMentionableUsers, errors.New("boom"))
	if _, err := client.ListMentionableUsers(context.Background(), repository, github.PageRequest{}); err == nil {
		test.Fatal("want the injected error")
	}
	calls := client.Calls()
	if len(calls) != 1 || calls[0].Method != MethodListMentionableUsers {
		test.Errorf("calls = %+v", calls)
	}
}
