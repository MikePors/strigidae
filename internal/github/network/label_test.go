package network

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
)

func TestAddLabel(test *testing.T) {
	testServer := &server{}
	client := newTestClient(test, testServer)
	in := github.AddLabelInput{Repository: repository, Number: 27, PullRequestIdentifier: "PR_kwDOExample01", Name: "bug"}
	if err := client.AddLabel(context.Background(), in); err != nil {
		test.Fatal(err)
	}
	calls := testServer.Calls()
	if len(calls) != 2 || calls[0].Operation != operationRepositoryLabel || calls[1].Operation != operationAddLabel {
		test.Fatalf("calls = %+v, want the lookup then the mutation", calls)
	}
	wantLookup := map[string]any{"owner": repository.Owner, "name": repository.Name, "label": "bug"}
	if diff := cmp.Diff(wantLookup, calls[0].Variables); diff != "" {
		test.Errorf("lookup variables (-want +got):\n%s", diff)
	}
	wantMutation := map[string]any{"labelableId": "PR_kwDOExample01", "labelIds": []any{"LA_kwDOExample01"}}
	if diff := cmp.Diff(wantMutation, calls[1].Variables); diff != "" {
		test.Errorf("mutation variables (-want +got):\n%s", diff)
	}
}

func TestAddLabelUnknownLabel(test *testing.T) {
	testServer := &server{override: func(recordedCall call, writer http.ResponseWriter) bool {
		if recordedCall.Operation != operationRepositoryLabel {
			return false
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"data": {"repository": {"label": null}}}`))
		return true
	}}
	client := newTestClient(test, testServer)
	err := client.AddLabel(context.Background(), github.AddLabelInput{Repository: repository, Number: 27, PullRequestIdentifier: "PR_kwDOExample01", Name: "nope"})
	if !errors.Is(err, github.ErrNotFound) {
		test.Fatalf("error = %v, want ErrNotFound", err)
	}
	if len(testServer.Calls()) != 1 {
		test.Error("the mutation was sent for a label that does not exist")
	}
}
