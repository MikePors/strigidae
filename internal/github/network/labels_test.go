package network

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
)

func TestListLabels(test *testing.T) {
	testServer := &server{}
	client := newTestClient(test, testServer)
	page, err := client.ListLabels(context.Background(), repository, github.PageRequest{Limit: 2})
	if err != nil {
		test.Fatal(err)
	}
	want := github.Page[github.Label]{
		Items: []github.Label{
			{Identifier: "LA_kwDOExample01", Name: "bug", Color: "d73a4a"},
			{Identifier: "LA_kwDOExample02", Name: "good first issue", Color: "7057ff"},
		},
		Next: "Y3Vyc29yOnYyOpHOAAAAAg==", Total: 3,
	}
	if diff := cmp.Diff(want, page); diff != "" {
		test.Errorf("page (-want +got):\n%s", diff)
	}
	call := testServer.Calls()[0]
	if call.Operation != operationListLabels {
		test.Errorf("operation = %q, want %q", call.Operation, operationListLabels)
	}
	wantVariables := map[string]any{"owner": "MikePors", "name": "strigidae", "first": float64(2), "after": nil}
	if diff := cmp.Diff(wantVariables, call.Variables); diff != "" {
		test.Errorf("variables (-want +got):\n%s", diff)
	}
}

func TestListLabelsNotFound(test *testing.T) {
	testServer := &server{override: func(_ call, writer http.ResponseWriter) bool {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"data":{"repository":null}}`))
		return true
	}}
	_, err := newTestClient(test, testServer).ListLabels(context.Background(), repository, github.PageRequest{})
	if !errors.Is(err, github.ErrNotFound) {
		test.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestAddLabels(test *testing.T) {
	testServer := &server{}
	client := newTestClient(test, testServer)
	in := github.AddLabelsInput{Repository: repository, Number: 27, PullRequestIdentifier: "PR_kwDOExample01", LabelIdentifiers: []string{"LA_kwDOExample01"}}
	if err := client.AddLabels(context.Background(), in); err != nil {
		test.Fatal(err)
	}
	call := testServer.Calls()[0]
	if call.Operation != operationAddLabels {
		test.Fatalf("operation = %q, want %q", call.Operation, operationAddLabels)
	}
	if !strings.Contains(call.Query, "addLabelsToLabelable(input: {labelableId: $labelableId, labelIds: $labelIds})") {
		test.Errorf("query does not call addLabelsToLabelable:\n%s", call.Query)
	}
	want := map[string]any{"labelableId": "PR_kwDOExample01", "labelIds": []any{"LA_kwDOExample01"}}
	if diff := cmp.Diff(want, call.Variables); diff != "" {
		test.Errorf("variables (-want +got):\n%s", diff)
	}
}

func TestAddLabelsRefused(test *testing.T) {
	testServer := &server{override: func(recordedCall call, writer http.ResponseWriter) bool {
		if recordedCall.Operation != operationAddLabels {
			return false
		}
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"data":{"addLabelsToLabelable":null},"errors":[{"message":"Resource not accessible by integration"}]}`))
		return true
	}}
	err := newTestClient(test, testServer).AddLabels(context.Background(), github.AddLabelsInput{Repository: repository, Number: 27, PullRequestIdentifier: "PR_1", LabelIdentifiers: []string{"LA_1"}})
	if err == nil || !strings.Contains(err.Error(), "Resource not accessible") {
		test.Errorf("err = %v, want GitHub's message", err)
	}
}
