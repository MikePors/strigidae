package network

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/MikePors/strigidae/internal/github"
)

func TestListCommits(test *testing.T) {
	server := &server{}
	client := newTestClient(test, server)
	got, err := client.ListCommits(context.Background(), repository, 27, github.PageRequest{Limit: 1})
	if err != nil {
		test.Fatal(err)
	}
	want := github.Page[github.Commit]{Items: []github.Commit{{SHA: "abc12345", Headline: "Merge main", URL: "https://example.test/commit/abc12345"}}, Total: 2, Next: "second"}
	if difference := cmp.Diff(want, got); difference != "" {
		test.Error(difference)
	}
	variables := map[string]any{"owner": repository.Owner, "name": repository.Name, "number": float64(27), "first": float64(1), "after": nil}
	if difference := cmp.Diff(variables, server.Calls()[0].Variables); difference != "" {
		test.Error(difference)
	}
}

func TestCommitPatches(test *testing.T) {
	server := &server{override: func(request call, writer http.ResponseWriter) bool {
		if request.Path != "/repos/MikePors/strigidae/commits/abc12345" {
			test.Errorf("unexpected path %s", request.Path)
		}
		writer.Header().Set("Content-Type", "application/json")
		switch request.RawQuery {
		case "per_page=100&page=1":
			writer.Header().Set("Link", `<https://example.test/page2>; rel="next"`)
			_, _ = writer.Write([]byte(`{"files":[{"filename":"new","previous_filename":"old","status":"renamed"}]}`))
		case "per_page=100&page=2":
			_, _ = writer.Write([]byte(`{"files":[{"filename":"added","status":"added","additions":1,"patch":"@@ -0,0 +1 @@\n+hello"}]}`))
		default:
			test.Errorf("unexpected query %q", request.RawQuery)
		}
		return true
	}}
	got, err := newTestClient(test, server).CommitPatches(context.Background(), repository, "abc12345")
	if err != nil {
		test.Fatal(err)
	}
	want := []github.FilePatch{{Path: "new", PreviousPath: "old", Change: github.FileRenamed}, {Path: "added", Change: github.FileAdded, Additions: 1, Patch: "@@ -0,0 +1 @@\n+hello"}}
	if difference := cmp.Diff(want, got); difference != "" {
		test.Error(difference)
	}
}

func TestMissingCommit(test *testing.T) {
	server := &server{override: func(_ call, writer http.ResponseWriter) bool {
		writer.WriteHeader(http.StatusNotFound)
		return true
	}}
	_, err := newTestClient(test, server).CommitPatches(context.Background(), repository, "missing")
	if !errors.Is(err, github.ErrNotFound) {
		test.Errorf("got %v, want ErrNotFound", err)
	}
}
