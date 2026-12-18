package network

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
)

func TestListMentionableUsers(test *testing.T) {
	testServer := &server{}
	client := newTestClient(test, testServer)
	page, err := client.ListMentionableUsers(context.Background(), repository, github.PageRequest{Limit: 2})
	if err != nil {
		test.Fatal(err)
	}
	want := github.Page[string]{Items: []string{"alice-example", "bob-example"}, Next: "Y3Vyc29yOnYyOpHOAAAAAg==", Total: 3}
	if diff := cmp.Diff(want, page); diff != "" {
		test.Errorf("page (-want +got):\n%s", diff)
	}
	call := testServer.Calls()[0]
	if call.Operation != operationListMentionableUsers {
		test.Errorf("operation = %q, want %q", call.Operation, operationListMentionableUsers)
	}
	wantVariables := map[string]any{"owner": "MikePors", "name": "strigidae", "first": float64(2), "after": nil}
	if diff := cmp.Diff(wantVariables, call.Variables); diff != "" {
		test.Errorf("variables (-want +got):\n%s", diff)
	}
}

func TestListMentionableUsersNotFound(test *testing.T) {
	testServer := &server{override: func(_ call, writer http.ResponseWriter) bool {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"data":{"repository":null}}`))
		return true
	}}
	_, err := newTestClient(test, testServer).ListMentionableUsers(context.Background(), repository, github.PageRequest{})
	if !errors.Is(err, github.ErrNotFound) {
		test.Errorf("err = %v, want ErrNotFound", err)
	}
}
